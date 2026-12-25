package sradmin

import (
	"fmt"
	"github.com/jonas-grgt/ktea/config"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func registry() (string, *DefaultSrClient) {
	url := fmt.Sprintf("http://localhost:%s", schemaRegistryPort.Port())
	return url, New(&config.SchemaRegistryConfig{Url: url})
}

// removeAfter deletes the subject and its config when the test is done: other tests list all subjects.
func removeAfter(t *testing.T, url string, subject string) {
	t.Helper()
	t.Cleanup(func() {
		for _, path := range []string{"/subjects/" + subject, "/subjects/" + subject + "?permanent=true", "/config/" + subject, "/mode/" + subject} {
			req, _ := http.NewRequest(http.MethodDelete, url+path, nil)
			if resp, err := http.DefaultClient.Do(req); err == nil {
				_ = resp.Body.Close()
			}
		}
	})
}

func register(t *testing.T, sra *DefaultSrClient, subject, schema string) {
	t.Helper()
	removeAfter(t, sra.url, subject)
	started := sra.CreateSchema(SubjectCreationDetails{Subject: subject, Schema: schema}).(SchemaCreationStartedMsg)
	require.IsType(t, SchemaCreatedMsg{}, started.AwaitCompletion())
}

func putRegistry(t *testing.T, url, path, body string) {
	t.Helper()
	var status int
	// a registry that has just been written to can answer 5xx for a moment
	for range 5 {
		req, err := http.NewRequest(http.MethodPut, url+path, strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", registryContentType)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		if status = resp.StatusCode; status < 500 {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	require.Less(t, status, 300, "PUT %s", path)
}

func TestSchemaEvolution(t *testing.T) {
	url, sra := registry()

	t.Run("a compatible evolution is checked, previewed and registered", func(t *testing.T) {
		register(t, sra, "evolution.compatible", avroV1)
		req := EvolutionRequest{Subject: "evolution.compatible", Schema: avroV2}

		checked, err := check(t, sra, req)

		require.NoError(t, err)
		assert.False(t, checked.NewSubject)
		assert.True(t, checked.CompatibilityKnown)
		assert.True(t, checked.Compatible)
		assert.Equal(t, 1, checked.Base.Version)
		assert.Equal(t, "AVRO", checked.Type)
		assert.NotEmpty(t, checked.Level)
		assert.Equal(t, "READWRITE", checked.Mode)

		req.Previewed, req.BaseVersion, req.BaseID = true, checked.Base.Version, checked.Base.Id
		got := evolve(t, sra, req)

		evolved, ok := got.(SchemaEvolvedMsg)
		require.True(t, ok, "got %#v", got)
		assert.Equal(t, 2, evolved.Version)
		assert.False(t, evolved.Recovered)
		again, err := check(t, sra, EvolutionRequest{Subject: "evolution.compatible", Schema: avroV2})
		require.NoError(t, err)
		assert.Equal(t, 2, again.Base.Version)
		assert.Equal(t, avroV2, again.Base.Value, "the schema is stored as typed")
	})

	t.Run("an incompatible evolution has reasons", func(t *testing.T) {
		register(t, sra, "evolution.incompatible", avroV1)
		breaking := `{"type":"record","name":"R","fields":[{"name":"id","type":"string"},{"name":"n","type":"int"}]}`

		checked, err := check(t, sra, EvolutionRequest{Subject: "evolution.incompatible", Schema: breaking})

		require.NoError(t, err)
		assert.True(t, checked.CompatibilityKnown)
		assert.False(t, checked.Compatible)
		assert.NotEmpty(t, checked.Messages)

		t.Run("and is refused by the registry", func(t *testing.T) {
			got := evolve(t, sra, EvolutionRequest{Subject: "evolution.incompatible", Schema: breaking})

			errMsg, ok := got.(SchemaEvolutionErrMsg)
			require.True(t, ok, "got %#v", got)
			assert.Equal(t, ErrIncompatible, KindOf(errMsg.Err))
		})
	})

	t.Run("any valid schema is accepted at level NONE", func(t *testing.T) {
		register(t, sra, "evolution.none", avroV1)
		putRegistry(t, url, "/config/evolution.none", `{"compatibility":"NONE"}`)
		breaking := `{"type":"record","name":"R","fields":[{"name":"n","type":"int"}]}`

		checked, err := check(t, sra, EvolutionRequest{Subject: "evolution.none", Schema: breaking})

		require.NoError(t, err)
		assert.Equal(t, CompatibilityNone, checked.Level)
		assert.Equal(t, LevelFromSubject, checked.LevelSource)
		assert.True(t, checked.Compatible)
	})

	t.Run("a new subject has nothing to be compatible with", func(t *testing.T) {
		removeAfter(t, url, "evolution.new")
		checked, err := check(t, sra, EvolutionRequest{Subject: "evolution.new", Schema: avroV1})

		require.NoError(t, err)
		assert.True(t, checked.NewSubject)
		assert.False(t, checked.CompatibilityKnown)
		assert.Nil(t, checked.Base)
		assert.Equal(t, LevelFromGlobal, checked.LevelSource)

		got := evolve(t, sra, EvolutionRequest{Subject: "evolution.new", Schema: avroV1, Previewed: true})

		evolved, ok := got.(SchemaEvolvedMsg)
		require.True(t, ok, "got %#v", got)
		assert.Equal(t, 1, evolved.Version)
	})

	// this registry answers a soft deleted subject like an unknown one, others say it has no versions
	t.Run("a soft deleted subject is a new subject", func(t *testing.T) {
		register(t, sra, "evolution.softdeleted", avroV1)
		deleted := sra.SoftDeleteSubject("evolution.softdeleted").(SubjectDeletionStartedMsg)
		require.IsType(t, SubjectDeletedMsg{}, deleted.AwaitCompletion())

		checked, err := check(t, sra, EvolutionRequest{Subject: "evolution.softdeleted", Schema: avroV2})

		require.NoError(t, err)
		assert.True(t, checked.NewSubject)
		assert.Nil(t, checked.Base)
	})

	t.Run("an invalid avro schema is refused by the registry", func(t *testing.T) {
		register(t, sra, "evolution.invalid", avroV1)

		_, err := check(t, sra, EvolutionRequest{Subject: "evolution.invalid", Schema: `{"type":"nope"}`})

		assert.Equal(t, ErrInvalidSchema, KindOf(err))
		assert.NotEmpty(t, err.Error())
	})

	t.Run("a schema that is not json is refused without asking", func(t *testing.T) {
		register(t, sra, "evolution.notjson", avroV1)

		_, err := check(t, sra, EvolutionRequest{Subject: "evolution.notjson", Schema: `{"type": `})

		assert.Equal(t, ErrInvalidSchema, KindOf(err))
		assert.Contains(t, err.Error(), "not valid JSON")
	})

	t.Run("a read only subject cannot be evolved", func(t *testing.T) {
		register(t, sra, "evolution.readonly", avroV1)
		putRegistry(t, url, "/mode/evolution.readonly?force=true", `{"mode":"READONLY"}`)
		t.Cleanup(func() { putRegistry(t, url, "/mode/evolution.readonly?force=true", `{"mode":"READWRITE"}`) })

		checked, err := check(t, sra, EvolutionRequest{Subject: "evolution.readonly", Schema: avroV2})

		require.NoError(t, err)
		assert.Equal(t, ModeReadOnly, checked.Mode)

		got := evolve(t, sra, EvolutionRequest{Subject: "evolution.readonly", Schema: avroV2})

		errMsg, ok := got.(SchemaEvolutionErrMsg)
		require.True(t, ok, "got %#v", got)
		assert.Equal(t, ErrReadOnly, KindOf(errMsg.Err))
	})

	t.Run("a version registered after the preview is not overwritten", func(t *testing.T) {
		other := New(&config.SchemaRegistryConfig{Url: url})
		register(t, sra, "evolution.race", avroV1)
		previewed, err := check(t, sra, EvolutionRequest{Subject: "evolution.race", Schema: avroV2})
		require.NoError(t, err)
		// someone else registers a version between the preview and the submit
		register(t, other, "evolution.race", `{"type":"record","name":"R","fields":[{"name":"id","type":"string"},{"name":"m","type":"int","default":1}]}`)

		got := evolve(t, sra, EvolutionRequest{
			Subject: "evolution.race", Schema: avroV2,
			Previewed: true, BaseVersion: previewed.Base.Version, BaseID: previewed.Base.Id,
		})

		moved, ok := got.(SchemaEvolutionBaseMovedMsg)
		require.True(t, ok, "got %#v", got)
		assert.True(t, moved.Check.BaseMoved)
		assert.Equal(t, 2, moved.Check.Base.Version)
		latest, err := check(t, sra, EvolutionRequest{Subject: "evolution.race", Schema: avroV2})
		require.NoError(t, err)
		assert.Equal(t, 2, latest.Base.Version, "nothing was registered")
	})

	t.Run("the same schema twice", func(t *testing.T) {
		register(t, sra, "evolution.identical", avroV1)

		checked, err := check(t, sra, EvolutionRequest{Subject: "evolution.identical", Schema: avroV1})

		require.NoError(t, err)
		assert.True(t, checked.Compatible)
		assert.Equal(t, avroV1, checked.Base.Value)
	})

	t.Run("a protobuf schema keeps its type", func(t *testing.T) {
		protoV1 := `syntax = "proto3"; message M { string id = 1; }`
		protoV2 := `syntax = "proto3"; message M { string id = 1; int32 n = 2; }`
		removeAfter(t, url, "evolution.proto")
		started := sra.CreateSchema(SubjectCreationDetails{Subject: "evolution.proto", Schema: protoV1, Type: SchemaTypeProtobuf}).(SchemaCreationStartedMsg)
		require.IsType(t, SchemaCreatedMsg{}, started.AwaitCompletion())

		checked, err := check(t, sra, EvolutionRequest{Subject: "evolution.proto", Schema: protoV2})

		require.NoError(t, err)
		assert.Equal(t, SchemaTypeProtobuf, checked.Type)
		assert.True(t, checked.Compatible)

		got := evolve(t, sra, EvolutionRequest{
			Subject: "evolution.proto", Schema: protoV2,
			Previewed: true, BaseVersion: checked.Base.Version, BaseID: checked.Base.Id,
		})

		evolved, ok := got.(SchemaEvolvedMsg)
		require.True(t, ok, "got %#v", got)
		assert.Equal(t, 2, evolved.Version)
	})

	t.Run("a json schema", func(t *testing.T) {
		jsonV1 := `{"type":"object","properties":{"id":{"type":"string"}}}`
		jsonV2 := `{"type":"object","properties":{"id":{"type":"string"},"n":{"type":"integer"}}}`
		removeAfter(t, url, "evolution.json")
		putRegistry(t, url, "/config/evolution.json", `{"compatibility":"NONE"}`)
		req, err := http.NewRequest(http.MethodPost, url+"/subjects/evolution.json/versions",
			strings.NewReader(`{"schemaType":"JSON","schema":`+jsonString(jsonV1)+`}`))
		require.NoError(t, err)
		req.Header.Set("Content-Type", registryContentType)
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		require.Equal(t, 200, resp.StatusCode)

		checked, err := check(t, sra, EvolutionRequest{Subject: "evolution.json", Schema: jsonV2})

		require.NoError(t, err)
		assert.Equal(t, "JSON", checked.Type)
		assert.True(t, checked.CompatibilityKnown)
	})
}
