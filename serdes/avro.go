package serdes

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/google/uuid"
	"github.com/linkedin/goavro/v2"
	"github.com/pkg/errors"

	"github.com/jonas-grgt/ktea/sradmin"
)

type GoAvroDeserializer struct {
	sra sradmin.Client
}

type DesData struct {
	Value  string
	Schema string
	// MessageType is the fully qualified protobuf message type, empty for other formats.
	MessageType string
	// RuleID identifies what decoded the value: the ID of the protobuf rule, or the subject of the
	// Avro schema. Transformations are kept per RuleID, empty when there is nothing to keep them by.
	RuleID string
	// SchemaID is the schema registry ID of an Avro value in the wire format, zero otherwise.
	SchemaID int
}

var ErrNoSchemaRegistry = errors.New("no schema registry configured")

// valueSchemaIDHeader holds the schema of the value when the serializer puts it in a header instead of
// in front of the value: the magic byte 1 and the 16 bytes of the GUID of the schema, or the magic byte 0
// and the 4 bytes of its id. For protobuf the message indexes follow, the value is the bare message.
const valueSchemaIDHeader = "__value_schema_id"

func (d *GoAvroDeserializer) Deserialize(data []byte) (DesData, error) {
	return d.DeserializeRecord(nil, data)
}

func (d *GoAvroDeserializer) DeserializeRecord(headers []Header, data []byte) (DesData, error) {
	if len(data) == 0 {
		return DesData{}, nil
	}

	for _, h := range headers {
		if h.Key == valueSchemaIDHeader {
			return d.deserializeWithSchemaIDHeader(h.Value, data)
		}
	}

	schemaId, isAvro := isAvroWithSchemaID(data)
	if !isAvro {
		return DesData{Value: string(data)}, nil
	}

	if d.sra == nil {
		return DesData{}, fmt.Errorf("avro deserialization failed: %w", ErrNoSchemaRegistry)
	}
	schema, err := d.getSchema(schemaId)
	if err != nil {
		return DesData{}, err
	}
	// the Confluent wire format is shared by the formats of the registry
	if schema.Type == sradmin.SchemaTypeProtobuf {
		indexes, message, err := readMessageIndexes(data[5:])
		if err != nil {
			return DesData{}, err
		}
		return decodeRegistryProtobuf(schema, indexes, message)
	}
	decoded, err := decodeAvro(schema, data[5:])
	if err == nil {
		decoded.SchemaID = schemaId
	}
	return decoded, err
}

func (d *GoAvroDeserializer) deserializeWithSchemaIDHeader(header, value []byte) (DesData, error) {
	if d.sra == nil {
		return DesData{}, fmt.Errorf("deserialization with %s failed: %w", valueSchemaIDHeader, ErrNoSchemaRegistry)
	}

	var (
		schema sradmin.Schema
		rest   []byte
		err    error
	)
	switch {
	case len(header) >= 17 && header[0] == 1:
		guid, _ := uuid.FromBytes(header[1:17])
		schema, err = d.awaitSchema(d.sra.GetSchemaByGuid(guid.String()))
		rest = header[17:]
	case len(header) >= 5 && header[0] == 0:
		schema, err = d.getSchema(int(binary.BigEndian.Uint32(header[1:5])))
		rest = header[5:]
	default:
		return DesData{}, fmt.Errorf("invalid %s header", valueSchemaIDHeader)
	}
	if err != nil {
		return DesData{}, err
	}

	if schema.Type != sradmin.SchemaTypeProtobuf {
		return decodeAvro(schema, value)
	}
	// without message indexes it is the first message
	indexes := []int{0}
	if len(rest) > 0 {
		if indexes, _, err = readMessageIndexes(rest); err != nil {
			return DesData{}, err
		}
	}
	return decodeRegistryProtobuf(schema, indexes, value)
}

func decodeAvro(schema sradmin.Schema, payload []byte) (DesData, error) {
	codec, err := goavro.NewCodec(schema.Value)
	if err != nil {
		return DesData{}, err
	}

	deserData, _, err := codec.NativeFromBinary(payload)
	if err != nil {
		return DesData{}, err
	}

	jsonData, err := json.Marshal(deserData)
	if err != nil {
		return DesData{}, err
	}
	return DesData{Value: string(jsonData), Schema: schema.Value}, nil
}

func (d *GoAvroDeserializer) getSchema(schemaId int) (sradmin.Schema, error) {
	return d.awaitSchema(d.sra.GetSchemaById(schemaId))
}

// awaitSchema waits for the schema of the message returned by one of the schema fetchers.
func (d *GoAvroDeserializer) awaitSchema(msg tea.Msg) (sradmin.Schema, error) {
	var schema sradmin.Schema

	switch msg := msg.(type) {

	case sradmin.GettingSchemaByIdMsg:
		{
			switch msg := msg.AwaitCompletion().(type) {

			case sradmin.SchemaByIdReceived:
				{
					schema = msg.Schema
				}
			case sradmin.FailedToFetchLatestSchemaBySubject:
				{
					return sradmin.Schema{}, msg.Err
				}
			}
		}

	case sradmin.SchemaByIdReceived:
		{
			schema = msg.Schema
		}
	}

	return schema, nil
}

func isAvroWithSchemaID(data []byte) (int, bool) {
	if len(data) < 5 {
		return -1, false
	}

	// Check the magic byte
	if data[0] != 0x00 {
		return -1, false
	}

	// Read the schema ID (4 bytes after the magic byte)
	var schemaId int32
	reader := bytes.NewReader(data[1:5])
	if err := binary.Read(reader, binary.BigEndian, &schemaId); err != nil {
		return -1, false
	}

	return int(schemaId), true
}

func NewAvroDeserializer(sra sradmin.Client) Deserializer {
	return &GoAvroDeserializer{sra: sra}
}
