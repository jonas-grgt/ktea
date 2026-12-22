package main

import (
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"encoding/json"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/sradmin"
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
		record := encodePlain(pd, nil, 0, id, event)

		var payload map[string]any
		require.NoError(t, json.Unmarshal(record.Value, &payload))
		assert.Equal(t, "15.00", payload["totalAmount"])
		assert.Equal(t, "application/json", record.Headers["content-type"])
	})

	t.Run("encodes registered protobuf topics in the wire format of the schema registry, ktea decodes them", func(t *testing.T) {
		messages := loadProtoMessages("../../" + protoDir)

		for _, pd := range plainTopics {
			if !pd.registered {
				continue
			}
			source, err := os.ReadFile(filepath.Join("../../", protoDir, messages[pd.messageType].ParentFile().Path()))
			require.NoError(t, err)
			sra := sradmin.NewMock()
			sra.GetSchemaByIdFunc = func(id int) tea.Msg {
				assert.Equal(t, 42, id)
				return sradmin.SchemaByIdReceived{Schema: sradmin.Schema{
					Id: "42", Value: string(source), Type: sradmin.SchemaTypeProtobuf,
				}}
			}

			id, event := pd.eventGenFunc("id-1")
			record := encodePlain(pd, messages, 42, id, event)

			data, err := serdes.NewAvroDeserializer(sra).Deserialize(record.Value)
			require.NoError(t, err, pd.topic.name)
			assert.Equal(t, pd.messageType, data.MessageType)
			assert.Contains(t, data.Value, `"id":"id-1"`, pd.topic.name)
		}
	})

	t.Run("encodes other protobuf topics as the bare message", func(t *testing.T) {
		messages := loadProtoMessages("../../" + protoDir)

		for _, pd := range plainTopics {
			if pd.messageType == "" || pd.registered {
				continue
			}
			id, event := pd.eventGenFunc("id-1")
			record := encodePlain(pd, messages, 0, id, event)

			msg := dynamicpb.NewMessage(messages[pd.messageType])
			require.NoError(t, proto.Unmarshal(record.Value, msg), pd.topic.name)
			decoded, err := protojson.Marshal(msg)
			require.NoError(t, err)
			assert.Contains(t, string(decoded), `"id":"id-1"`, pd.topic.name)
			assert.Equal(t, pd.messageType, record.Headers["eventType"])
		}
	})
}
