package serdes

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/bufbuild/protocompile"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"ktea/sradmin"
)

// registrySchemaFile is the name the schema of a record is compiled as.
const registrySchemaFile = "ktea-registry-schema.proto"

// compiledRegistrySchemas caches the compiled schemas by their text, records of a topic share a few.
var compiledRegistrySchemas sync.Map // string -> registrySchema

type registrySchema struct {
	file protoreflect.FileDescriptor
	err  error
}

// decodeRegistryProtobuf decodes a record in the Confluent wire format of protobuf, that is the
// payload after the magic byte and the schema id: the message indexes, then the message.
func decodeRegistryProtobuf(schema sradmin.Schema, payload []byte) (DesData, error) {
	indexes, message, err := readMessageIndexes(payload)
	if err != nil {
		return DesData{}, err
	}

	file, err := compileRegistrySchema(schema)
	if err != nil {
		return DesData{}, err
	}
	md, err := messageByIndexes(file, indexes)
	if err != nil {
		return DesData{}, err
	}

	msg := dynamicpb.NewMessage(md)
	if err := proto.Unmarshal(message, msg); err != nil {
		return DesData{}, fmt.Errorf("unable to decode record as %s: %w", md.FullName(), err)
	}
	jsonData, err := protojson.Marshal(msg)
	if err != nil {
		return DesData{}, fmt.Errorf("unable to convert %s to json: %w", md.FullName(), err)
	}
	return DesData{Value: string(jsonData), Schema: schema.Value, MessageType: string(md.FullName())}, nil
}

// readMessageIndexes reads the path of the message in the schema: the index of a top level
// message, followed by the indexes of the nested ones. A single 0 byte stands for the first message.
func readMessageIndexes(data []byte) (indexes []int, rest []byte, err error) {
	count, n := binary.Varint(data)
	if n <= 0 || count < 0 || count > int64(len(data)) {
		return nil, nil, fmt.Errorf("invalid protobuf message index")
	}
	data = data[n:]
	if count == 0 {
		return []int{0}, data, nil
	}
	for range count {
		index, n := binary.Varint(data)
		if n <= 0 || index < 0 {
			return nil, nil, fmt.Errorf("invalid protobuf message index")
		}
		indexes = append(indexes, int(index))
		data = data[n:]
	}
	return indexes, data, nil
}

func messageByIndexes(file protoreflect.FileDescriptor, indexes []int) (protoreflect.MessageDescriptor, error) {
	messages := file.Messages()
	var md protoreflect.MessageDescriptor
	for _, index := range indexes {
		if index >= messages.Len() {
			return nil, fmt.Errorf("protobuf message index %v does not exist in the schema", indexes)
		}
		md = messages.Get(index)
		messages = md.Messages()
	}
	return md, nil
}

// compileRegistrySchema compiles the schema in process, its imports come from the references
// of the schema, the well known types are built in.
func compileRegistrySchema(schema sradmin.Schema) (protoreflect.FileDescriptor, error) {
	if cached, ok := compiledRegistrySchemas.Load(schema.Value); ok {
		c := cached.(registrySchema)
		return c.file, c.err
	}

	sources := protocompile.SourceResolver{
		Accessor: func(path string) (io.ReadCloser, error) {
			if path == registrySchemaFile {
				return io.NopCloser(strings.NewReader(schema.Value)), nil
			}
			if content, ok := schema.Imports[path]; ok {
				return io.NopCloser(strings.NewReader(content)), nil
			}
			return nil, fmt.Errorf("%s is not referenced by the schema", path)
		},
	}
	compiler := protocompile.Compiler{Resolver: protocompile.WithStandardImports(&sources)}

	var c registrySchema
	if files, err := compiler.Compile(context.Background(), registrySchemaFile); err != nil {
		c.err = fmt.Errorf("unable to compile protobuf schema %s: %w", schema.Id, err)
	} else {
		c.file = files[0]
	}
	compiledRegistrySchemas.Store(schema.Value, c)
	return c.file, c.err
}
