package kadmin

import (
	"context"
	"errors"
	"fmt"
	"github.com/jonas-grgt/ktea/async"
	"maps"
	"net"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/IBM/sarama"
)

// OffsetResetter resets the committed offsets of an empty consumer group.
type OffsetResetter interface {
	// InspectGroup reads the state and the committed offsets of a group, it returns a GroupInspectionStartedMsg.
	InspectGroup(group string) tea.Msg
	// PlanOffsetReset works out what a reset of the topics would commit, it returns a ResetPlanStartedMsg.
	PlanOffsetReset(group string, topics []string, strategy ResetStrategy) tea.Msg
	// ApplyOffsetReset commits the offsets of the plan, it returns a ResetApplyStartedMsg.
	ApplyOffsetReset(plan ResetPlan) tea.Msg
}

type CommittedOffset struct {
	Topic     string
	Partition int32
	Offset    int64
	Metadata  string
}

type GroupInspectionStartedMsg struct {
	Result chan GroupInspectedMsg
	ReqID  async.ReqID
}

func (msg *GroupInspectionStartedMsg) AwaitCompletion() tea.Msg {
	result := <-msg.Result
	result.ReqID = msg.ReqID
	return result
}

type GroupInspectedMsg struct {
	Group GroupDescription
	// Committed are the committed offsets, only read when the group can be reset.
	Committed []CommittedOffset
	// Err is why the committed offsets could not be read.
	Err   error
	ReqID async.ReqID
}

type ResetPlanStartedMsg struct {
	Result chan ResetPlannedMsg
	ReqID  async.ReqID
}

func (msg *ResetPlanStartedMsg) AwaitCompletion() tea.Msg {
	result := <-msg.Result
	result.ReqID = msg.ReqID
	return result
}

type ResetPlannedMsg struct {
	Plan  ResetPlan
	Err   error
	ReqID async.ReqID
}

type ResetApplyStartedMsg struct {
	Result chan ResetAppliedMsg
	ReqID  async.ReqID
}

func (msg *ResetApplyStartedMsg) AwaitCompletion() tea.Msg {
	result := <-msg.Result
	result.ReqID = msg.ReqID
	return result
}

type ResetStatus int

const (
	ResetApplied ResetStatus = iota
	ResetFailed
	// ResetUnknown means it cannot be told whether the offset was committed.
	ResetUnknown
)

type ResetOutcome struct {
	Topic     string
	Partition int32
	Target    int64
	Status    ResetStatus
	Reason    string
}

type ResetAppliedMsg struct {
	// Aborted is why nothing was committed, "" when the commit was sent.
	Aborted string
	// Blocked is set when it was aborted because the group can no longer be reset.
	Blocked  bool
	Outcomes []ResetOutcome
	ReqID    async.ReqID
}

func (ka *SaramaKafkaAdmin) InspectGroup(group string) tea.Msg {
	result := make(chan GroupInspectedMsg, 1)
	go func() {
		MaybeIntroduceLatency()
		msg := GroupInspectedMsg{Group: ka.describeGroup(group)}
		if ResetBlockReason(msg.Group) == "" {
			msg.Committed, msg.Err = ka.committedOffsets(group)
		}
		result <- msg
	}()
	return GroupInspectionStartedMsg{Result: result}
}

func (ka *SaramaKafkaAdmin) PlanOffsetReset(group string, topics []string, strategy ResetStrategy) tea.Msg {
	result := make(chan ResetPlannedMsg, 1)
	topics = slices.Clone(topics)
	go func() {
		MaybeIntroduceLatency()
		states, err := ka.resetStates(group, topics, strategy)
		if err != nil {
			result <- ResetPlannedMsg{Err: err}
			return
		}
		result <- ResetPlannedMsg{Plan: PlanReset(group, strategy, states)}
	}()
	return ResetPlanStartedMsg{Result: result}
}

func (ka *SaramaKafkaAdmin) ApplyOffsetReset(plan ResetPlan) tea.Msg {
	result := make(chan ResetAppliedMsg, 1)
	go func() {
		MaybeIntroduceLatency()
		result <- ka.applyReset(plan)
	}()
	return ResetApplyStartedMsg{Result: result}
}

