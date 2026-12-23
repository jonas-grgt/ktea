package cgroups_lag_page

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/lagmon"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type result struct {
	lag lagmon.Lag
	err error
}

// feed is a fetcher whose polls return what the test sends, a poll waits until it does.
type feed struct {
	results chan result
}

func (f *feed) FetchLag(ctx context.Context, _, _ string) (lagmon.Lag, error) {
	select {
	case r := <-f.results:
		return r.lag, r.err
	case <-ctx.Done():
		return lagmon.Lag{}, ctx.Err()
	}
}

// fixture is a page with a registry whose monitors poll as soon as the test sends a result.
type fixture struct {
	t        *testing.T
	feed     *feed
	registry *lagmon.Registry
	page     *Model
	key      lagmon.SeriesKey
	mu       sync.Mutex
	now      time.Time
}

func newFixture(t *testing.T, topic string) *fixture {
	f := &fixture{t: t, feed: &feed{results: make(chan result)}, now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local)}
	instant := make(chan time.Time)
	close(instant)
	f.registry = lagmon.NewRegistry("cluster", f.feed, lagmon.Options{
		Interval: 5 * time.Second,
		Now: func() time.Time {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.now = f.now.Add(5 * time.Second)
			return f.now
		},
		After: func(time.Duration) <-chan time.Time { return instant },
	})
	t.Cleanup(func() { f.registry.StopAll(time.Second) })
	f.key = f.registry.Key("grp", topic)
	page, _, err := New(f.registry, f.key, tabs.NewMockCGroupsTabNavigator())
	require.NoError(t, err)
	f.page = page
	return f
}

// push makes the monitor take a sample and waits until it has.
func (f *fixture) push(lag lagmon.Lag, err error) {
	f.t.Helper()
	monitor := f.registry.Get(f.key)
	n := len(monitor.Snapshot())
	f.feed.results <- result{lag, err}
	require.Eventually(f.t, func() bool { return len(monitor.Snapshot()) > n }, 2*time.Second, time.Millisecond)
}

// tick delivers the tick of the page's current render loop.
func (f *fixture) tick() tea.Cmd {
	return f.page.Update(TickMsg{ReqID: f.page.ticks.Current()})
}

func (f *fixture) render(width, height int) string {
	ktx := tests.NewKontext()
	ktx.WindowWidth = width
	ktx.AvailableHeight = height
	return ansi.Strip(f.page.View(ktx, ui.NewRenderer(ktx)))
}

func total(n int64) lagmon.Lag {
	return lagmon.Lag{Total: n, ByTopic: map[string]int64{"orders": n}}
}

func TestEmptyState(t *testing.T) {
	f := newFixture(t, "")

	render := f.render(100, 30)

	assert.Contains(t, render, "Lag · grp")
	assert.Contains(t, render, "Collecting samples…")
	assert.Contains(t, render, "Lag -")

	f.push(total(5), nil)
	f.tick()
	render = f.render(100, 30)
	assert.Contains(t, render, "Collecting samples…", "a line needs two samples")
	assert.Contains(t, render, "Lag 5 ·")
}

func TestHeader(t *testing.T) {
	f := newFixture(t, "orders")
	f.push(total(1000), nil)
	f.push(total(1250), nil)
	f.tick()

	render := f.render(120, 30)

	assert.Contains(t, render, "Lag · grp / orders")
	assert.Contains(t, render, "Lag 1,250 ↑ +50 msg/s · every 5s · 2 samples · since 12:00:05")
	assert.NotContains(t, render, "Collecting samples…")

	f.push(total(1000), nil)
	f.tick()
	assert.Contains(t, f.render(120, 30), "Lag 1,000 ↓ -50 msg/s")

	f.push(total(1000), nil)
	f.tick()
	assert.Contains(t, f.render(120, 30), "Lag 1,000 → 0 msg/s")
}

