package kadmin

import (
	"bytes"
	"context"
	"encoding/binary"
	"testing"

	"github.com/IBM/sarama"
	"github.com/jonas-grgt/ktea/lagmon"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComputeLag(t *testing.T) {
	tests := []struct {
		name      string
		committed partitionOffsets
		ends      partitionOffsets
		topic     string
		expected  lagmon.Lag
	}{
		{
			name:      "sums the lag of all partitions",
			committed: partitionOffsets{"a": {0: 10, 1: 20}, "b": {0: 5}},
			ends:      partitionOffsets{"a": {0: 15, 1: 20}, "b": {0: 105}},
			expected:  lagmon.Lag{Total: 105, ByTopic: map[string]int64{"a": 5, "b": 100}},
		},
		{
			name:      "leaves out partitions without a committed offset",
			committed: partitionOffsets{"a": {0: -1, 1: 10, 2: -1}},
			ends:      partitionOffsets{"a": {0: 50, 1: 12, 2: 50}},
			expected:  lagmon.Lag{Total: 2, ByTopic: map[string]int64{"a": 2}, Uncommitted: 2},
		},
		{
			name:      "an end offset below the committed one is no lag",
			committed: partitionOffsets{"a": {0: 30}},
			ends:      partitionOffsets{"a": {0: 25}},
			expected:  lagmon.Lag{Total: 0, ByTopic: map[string]int64{"a": 0}},
		},
		{
			name:      "a missing end offset makes the lag partial",
			committed: partitionOffsets{"a": {0: 1, 1: 1}},
			ends:      partitionOffsets{"a": {0: 3}},
			expected:  lagmon.Lag{Total: 2, ByTopic: map[string]int64{"a": 2}, Partial: true},
		},
		{
			name:      "no partitions",
			committed: partitionOffsets{},
			ends:      partitionOffsets{},
			expected:  lagmon.Lag{ByTopic: map[string]int64{}},
		},
		{
			name:      "only the given topic",
			committed: partitionOffsets{"a": {0: 1}, "b": {0: 1, 1: -1}},
			ends:      partitionOffsets{"a": {0: 100}, "b": {0: 4}},
			topic:     "b",
			expected:  lagmon.Lag{Total: 3, ByTopic: map[string]int64{"b": 3}, Uncommitted: 1},
		},
		{
			name:      "a topic the group does not consume",
			committed: partitionOffsets{"a": {0: 1}},
			ends:      partitionOffsets{"a": {0: 100}},
			topic:     "c",
			expected:  lagmon.Lag{ByTopic: map[string]int64{}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, computeLag(tt.committed, tt.ends, tt.topic))
		})
	}
}

func TestComputeLagUnknownCommittedOffset(t *testing.T) {
	lag := computeLag(partitionOffsets{"a": {0: 1, 1: unknownOffset}}, partitionOffsets{"a": {0: 3}}, "")

	assert.Equal(t, lagmon.Lag{Total: 2, ByTopic: map[string]int64{"a": 2}, Partial: true}, lag)
}

// assignment encodes the assignment of a group member the way a consumer sends it.
func assignment(topic string, partitions ...int32) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.BigEndian, int16(0))
	_ = binary.Write(&b, binary.BigEndian, int32(1))
	_ = binary.Write(&b, binary.BigEndian, int16(len(topic)))
	b.WriteString(topic)
	_ = binary.Write(&b, binary.BigEndian, int32(len(partitions)))
	for _, p := range partitions {
		_ = binary.Write(&b, binary.BigEndian, p)
	}
	_ = binary.Write(&b, binary.BigEndian, int32(-1))
	return b.Bytes()
}

func TestAddAssigned(t *testing.T) {
	group := &sarama.GroupDescription{Members: map[string]*sarama.GroupMemberDescription{
		"m1": {MemberAssignment: assignment("a", 0, 1)},
		"m2": {MemberAssignment: assignment("b", 0)},
		"m3": {MemberAssignment: []byte{1}},
	}}
	committed := partitionOffsets{"a": {0: 7}}

	addAssigned(committed, group)

	assert.Equal(t, partitionOffsets{"a": {0: 7, 1: uncommittedOffset}, "b": {0: uncommittedOffset}}, committed)
}

func TestFetchLag(t *testing.T) {
	topic := topicName()
	msg := ka.CreateTopic(TopicCreationDetails{
		Name:              topic,
		NumPartitions:     1,
		ReplicationFactor: 1,
	}).(TopicCreationStartedMsg)
	if _, ok := msg.AwaitCompletion().(TopicCreatedMsg); !ok {
		t.Fatal("Unable to create topic")
	}
	for i := 0; i < 10; i++ {
		ka.PublishRecord(&ProducerRecord{Key: "key", Value: []byte("value"), Topic: topic})
	}

	groupName := "lag-fetch-test-group"
	consumerGroup, err := sarama.NewConsumerGroupFromClient(groupName, kafkaClient())
	require.NoError(t, err)
	defer consumerGroup.Close()
	handler := testConsumer{ExpectedMsgCount: 10}
	consumerGroup.Consume(context.WithoutCancel(context.Background()), []string{topic}, &handler)

	t.Run("of the group", func(t *testing.T) {
		lag, err := ka.FetchLag(context.Background(), groupName, "")

		require.NoError(t, err)
		assert.Equal(t, lagmon.Lag{Total: 1, ByTopic: map[string]int64{topic: 1}}, lag)
	})

	t.Run("of a topic", func(t *testing.T) {
		lag, err := ka.FetchLag(context.Background(), groupName, topic)

		require.NoError(t, err)
		assert.Equal(t, lagmon.Lag{Total: 1, ByTopic: map[string]int64{topic: 1}}, lag)
	})

	t.Run("of a group without offsets", func(t *testing.T) {
		lag, err := ka.FetchLag(context.Background(), "lag-fetch-unknown-group", "")

		require.NoError(t, err)
		assert.Equal(t, lagmon.Lag{ByTopic: map[string]int64{}}, lag)
	})

	t.Run("of a topic of a group without offsets", func(t *testing.T) {
		lag, err := ka.FetchLag(context.Background(), "lag-fetch-unknown-group", topic)

		require.NoError(t, err)
		assert.Equal(t, lagmon.Lag{ByTopic: map[string]int64{topic: 0}, Uncommitted: 1}, lag)
	})
}