// committedOffsets returns the committed offsets of the group, sorted by topic and partition.
// A partition whose offset cannot be read fails all of them.
func (ka *SaramaKafkaAdmin) committedOffsets(group string) ([]CommittedOffset, error) {
	response, err := ka.admin.ListConsumerGroupOffsets(group, nil)
	if err != nil {
		return nil, fmt.Errorf("reading the committed offsets: %s", ExplainResetError(err))
	}
	var offsets []CommittedOffset
	var failures []string
	for _, topic := range slices.Sorted(maps.Keys(response.Blocks)) {
		for _, partition := range slices.Sorted(maps.Keys(response.Blocks[topic])) {
			block := response.Blocks[topic][partition]
			if !errors.Is(block.Err, sarama.ErrNoError) {
				failures = append(failures, fmt.Sprintf("%s/%d: %s", topic, partition, ExplainResetError(block.Err)))
				continue
			}
			if block.Offset < 0 {
				continue
			}
			offsets = append(offsets, CommittedOffset{
				Topic:     topic,
				Partition: partition,
				Offset:    block.Offset,
				Metadata:  block.Metadata,
			})
		}
	}
	if len(failures) > 0 {
		return nil, fmt.Errorf("reading the committed offsets failed for %s", strings.Join(failures, ", "))
	}
	return offsets, nil
}

// topicPartitions returns the partitions of the topics. Unlike the metadata of the client
// it never makes the broker create a topic that does not exist.
func (ka *SaramaKafkaAdmin) topicPartitions(topics []string) (map[string][]int32, error) {
	metadata, err := ka.admin.DescribeTopics(topics)
	if err != nil {
		return nil, fmt.Errorf("describing the topics: %w", err)
	}
	partitions := map[string][]int32{}
	var failures []string
	for _, topic := range metadata {
		if !errors.Is(topic.Err, sarama.ErrNoError) {
			failures = append(failures, fmt.Sprintf("%s: %s", topic.Name, ExplainResetError(topic.Err)))
			continue
		}
		for _, p := range topic.Partitions {
			partitions[topic.Name] = append(partitions[topic.Name], p.ID)
		}
	}
	for _, topic := range topics {
		if len(partitions[topic]) == 0 && len(failures) == 0 {
			failures = append(failures, topic+": no partitions")
		}
	}
	if len(failures) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(failures, ", "))
	}
	// fresh leaders for the offset lookups
	if err := ka.client.RefreshMetadata(topics...); err != nil {
		return nil, fmt.Errorf("refreshing the topic metadata: %w", err)
	}
	return partitions, nil
}

type partitionID struct {
	topic     string
	partition int32
}

// lookupOffsets looks up an offset of every partition, at is a timestamp in milliseconds,
// sarama.OffsetOldest or sarama.OffsetNewest. Any partition that fails, fails the lookup.
func (ka *SaramaKafkaAdmin) lookupOffsets(partitions map[string][]int32, at int64) (map[partitionID]int64, error) {
	query := map[string]map[int32]int64{}
	for topic, ids := range partitions {
		query[topic] = map[int32]int64{}
		for _, id := range ids {
			query[topic][id] = at
		}
	}

	results, err := ka.admin.ListOffsets(query, nil)

	offsets := map[partitionID]int64{}
	var failures []string
	for _, topic := range slices.Sorted(maps.Keys(partitions)) {
		for _, id := range slices.Sorted(slices.Values(partitions[topic])) {
			result := results[topic][id]
			switch {
			case result == nil:
				reason := "no answer"
				if err != nil {
					reason = err.Error()
				}
				failures = append(failures, fmt.Sprintf("%s/%d: %s", topic, id, reason))
			case result.Err != nil && !errors.Is(result.Err, sarama.ErrNoError):
				failures = append(failures, fmt.Sprintf("%s/%d: %s", topic, id, ExplainResetError(result.Err)))
			default:
				offsets[partitionID{topic, id}] = result.Offset
			}
		}
	}
	if len(failures) > 0 {
		return nil, fmt.Errorf("looking up the offsets failed for %s", strings.Join(failures, ", "))
	}
	return offsets, nil
}

