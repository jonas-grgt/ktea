package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/sradmin"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/bufbuild/protocompile"
	"github.com/google/uuid"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// protoDir holds the .proto files of the protobuf topics, point the protobuf decoder of ktea to it.
const protoDir = "docker/proto"

// plainData describes a topic of JSON records, or of protobuf records when messageType is set.
type plainData struct {
	topic
	// messageType is the fully qualified protobuf message type, empty for JSON topics
	messageType string
	// registered protobuf records are in the wire format of the schema registry, with the schema id
	// and the message index in front of the message, their schema is registered. Others are only
	// the message, ktea needs a decoder for them.
	registered bool
	eventGenFunc
}

var plainTopics = []plainData{
	{topic{"dev.customer.action.json", false}, "", false,
		func(id string) (string, interface{}) {
			return id, map[string]interface{}{
				"id":         id,
				"customerId": uuid.New().String(),
				"action":     "Logged in to the system.",
				"actionDate": time.Now().Format(time.RFC3339),
			}
		},
	},
	{topic{"dev.product.category.json", false}, "", false,
		func(id string) (string, interface{}) {
			return id, map[string]interface{}{
				"id":             id,
				"productId":      uuid.New().String(),
				"category":       "Electronics",
				"assignmentDate": time.Now().Format(time.RFC3339),
			}
		},
	},
	{topic{"dev.order.checkout.json", false}, "", false,
		func(id string) (string, interface{}) {
			return id, map[string]interface{}{
				"id":           id,
				"cartId":       uuid.New().String(),
				"totalAmount":  big.NewRat(1500, 100),
				"currency":     "USD",
				"checkoutDate": time.Now().Format(time.RFC3339),
			}
		},
	},
	{topic{"dev.finance.payment.proto", false}, "io.jonasg.ktea.payment.PaymentProcessed", true,
		func(id string) (string, interface{}) {
			return id, map[string]interface{}{
				"id":          id,
				"invoiceId":   uuid.New().String(),
				"amount":      big.NewRat(500, 100),
				"currency":    "USD",
				"paymentDate": time.Now().Format(time.RFC3339),
				"status":      "Completed",
				"method":      "Credit Card",
			}
		},
	},
	{topic{"dev.order.shipment.proto", false}, "io.jonasg.ktea.order.ShipmentCreated", true,
		func(id string) (string, interface{}) {
			return id, map[string]interface{}{
				"id":             id,
				"orderId":        uuid.New().String(),
				"shipmentDate":   time.Now().Format(time.RFC3339),
				"carrier":        "FedEx",
				"trackingNumber": "123456789",
			}
		},
	},
	{topic{"dev.product.stock.proto", false}, "io.jonasg.ktea.product.StockUpdated", false,
		func(id string) (string, interface{}) {
			return id, map[string]interface{}{
				"id":         id,
				"productId":  uuid.New().String(),
				"quantity":   100,
				"updateDate": time.Now().Format(time.RFC3339),
			}
		},
	},
}

// protoMessages are the message types of the .proto files in protoDir. They are compiled in
// process, so generating data does not need protoc.
type protoMessages map[string]protoreflect.MessageDescriptor

func loadProtoMessages(dir string) protoMessages {
	paths, err := filepath.Glob(filepath.Join(dir, "*.proto"))
	if err != nil || len(paths) == 0 {
		panic(fmt.Sprintf("No .proto files found in %s: %v", dir, err))
	}
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = filepath.Base(p)
	}
	compiler := protocompile.Compiler{Resolver: protocompile.WithStandardImports(&protocompile.SourceResolver{ImportPaths: []string{dir}})}
	files, err := compiler.Compile(context.Background(), names...)
	if err != nil {
		panic(fmt.Sprintf("Failed to compile the .proto files in %s: %v", dir, err))
	}

	messages := protoMessages{}
	for _, file := range files {
		for i := 0; i < file.Messages().Len(); i++ {
			md := file.Messages().Get(i)
			messages[string(md.FullName())] = md
		}
	}
	return messages
}

// encode encodes the JSON object as the message type.
func (m protoMessages) encode(messageType string, jsonData []byte) ([]byte, error) {
	md, ok := m[messageType]
	if !ok {
		return nil, fmt.Errorf("protobuf message type %s not found in %s", messageType, protoDir)
	}
	msg := dynamicpb.NewMessage(md)
	if err := protojson.Unmarshal(jsonData, msg); err != nil {
		return nil, fmt.Errorf("unable to convert json to %s: %w", messageType, err)
	}
	return proto.Marshal(msg)
}

