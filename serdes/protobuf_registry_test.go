package serdes

import (
	"encoding/binary"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"ktea/sradmin"
)

const registryProto = `
syntax = "proto3";
package acme;

import "money.proto";
import "google/protobuf/timestamp.proto";

message Order {
  string id = 1;
  Money total = 2;
  google.protobuf.Timestamp created = 3;
}

message Shipment {
  message Parcel {
    string tracking = 1;
  }
  Parcel parcel = 1;
}
`

const moneyProto = `
syntax = "proto3";
package acme;

message Money {
  string currency = 1;
}
`

func registrySchemaOf(t *testing.T, value string, imports map[string]string) sradmin.Schema {
	t.Helper()
	return sradmin.Schema{Id: "7", Value: value, Type: sradmin.SchemaTypeProtobuf, Imports: imports}
}

// wireFormat frames the message the way the Confluent serializer does.
func wireFormat(t *testing.T, schema sradmin.Schema, messageType string, indexes []byte, fields map[string]any) []byte {
	t.Helper()
	file, err := compileRegistrySchema(schema)
	require.NoError(t, err)
	desc := file.Messages().ByName("Order")
	if messageType != "Order" {
		desc = file.Messages().ByName(protoreflect.Name(messageType))
	}
	msg := dynamicpb.NewMessage(desc)
	for name, value := range fields {
		msg.Set(desc.Fields().ByName(protoreflect.Name(name)), protoreflect.ValueOf(value))
	}
	body, err := proto.Marshal(msg)
	require.NoError(t, err)

	record := []byte{0, 0, 0, 0, 7}
	record = append(record, indexes...)
	return append(record, body...)
}

func registryDeserializer(schema sradmin.Schema) Deserializer {
	sra := sradmin.NewMock()
	sra.GetSchemaByIdFunc = func(int) tea.Msg { return sradmin.SchemaByIdReceived{Schema: schema} }
	return NewAvroDeserializer(sra)
}

func TestDeserializeRegistryProtobuf(t *testing.T) {
	schema := registrySchemaOf(t, registryProto, map[string]string{"money.proto": moneyProto})

	t.Run("decodes the first message, indicated by a single 0 byte", func(t *testing.T) {
		record := wireFormat(t, schema, "Order", []byte{0}, map[string]any{"id": "o-1"})

		data, err := registryDeserializer(schema).Deserialize(record)

		require.NoError(t, err)
		assert.JSONEq(t, `{"id": "o-1"}`, data.Value)
		assert.Equal(t, "acme.Order", data.MessageType)
		assert.Equal(t, registryProto, data.Schema)
	})

	t.Run("decodes another message by its index", func(t *testing.T) {
		// count 1 and index 1, zigzag encoded
		record := wireFormat(t, schema, "Shipment", []byte{2, 2}, nil)

		data, err := registryDeserializer(schema).Deserialize(record)

		require.NoError(t, err)
		assert.Equal(t, "acme.Shipment", data.MessageType)
	})

	t.Run("decodes a nested message by its path", func(t *testing.T) {
		file, err := compileRegistrySchema(schema)
		require.NoError(t, err)
		md, err := messageByIndexes(file, []int{1, 0})
		require.NoError(t, err)
		assert.Equal(t, "acme.Shipment.Parcel", string(md.FullName()))

		msg := dynamicpb.NewMessage(md)
		msg.Set(md.Fields().ByName("tracking"), protoreflect.ValueOfString("t-1"))
		body, err := proto.Marshal(msg)
		require.NoError(t, err)
		// count 2, indexes 1 and 0, zigzag encoded
		record := append([]byte{0, 0, 0, 0, 7, 4, 2, 0}, body...)

		data, err := registryDeserializer(schema).Deserialize(record)

		require.NoError(t, err)
		assert.JSONEq(t, `{"tracking": "t-1"}`, data.Value)
		assert.Equal(t, "acme.Shipment.Parcel", data.MessageType)
	})

	t.Run("reports an index that does not exist", func(t *testing.T) {
		record := wireFormat(t, schema, "Order", []byte{2, 20}, nil)

		_, err := registryDeserializer(schema).Deserialize(record)

		assert.ErrorContains(t, err, "does not exist")
	})

	t.Run("reports an import that is not referenced", func(t *testing.T) {
		unreferenced := registrySchemaOf(t, registryProto+"// no references", nil)
		record := append([]byte{0, 0, 0, 0, 7, 0}, 0x0a, 0x01, 'x')

		_, err := registryDeserializer(unreferenced).Deserialize(record)

		assert.ErrorContains(t, err, "money.proto")
	})
}

func TestReadMessageIndexes(t *testing.T) {
	size := func(n int64) []byte { return binary.AppendVarint(nil, n) }

	indexes, rest, err := readMessageIndexes(append(size(0), 'x'))
	require.NoError(t, err)
	assert.Equal(t, []int{0}, indexes)
	assert.Equal(t, []byte("x"), rest)

	_, _, err = readMessageIndexes(size(5))
	assert.Error(t, err, "more indexes than bytes")

	_, _, err = readMessageIndexes(nil)
	assert.Error(t, err)
}