func TestLegend(t *testing.T) {
	t.Run("a group has a line per topic", func(t *testing.T) {
		f := newFixture(t, "")
		lag := lagmon.Lag{Total: 30, ByTopic: map[string]int64{"orders": 20, "payments": 10}}
		f.push(lag, nil)
		f.push(lag, nil)
		f.tick()

		assert.Contains(t, f.render(100, 30), "━ total  ━ orders  ━ payments")
	})

	t.Run("at most the topics with the most lag", func(t *testing.T) {
		f := newFixture(t, "")
		lag := lagmon.Lag{ByTopic: map[string]int64{"t1": 1, "t2": 2, "t3": 3, "t4": 4, "t5": 5, "t6": 6, "t7": 7, "t8": 0}}
		f.push(lag, nil)
		f.push(lag, nil)
		f.tick()

		render := f.render(150, 30)
		assert.Contains(t, render, "━ total  ━ t7  ━ t6  ━ t5  ━ t4  ━ t3  ━ t2")
		assert.NotContains(t, render, "━ t1")
	})

	t.Run("the total can be hidden", func(t *testing.T) {
		f := newFixture(t, "")
		lag := lagmon.Lag{Total: 30, ByTopic: map[string]int64{"orders": 20, "payments": 10}}
		f.push(lag, nil)
		f.push(lag, nil)
		f.tick()

		f.page.Update(tests.Key('t'))

		render := f.render(100, 30)
		assert.Contains(t, render, "━ orders  ━ payments")
		assert.NotContains(t, render, "━ total")
	})

	t.Run("a topic has a single line", func(t *testing.T) {
		f := newFixture(t, "orders")
		f.push(total(1), nil)
		f.push(total(2), nil)
		f.tick()

		assert.NotContains(t, f.render(100, 30), "━")
	})
}

func TestTicks(t *testing.T) {
	t.Run("take the new samples", func(t *testing.T) {
		f := newFixture(t, "orders")
		f.push(total(1), nil)

		assert.Contains(t, f.render(100, 30), "0 samples", "the samples are taken on the next tick")
		assert.NotNil(t, f.tick(), "the loop goes on")
		assert.Contains(t, f.render(100, 30), "1 samples")
	})

	t.Run("of an earlier loop are dropped", func(t *testing.T) {
		f := newFixture(t, "orders")
		stale := f.page.ticks.Current()
		f.page.Update(ui.RegainedFocusMsg{})
		f.push(total(1), nil)

		assert.Nil(t, f.page.Update(TickMsg{ReqID: stale}), "a stale loop ends")
		assert.Contains(t, f.render(100, 30), "0 samples")
		assert.NotNil(t, f.tick())
		assert.Contains(t, f.render(100, 30), "1 samples")
	})
}

func TestStop(t *testing.T) {
	f := newFixture(t, "")
	monitor := f.registry.Get(f.key)

	cmd := f.page.Update(tests.Key('x'))

	assert.Equal(t, tabs.BackFromLagPageCalledMsg{}, cmd())
	assert.False(t, f.registry.Has(f.key))
	<-monitor.Done()
}

func TestGoBackKeepsMonitoring(t *testing.T) {
	f := newFixture(t, "")

	cmd := f.page.Update(tests.Key(tea.KeyEscape))

	assert.Equal(t, tabs.BackFromLagPageCalledMsg{}, cmd())
	assert.True(t, f.registry.Has(f.key))
	assert.True(t, f.registry.Get(f.key).Status().Running)
}

func TestFailedPolls(t *testing.T) {
	f := newFixture(t, "orders")
	f.push(total(1), nil)
	f.push(lagmon.Lag{}, errors.New("broker unreachable"))
	f.tick()
	assert.Contains(t, f.render(100, 30), "Last poll failed: broker unreachable")

	f.push(lagmon.Lag{}, errors.New("broker unreachable"))
	f.tick()
	render := f.render(100, 30)
	assert.Contains(t, render, "Last 2 polls failed: broker unreachable")
	assert.Contains(t, render, "Collecting samples…", "failed polls are no points")

	f.push(total(3), nil)
	f.tick()
	render = f.render(100, 30)
	assert.NotContains(t, render, "failed")
	assert.Contains(t, render, "Lag 3 ↑")
}

