package lagmon

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// clock is a fake clock: Now advances by a second on every call and After waits are released by the test.
type clock struct {
	mu     sync.Mutex
	now    time.Time
	waits  chan time.Duration
	fire   chan time.Time
	called atomic.Int32
}

func newClock() *clock {
	return &clock{
		now:   time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
		waits: make(chan time.Duration, 100),
		fire:  make(chan time.Time),
	}
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Second)
	return c.now
}

func (c *clock) After(d time.Duration) <-chan time.Time {
	c.called.Add(1)
	c.waits <- d
	return c.fire
}

// tick releases the wait for the next poll.
func (c *clock) tick(t *testing.T) {
	t.Helper()
	select {
	case c.fire <- time.Time{}:
	case <-time.After(2 * time.Second):
		t.Fatal("the monitor does not wait for its next poll")
	}
}

// nextWait returns the wait the monitor asked for.
func (c *clock) nextWait(t *testing.T) time.Duration {
	t.Helper()
	select {
	case d := <-c.waits:
		return d
	case <-time.After(2 * time.Second):
		t.Fatal("the monitor does not wait for its next poll")
		return 0
	}
}

// scriptedFetcher returns the lags or errors it is given, in order, the last one repeatedly.
type scriptedFetcher struct {
	mu      sync.Mutex
	results []any
	calls   int
}

func (f *scriptedFetcher) FetchLag(context.Context, string, string) (Lag, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.results[min(f.calls, len(f.results)-1)]
	f.calls++
	if err, ok := r.(error); ok {
		return Lag{}, err
	}
	return Lag{Total: r.(int64)}, nil
}

func newTestRegistry(f Fetcher, c *clock, opts Options) *Registry {
	opts.Now = c.Now
	opts.After = c.After
	return NewRegistry("cluster", f, opts)
}

// samplesOf waits until the monitor has n samples and returns them.
func samplesOf(t *testing.T, m *Monitor, n int) []Sample {
	t.Helper()
	var s []Sample
	require.Eventually(t, func() bool {
		s = m.Snapshot()
		return len(s) >= n
	}, 2*time.Second, time.Millisecond)
	return s
}

func totals(samples []Sample) []int64 {
	var out []int64
	for _, s := range samples {
		out = append(out, s.Total)
	}
	return out
}

func TestRing(t *testing.T) {
	t.Run("keeps the samples oldest first", func(t *testing.T) {
		r := newRing(3)
		r.push(Sample{Lag: Lag{Total: 1}})
		r.push(Sample{Lag: Lag{Total: 2}})

		assert.Equal(t, []int64{1, 2}, totals(r.snapshot()))
	})

	t.Run("drops the oldest sample when full", func(t *testing.T) {
		r := newRing(3)
		for i := range int64(5) {
			r.push(Sample{Lag: Lag{Total: i}})
		}

		assert.Equal(t, []int64{2, 3, 4}, totals(r.snapshot()))
	})

	t.Run("snapshot is a copy", func(t *testing.T) {
		r := newRing(3)
		r.push(Sample{Lag: Lag{Total: 1}})
		s := r.snapshot()
		s[0].Total = 99
		r.push(Sample{Lag: Lag{Total: 2}})

		assert.Equal(t, []int64{1, 2}, totals(r.snapshot()))
		assert.Equal(t, int64(99), s[0].Total)
	})
}

func TestBackoff(t *testing.T) {
	assert.Equal(t, 5*time.Second, backoff(5*time.Second, time.Minute, 0))
	assert.Equal(t, 10*time.Second, backoff(5*time.Second, time.Minute, 1))
	assert.Equal(t, 40*time.Second, backoff(5*time.Second, time.Minute, 3))
	assert.Equal(t, time.Minute, backoff(5*time.Second, time.Minute, 4))
	assert.Equal(t, time.Minute, backoff(5*time.Second, time.Minute, 100))
	// a limit below the interval never polls more often than the interval
	assert.Equal(t, 2*time.Minute, backoff(2*time.Minute, time.Minute, 1))
}

func TestMonitorSamplesOnEveryInterval(t *testing.T) {
	c := newClock()
	r := newTestRegistry(&scriptedFetcher{results: []any{int64(10), int64(20), int64(30)}}, c, Options{Interval: 5 * time.Second})
	defer r.StopAll(time.Second)

	m, err := r.Start(r.Key("group", ""))
	require.NoError(t, err)

	samplesOf(t, m, 1)
	assert.Equal(t, 5*time.Second, c.nextWait(t))
	c.tick(t)
	c.tick(t)
	s := samplesOf(t, m, 3)

	assert.Equal(t, []int64{10, 20, 30}, totals(s))
	assert.True(t, s[0].At.Before(s[1].At), "samples are taken with the injected clock")
	assert.Equal(t, Status{Running: true, StartedAt: c.now.Add(-3 * time.Second), Interval: 5 * time.Second}, m.Status())
}