func generatePlain(ka kadmin.Kadmin, sa sradmin.Client, pd plainData, messages protoMessages, count int) {
	ensureTopic(ka, pd.topic)

	var schemaID int
	if pd.registered {
		schemaID = registerProtoSchema(sa, pd, messages)
	}

	records := make([]*kadmin.ProducerRecord, 0, count)
	for i := 0; i < count; i++ {
		id, event := pd.eventGenFunc(uuid.New().String())
		records = append(records, encodePlain(pd, messages, schemaID, id, event))
	}
	if err := ka.PublishBatch(records); err != nil {
		panic(fmt.Sprintf("Failed to publish events to topic %s: %v", pd.topic.name, err))
	}
	fmt.Printf("Published %d events to topic %s\n", count, pd.topic.name)
}

// registerProtoSchema registers the .proto file of the message type and returns the id of the schema.
func registerProtoSchema(sa sradmin.Client, pd plainData, messages protoMessages) int {
	source, err := os.ReadFile(filepath.Join(protoDir, messages[pd.messageType].ParentFile().Path()))
	if err != nil {
		panic(fmt.Sprintf("Failed to read the .proto file of %s: %v", pd.messageType, err))
	}
	subject := pd.topic.name + "-" + pd.messageType
	registerSchema(sa, subject, string(source), sradmin.SchemaTypeProtobuf)

	id, err := strconv.Atoi(getLatestSchema(sa, subject).Id)
	if err != nil {
		panic(fmt.Sprintf("Failed to convert schema ID: %v", err))
	}
	return id
}

// encodePlain encodes the event, in the wire format of the schema registry when schemaID is not 0.
func encodePlain(pd plainData, messages protoMessages, schemaID int, id string, event interface{}) *kadmin.ProducerRecord {
	value, err := json.Marshal(withDecimalStrings(event))
	if err != nil {
		panic(fmt.Sprintf("Failed to convert event to JSON: %v", err))
	}

	contentType, eventType := "application/json", "ProductCreated"
	if pd.messageType != "" {
		if value, err = messages.encode(pd.messageType, value); err != nil {
			panic(fmt.Sprintf("Failed to encode event as %s: %v", pd.messageType, err))
		}
		// the type is in a header, so records of one topic can have different message types
		contentType, eventType = "application/x-protobuf", pd.messageType
		if schemaID != 0 {
			value = append(protoFraming(schemaID, messages[pd.messageType]), value...)
		}
	}

	return &kadmin.ProducerRecord{
		Key:   id,
		Value: value,
		Topic: pd.topic.name,
		Headers: map[string]string{
			"content-type": contentType,
			"eventId":      id,
			"eventType":    eventType,
			"eventSource":  "ktea",
			"eventVersion": "1.0",
			"eventTime":    time.Now().String(),
		},
	}
}

// protoFraming is what the Confluent serializer puts in front of a protobuf message: the magic byte, the
// schema id and the path of the message in the schema as message indexes. The first message is a single 0.
func protoFraming(schemaID int, md protoreflect.MessageDescriptor) []byte {
	framing := binary.BigEndian.AppendUint32([]byte{0}, uint32(schemaID))
	var path []int64
	for ; md.Parent() != md.ParentFile(); md = md.Parent().(protoreflect.MessageDescriptor) {
		path = append([]int64{int64(md.Index())}, path...)
	}
	path = append([]int64{int64(md.Index())}, path...)
	if len(path) == 1 && path[0] == 0 {
		return append(framing, 0)
	}
	framing = binary.AppendVarint(framing, int64(len(path)))
	for _, index := range path {
		framing = binary.AppendVarint(framing, index)
	}
	return framing
}

// withDecimalStrings returns the event with its decimals as strings, as JSON has no decimal type.
func withDecimalStrings(event interface{}) interface{} {
	fields, ok := event.(map[string]interface{})
	if !ok {
		return event
	}
	converted := make(map[string]interface{}, len(fields))
	for name, value := range fields {
		if r, ok := value.(*big.Rat); ok {
			value = r.FloatString(2)
		}
		converted[name] = value
	}
	return converted
}
