package main

import (
	"context"
	"encoding/json"
	"fmt"
	"ktea/kadmin"
	"math/big"
	"path/filepath"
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

// plainData describes a topic without schema registry: its records are JSON, or protobuf without
// the schema registry framing when messageType is set.
type plainData struct {
	topic
	// messageType is the fully qualified protobuf message type, empty for JSON topics
	messageType string
	eventGenFunc
}

var plainTopics = []plainData{
	{topic{"dev.customer.action.json", false}, "",
		func(id string) (string, interface{}) {
			return id, map[string]interface{}{
				"id":         id,
				"customerId": uuid.New().String(),
				"action":     "Logged in to the system.",
				"actionDate": time.Now().Format(time.RFC3339),
			}
		},
	},
	{topic{"dev.product.category.json", false}, "",
		func(id string) (string, interface{}) {
			return id, map[string]interface{}{
				"id":             id,
				"productId":      uuid.New().String(),
				"category":       "Electronics",
				"assignmentDate": time.Now().Format(time.RFC3339),
			}
		},
	},
	{topic{"dev.order.checkout.json", false}, "",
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
	{topic{"dev.finance.payment.proto", false}, "io.jonasg.ktea.payment.PaymentProcessed",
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
	{topic{"dev.order.shipment.proto", false}, "io.jonasg.ktea.order.ShipmentCreated",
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
	{topic{"dev.product.stock.proto", false}, "io.jonasg.ktea.product.StockUpdated",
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

func generatePlain(ka kadmin.Kadmin, pd plainData, messages protoMessages, count int) {
	ensureTopic(ka, pd.topic)

	records := make([]*kadmin.ProducerRecord, 0, count)
	for i := 0; i < count; i++ {
		id, event := pd.eventGenFunc(uuid.New().String())
		records = append(records, encodePlain(pd, messages, id, event))
	}
	if err := ka.PublishBatch(records); err != nil {
		panic(fmt.Sprintf("Failed to publish events to topic %s: %v", pd.topic.name, err))
	}
	fmt.Printf("Published %d events to topic %s\n", count, pd.topic.name)
}

func encodePlain(pd plainData, messages protoMessages, id string, event interface{}) *kadmin.ProducerRecord {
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
