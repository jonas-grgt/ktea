package kadmin

import (
	"github.com/jonas-grgt/ktea/config"
	"testing"
	"time"

	"github.com/IBM/sarama"
	kgo "github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListTopics(t *testing.T) {
	t.Run("List all topics", func(t *testing.T) {
		topic1 := topicName()
		topic2 := topicName()
		// given
		createTopic(t, []kgo.TopicConfig{
			{
				Topic:             topic1,
				NumPartitions:     2,
				ReplicationFactor: 1,
				ConfigEntries: []kgo.ConfigEntry{
					{
						ConfigName:  "cleanup.policy",
						ConfigValue: "delete",
					},
				},
			},
			{
				Topic:             topic2,
				NumPartitions:     1,
				ReplicationFactor: 1,
				ConfigEntries: []kgo.ConfigEntry{
					{
						ConfigName:  "cleanup.policy",
						ConfigValue: "compact",
					},
				},
			},
		})

		// when

		assert.EventuallyWithT(t, func(c *assert.CollectT) {
			listTopicsMsg := ka.ListTopics().(TopicListingStartedMsg)
			var topics []ListedTopic
			select {
			case topics = <-listTopicsMsg.Topics:
			case err := <-listTopicsMsg.Err:
				assert.Fail(c, "Failed to list topics", err.Error())
				return
			}
			// asserted on c, so a topic that is not listed yet only fails this attempt
			assert.Contains(c, topics, ListedTopic{topic1, 2, 1, "delete"})
			assert.Contains(c, topics, ListedTopic{topic2, 1, 1, "compact"})
		}, 10*time.Second, 10*time.Millisecond)

		// clean up
		ka.DeleteTopic(topic1)
		ka.DeleteTopic(topic2)
	})
}

func TestListTopicsAfterBrokerRestart(t *testing.T) {
	broker := startMockBroker(t, "")
	k, err := NewSaramaKadmin(&config.Cluster{
		Name:             "mock",
		BootstrapServers: []string{broker.Addr()},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = k.Close() })

	listed := k.ListTopics().(TopicListingStartedMsg)
	require.IsType(t, TopicsListedMsg{}, listed.AwaitTopicListCompletion())

	// a restart drops every connection and brings the broker back on the same address
	addr := broker.Addr()
	broker.Close()
	broker = startMockBroker(t, addr)
	t.Cleanup(broker.Close)

	listed = k.ListTopics().(TopicListingStartedMsg)
	msg := listed.AwaitTopicListCompletion()
	require.IsType(t, TopicsListedMsg{}, msg, "got %v", msg)
	assert.Equal(t, "orders", msg.(TopicsListedMsg).Topics[0].Name)
}

// startMockBroker starts a single broker cluster with one topic "orders" on
// addr, or on a random port when addr is empty.
func startMockBroker(t *testing.T, addr string) *sarama.MockBroker {
	var b *sarama.MockBroker
	if addr == "" {
		b = sarama.NewMockBroker(t, 1)
	} else {
		b = sarama.NewMockBrokerAddr(t, 1, addr)
	}
	b.SetHandlerByMap(map[string]sarama.MockResponse{
		"ApiVersionsRequest": sarama.NewMockApiVersionsResponse(t).SetApiKeys([]sarama.ApiVersionsResponseKey{
			{ApiKey: 3, MinVersion: 0, MaxVersion: 12}, // Metadata
			{ApiKey: 18, MinVersion: 0, MaxVersion: 3}, // ApiVersions
			{ApiKey: 32, MinVersion: 0, MaxVersion: 4}, // DescribeConfigs
		}),
		"MetadataRequest": sarama.NewMockMetadataResponse(t).
			SetBroker(b.Addr(), b.BrokerID()).
			SetController(b.BrokerID()).
			SetLeader("orders", 0, b.BrokerID()),
		"DescribeConfigsRequest": sarama.NewMockDescribeConfigsResponse(t),
	})
	return b
}
