package lagmon

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	DefaultInterval    = 5 * time.Second
	DefaultMaxPoints   = 720
	DefaultMaxMonitors = 10
	DefaultMaxBackoff  = 60 * time.Second
)

// ErrStopped is returned when a monitor is started on a registry that has been stopped.
var ErrStopped = errors.New("lag monitoring has been stopped")

// TooManyMonitorsError is returned when starting a monitor would exceed the maximum.
type TooManyMonitorsError struct {
	Max int
}

func (e TooManyMonitorsError) Error() string {
	return fmt.Sprintf("at most %d lags can be monitored at the same time, stop one first", e.Max)
}

// Options tune the monitors of a registry, zero values take the defaults.
type Options struct {
	// Interval is the time between two polls.
	Interval time.Duration
	// MaxPoints is the number of samples kept per monitor, older ones are dropped.
	MaxPoints int
	// MaxMonitors is the number of monitors that can run at the same time.
	MaxMonitors int
	// MaxBackoff limits the wait after failed polls.
	MaxBackoff time.Duration
	// Now and After are the clock, replaced by tests.
	Now   func() time.Time
	After func(time.Duration) <-chan time.Time
}

func (o Options) withDefaults() Options {
	if o.Interval <= 0 {
		o.Interval = DefaultInterval
	}
	if o.MaxPoints <= 0 {
		o.MaxPoints = DefaultMaxPoints
	}
	if o.MaxMonitors <= 0 {
		o.MaxMonitors = DefaultMaxMonitors
	}
	if o.MaxBackoff <= 0 {
		o.MaxBackoff = DefaultMaxBackoff
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.After == nil {
		o.After = time.After
	}
	return o
}

// Registry holds the monitors of one cluster. It is safe for concurrent use.
type Registry struct {
	cluster string
	fetcher Fetcher
	opts    Options

	mu       sync.RWMutex
	monitors map[SeriesKey]*Monitor
	stopped  bool
	wg       sync.WaitGroup
}

// NewRegistry returns a registry for the monitors of cluster, they look up the lag with fetcher.
func NewRegistry(cluster string, fetcher Fetcher, opts Options) *Registry {
	return &Registry{
		cluster:  cluster,
		fetcher:  fetcher,
		opts:     opts.withDefaults(),
		monitors: make(map[SeriesKey]*Monitor),
	}
}

// Key returns the key of the lag of group in the registry's cluster, of only topic when it is not "".
func (r *Registry) Key(group, topic string) SeriesKey {
	return SeriesKey{Cluster: r.cluster, Group: group, Topic: topic}
}

// Start starts monitoring key, it returns the running monitor when there is one already.
func (r *Registry) Start(key SeriesKey) (*Monitor, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return nil, ErrStopped
	}
	if m, ok := r.monitors[key]; ok {
		return m, nil
	}
	if len(r.monitors) >= r.opts.MaxMonitors {
		return nil, TooManyMonitorsError{Max: r.opts.MaxMonitors}
	}
	m := newMonitor(key, r.fetcher, r.opts)
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	r.monitors[key] = m
	r.wg.Go(func() { m.run(ctx) })
	return m, nil
}

// Get returns the monitor of key, nil when key is not monitored.
func (r *Registry) Get(key SeriesKey) *Monitor {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.monitors[key]
}

// Has reports whether key is monitored.
func (r *Registry) Has(key SeriesKey) bool {
	return r.Get(key) != nil
}

// HasGroup reports whether the lag of group, or of one of its topics, is monitored.
func (r *Registry) HasGroup(group string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for key := range r.monitors {
		if key.Group == group {
			return true
		}
	}
	return false
}

// Stop stops monitoring key and forgets its samples. It does not wait for the poll in progress.
func (r *Registry) Stop(key SeriesKey) {
	r.mu.Lock()
	m, ok := r.monitors[key]
	delete(r.monitors, key)
	r.mu.Unlock()
	if ok {
		m.cancel()
	}
}

// StopAll stops all monitors and waits up to timeout for them to return, it reports whether they did.
// No monitor can be started afterwards.
func (r *Registry) StopAll(timeout time.Duration) bool {
	r.mu.Lock()
	r.stopped = true
	for key, m := range r.monitors {
		m.cancel()
		delete(r.monitors, key)
	}
	r.mu.Unlock()

	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// List returns the monitored keys, sorted by group and topic.
func (r *Registry) List() []SeriesKey {
	r.mu.RLock()
	keys := make([]SeriesKey, 0, len(r.monitors))
	for key := range r.monitors {
		keys = append(keys, key)
	}
	r.mu.RUnlock()
	slices.SortFunc(keys, func(a, b SeriesKey) int {
		if c := strings.Compare(a.Group, b.Group); c != 0 {
			return c
		}
		return strings.Compare(a.Topic, b.Topic)
	})
	return keys
}

// Interval returns the time between two polls.
func (r *Registry) Interval() time.Duration {
	return r.opts.Interval
}