func (ka *SaramaKafkaAdmin) resetStates(
	group string,
	topics []string,
	strategy ResetStrategy,
) ([]ResetPartitionState, error) {
	if len(topics) == 0 {
		return nil, errors.New("no topics selected")
	}
	committed, err := ka.committedOffsets(group)
	if err != nil {
		return nil, err
	}
	partitions, err := ka.topicPartitions(topics)
	if err != nil {
		return nil, err
	}
	low, err := ka.lookupOffsets(partitions, sarama.OffsetOldest)
	if err != nil {
		return nil, err
	}
	// looked up before the end, so it can't be past it
	var atTime map[partitionID]int64
	if strategy.Kind == ResetTimestamp {
		if atTime, err = ka.lookupOffsets(partitions, strategy.Timestamp.UnixMilli()); err != nil {
			return nil, err
		}
	}
	high, err := ka.lookupOffsets(partitions, sarama.OffsetNewest)
	if err != nil {
		return nil, err
	}

	current := map[partitionID]CommittedOffset{}
	for _, c := range committed {
		current[partitionID{c.Topic, c.Partition}] = c
	}

	var states []ResetPartitionState
	for topic, ids := range partitions {
		for _, id := range ids {
			key := partitionID{topic, id}
			state := ResetPartitionState{
				Topic:     topic,
				Partition: id,
				Committed: NoOffset,
				Low:       low[key],
				High:      high[key],
				AtTime:    NoOffset,
			}
			if c, ok := current[key]; ok {
				state.Committed, state.Metadata = c.Offset, c.Metadata
			}
			if atTime != nil {
				state.AtTime = atTime[key]
			}
			states = append(states, state)
		}
	}
	return states, nil
}

// applyReset commits the targets of the plan, provided the group is still empty and nothing moved.
func (ka *SaramaKafkaAdmin) applyReset(plan ResetPlan) ResetAppliedMsg {
	if reason := ResetBlockReason(ka.describeGroup(plan.Group)); reason != "" {
		return ResetAppliedMsg{Aborted: reason, Blocked: true}
	}

	var topics []string
	for _, p := range plan.Partitions {
		if !slices.Contains(topics, p.Topic) {
			topics = append(topics, p.Topic)
		}
	}
	committed, err := ka.committedOffsets(plan.Group)
	if err != nil {
		return ResetAppliedMsg{Aborted: err.Error()}
	}
	partitions, err := ka.topicPartitions(topics)
	if err != nil {
		return ResetAppliedMsg{Aborted: err.Error()}
	}
	low, err := ka.lookupOffsets(partitions, sarama.OffsetOldest)
	if err != nil {
		return ResetAppliedMsg{Aborted: err.Error()}
	}
	if moved := movedPartitions(plan, committed, low); len(moved) > 0 {
		return ResetAppliedMsg{Aborted: "Offsets changed since the preview: " + strings.Join(moved, ", ")}
	}

	offsets := map[string]map[int32]sarama.OffsetAndMetadata{}
	for _, p := range plan.Partitions {
		if !p.Changes() {
			continue
		}
		if offsets[p.Topic] == nil {
			offsets[p.Topic] = map[int32]sarama.OffsetAndMetadata{}
		}
		offsets[p.Topic][p.Partition] = sarama.OffsetAndMetadata{
			Offset:   p.Target,
			Metadata: p.Metadata,
			// the zero value is a valid epoch, -1 leaves it out
			LeaderEpoch: -1,
		}
	}
	if len(offsets) == 0 {
		return ResetAppliedMsg{Aborted: "There is nothing to change."}
	}

	response, commitErr := ka.admin.AlterConsumerGroupOffsets(plan.Group, offsets, nil)

	reread, rereadErr := ka.committedOffsets(plan.Group)
	return ResetAppliedMsg{Outcomes: resetOutcomes(plan, response, commitErr, reread, rereadErr)}
}

