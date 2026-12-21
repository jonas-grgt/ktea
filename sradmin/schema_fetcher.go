package sradmin

import (
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/riferrei/srclient"
)

type SchemaFetcher interface {
	GetSchemaById(id int) tea.Msg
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
