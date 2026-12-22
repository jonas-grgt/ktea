package kadmin

import (
	"errors"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/stretchr/testify/assert"
)

func TestPlanReset(t *testing.T) {
	// committed 50 of [10, 100]
	state := ResetPartitionState{Topic: "t", Committed: 50, Low: 10, High: 100, AtTime: NoOffset}
	with := func(change func(*ResetPartitionState)) ResetPartitionState {
		s := state
		change(&s)
		return s
	}
	noOffset := with(func(s *ResetPartitionState) { s.Committed = NoOffset })
	expired := with(func(s *ResetPartitionState) { s.Committed = 3 })
	empty := with(func(s *ResetPartitionState) { s.Committed, s.Low, s.High = 7, 7, 7 })
	shift := func(n int64) ResetStrategy { return ResetStrategy{Kind: ResetShift, Shift: n} }
	offset := func(n int64) ResetStrategy { return ResetStrategy{Kind: ResetOffset, Offset: n} }
	atTime := ResetStrategy{Kind: ResetTimestamp, Timestamp: time.Unix(1000, 0)}

	for name, tc := range map[string]struct {
		strategy ResetStrategy
		state    ResetPartitionState
		target   int64
		notes    ResetNote
		totals   ResetTotals
	}{
		"earliest": {ResetStrategy{Kind: ResetEarliest}, state, 10, 0, ResetTotals{1, 40, 0}},
		"latest":   {ResetStrategy{Kind: ResetLatest}, state, 100, 0, ResetTotals{1, 0, 50}},
		"timestamp": {atTime, with(func(s *ResetPartitionState) { s.AtTime = 60 }), 60, 0,
			ResetTotals{1, 0, 10}},
		"timestamp after the last record": {atTime, state, 100, NoteNoLaterRecord, ResetTotals{1, 0, 50}},
		"shift back":                      {shift(-5), state, 45, 0, ResetTotals{1, 5, 0}},
		"shift forward":                   {shift(5), state, 55, 0, ResetTotals{1, 0, 5}},
		"shift below the first":           {shift(-500), state, 10, NoteClamped, ResetTotals{1, 40, 0}},
		"shift past the end":              {shift(500), state, 100, NoteClamped, ResetTotals{1, 0, 50}},
		"shift overflowing":               {shift(1<<63 - 1), state, 100, NoteClamped, ResetTotals{1, 0, 50}},
		"offset":                          {offset(20), state, 20, 0, ResetTotals{1, 30, 0}},
		"offset below the first":          {offset(0), state, 10, NoteClamped, ResetTotals{1, 40, 0}},
		"offset past the end":             {offset(1000), state, 100, NoteClamped, ResetTotals{1, 0, 50}},
		"unchanged":                       {offset(50), state, 50, NoteUnchanged, ResetTotals{}},
		"empty partition":                 {ResetStrategy{Kind: ResetEarliest}, empty, 7, NoteUnchanged, ResetTotals{}},
		"new":                             {ResetStrategy{Kind: ResetEarliest}, noOffset, 10, NoteNew, ResetTotals{1, 0, 0}},
		"new moved past records":          {ResetStrategy{Kind: ResetLatest}, noOffset, 100, NoteNew, ResetTotals{1, 0, 90}},
		"new with a shift":                {shift(-5), noOffset, NoOffset, NoteNewSkipped, ResetTotals{}},
		"expired": {ResetStrategy{Kind: ResetEarliest}, expired, 10, NoteExpired,
			ResetTotals{1, 0, 0}},
		"expired shifted within the gap": {shift(1), expired, 10, NoteExpired | NoteClamped, ResetTotals{1, 0, 0}},
	} {
		t.Run(name, func(t *testing.T) {
			plan := PlanReset("g", tc.strategy, []ResetPartitionState{tc.state})

			assert.Equal(t, tc.target, plan.Partitions[0].Target)
			assert.Equal(t, tc.notes, plan.Partitions[0].Notes)
			assert.Equal(t, tc.totals, plan.Totals())
		})
	}
}