func TestMonitorKeepsMaxPoints(t *testing.T) {
	c := newClock()
	r := newTestRegistry(&scriptedFetcher{results: []any{int64(1), int64(2), int64(3), int64(4)}}, c, Options{MaxPoints: 2})
	defer r.StopAll(time.Second)

	m, _ := r.Start(r.Key("group", ""))
	samplesOf(t, m, 1)
	c.tick(t)
	c.tick(t)
	c.tick(t)

	require.Eventually(t, func() bool {
		return assert.ObjectsAreEqual([]int64{3, 4}, totals(m.Snapshot()))
	}, 2*time.Second, time.Millisecond)
}

func TestFailedPollsBackOff(t *testing.T) {
	c := newClock()
	boom := errors.New("broker down")
	f := &scriptedFetcher{results: []any{boom, boom, boom, int64(7)}}
	r := newTestRegistry(f, c, Options{Interval: 5 * time.Second, MaxBackoff: 15 * time.Second})
	defer r.StopAll(time.Second)

	m, _ := r.Start(r.Key("group", ""))

	assert.Equal(t, 10*time.Second, c.nextWait(t))
	assert.Equal(t, 1, m.Status().Failures)
	c.tick(t)
	assert.Equal(t, 15*time.Second, c.nextWait(t))
	c.tick(t)
	assert.Equal(t, 15*time.Second, c.nextWait(t), "the wait is limited")
	assert.Equal(t, 3, m.Status().Failures)
	c.tick(t)

	assert.Equal(t, 5*time.Second, c.nextWait(t), "a successful poll resets the wait")
	assert.Equal(t, 0, m.Status().Failures)
	s := m.Snapshot()
	require.Len(t, s, 4)
	assert.ErrorIs(t, s[0].Err, boom, "failed polls are kept as samples")
	assert.NoError(t, s[3].Err)
	assert.Equal(t, int64(7), s[3].Total)
}

func TestStartIsIdempotent(t *testing.T) {
	c := newClock()
	f := &scriptedFetcher{results: []any{int64(1)}}
	r := newTestRegistry(f, c, Options{})
	defer r.StopAll(time.Second)

	first, err := r.Start(r.Key("group", ""))
	require.NoError(t, err)
	second, err := r.Start(r.Key("group", ""))
	require.NoError(t, err)

	assert.Same(t, first, second)
	samplesOf(t, first, 1)
	c.nextWait(t)
	assert.Equal(t, int32(1), c.called.Load(), "a single poller runs")
}

func TestMonitorsAreCapped(t *testing.T) {
	r := newTestRegistry(&scriptedFetcher{results: []any{int64(1)}}, newClock(), Options{MaxMonitors: 2})
	defer r.StopAll(time.Second)

	_, err := r.Start(r.Key("a", ""))
	require.NoError(t, err)
	_, err = r.Start(r.Key("b", ""))
	require.NoError(t, err)
	_, err = r.Start(r.Key("c", ""))
	assert.ErrorAs(t, err, &TooManyMonitorsError{})
	assert.Equal(t, "at most 2 lags can be monitored at the same time, stop one first", err.Error())

	_, err = r.Start(r.Key("a", ""))
	assert.NoError(t, err, "a running monitor can still be reopened")

	r.Stop(r.Key("a", ""))
	_, err = r.Start(r.Key("c", ""))
	assert.NoError(t, err, "stopping one makes room")
}

// blockingFetcher blocks until its ctx is done, or forever when it ignores ctx.
type blockingFetcher struct {
	ignoreCtx bool
	entered   chan struct{}
	cancelled chan struct{}
}

func (f *blockingFetcher) FetchLag(ctx context.Context, _, _ string) (Lag, error) {
	f.entered <- struct{}{}
	if f.ignoreCtx {
		select {}
	}
	<-ctx.Done()
	close(f.cancelled)
	return Lag{}, ctx.Err()
}

func TestStopCancelsTheFetchInProgress(t *testing.T) {
	f := &blockingFetcher{entered: make(chan struct{}, 1), cancelled: make(chan struct{})}
	r := newTestRegistry(f, newClock(), Options{})
	key := r.Key("group", "topic")
	m, _ := r.Start(key)
	<-f.entered

	r.Stop(key)

	select {
	case <-f.cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("the fetch was not cancelled")
	}
	<-m.Done()
	assert.False(t, m.Status().Running)
	assert.Empty(t, m.Snapshot(), "the cancelled fetch is not recorded")
	assert.False(t, r.Has(key))
	assert.Nil(t, r.Get(key))
}

