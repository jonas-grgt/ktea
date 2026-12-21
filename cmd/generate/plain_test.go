package main

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"ktea/serdes"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
		if _, err := exec.LookPath("protoc"); err != nil {
			t.Skip("protoc is not installed")
		}
		schema, err := serdes.CompileProtoDir("protoc", "../../"+protoDir)
		require.NoError(t, err)

		for _, pd := range plainTopics {
			if pd.messageType == "" {
				continue
			}
			id, event := pd.eventGenFunc("id-1")
			record := encodePlain(pd, schema, id, event)

			decoded, err := schema.Decode(pd.messageType, record.Value)
			require.NoError(t, err, pd.topic.name)
			assert.Contains(t, decoded.Value, `"id":"id-1"`, pd.topic.name)
			assert.Equal(t, pd.messageType, record.Headers["eventType"])
		}
	})
}
