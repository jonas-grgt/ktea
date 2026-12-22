package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/styles"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/IBM/sarama"
	"github.com/google/uuid"
	"github.com/linkedin/goavro/v2"
	"golang.org/x/exp/rand"
)

type eventGenFunc func(id string) (string, interface{})

type topic struct {
	name      string
	compacted bool
}
type generationData struct {
	topic
	subject string
	schema  []string
	eventGenFunc
}

func main() {
	genData := []generationData{
		{topic{"dev.finance.invoice.avro", false},
			"dev.finance.invoice.avro-io.jonasg.ktea.invoice.InvoiceCreated",
			[]string{`
			{
				"type": "record",
				"name": "InvoiceCreated",
				"namespace": "io.jonasg.ktea.invoice",
				"doc": "Schema for the InvoiceCreated event.",
				"fields": [
					{"name": "id", "type": "string", "doc": "Unique identifier for the invoice."},
					{"name": "customerId", "type": "string", "doc": "Unique identifier for the customer."},
					{"name": "amount", "type": "bytes", "logicalType": "decimal", "precision": 4, "scale": 2, "doc": "Total amount of the invoice."},
					{"name": "currency", "type": "string", "doc": "Currency of the invoice amount."},
					{"name": "issueDate", "type": "string", "doc": "Date when the invoice was issued, in ISO 8601 format."},
					{"name": "dueDate", "type": "string", "doc": "Date when the invoice is due, in ISO 8601 format."},
					{"name": "status", "type": "string", "doc": "Current status of the invoice (e.g., 'Paid', 'Pending')."},
					{"name": "description", "type": "string", "doc": "Description or notes about the invoice."}
				]
			}
		`},
			func(id string) (string, interface{}) {
				return id, map[string]interface{}{
					"id":          id,
					"customerId":  uuid.New().String(),
					"amount":      big.NewRat(100, 100),
					"currency":    "USD",
					"issueDate":   time.Now().Format(time.RFC3339),
					"dueDate":     time.Now().AddDate(0, 0, 30).Format(time.RFC3339),
					"status":      "Pending",
					"description": "Invoice for services rendered.",
				}
			},
		},

		{
			topic{"dev.product.price.avro.header", false},
			"dev.product.price.avro.header-io.jonasg.ktea.product.PriceUpdated",
			[]string{`
	{
		"type": "record",
		"name": "PriceUpdated",
		"namespace": "io.jonasg.ktea.product",
		"doc": "Schema for the PriceUpdated event.",
		"fields": [
			{"name": "id", "type": "string", "doc": "Unique identifier for the price update."},
			{"name": "productId", "type": "string", "doc": "Unique identifier for the product."},
			{"name": "price", "type": "bytes", "logicalType": "decimal", "precision": 10, "scale": 2, "doc": "Updated price of the product."},
			{"name": "currency", "type": "string", "doc": "Currency of the price."},
			{"name": "updateDate", "type": "string", "doc": "Date when the price was updated, in ISO 8601 format."}
		]
	}
	`},
			func(id string) (string, interface{}) {
				return id, map[string]interface{}{
					"id":         id,
					"productId":  uuid.New().String(),
					"price":      big.NewRat(2000, 100),
					"currency":   "USD",
					"updateDate": time.Now().Format(time.RFC3339),
				}
			},
		},
		{
			topic{"dev.customer.profile.avro", true},
			"dev.customer.profile.avro-io.jonasg.ktea.customer.ProfileUpdated",
			[]string{`
	{
		"type": "record",
		"name": "ProfileUpdated",
		"namespace": "io.jonasg.ktea.customer",
		"doc": "Schema for the ProfileUpdated event.",
		"fields": [
			{"name": "id", "type": "string", "doc": "Unique identifier for the profile update."},
			{"name": "customerId", "type": "string", "doc": "Unique identifier for the customer."},
			{"name": "updateDate", "type": "string", "doc": "Date when the profile was updated, in ISO 8601 format."},
			{"name": "changes", "type": "string", "doc": "Description of the changes made to the profile."}
		]
	}
	`},
			func(_ string) (string, interface{}) {
				id := fmt.Sprintf("%d", rand.Intn(10)+1)
				return id, map[string]interface{}{
					"id":         id,
					"customerId": uuid.New().String(),
					"updateDate": time.Now().Format(time.RFC3339),
					"changes":    "Updated email address and phone number.",
				}
			},
		},
		{
			topic{"dev.customer.feedback.avro", false},
			"dev.customer.feedback.avro-io.jonasg.ktea.customer.FeedbackReceived",
			[]string{`
	{
		"type": "record",
		"name": "FeedbackReceived",
		"namespace": "io.jonasg.ktea.customer",
		"doc": "Schema for the FeedbackReceived event.",
		"fields": [
			{"name": "id", "type": "string", "doc": "Unique identifier for the feedback."},
			{"name": "customerId", "type": "string", "doc": "Unique identifier for the customer."},
			{"name": "feedback", "type": "string", "doc": "Content of the feedback provided by the customer."},
			{"name": "feedbackDate", "type": "string", "doc": "Date when the feedback was provided, in ISO 8601 format."}
		]
	}
	`, feedbackSchemaV2},
			newFeedbackEvent,
		},
	}

	ka, sa := getAdmins()
	// compiled first, so a broken .proto file stops the run before any record is published
	messages := loadProtoMessages(protoDir)

	wg := sync.WaitGroup{}

	for _, gd := range genData {
		wg.Go(func() {
			generateData(ka, gd, sa, 1000)
		})
	}

	for _, pd := range plainTopics {
		wg.Go(func() {
			generatePlain(ka, sa, pd, messages, 1000)
		})
	}

	wg.Wait()

	// reset the group, so that this run reads from the beginning instead of resuming where the last run stopped
	started := ka.DeleteCGroup("generator").(kadmin.CGroupDeletionStartedMsg)
	switch msg := started.AwaitCompletion().(type) {
	case kadmin.CGroupDeletedMsg:
	case kadmin.CGroupDeletionErrMsg:
		if !errors.Is(msg.Err, sarama.ErrGroupIDNotFound) {
			panic(fmt.Sprintf("Failed to reset consumer group generator: %v", msg.Err))
		}
	}

	cfg := sarama.NewConfig()
	cfg.Consumer.Offsets.Initial = sarama.OffsetOldest
	brokers := []string{"localhost:9092"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	groupHandler := &handler{
		cancel: cancel,
		limit:  2000,
	}
	if group, err := sarama.NewConsumerGroup(brokers, "generator", cfg); err != nil {
		panic(fmt.Sprintf("Failed to create consumer group: %v", err))
	} else {
		defer func() { _ = group.Close() }()
		for {
			if ctx.Err() != nil {
				break
			}
			if err := group.Consume(ctx, []string{"dev.finance.invoice.avro", "dev.finance.payment.proto"}, groupHandler); err != nil {
				fmt.Printf("Error from consumer: %v", err)
				cancel()
			}
		}
	}

}

func generateData(ka kadmin.Kadmin, gd generationData, sa sradmin.Client, count int) {
	ensureTopic(ka, gd.topic)

	// registering a schema that exists is a no-op, so a cluster that was filled before a new
	// version was added gets it as well
	for _, s := range gd.schema {
		registerSchema(sa, gd.subject, s, sradmin.SchemaTypeAvro)
	}

	schemaInfo := getLatestSchema(sa, gd.subject)
	// topics with the suffix .header have the schema in a header instead of in front of the value
	var guid []byte
	if strings.HasSuffix(gd.topic.name, headerSuffix) {
		guid = fetchSchemaGUID(gd.subject)
	}

	records := make([]*kadmin.ProducerRecord, 0, count)
	for i := 0; i < count; i++ {
		id := uuid.New().String()
		id, event := gd.eventGenFunc(id)
		records = append(records, encode(gd.topic.name, id, event, schemaInfo, guid))
	}
	// the records are sent without waiting for each acknowledgement, the batch returns once all are acknowledged
	if err := ka.PublishBatch(records); err != nil {
		panic(fmt.Sprintf("Failed to publish events to topic %s: %v", gd.topic.name, err))
	}
	fmt.Printf("Published 1000 events to topic %s with subject %s\n", gd.topic.name, gd.subject)
}

type handler struct {
	// count is shared by the claims of all partitions, which are consumed concurrently
	count  atomic.Int64
	limit  int64
	cancel context.CancelFunc
}

func (h *handler) Setup(_ sarama.ConsumerGroupSession) error {
	return nil
}

func (h *handler) Cleanup(_ sarama.ConsumerGroupSession) error {
	return nil
}

func (h *handler) ConsumeClaim(s sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	for msg := range claim.Messages() {
		count := h.count.Add(1)
		fmt.Println(fmt.Sprintf("Consumed message number %d", count))
		s.MarkMessage(msg, "")
		if count >= h.limit {
			h.cancel()
			return nil
		}
	}
	return nil
}

// headerSuffix is the suffix of the topics of which the records have the id of their schema in a header.
const headerSuffix = ".header"

// fetchSchemaGUID returns the 16 bytes of the GUID of the latest schema of the subject, the schema
// registry (8.1 and up) has it in the response of the latest version.
func fetchSchemaGUID(subject string) []byte {
	resp, err := http.Get("http://localhost:8081/subjects/" + url.PathEscape(subject) + "/versions/latest")
	if err != nil {
		panic(fmt.Sprintf("Failed to fetch the latest version of subject %s: %v", subject, err))
	}
	defer func() { _ = resp.Body.Close() }()
	var version struct {
		Guid string `json:"guid"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&version); err != nil {
		panic(fmt.Sprintf("Failed to read the latest version of subject %s: %v", subject, err))
	}
	guid, err := uuid.Parse(version.Guid)
	if err != nil {
		panic(fmt.Sprintf("Subject %s has no schema GUID (needs schema registry 8.1 or up): %v", subject, err))
	}
	return guid[:]
}

// encode serializes the event with the schema, the id of the schema is in front of the value or, when guid
// is not nil, in the __value_schema_id header.
func encode(topic string, id string, event interface{}, schemaInfo sradmin.Schema, guid []byte) *kadmin.ProducerRecord {
	//personJson, _ := json.Marshal(event)
	codec, _ := goavro.NewCodec(schemaInfo.Value)
	valueBytes, err := codec.BinaryFromNative(nil, event)
	if err != nil {
		panic(fmt.Sprintf("Failed to convert JSON to native Avro: %v", err))
	}
	//valueBytes, _ := codec.BinaryFromNative(nil, native)
	schemaId, err := strconv.Atoi(schemaInfo.Id)
	if err != nil {
		panic(fmt.Sprintf("Failed to convert schema ID to bytes: %v", err))
	}
	schemaIDBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(schemaIDBytes, uint32(schemaId))

	headers := map[string]string{
		"content-type": "application/vnd.apache.avro+json",
		"eventId":      id,
		"eventType":    "ProductCreated",
		"eventSource":  "ktea",
		"eventVersion": "1.0",
		"eventTime":    time.Now().String(),
	}

	var record []byte
	if guid != nil {
		// the magic byte 1 and the GUID, the value is only the serialized event
		headers["__value_schema_id"] = string(append([]byte{1}, guid...))
		record = valueBytes
	} else {
		record = append(record, byte(0))
		record = append(record, schemaIDBytes...)
		record = append(record, valueBytes...)
	}

	return &kadmin.ProducerRecord{
		Key:       id,
		Value:     record,
		Topic:     topic,
		Partition: nil,
		Headers:   headers,
	}
}

func getLatestSchema(sa sradmin.Client, subject string) sradmin.Schema {
	msg := sa.GetLatestSchemaBySubject(subject).(sradmin.FetchingLatestSchemaBySubjectMsg)

	var schemaInfo sradmin.Schema
	switch msg := msg.AwaitCompletion().(type) {
	case sradmin.LatestSchemaBySubjectReceived:
		fmt.Println("Latest schema fetched successfully for subject:", subject)
		schemaInfo = msg.Schema
	case sradmin.FailedToFetchLatestSchemaBySubject:
		panic(fmt.Sprintf("Failed to get latest schema by subject: %v", msg.Err))
	}
	return schemaInfo
}

func registerSchema(srAdmin sradmin.Client, subject string, schema string, schemaType string) {
	msg := srAdmin.CreateSchema(sradmin.SubjectCreationDetails{
		Subject: subject,
		Schema:  schema,
		Type:    schemaType,
	}).(sradmin.SchemaCreationStartedMsg)

	switch msg := msg.AwaitCompletion().(type) {
	case sradmin.SchemaCreatedMsg:
		fmt.Println("Schema created successfully for subject:", subject)
	case sradmin.SchemaCreationErrMsg:
		panic(fmt.Sprintf("Failed to create schema for subject %s: %v", subject, msg.Err))
	}
}

func getAdmins() (kadmin.Kadmin, sradmin.Client) {
	ka, err := kadmin.NewSaramaKadmin(&config.Cluster{
		Name:             "generate",
		Color:            styles.ColorGreen,
		Active:           true,
		BootstrapServers: []string{"localhost:9092"},
		SASLConfig: config.SASLConfig{
			AuthMethod: config.AuthMethodNone,
		},
		SchemaRegistry: nil,
		TLSConfig: config.TLSConfig{
			Enable: false,
		},
		KafkaConnectClusters: nil,
	})
	if err != nil {
		panic(fmt.Sprintf("Failed to create Kafka admin client: %v", err))
	}

	sa := sradmin.New(&config.SchemaRegistryConfig{
		Url:      "http://localhost:8081",
		Username: "",
		Password: "",
	})

	return ka, sa
}

func ensureTopic(ka kadmin.Kadmin, topic topic) {
	if !topicExists(ka, topic.name) {
		createTopic(ka, topic)
	}
}

func createTopic(ka kadmin.Kadmin, topic topic) {
	partitions := 1
	if (rand.Intn(1) % 2) == 0 {
		partitions = rand.Intn(10) + 1
	}
	var properties = map[string]string{}
	if topic.compacted {
		properties["cleanup.policy"] = "compact"
	}
	tm := ka.CreateTopic(kadmin.TopicCreationDetails{
		Name:              topic.name,
		NumPartitions:     partitions,
		ReplicationFactor: 1,
		Properties:        properties,
	}).(kadmin.TopicCreationStartedMsg)

	switch msg := tm.AwaitCompletion().(type) {
	case kadmin.TopicCreatedMsg:
		fmt.Printf("Topic %s created successfully", topic.name)
	case kadmin.TopicCreationErrMsg:
		panic(fmt.Sprintf("Failed to create topic: %v", msg.Err))
	}
}

func topicExists(ka kadmin.Kadmin, expectedTopic string) bool {
	msg := ka.ListTopics().(kadmin.TopicListingStartedMsg)
	switch msg := msg.AwaitTopicListCompletion().(type) {
	case kadmin.TopicsListedMsg:
		topics := msg.Topics
		for _, topic := range topics {
			if topic.Name == expectedTopic {
				fmt.Println("Topic " + expectedTopic + " already exists")
				return true
			}
		}
	case kadmin.TopicListedErrorMsg:
		panic(fmt.Sprintf("Failed to list topics: %v", msg.Err))
	}
	return false
}