func TestPartitionWarnings(t *testing.T) {
	f := newFixture(t, "orders")
	f.push(lagmon.Lag{Total: 1, Uncommitted: 3, Partial: true}, nil)
	f.tick()

	render := f.render(120, 30)
	assert.Contains(t, render, "3 partitions have no committed offset")
	assert.Contains(t, render, "The end offset of some partitions was not found")
}

func TestSmallWindows(t *testing.T) {
	f := newFixture(t, "")
	lag := lagmon.Lag{Total: 30, ByTopic: map[string]int64{"orders": 20, "payments": 10}}
	f.push(lag, nil)
	f.push(lagmon.Lag{}, errors.New("down"))
	f.push(lag, nil)
	f.tick()

	for _, size := range [][2]int{{0, 0}, {1, 1}, {5, 3}, {19, 5}, {20, 6}, {25, 9}, {40, 12}} {
		assert.NotPanics(t, func() { f.render(size[0], size[1]) }, "%dx%d", size[0], size[1])
	}
	assert.Contains(t, f.render(40, 7), "window too small")
	assert.NotContains(t, f.render(100, 30), "window too small")
}

func TestShortcuts(t *testing.T) {
	group := newFixture(t, "")
	topic := newFixture(t, "orders")

	assert.Equal(t, []string{"Go Back", "Stop Monitoring", "Toggle Total", "Refresh Now"}, names(group.page))
	assert.Equal(t, []string{"Go Back", "Stop Monitoring", "Refresh Now"}, names(topic.page))
}

func names(m *Model) []string {
	var out []string
	for _, s := range m.Shortcuts() {
		out = append(out, s.Name)
	}
	return out
}

func TestTooManyMonitors(t *testing.T) {
	registry := lagmon.NewRegistry("cluster", &feed{results: make(chan result)}, lagmon.Options{MaxMonitors: 1})
	defer registry.StopAll(time.Second)
	_, _, err := New(registry, registry.Key("a", ""), tabs.NewMockCGroupsTabNavigator())
	require.NoError(t, err)

	_, _, err = New(registry, registry.Key("b", ""), tabs.NewMockCGroupsTabNavigator())

	assert.ErrorAs(t, err, &lagmon.TooManyMonitorsError{})
}

func TestBuildChart(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local)
	series := []chartSeries{{Name: "total", Points: []chartPoint{
		{At: at, Value: 10},
		{At: at.Add(5 * time.Second), Gap: true},
		{At: at.Add(10 * time.Second), Value: 1500},
	}}}

	chart := ansi.Strip(buildChart(60, 10, series))

	assert.Contains(t, chart, "12:00:00")
	assert.Contains(t, chart, "1.7k", "the top of the axis leaves room above the highest value")
	assert.Equal(t, "window too small for chart", buildChart(19, 10, series))
	assert.Equal(t, "window too small for chart", buildChart(60, 5, series))
	assert.NotPanics(t, func() { buildChart(60, 10, nil) })
	assert.NotPanics(t, func() { buildChart(60, 10, []chartSeries{{Name: "gaps", Points: []chartPoint{{At: at, Gap: true}}}}) })
}

func TestCompact(t *testing.T) {
	assert.Equal(t, "950", compact(950))
	assert.Equal(t, "12.3k", compact(12_345))
	assert.Equal(t, "2k", compact(2_000))
	assert.Equal(t, "4.1M", compact(4_100_000))
	assert.Equal(t, "1G", compact(1e9))
	assert.Equal(t, "-50", compact(-50))
}
