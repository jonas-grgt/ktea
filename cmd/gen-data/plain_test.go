package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/dynamicpb"
)

func TestPlainTopicsFollowTheirSuffix(t *testing.T) {
	for _, pd := range plainTopics {
		if pd.messageType == "" {
			assert.True(t, strings.HasSuffix(pd.topic.name, ".json"), pd.topic.name)
		} else {
			assert.True(t, strings.HasSuffix(pd.topic.name, ".proto"), pd.topic.name)
		}
	}
}

func TestEncodePlain(t *testing.T) {
	t.Run("encodes JSON topics with decimals as strings", func(t *testing.T) {
		pd := plainTopics[2]
		require.Equal(t, "dev.order.checkout.json", pd.topic.name)

		id, event := pd.eventGenFunc("id-1")
		record := encodePlain(pd, nil, id, event)

		var payload map[string]any
		require.NoError(t, json.Unmarshal(record.Value, &payload))
		assert.Equal(t, "15.00", payload["totalAmount"])
		assert.Equal(t, "application/json", record.Headers["content-type"])
	})

	t.Run("encodes protobuf topics so ktea decodes them with the proto files", func(t *testing.T) {
		messages := loadProtoMessages("../../" + protoDir)

		for _, pd := range plainTopics {
			if pd.messageType == "" {
				continue
			}
			id, event := pd.eventGenFunc("id-1")
			record := encodePlain(pd, messages, id, event)

			msg := dynamicpb.NewMessage(messages[pd.messageType])
			require.NoError(t, proto.Unmarshal(record.Value, msg), pd.topic.name)
			decoded, err := protojson.Marshal(msg)
			require.NoError(t, err)
			assert.Contains(t, string(decoded), `"id":"id-1"`, pd.topic.name)
			assert.Equal(t, pd.messageType, record.Headers["eventType"])
		}
	})
}
