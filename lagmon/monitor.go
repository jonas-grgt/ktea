package lagmon

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Monitor polls the lag of one SeriesKey until it is stopped.
type Monitor struct {
	key     SeriesKey
	fetcher Fetcher
	opts    Options
	started time.Time

	mu       sync.RWMutex
	samples  *ring
	failures int
	running  bool

	cancel context.CancelFunc
	// wake cuts the wait for the next poll short
	wake chan struct{}
	done chan struct{}
}

// Status is the state of a monitor besides its samples.
type Status struct {
	Running bool
	// Failures is the number of polls that failed in a row, 0 after a successful poll.
	Failures  int
	StartedAt time.Time
	Interval  time.Duration
}

func newMonitor(key SeriesKey, fetcher Fetcher, opts Options) *Monitor {
	return &Monitor{
		key:     key,
		fetcher: fetcher,
		opts:    opts,
		started: opts.Now(),
		samples: newRing(opts.MaxPoints),
		running: true,
		wake:    make(chan struct{}, 1),
		done:    make(chan struct{}),
	}
}

// Key returns what the monitor samples.
func (m *Monitor) Key() SeriesKey {
	return m.key
}

// Snapshot returns a copy of the samples, oldest first.
func (m *Monitor) Snapshot() []Sample {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.samples.snapshot()
}

// Status returns whether the monitor still polls and how its last polls went.
func (m *Monitor) Status() Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return Status{
		Running:   m.running,
		Failures:  m.failures,
		StartedAt: m.started,
		Interval:  m.opts.Interval,
	}
}

// PollNow polls right away instead of waiting for the interval to pass.
func (m *Monitor) PollNow() {
	select {
	case m.wake <- struct{}{}:
	default:
		// a poll is already pending
	}
}

// Done is closed once the monitor has stopped polling.
func (m *Monitor) Done() <-chan struct{} {
	return m.done
}

func (m *Monitor) push(s Sample) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.samples.push(s)
	if s.Err != nil {
		m.failures++
	} else {
		m.failures = 0
	}
}

func (m *Monitor) stopped() {
	m.mu.Lock()
	m.running = false
	m.mu.Unlock()
	close(m.done)
}

// run polls until ctx is done. The first poll happens right away.
func (m *Monitor) run(ctx context.Context) {
	defer m.stopped()
	for {
		s, ok := m.poll(ctx)
		if !ok {
			return
		}
		m.push(s)

		delay := backoff(m.opts.Interval, m.opts.MaxBackoff, m.Status().Failures)
		select {
		case <-ctx.Done():
			return
		case <-m.wake:
		case <-m.opts.After(delay):
		}
	}
}

// poll fetches the lag once, it reports false when ctx is done before the fetch returns.
// The fetch runs on its own goroutine, so a fetch that ignores ctx does not keep the monitor from stopping.
func (m *Monitor) poll(ctx context.Context) (Sample, bool) {
	type result struct {
		lag Lag
		err error
	}
	results := make(chan result, 1)
	go func() {
		// a fetch abandoned on a cluster switch or quit runs on a closed client, it must not take ktea down
		defer func() {
			if p := recover(); p != nil {
				results <- result{err: fmt.Errorf("fetching the lag failed: %v", p)}
			}
		}()
		lag, err := m.fetcher.FetchLag(ctx, m.key.Group, m.key.Topic)
		results <- result{lag, err}
	}()
	select {
	case <-ctx.Done():
		return Sample{}, false
	case r := <-results:
		if ctx.Err() != nil {
			return Sample{}, false
		}
		return Sample{At: m.opts.Now(), Lag: r.lag, Err: r.err}, true
	}
}

// backoff is the wait before the next poll: the interval, doubled for every failed poll in a row up to limit.
func backoff(interval, limit time.Duration, failures int) time.Duration {
	d := interval
	for range failures {
		d *= 2
		if d >= limit {
			return max(limit, interval)
		}
	}
	return d
}