func TestStopAllWaitsForThePollers(t *testing.T) {
	t.Run("returns once they stopped", func(t *testing.T) {
		f := &blockingFetcher{entered: make(chan struct{}, 2), cancelled: make(chan struct{})}
		r := newTestRegistry(f, newClock(), Options{})
		a, _ := r.Start(r.Key("a", ""))
		<-f.entered

		assert.True(t, r.StopAll(2*time.Second))

		select {
		case <-a.Done():
		default:
			t.Fatal("StopAll returned before the poller stopped")
		}
		assert.Empty(t, r.List())
		_, err := r.Start(r.Key("b", ""))
		assert.ErrorIs(t, err, ErrStopped)
	})

	t.Run("a fetch ignoring its context does not hold it up", func(t *testing.T) {
		f := &blockingFetcher{ignoreCtx: true, entered: make(chan struct{}, 1)}
		r := newTestRegistry(f, newClock(), Options{})
		r.Start(r.Key("a", ""))
		<-f.entered

		assert.True(t, r.StopAll(2*time.Second))
	})
}

// panickingFetcher panics like a fetch on a closed client may do.
type panickingFetcher struct{}

func (panickingFetcher) FetchLag(context.Context, string, string) (Lag, error) {
	panic("client is closed")
}

func TestPanickingFetchIsAFailedPoll(t *testing.T) {
	r := newTestRegistry(panickingFetcher{}, newClock(), Options{})
	m, _ := r.Start(r.Key("group", ""))

	s := samplesOf(t, m, 1)

	assert.ErrorContains(t, s[0].Err, "client is closed")
	assert.Equal(t, 1, m.Status().Failures)
	assert.True(t, r.StopAll(2*time.Second))
}

func TestPollNow(t *testing.T) {
	c := newClock()
	r := newTestRegistry(&scriptedFetcher{results: []any{int64(1), int64(2)}}, c, Options{})
	defer r.StopAll(time.Second)
	m, _ := r.Start(r.Key("group", ""))
	samplesOf(t, m, 1)
	c.nextWait(t)

	m.PollNow()

	assert.Equal(t, []int64{1, 2}, totals(samplesOf(t, m, 2)))
}

func TestRegistry(t *testing.T) {
	r := newTestRegistry(&scriptedFetcher{results: []any{int64(1)}}, newClock(), Options{})
	defer r.StopAll(time.Second)

	r.Start(r.Key("b", ""))
	r.Start(r.Key("a", "t2"))
	r.Start(r.Key("a", "t1"))

	assert.Equal(t, []SeriesKey{
		{Cluster: "cluster", Group: "a", Topic: "t1"},
		{Cluster: "cluster", Group: "a", Topic: "t2"},
		{Cluster: "cluster", Group: "b"},
	}, r.List())
	assert.True(t, r.HasGroup("a"), "a topic of the group is monitored")
	assert.True(t, r.HasGroup("b"))
	assert.False(t, r.HasGroup("c"))
	assert.True(t, r.Has(r.Key("a", "t1")))
	assert.False(t, r.Has(r.Key("a", "")))
	assert.True(t, r.Key("a", "").GroupLevel())
	assert.False(t, r.Key("a", "t1").GroupLevel())
}

func TestRegistriesAreIsolated(t *testing.T) {
	a := newTestRegistry(&scriptedFetcher{results: []any{int64(1)}}, newClock(), Options{})
	b := newTestRegistry(&scriptedFetcher{results: []any{int64(2)}}, newClock(), Options{})
	defer b.StopAll(time.Second)

	a.Start(a.Key("group", ""))
	a.StopAll(time.Second)

	assert.False(t, b.Has(b.Key("group", "")))
	_, err := b.Start(b.Key("group", ""))
	assert.NoError(t, err, "stopping one registry leaves the other usable")
}

func TestSnapshotWhilePolling(t *testing.T) {
	var n atomic.Int64
	f := FetcherFunc(func(context.Context, string, string) (Lag, error) {
		v := n.Add(1)
		return Lag{Total: v, ByTopic: map[string]int64{"t": v}}, nil
	})
	instant := make(chan time.Time)
	close(instant)
	r := NewRegistry("cluster", f, Options{MaxPoints: 50, After: func(time.Duration) <-chan time.Time { return instant }})
	m, _ := r.Start(r.Key("group", ""))

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 200 {
				s := m.Snapshot()
				for i := 1; i < len(s); i++ {
					assert.Less(t, s[i-1].Total, s[i].Total)
				}
				_ = m.Status()
			}
		})
	}
	wg.Wait()
	assert.True(t, r.StopAll(2*time.Second))
}
