package sradmin

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/riferrei/srclient"
)

type SchemaFetcher interface {
	GetSchemaById(id int) tea.Msg
	// GetSchemaByGuid fetches a schema by its GUID, which is what the schema id header holds
	// instead of an id. It returns the same messages as GetSchemaById.
	GetSchemaByGuid(guid string) tea.Msg
}

type GettingSchemaByIdMsg struct {
	SchemaChan chan Schema
	ErrChan    chan error
}

type SchemaByIdReceived struct {
	Schema Schema
}

type FailedToFetchLatestSchemaBySubject struct {
	Err error
}

func (msg *GettingSchemaByIdMsg) AwaitCompletion() tea.Msg {
	select {
	case schema := <-msg.SchemaChan:
		return SchemaByIdReceived{
			Schema: schema,
		}
	case err := <-msg.ErrChan:
		return FailedToFetchLatestSchemaBySubject{Err: err}
	}
}

func (s *DefaultSrClient) GetSchemaById(id int) tea.Msg {
	if schema, ok := s.schemaCache[id]; ok {
		return SchemaByIdReceived{Schema: schema}
	}
	schemaChan := make(chan Schema)
	errChan := make(chan error)

	go s.doGetSchemaById(id, schemaChan, errChan)
	return GettingSchemaByIdMsg{
		SchemaChan: schemaChan,
		ErrChan:    errChan,
	}
}

func (s *DefaultSrClient) doGetSchemaById(id int, schemaChan chan Schema, errChan chan error) {
	schema, err := s.client.GetSchema(id)
	if err != nil {
		errChan <- err
		return
	}
	result := Schema{
		Id:      strconv.Itoa(schema.ID()),
		Value:   schema.Schema(),
		Version: schema.Version(),
		Type:    SchemaTypeAvro,
		Err:     nil,
	}
	if t := schema.SchemaType(); t != nil {
		result.Type = t.String()
	}
	if result.Type == SchemaTypeProtobuf {
		result.Imports = map[string]string{}
		if err := s.fetchImports(schema.References(), result.Imports); err != nil {
			errChan <- err
			return
		}
	}
	schemaChan <- result
}

// fetchImports adds the referenced schemas, and the ones they reference, to imports.
func (s *DefaultSrClient) fetchImports(references []srclient.Reference, imports map[string]string) error {
	for _, ref := range references {
		if _, ok := imports[ref.Name]; ok {
			continue
		}
		referenced, err := s.client.GetSchemaByVersion(ref.Subject, ref.Version)
		if err != nil {
			return fmt.Errorf("unable to fetch %s (%s version %d): %w", ref.Name, ref.Subject, ref.Version, err)
		}
		imports[ref.Name] = referenced.Schema()
		if err := s.fetchImports(referenced.References(), imports); err != nil {
			return err
		}
	}
	return nil
}

func (s *DefaultSrClient) GetSchemaByGuid(guid string) tea.Msg {
	schemaChan := make(chan Schema)
	errChan := make(chan error)

	go func() {
		schema, err := s.doGetSchemaByGuid(guid)
		if err != nil {
			errChan <- err
			return
		}
		schemaChan <- schema
	}()
	return GettingSchemaByIdMsg{
		SchemaChan: schemaChan,
		ErrChan:    errChan,
	}
}

// guidSchema is the response of GET /schemas/guids/{guid}.
type guidSchema struct {
	Guid       string               `json:"guid"`
	SchemaType string               `json:"schemaType"`
	Schema     string               `json:"schema"`
	References []srclient.Reference `json:"references"`
}

func (s *DefaultSrClient) doGetSchemaByGuid(guid string) (Schema, error) {
	maybeIntroduceLatency()
	resp, err := s.httpClient.Get(s.url + "/schemas/guids/" + url.PathEscape(guid))
	if err != nil {
		return Schema{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Schema{}, fmt.Errorf("unable to fetch schema with guid %s: %s", guid, resp.Status)
	}

	var body guidSchema
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return Schema{}, fmt.Errorf("unable to read schema with guid %s: %w", guid, err)
	}
	schema := Schema{Id: guid, Value: body.Schema, Type: body.SchemaType}
	// the registry leaves out the type of Avro schemas
	if schema.Type == "" {
		schema.Type = SchemaTypeAvro
	}
	if schema.Type == SchemaTypeProtobuf {
		schema.Imports = map[string]string{}
		if err := s.fetchImports(body.References, schema.Imports); err != nil {
			return Schema{}, err
		}
	}
	return schema, nil
}

// SubjectsOfSchema asks the registry once per ID. A failure is remembered as no subjects, so a
// registry that cannot answer is not asked again for every record.
func (s *DefaultSrClient) SubjectsOfSchema(id int) ([]string, error) {
	s.subjectsMu.Lock()
	defer s.subjectsMu.Unlock()
	if subjects, ok := s.subjectsByID[id]; ok {
		return subjects, nil
	}
	pairs, err := s.client.GetSubjectVersionsById(id)
	var subjects []string
	for _, pair := range pairs {
		subjects = append(subjects, pair.Subject)
	}
	if s.subjectsByID == nil {
		s.subjectsByID = map[int][]string{}
	}
	s.subjectsByID[id] = subjects
	return subjects, err
}