func TestResetBlockReason(t *testing.T) {
	member := []GroupMember{{ClientId: "c"}}
	for name, tc := range map[string]struct {
		group  GroupDescription
		reason string
	}{
		"empty":                {GroupDescription{State: "Empty"}, ""},
		"empty consumer":       {GroupDescription{State: "Empty", ProtocolType: "consumer"}, ""},
		"other protocol":       {GroupDescription{State: "Empty", ProtocolType: "connect"}, "not a consumer group"},
		"stable":               {GroupDescription{State: "Stable", Members: member}, "has members"},
		"preparing rebalance":  {GroupDescription{State: "PreparingRebalance"}, "has members"},
		"completing rebalance": {GroupDescription{State: "CompletingRebalance"}, "has members"},
		"empty with members":   {GroupDescription{State: "Empty", Members: member}, "has members"},
		"dead":                 {GroupDescription{State: "Dead"}, "dead or does not exist"},
		"unknown state":        {GroupDescription{State: "Assigning"}, "only an Empty group"},
		"no state":             {GroupDescription{}, "only an Empty group"},
		"describe failed":      {GroupDescription{State: "Empty", Err: errors.New("boom")}, "boom"},
		"not authorized": {GroupDescription{Err: sarama.ErrGroupAuthorizationFailed},
			"Describe permission on the group is missing"},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.reason == "" {
				assert.Empty(t, ResetBlockReason(tc.group))
			} else {
				assert.Contains(t, ResetBlockReason(tc.group), tc.reason)
			}
		})
	}
}

func TestResetOutcomes(t *testing.T) {
	plan := PlanReset("g", ResetStrategy{Kind: ResetEarliest}, []ResetPartitionState{
		{Topic: "t", Partition: 0, Committed: 5, High: 10},
		// unchanged, so not committed and not reported
		{Topic: "t", Partition: 1, Committed: 0, High: 10},
	})
	response := func(kerr sarama.KError) *sarama.OffsetCommitResponse {
		return &sarama.OffsetCommitResponse{Errors: map[string]map[int32]sarama.KError{"t": {0: kerr}}}
	}
	moved := []CommittedOffset{{Topic: "t", Offset: 0}}
	unmoved := []CommittedOffset{{Topic: "t", Offset: 5}}

	for name, tc := range map[string]struct {
		response  *sarama.OffsetCommitResponse
		commitErr error
		reread    []CommittedOffset
		rereadErr error
		status    ResetStatus
		reason    string
	}{
		"applied": {response: response(sarama.ErrNoError), reread: moved, status: ResetApplied},
		"group became active": {response: response(sarama.ErrUnknownMemberId), reread: unmoved,
			status: ResetFailed, reason: "became active"},
		"no permission": {response: response(sarama.ErrTopicAuthorizationFailed), reread: unmoved,
			status: ResetFailed, reason: "Read permission on the topic"},
		"broker timeout": {response: response(sarama.ErrRequestTimedOut), reread: unmoved,
			status: ResetUnknown, reason: "timed out"},
		"connection lost": {commitErr: errors.New("EOF"), reread: unmoved, status: ResetUnknown},
		"connection lost after the commit": {commitErr: errors.New("EOF"), reread: moved,
			status: ResetApplied},
		"commit refused as a whole": {commitErr: sarama.ErrGroupAuthorizationFailed, reread: unmoved,
			status: ResetFailed, reason: "Read permission on the group"},
		"read back fails": {response: response(sarama.ErrNoError), rereadErr: errors.New("nope"),
			status: ResetApplied, reason: "reading it back failed"},
		"another value reads back": {response: response(sarama.ErrNoError), reread: unmoved,
			status: ResetUnknown},
	} {
		t.Run(name, func(t *testing.T) {
			outcomes := resetOutcomes(plan, tc.response, tc.commitErr, tc.reread, tc.rereadErr)

			assert.Len(t, outcomes, 1)
			assert.Equal(t, tc.status, outcomes[0].Status)
			assert.Contains(t, outcomes[0].Reason, tc.reason)
		})
	}
}

func TestMovedPartitions(t *testing.T) {
	plan := PlanReset("g", ResetStrategy{Kind: ResetLatest}, []ResetPartitionState{
		{Topic: "t", Partition: 0, Committed: 5, Low: 1, High: 10},
		{Topic: "t", Partition: 1, Committed: NoOffset, Low: 1, High: 10},
	})
	committed := []CommittedOffset{{Topic: "t", Partition: 0, Offset: 5}}
	low := map[partitionID]int64{{"t", 0}: 1, {"t", 1}: 1}

	assert.Empty(t, movedPartitions(plan, committed, low))
	assert.Equal(t, []string{"t/0"}, movedPartitions(plan, []CommittedOffset{{Topic: "t", Offset: 6}}, low))
	assert.Equal(t, []string{"t/1"},
		movedPartitions(plan, append(committed, CommittedOffset{Topic: "t", Partition: 1, Offset: 2}), low))
	assert.Equal(t, []string{"t/0"}, movedPartitions(plan, committed, map[partitionID]int64{{"t", 0}: 2, {"t", 1}: 1}))
	assert.Equal(t, []string{"t/2"},
		movedPartitions(plan, committed, map[partitionID]int64{{"t", 0}: 1, {"t", 1}: 1, {"t", 2}: 0}))
}
