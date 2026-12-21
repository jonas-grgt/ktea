package main

import (
	"encoding/json"
	"fmt"
	"ktea/kadmin"
	"ktea/serdes"
	"math/big"
	"time"

	"github.com/google/uuid"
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

func loadProtoSchema() *serdes.ProtoSchema {
	schema, err := serdes.CompileProtoDir("protoc", protoDir)
	if err != nil {
		panic(fmt.Sprintf("Failed to compile the .proto files in %s: %v", protoDir, err))
	}
	return schema
}

func generatePlain(ka kadmin.Kadmin, pd plainData, schema *serdes.ProtoSchema, count int) {
	ensureTopic(ka, pd.topic)

	records := make([]*kadmin.ProducerRecord, 0, count)
	for i := 0; i < count; i++ {
		id, event := pd.eventGenFunc(uuid.New().String())
		records = append(records, encodePlain(pd, schema, id, event))
	}
	if err := ka.PublishBatch(records); err != nil {
		panic(fmt.Sprintf("Failed to publish events to topic %s: %v", pd.topic.name, err))
	}
	fmt.Printf("Published %d events to topic %s\n", count, pd.topic.name)
}

func encodePlain(pd plainData, schema *serdes.ProtoSchema, id string, event interface{}) *kadmin.ProducerRecord {
	value, err := json.Marshal(withDecimalStrings(event))
	if err != nil {
		panic(fmt.Sprintf("Failed to convert event to JSON: %v", err))
	}

	contentType, eventType := "application/json", "ProductCreated"
	if pd.messageType != "" {
		if value, err = schema.Encode(pd.messageType, value); err != nil {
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