// movedPartitions returns the partitions whose committed offset or first offset differs from the plan,
// and those added to or removed from the topics since.
func movedPartitions(plan ResetPlan, committed []CommittedOffset, low map[partitionID]int64) []string {
	current := map[partitionID]int64{}
	for _, c := range committed {
		current[partitionID{c.Topic, c.Partition}] = c.Offset
	}

	var moved []string
	planned := map[partitionID]bool{}
	for _, p := range plan.Partitions {
		key := partitionID{p.Topic, p.Partition}
		planned[key] = true
		offset, ok := current[key]
		if !ok {
			offset = NoOffset
		}
		first, exists := low[key]
		if !exists || offset != p.Committed || first != p.Low {
			moved = append(moved, fmt.Sprintf("%s/%d", p.Topic, p.Partition))
		}
	}
	var added []string
	for key := range low {
		if !planned[key] {
			added = append(added, fmt.Sprintf("%s/%d", key.topic, key.partition))
		}
	}
	slices.Sort(added)
	return append(moved, added...)
}

// resetOutcomes tells per changed partition what became of its commit, going by the answer to
// the commit and by the offsets read back after it.
func resetOutcomes(
	plan ResetPlan,
	response *sarama.OffsetCommitResponse,
	commitErr error,
	reread []CommittedOffset,
	rereadErr error,
) []ResetOutcome {
	current := map[partitionID]int64{}
	for _, c := range reread {
		current[partitionID{c.Topic, c.Partition}] = c.Offset
	}

	var outcomes []ResetOutcome
	for _, p := range plan.Partitions {
		if !p.Changes() {
			continue
		}
		outcome := ResetOutcome{Topic: p.Topic, Partition: p.Partition, Target: p.Target}

		var partitionErr error
		answered := false
		if response != nil {
			var kerr sarama.KError
			if kerr, answered = response.Errors[p.Topic][p.Partition]; answered && !errors.Is(kerr, sarama.ErrNoError) {
				partitionErr = kerr
			}
		}
		if !answered {
			partitionErr = commitErr
		}
		offset, found := current[partitionID{p.Topic, p.Partition}]

		switch {
		case rereadErr == nil && found && offset == p.Target:
			outcome.Status = ResetApplied
		case partitionErr != nil && rejected(partitionErr):
			outcome.Status = ResetFailed
			outcome.Reason = ExplainResetError(partitionErr)
		case partitionErr != nil:
			outcome.Status = ResetUnknown
			outcome.Reason = ExplainResetError(partitionErr)
		case !answered:
			outcome.Status = ResetUnknown
			outcome.Reason = "the broker did not answer for this partition"
		case rereadErr != nil:
			outcome.Status = ResetApplied
			outcome.Reason = "accepted by the broker, reading it back failed: " + rereadErr.Error()
		default:
			outcome.Status = ResetUnknown
			outcome.Reason = "accepted by the broker, but another offset reads back: something else may have committed"
		}
		outcomes = append(outcomes, outcome)
	}
	return outcomes
}

// rejected reports whether the error is the broker refusing the commit. Anything else, like a
// timeout or a lost connection, leaves open whether it was committed.
func rejected(err error) bool {
	var kerr sarama.KError
	return errors.As(err, &kerr) && kerr != sarama.ErrRequestTimedOut && kerr != sarama.ErrUnknown
}

// ExplainResetError words the errors a reset can run into.
func ExplainResetError(err error) string {
	var netErr net.Error
	switch {
	case errors.Is(err, sarama.ErrUnknownMemberId),
		errors.Is(err, sarama.ErrIllegalGeneration),
		errors.Is(err, sarama.ErrRebalanceInProgress):
		return "the group became active, stop its consumers and try again"
	case errors.Is(err, sarama.ErrGroupAuthorizationFailed):
		return "not authorized: the Read permission on the group is missing"
	case errors.Is(err, sarama.ErrTopicAuthorizationFailed):
		return "not authorized: the Read permission on the topic is missing"
	case errors.Is(err, sarama.ErrUnknownTopicOrPartition):
		return "the topic or partition does not exist"
	case errors.Is(err, sarama.ErrRequestTimedOut),
		errors.Is(err, context.DeadlineExceeded),
		errors.As(err, &netErr) && netErr.Timeout():
		return "timed out, the outcome is unknown"
	}
	return err.Error()
}
