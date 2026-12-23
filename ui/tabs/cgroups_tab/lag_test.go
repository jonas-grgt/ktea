package cgroups_tab

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/lagmon"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// feedingFetcher returns the lags the test sends, a poll waits until it does.
type feedingFetcher chan lagmon.Lag

func (f feedingFetcher) FetchLag(ctx context.Context, _, _ string) (lagmon.Lag, error) {
	select {
	case lag := <-f:
		return lag, nil
	case <-ctx.Done():
		return lagmon.Lag{}, ctx.Err()
	}
}

func newLagTab(registry *lagmon.Registry) *Model {
	groupsTab, _ := New(&MockConsumerGroupLister{}, &MockConsumerGroupDeleter{}, &MockConsumerGroupOffsetLister{}, kadmin.NewMockKadmin(), registry, statusbar.New())
	return groupsTab
}

func totalsOf(samples []lagmon.Sample) []int64 {
	var out []int64
	for _, s := range samples {
		out = append(out, s.Total)
	}
	return out
}

// The monitor keeps sampling after leaving the chart, reopening it shows the samples taken meanwhile.
func TestLagIsMonitoredWhileTheChartIsNotShown(t *testing.T) {
	ktx := tests.NewKontext()
	fetcher := make(feedingFetcher)
	instant := make(chan time.Time)
	close(instant)
	registry := lagmon.NewRegistry("cluster", fetcher, lagmon.Options{After: func(time.Duration) <-chan time.Time { return instant }})
	defer registry.StopAll(time.Second)
	groupsTab := newLagTab(registry)
	groupsTab.Update(kadmin.ConsumerGroupsListedMsg{ConsumerGroups: []*kadmin.ConsumerGroup{{Name: "grp"}}})
	groupsTab.View(ktx, tests.Renderer)
	key := registry.Key("grp", "")
	push := func(lags ...int64) {
		t.Helper()
		monitor := registry.Get(key)
		n := len(monitor.Snapshot())
		for _, lag := range lags {
			fetcher <- lagmon.Lag{Total: lag, ByTopic: map[string]int64{"orders": lag}}
		}
		require.Eventually(t, func() bool { return len(monitor.Snapshot()) == n+len(lags) }, 2*time.Second, time.Millisecond)
	}

	groupsTab.Update(tests.Key('w'))
	monitor := registry.Get(key)
	require.NotNil(t, monitor, "opening the chart starts monitoring")
	push(10, 20)
	groupsTab.Update(ui.RegainedFocusMsg{})
	assert.Contains(t, ansi.Strip(groupsTab.View(ktx, tests.Renderer)), "2 samples")

	groupsTab.Update(tests.Key(tea.KeyEscape))
	render := ansi.Strip(groupsTab.View(ktx, tests.Renderer))
	assert.Contains(t, render, "grp ◉", "back on the groups, marked as monitored")
	assert.NotContains(t, render, "samples")

	push(30, 40)

	groupsTab.Update(tests.Key('w'))
	assert.Same(t, monitor, registry.Get(key), "the monitor is reused")
	assert.True(t, monitor.Status().Running)
	assert.Equal(t, []int64{10, 20, 30, 40}, totalsOf(monitor.Snapshot()))
	assert.Contains(t, ansi.Strip(groupsTab.View(ktx, tests.Renderer)), "Lag 40 ↑")

	groupsTab.Update(tests.Key('x'))
	render = ansi.Strip(groupsTab.View(ktx, tests.Renderer))
	assert.False(t, registry.Has(key), "stopped")
	assert.Contains(t, render, "grp")
	assert.NotContains(t, render, "grp ◉")
}

// The chart returns to the topics of the group it was opened from.
func TestLagChartReturnsToTheTopics(t *testing.T) {
	ktx := tests.NewKontext()
	registry := lagmon.NewRegistry("cluster", make(feedingFetcher), lagmon.Options{})
	defer registry.StopAll(time.Second)
	groupsTab := newLagTab(registry)
	groupsTab.ToCGroupTopicsPage("grp")
	groupsTab.Update(kadmin.OffsetListedMsg{Offsets: []kadmin.TopicPartitionOffset{{Topic: "orders"}}})
	groupsTab.View(ktx, tests.Renderer)

	groupsTab.Update(tests.Key('w'))
	assert.Contains(t, ansi.Strip(groupsTab.View(ktx, tests.Renderer)), "Lag · grp / orders")

	groupsTab.Update(tests.Key(tea.KeyEscape))
	assert.Contains(t, ansi.Strip(groupsTab.View(ktx, tests.Renderer)), "orders ◉")

	groupsTab.Update(tests.Key('W'))
	assert.Contains(t, ansi.Strip(groupsTab.View(ktx, tests.Renderer)), "Lag · grp ")
	assert.True(t, registry.Has(registry.Key("grp", "")))
}

// Starting more monitors than allowed keeps the page and tells why.
func TestTooManyLagMonitors(t *testing.T) {
	ktx := tests.NewKontext()
	registry := lagmon.NewRegistry("cluster", make(feedingFetcher), lagmon.Options{MaxMonitors: 1})
	defer registry.StopAll(time.Second)
	registry.Start(registry.Key("other", ""))
	groupsTab := newLagTab(registry)
	groupsTab.Update(kadmin.ConsumerGroupsListedMsg{ConsumerGroups: []*kadmin.ConsumerGroup{{Name: "grp"}}})
	groupsTab.View(ktx, tests.Renderer)

	cmd := groupsTab.Update(tests.Key('w'))
	groupsTab.Update(cmd())

	render := ansi.Strip(groupsTab.View(ktx, tests.Renderer))
	assert.Contains(t, render, "Unable to monitor the lag: at most 1 lags can be monitored at the same time")
	assert.NotContains(t, render, "Lag · grp")
}
