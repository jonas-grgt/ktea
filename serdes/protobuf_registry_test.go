package serdes

import (
	"encoding/binary"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/linkedin/goavro/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/jonas-grgt/ktea/sradmin"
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

func TestDeserializeWithSchemaIDHeader(t *testing.T) {
	const guid = "291b3d2b-1661-8a1b-d24e-b3588b134858"
	guidBytes := []byte{0x29, 0x1b, 0x3d, 0x2b, 0x16, 0x61, 0x8a, 0x1b, 0xd2, 0x4e, 0xb3, 0x58, 0x8b, 0x13, 0x48, 0x58}
	protoSchema := registrySchemaOf(t, registryProto, map[string]string{"money.proto": moneyProto})

	avroSchema := `{"type":"record","name":"Sale","fields":[{"name":"id","type":"string"}]}`
	codec, err := goavro.NewCodec(avroSchema)
	require.NoError(t, err)
	avroValue, err := codec.BinaryFromNative(nil, map[string]any{"id": "s-1"})
	require.NoError(t, err)

	deserializer := func(schema sradmin.Schema) Deserializer {
		sra := sradmin.NewMock()
		sra.GetSchemaByGuidFunc = func(g string) tea.Msg {
			assert.Equal(t, guid, g)
			return sradmin.SchemaByIdReceived{Schema: schema}
		}
		sra.GetSchemaByIdFunc = func(id int) tea.Msg {
			assert.Equal(t, 7, id)
			return sradmin.SchemaByIdReceived{Schema: schema}
		}
		return NewAvroDeserializer(sra)
	}
	header := func(value []byte) []Header { return []Header{{Key: "__value_schema_id", Value: value}} }

	t.Run("decodes an avro value without magic byte with the schema of the GUID", func(t *testing.T) {
		schema := sradmin.Schema{Id: guid, Value: avroSchema, Type: sradmin.SchemaTypeAvro}

		data, err := deserializer(schema).DeserializeRecord(header(append([]byte{1}, guidBytes...)), avroValue)

		require.NoError(t, err)
		assert.JSONEq(t, `{"id": "s-1"}`, data.Value)
		assert.Equal(t, avroSchema, data.Schema)
	})

	t.Run("decodes a value with the schema id of the header", func(t *testing.T) {
		schema := sradmin.Schema{Id: "7", Value: avroSchema, Type: sradmin.SchemaTypeAvro}

		data, err := deserializer(schema).DeserializeRecord(header([]byte{0, 0, 0, 0, 7}), avroValue)

		require.NoError(t, err)
		assert.JSONEq(t, `{"id": "s-1"}`, data.Value)
	})

	t.Run("decodes protobuf, the message indexes are in the header", func(t *testing.T) {
		file, err := compileRegistrySchema(protoSchema)
		require.NoError(t, err)
		md := file.Messages().ByName("Shipment")
		msg := dynamicpb.NewMessage(md)
		parcel := msg.Mutable(md.Fields().ByName("parcel")).Message()
		parcel.Set(parcel.Descriptor().Fields().ByName("tracking"), protoreflect.ValueOfString("t-1"))
		body, err := proto.Marshal(msg)
		require.NoError(t, err)

		data, err := deserializer(protoSchema).DeserializeRecord(header(append(append([]byte{1}, guidBytes...), 2, 2)), body)

		require.NoError(t, err)
		assert.Equal(t, "acme.Shipment", data.MessageType)
	})

	t.Run("decodes the first protobuf message when the header has no message indexes", func(t *testing.T) {
		file, err := compileRegistrySchema(protoSchema)
		require.NoError(t, err)
		msg := dynamicpb.NewMessage(file.Messages().ByName("Order"))
		msg.Set(msg.Descriptor().Fields().ByName("id"), protoreflect.ValueOfString("o-1"))
		body, err := proto.Marshal(msg)
		require.NoError(t, err)

		data, err := deserializer(protoSchema).DeserializeRecord(header(append([]byte{1}, guidBytes...)), body)

		require.NoError(t, err)
		assert.JSONEq(t, `{"id": "o-1"}`, data.Value)
	})

	t.Run("rejects an invalid header", func(t *testing.T) {
		_, err := deserializer(protoSchema).DeserializeRecord(header([]byte{1, 2, 3}), []byte{1})

		assert.ErrorContains(t, err, "invalid __value_schema_id header")
	})

	t.Run("ignores the header of records of other topics without it", func(t *testing.T) {
		data, err := deserializer(protoSchema).DeserializeRecord([]Header{{Key: "other", Value: []byte("x")}}, []byte("plain"))

		require.NoError(t, err)
		assert.Equal(t, "plain", data.Value)
	})
}
