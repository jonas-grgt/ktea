// Package lagmon samples the lag of consumer groups over time.
//
// A Monitor polls the lag of one group, or of one topic of a group, on its own
// goroutine and keeps the most recent samples. The Registry holds the monitors
// of a cluster, so they keep sampling while no page shows them.
package lagmon

import (
	"context"
	"time"
)

// SeriesKey identifies what a monitor samples. Topic is "" for the lag of the whole group.
type SeriesKey struct {
	Cluster string
	Group   string
	Topic   string
}

// GroupLevel reports whether the key is the lag of the whole group.
func (k SeriesKey) GroupLevel() bool {
	return k.Topic == ""
}

// Lag is the lag of a group at one moment, as a Fetcher reports it.
type Lag struct {
	// Total is the sum of the lag of all partitions with a committed offset.
	Total int64
	// ByTopic is the lag per topic.
	ByTopic map[string]int64
	// Uncommitted is the number of partitions without a committed offset, they are left out of the lag.
	Uncommitted int
	// Partial is set when the end offset of a partition was not found, its lag is left out.
	Partial bool
}

// Fetcher looks up the lag of a group, of only topic when it is not "".
// It should return when ctx is done.
type Fetcher interface {
	FetchLag(ctx context.Context, group, topic string) (Lag, error)
}

// FetcherFunc adapts a function to a Fetcher.
type FetcherFunc func(ctx context.Context, group, topic string) (Lag, error)

func (f FetcherFunc) FetchLag(ctx context.Context, group, topic string) (Lag, error) {
	return f(ctx, group, topic)
}

// Sample is the outcome of one poll. Err is set when the poll failed, the lag is then unknown.
// The ByTopic map is shared between snapshots and must not be changed.
type Sample struct {
	At time.Time
	Lag
	Err error
}

// ring keeps the last len(buf) samples, it is not safe for concurrent use.
type ring struct {
	buf   []Sample
	start int
	n     int
}

func newRing(size int) *ring {
	return &ring{buf: make([]Sample, max(size, 1))}
}

func (r *ring) push(s Sample) {
	if r.n < len(r.buf) {
		r.buf[(r.start+r.n)%len(r.buf)] = s
		r.n++
		return
	}
	// full, the oldest sample makes room
	r.buf[r.start] = s
	r.start = (r.start + 1) % len(r.buf)
}

// snapshot returns a copy of the samples, oldest first.
func (r *ring) snapshot() []Sample {
	out := make([]Sample, r.n)
	for i := range r.n {
		out[i] = r.buf[(r.start+i)%len(r.buf)]
	}
	return out
}
