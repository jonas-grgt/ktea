package kadmin

import (
	"cmp"
	"slices"
	"time"
)

// NoOffset marks a partition without a committed offset, or a timestamp without a later record.
const NoOffset int64 = -1

type ResetKind int

const (
	ResetEarliest ResetKind = iota
	ResetLatest
	// ResetTimestamp moves to the first record at or after a moment.
	ResetTimestamp
	// ResetShift moves the committed offset of every partition by a number of offsets.
	ResetShift
	// ResetOffset moves to one offset.
	ResetOffset
)

type ResetStrategy struct {
	Kind      ResetKind
	Timestamp time.Time
	Shift     int64
	Offset    int64
}

// ResetPartitionState is what the cluster knows about a partition before a reset.
type ResetPartitionState struct {
	Topic     string
	Partition int32
	// Committed is the committed offset of the group, NoOffset when it has none.
	Committed int64
	Metadata  string
	Low       int64
	High      int64
	// AtTime is the offset of the first record at or after the timestamp of the strategy,
	// NoOffset when there is none.
	AtTime int64
}

type ResetNote int

const (
	// NoteNew is a partition the group has no committed offset for.
	NoteNew ResetNote = 1 << iota
	// NoteNewSkipped is such a partition that a shift leaves alone.
	NoteNewSkipped
	// NoteClamped is a target that was outside the offsets of the partition.
	NoteClamped
	NoteUnchanged
	// NoteExpired is a committed offset below the first offset still available.
	NoteExpired
	// NoteNoLaterRecord is a timestamp after the last record, the end of the partition is used.
	NoteNoLaterRecord
)

func (n ResetNote) Has(other ResetNote) bool { return n&other != 0 }

// ResetPartition is what a reset does to one partition.
type ResetPartition struct {
	ResetPartitionState
	// Target is the offset to commit, NoOffset when the partition is skipped.
	Target int64
	Notes  ResetNote
}

// Changes reports whether the reset commits an offset for the partition.
func (p ResetPartition) Changes() bool {
	return p.Target != NoOffset && p.Target != p.Committed
}

// ResetPlan is what a reset will commit, shown to the user before it is applied.
type ResetPlan struct {
	Group      string
	Strategy   ResetStrategy
	Partitions []ResetPartition
}

type ResetTotals struct {
	// Changed is the number of partitions an offset is committed for.
	Changed int
	// Reread is the number of offsets that are consumed again.
	Reread int64
	// Skipped is the number of still available offsets the group moves past without consuming them.
	Skipped int64
}

func (p ResetPlan) Totals() ResetTotals {
	var totals ResetTotals
	for _, partition := range p.Partitions {
		if !partition.Changes() {
			continue
		}
		totals.Changed++
		position := partition.Committed
		if position == NoOffset {
			// without a committed offset the group may still have read everything from the start
			position = partition.Low
		} else if partition.Target < position {
			totals.Reread += max(0, min(position, partition.High)-partition.Target)
		}
		totals.Skipped += max(0, partition.Target-max(position, partition.Low))
	}
	return totals
}

// PlanReset works out the target offset of every partition, sorted by topic and partition.
func PlanReset(group string, strategy ResetStrategy, states []ResetPartitionState) ResetPlan {
	plan := ResetPlan{Group: group, Strategy: strategy}
	for _, s := range states {
		plan.Partitions = append(plan.Partitions, planPartition(strategy, s))
	}
	slices.SortFunc(plan.Partitions, func(a, b ResetPartition) int {
		return cmp.Or(cmp.Compare(a.Topic, b.Topic), cmp.Compare(a.Partition, b.Partition))
	})
	return plan
}

func planPartition(strategy ResetStrategy, s ResetPartitionState) ResetPartition {
	p := ResetPartition{ResetPartitionState: s}

	if s.Committed == NoOffset {
		if strategy.Kind == ResetShift {
			p.Target = NoOffset
			p.Notes = NoteNewSkipped
			return p
		}
		p.Notes |= NoteNew
	} else if s.Committed < s.Low {
		p.Notes |= NoteExpired
	}

	var target int64
	switch strategy.Kind {
	case ResetEarliest:
		target = s.Low
	case ResetLatest:
		target = s.High
	case ResetTimestamp:
		target = s.AtTime
		if target == NoOffset {
			target = s.High
			p.Notes |= NoteNoLaterRecord
		}
	case ResetShift:
		target = s.Committed + strategy.Shift
		// an overflowing shift ends up at the end it was heading for
		if strategy.Shift > 0 && target < s.Committed {
			target = s.High + 1
		}
	case ResetOffset:
		target = strategy.Offset
	}

	p.Target = min(max(target, s.Low), s.High)
	if p.Target != target {
		p.Notes |= NoteClamped
	}
	if p.Target == s.Committed {
		p.Notes |= NoteUnchanged
	}
	return p
}
