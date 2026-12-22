package kadmin

import (
	"context"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// valueCollector reads the values of a topic as a member of a group until it has seen enough.
type valueCollector struct {
	want   int
	values []string
	done   context.CancelFunc
}

func (c *valueCollector) Setup(sarama.ConsumerGroupSession) error   { return nil }
func (c *valueCollector) Cleanup(sarama.ConsumerGroupSession) error { return nil }

func (c *valueCollector) ConsumeClaim(session sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	for {
		select {
		case message, ok := <-claim.Messages():
			if !ok {
				return nil
			}
			c.values = append(c.values, string(message.Value))
			session.MarkMessage(message, "")
			if len(c.values) == c.want {
				c.done()
				return nil
			}
		case <-session.Context().Done():
			return nil
		}
	}
}

// consume joins the group, reads want records and leaves.
func consume(t *testing.T, group, topic string, want int) []string {
	t.Helper()
	client := kafkaClient()
	defer client.Close()
	consumer, err := sarama.NewConsumerGroupFromClient(group, client)
	require.NoError(t, err)
	defer consumer.Close()

	timeout, cancelTimeout := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelTimeout()
	until, done := context.WithCancel(timeout)
	collector := &valueCollector{want: want, done: done}
	for until.Err() == nil {
		require.NoError(t, consumer.Consume(until, []string{topic}, collector))
	}
	require.Len(t, collector.values, want)
	return collector.values
}

func resetTopic(t *testing.T, partitions int) string {
	t.Helper()
	topic := "reset-" + topicName()
	msg := ka.CreateTopic(TopicCreationDetails{Name: topic, NumPartitions: partitions, ReplicationFactor: 1}).(TopicCreationStartedMsg)
	_, ok := msg.AwaitCompletion().(TopicCreatedMsg)
	require.True(t, ok)
	return topic
}

// produce writes one record per timestamp to partition 0, with the values "0", "1", …
func produce(t *testing.T, topic string, timestamps ...time.Time) {
	t.Helper()
	conf := sarama.NewConfig()
	conf.Producer.Return.Successes = true
	conf.Producer.Partitioner = sarama.NewManualPartitioner
	producer, err := sarama.NewSyncProducer(brokers, conf)
	require.NoError(t, err)
	defer producer.Close()
	for i, ts := range timestamps {
		_, _, err := producer.SendMessage(&sarama.ProducerMessage{
			Topic: topic, Value: sarama.StringEncoder(string(rune('0' + i))), Timestamp: ts,
		})
		require.NoError(t, err)
	}
}

func inspect(group string) GroupInspectedMsg {
	msg := ka.InspectGroup(group).(GroupInspectionStartedMsg)
	return msg.AwaitCompletion().(GroupInspectedMsg)
}

func plan(t *testing.T, group, topic string, strategy ResetStrategy) ResetPlan {
	t.Helper()
	msg := ka.PlanOffsetReset(group, []string{topic}, strategy).(ResetPlanStartedMsg)
	planned := msg.AwaitCompletion().(ResetPlannedMsg)
	require.NoError(t, planned.Err)
	return planned.Plan
}

func apply(p ResetPlan) ResetAppliedMsg {
	msg := ka.ApplyOffsetReset(p).(ResetApplyStartedMsg)
	return msg.AwaitCompletion().(ResetAppliedMsg)
}

func TestOffsetReset(t *testing.T) {
	start := time.Now().Add(-time.Hour).Truncate(time.Second)
	at := func(minute int) time.Time { return start.Add(time.Duration(minute) * time.Minute) }

	t.Run("a consumer resumes at the target", func(t *testing.T) {
		topic := resetTopic(t, 2)
		group := "group-" + topic
		produce(t, topic, at(0), at(1), at(2), at(3), at(4))
		consume(t, group, topic, 5)

		inspected := inspect(group)
		require.Empty(t, ResetBlockReason(inspected.Group))
		require.NoError(t, inspected.Err)

		p := plan(t, group, topic, ResetStrategy{Kind: ResetOffset, Offset: 2})
		require.Len(t, p.Partitions, 2)
		result := apply(p)

		require.Empty(t, result.Aborted)
		for _, outcome := range result.Outcomes {
			assert.Equal(t, ResetApplied, outcome.Status, outcome.Reason)
		}
		assert.Equal(t, []string{"2", "3", "4"}, consume(t, group, topic, 3))
	})

	t.Run("a timestamp is looked up", func(t *testing.T) {
		topic := resetTopic(t, 1)
		group := "group-" + topic
		produce(t, topic, at(0), at(1), at(2), at(3))
		consume(t, group, topic, 4)

		p := plan(t, group, topic, ResetStrategy{Kind: ResetTimestamp, Timestamp: at(1).Add(time.Second)})
		assert.Equal(t, int64(2), p.Partitions[0].Target)

		later := plan(t, group, topic, ResetStrategy{Kind: ResetTimestamp, Timestamp: at(30)})
		assert.Equal(t, int64(4), later.Partitions[0].Target)
		assert.True(t, later.Partitions[0].Notes.Has(NoteNoLaterRecord))
	})

	t.Run("a moved offset aborts", func(t *testing.T) {
		topic := resetTopic(t, 1)
		group := "group-" + topic
		produce(t, topic, at(0), at(1))
		consume(t, group, topic, 2)
		p := plan(t, group, topic, ResetStrategy{Kind: ResetEarliest})
		require.Empty(t, apply(plan(t, group, topic, ResetStrategy{Kind: ResetOffset, Offset: 1})).Aborted)

		result := apply(p)

		assert.Contains(t, result.Aborted, topic+"/0")
		assert.False(t, result.Blocked)
		assert.Equal(t, int64(1), inspect(group).Committed[0].Offset)
	})

	t.Run("an active group is blocked", func(t *testing.T) {
		topic := resetTopic(t, 1)
		group := "group-" + topic
		produce(t, topic, at(0), at(1))
		consume(t, group, topic, 2)
		p := plan(t, group, topic, ResetStrategy{Kind: ResetEarliest})

		client := kafkaClient()
		defer client.Close()
		member, err := sarama.NewConsumerGroupFromClient(group, client)
		require.NoError(t, err)
		running, stop := context.WithCancel(context.Background())
		stopped := make(chan struct{})
		go func() {
			defer close(stopped)
			for running.Err() == nil {
				_ = member.Consume(running, []string{topic}, &valueCollector{want: -1})
			}
		}()
		defer func() {
			stop()
			<-stopped
			_ = member.Close()
		}()
		require.Eventually(t, func() bool {
			return inspect(group).Group.State == GroupStateStable
		}, 30*time.Second, 200*time.Millisecond)

		assert.Contains(t, ResetBlockReason(inspect(group).Group), "has members")
		result := apply(p)
		assert.True(t, result.Blocked)
		assert.Contains(t, result.Aborted, "has members")

		// the broker refuses the commit itself too
		response, err := ka.(*SaramaKafkaAdmin).admin.AlterConsumerGroupOffsets(group,
			map[string]map[int32]sarama.OffsetAndMetadata{topic: {0: {Offset: 0, LeaderEpoch: -1}}}, nil)
		require.NoError(t, err)
		outcomes := resetOutcomes(p, response, nil, nil, assert.AnError)
		require.Len(t, outcomes, 1)
		assert.Equal(t, ResetFailed, outcomes[0].Status)
		assert.Contains(t, outcomes[0].Reason, "became active")
	})

	t.Run("a topic that does not exist is not created", func(t *testing.T) {
		msg := ka.PlanOffsetReset("some-group", []string{"reset-missing"}, ResetStrategy{Kind: ResetEarliest}).(ResetPlanStartedMsg)

		planned := msg.AwaitCompletion().(ResetPlannedMsg)

		assert.ErrorContains(t, planned.Err, "reset-missing")
		client := kafkaClient()
		defer client.Close()
		topics, err := client.Topics()
		require.NoError(t, err)
		assert.NotContains(t, topics, "reset-missing")
	})
}
