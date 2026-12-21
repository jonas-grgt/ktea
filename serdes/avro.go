package serdes

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/linkedin/goavro/v2"
	"github.com/pkg/errors"
	"ktea/sradmin"
)

type GoAvroDeserializer struct {
	sra sradmin.Client
}

type DesData struct {
	Value  string
	Schema string
	// MessageType is the fully qualified protobuf message type, empty for other formats.
	MessageType string
}

var ErrNoSchemaRegistry = errors.New("no schema registry configured")

func (d *GoAvroDeserializer) Deserialize(data []byte) (DesData, error) {
	if len(data) == 0 {
		return DesData{}, nil
	}

	schemaId, isAvro := isAvroWithSchemaID(data)

	if isAvro {

		if d.sra == nil {
			return DesData{}, fmt.Errorf("avro deserialization failed: %w", ErrNoSchemaRegistry)
		}

		if schema, err := d.getSchema(schemaId); err != nil {
			return DesData{}, err
		} else {
			// the Confluent wire format is shared by the formats of the registry
			if schema.Type == sradmin.SchemaTypeProtobuf {
				return decodeRegistryProtobuf(schema, data[5:])
			}
			var codec *goavro.Codec
			if codec, err = goavro.NewCodec(schema.Value); err != nil {
				return DesData{}, err
			}

			deserData, _, err := codec.NativeFromBinary(data[5:])
			if err != nil {
				return DesData{}, err
			}

			jsonData, err := json.Marshal(deserData)
			if err != nil {
				return DesData{}, err
			}
			return DesData{Value: string(jsonData), Schema: schema.Value}, nil
		}
	} else {
		return DesData{Value: string(data)}, nil
	}

}

func (d *GoAvroDeserializer) getSchema(schemaId int) (sradmin.Schema, error) {
	var schema sradmin.Schema

	switch msg := d.sra.GetSchemaById(schemaId).(type) {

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
