package sradmin

import (
	"github.com/jonas-grgt/ktea/async"
	"github.com/riferrei/srclient"
	"strconv"
	"sync"

	tea "charm.land/bubbletea/v2"
)

// Schema types, as the Schema Registry names them.
const (
	SchemaTypeAvro     = "AVRO"
	SchemaTypeProtobuf = "PROTOBUF"
)

type Schema struct {
	Id      string
	Value   string
	Version int
	// Type is the schema type, empty for the schemas of which it is not known: they are Avro
	Type string
	// Imports are the schemas this schema references, by the name it imports them with.
	// They are only fetched for protobuf schemas by id.
	Imports map[string]string
	Err     error
}

type SchemasListed struct {
	Schemas []Schema
	ReqID   async.ReqID
}

type SchemaListingStarted struct {
	schemaChan   chan Schema
	versionCount int
	// ReqID is set by the page that requested the listing, and copied into its result.
	ReqID async.ReqID
}

// NewSchemaListingStarted returns a listing that completes with schemas.
func NewSchemaListingStarted(schemas ...Schema) SchemaListingStarted {
	c := make(chan Schema, len(schemas))
	for _, s := range schemas {
		c <- s
	}
	close(c)
	return SchemaListingStarted{schemaChan: c, versionCount: len(schemas)}
}

func (s *SchemaListingStarted) AwaitCompletion() tea.Msg {
	var schemas []Schema
	count := 0

	for count < s.versionCount {
		select {
		case schema, ok := <-s.schemaChan:
			if !ok {
				// Channel is closed; exit loop
				return SchemasListed{Schemas: schemas, ReqID: s.ReqID}
			}
			schemas = append(schemas, schema)
			count++
		}
	}

	return SchemasListed{Schemas: schemas, ReqID: s.ReqID}
}

func (s *DefaultSrClient) ListVersions(subject string, versions []int) tea.Msg {
	schemaChan := make(chan Schema, len(versions))
	var wg sync.WaitGroup

	for _, version := range versions {
		v := version
		wg.Go(func() {
			schema, err := s.client.GetSchemaByVersion(subject, v)
			if err == nil {
				schemaChan <- Schema{
					Id:      strconv.Itoa(schema.ID()),
					Value:   schema.Schema(),
					Version: version,
					Type:    schemaTypeName(schema.SchemaType()),
				}
			} else {
				schemaChan <- Schema{
					Err:     err,
					Version: v,
				}
			}
		})
	}

	go func() {
		wg.Wait()
		close(schemaChan)
	}()

	return SchemaListingStarted{
		schemaChan: schemaChan, versionCount: len(versions),
	}
}

// schemaTypeName is the type of a schema as srclient parsed it, empty when the registry did not say, which means Avro.
func schemaTypeName(schemaType *srclient.SchemaType) string {
	if schemaType == nil {
		return ""
	}
	return schemaType.String()
}
