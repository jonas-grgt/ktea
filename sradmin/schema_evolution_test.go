package sradmin

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jonas-grgt/ktea/config"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeResponse struct {
	status int
	body   string
	delay  time.Duration
	// contentType defaults to the registry's
	contentType string
}

type fakeRegistry struct {
	*httptest.Server
	mu        sync.Mutex
	responses map[string]fakeResponse
	requests  []string
	bodies    map[string]string
}

// newFakeRegistry answers "METHOD /path" with the given response, and 404 without an error code for the rest.
func newFakeRegistry(t *testing.T, responses map[string]fakeResponse) (*fakeRegistry, *DefaultSrClient) {
	t.Helper()
	f := &fakeRegistry{responses: map[string]fakeResponse{}, bodies: map[string]string{}}
	for k, v := range responses {
		f.responses[k] = v
	}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.requests = append(f.requests, key+"?"+r.URL.RawQuery)
		f.bodies[key] = string(body)
		resp, ok := f.responses[key]
		f.mu.Unlock()
		if !ok {
			resp = fakeResponse{status: 404, body: `{"message":"HTTP 404 Not Found"}`}
		}
		if resp.delay > 0 {
			select {
			case <-time.After(resp.delay):
			case <-r.Context().Done():
				return
			}
		}
		if resp.contentType == "" {
			resp.contentType = registryJson
		}
		w.Header().Set("Content-Type", resp.contentType)
		w.WriteHeader(resp.status)
		_, _ = fmt.Fprint(w, resp.body)
	}))
	t.Cleanup(f.Close)
	sra := New(&config.SchemaRegistryConfig{Url: f.URL})
	sra.timeoutOverride = 300 * time.Millisecond
	return f, sra
}

func (f *fakeRegistry) set(key string, resp fakeResponse) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.responses[key] = resp
}

func (f *fakeRegistry) count(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.requests {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

func latestJson(id, version int, schema string) fakeResponse {
	encoded, _ := json.Marshal(schema)
	return fakeResponse{status: 200, body: fmt.Sprintf(`{"subject":"s","id":%d,"version":%d,"schema":%s}`, id, version, encoded)}
}

const (
	avroV1 = `{"type":"record","name":"R","fields":[{"name":"id","type":"string"}]}`
	avroV2 = `{"type":"record","name":"R","fields":[{"name":"id","type":"string"},{"name":"n","type":"int","default":0}]}`
)

func check(t *testing.T, sra *DefaultSrClient, req EvolutionRequest) (EvolutionCheck, error) {
	t.Helper()
	started := sra.CheckEvolution(req).(EvolutionCheckStartedMsg)
	switch msg := started.AwaitCompletion().(type) {
	case EvolutionCheckedMsg:
		return msg.Check, nil
	case EvolutionCheckErrMsg:
		return EvolutionCheck{}, msg.Err
	}
	t.Fatal("unexpected message")
	return EvolutionCheck{}, nil
}

func evolve(t *testing.T, sra *DefaultSrClient, req EvolutionRequest) any {
	t.Helper()
	started := sra.EvolveSchema(req).(SchemaEvolutionStartedMsg)
	return started.AwaitCompletion()
}

func TestCheckEvolutionWithFakeRegistry(t *testing.T) {
	existing := map[string]fakeResponse{
		"GET /subjects/s/versions/latest": latestJson(7, 3, avroV1),
		"GET /config/s":                   {status: 200, body: `{"compatibilityLevel":"FULL"}`},
		"GET /mode/s":                     {status: 200, body: `{"mode":"READWRITE"}`},
	}
	with := func(extra map[string]fakeResponse) map[string]fakeResponse {
		m := map[string]fakeResponse{}
		for k, v := range existing {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	req := EvolutionRequest{Subject: "s", Schema: avroV2}

	t.Run("compatible", func(t *testing.T) {
		f, sra := newFakeRegistry(t, with(map[string]fakeResponse{
			"POST /compatibility/subjects/s/versions/latest": {status: 200, body: `{"is_compatible":true}`},
		}))

		got, err := check(t, sra, req)

		require.NoError(t, err)
		assert.True(t, got.CompatibilityKnown)
		assert.True(t, got.Compatible)
		assert.Equal(t, 3, got.Base.Version)
		assert.Equal(t, "7", got.Base.Id)
		assert.Equal(t, avroV1, got.Base.Value)
		assert.Equal(t, "AVRO", got.Type)
		assert.Equal(t, "FULL", got.Level)
		assert.Equal(t, LevelFromSubject, got.LevelSource)
		assert.Equal(t, "READWRITE", got.Mode)
		assert.Contains(t, f.bodies["POST /compatibility/subjects/s/versions/latest"], `"schemaType":"AVRO"`)
	})

	t.Run("incompatible with reasons", func(t *testing.T) {
		_, sra := newFakeRegistry(t, with(map[string]fakeResponse{
			"POST /compatibility/subjects/s/versions/latest": {status: 200, body: `{"is_compatible":false,"messages":["READER_FIELD_MISSING_DEFAULT_VALUE: n"]}`},
		}))

		got, err := check(t, sra, req)

		require.NoError(t, err)
		assert.True(t, got.CompatibilityKnown)
		assert.False(t, got.Compatible)
		assert.Equal(t, []string{"READER_FIELD_MISSING_DEFAULT_VALUE: n"}, got.Messages)
	})

	t.Run("a registry that ignores verbose gives no reasons", func(t *testing.T) {
		_, sra := newFakeRegistry(t, with(map[string]fakeResponse{
			"POST /compatibility/subjects/s/versions/latest": {status: 200, body: `{"is_compatible":false}`},
		}))

		got, err := check(t, sra, req)

		require.NoError(t, err)
		assert.False(t, got.Compatible)
		assert.Empty(t, got.Messages)
	})

	t.Run("it retries without verbose when that is refused", func(t *testing.T) {
		f, sra := newFakeRegistry(t, with(map[string]fakeResponse{
			"POST /compatibility/subjects/s/versions/latest": {status: 400, body: `{"error_code":400,"message":"unknown parameter"}`},
		}))

		_, err := check(t, sra, req)

		// the fake answers both requests with 400
		assert.Error(t, err)
		assert.Equal(t, 2, f.count("POST /compatibility"))
		assert.Contains(t, f.requests[len(f.requests)-1], "POST /compatibility/subjects/s/versions/latest?")
		assert.NotContains(t, f.requests[len(f.requests)-1], "verbose")
	})

	t.Run("the base references are sent along", func(t *testing.T) {
		f, sra := newFakeRegistry(t, with(map[string]fakeResponse{
			"GET /subjects/s/versions/latest":                {status: 200, body: `{"subject":"s","id":7,"version":3,"schemaType":"PROTOBUF","schema":"syntax = \"proto3\";","references":[{"name":"a.proto","subject":"a","version":2}]}`},
			"POST /compatibility/subjects/s/versions/latest": {status: 200, body: `{"is_compatible":true}`},
		}))

		got, err := check(t, sra, EvolutionRequest{Subject: "s", Schema: `syntax = "proto3"; message M {}`})

		require.NoError(t, err)
		assert.Equal(t, "PROTOBUF", got.Type)
		body := f.bodies["POST /compatibility/subjects/s/versions/latest"]
		assert.Contains(t, body, `"schemaType":"PROTOBUF"`)
		assert.Contains(t, body, `"references":[{"name":"a.proto","subject":"a","version":2}]`)
	})

	t.Run("no compatibility endpoint", func(t *testing.T) {
		_, sra := newFakeRegistry(t, with(nil))

		got, err := check(t, sra, req)

		require.NoError(t, err)
		assert.False(t, got.CompatibilityKnown)
		assert.True(t, got.CompatibilityUnsupported)
	})

	t.Run("new subject", func(t *testing.T) {
		_, sra := newFakeRegistry(t, map[string]fakeResponse{
			"GET /subjects/s/versions/latest": {status: 404, body: `{"error_code":40401,"message":"Subject 's' not found."}`},
			"GET /config":                     {status: 200, body: `{"compatibilityLevel":"BACKWARD"}`},
		})

		got, err := check(t, sra, req)

		require.NoError(t, err)
		assert.True(t, got.NewSubject)
		assert.False(t, got.SoftDeleted)
		assert.False(t, got.CompatibilityKnown)
		assert.Nil(t, got.Base)
		assert.Equal(t, "BACKWARD", got.Level)
		assert.Equal(t, LevelFromGlobal, got.LevelSource)
		assert.Equal(t, "", got.Mode)
	})

	t.Run("a subject of which all versions are soft deleted is a new subject", func(t *testing.T) {
		_, sra := newFakeRegistry(t, map[string]fakeResponse{
			"GET /subjects/s/versions/latest": {status: 404, body: `{"error_code":40402,"message":"Version not found."}`},
		})

		got, err := check(t, sra, req)

		require.NoError(t, err)
		assert.True(t, got.NewSubject)
		assert.True(t, got.SoftDeleted)
		assert.Equal(t, "", got.Level)
	})

	t.Run("a base that is not the one previewed", func(t *testing.T) {
		_, sra := newFakeRegistry(t, with(map[string]fakeResponse{
			"POST /compatibility/subjects/s/versions/latest": {status: 200, body: `{"is_compatible":true}`},
		}))

		moved, _ := check(t, sra, EvolutionRequest{Subject: "s", Schema: avroV2, Previewed: true, BaseVersion: 2, BaseID: "5"})
		same, _ := check(t, sra, EvolutionRequest{Subject: "s", Schema: avroV2, Previewed: true, BaseVersion: 3, BaseID: "7"})
		first, _ := check(t, sra, req)

		assert.True(t, moved.BaseMoved)
		assert.False(t, same.BaseMoved)
		assert.False(t, first.BaseMoved)
	})

	t.Run("invalid schema is found without asking the registry to compare", func(t *testing.T) {
		f, sra := newFakeRegistry(t, with(nil))

		_, err := check(t, sra, EvolutionRequest{Subject: "s", Schema: `{"type": `})

		assert.Equal(t, ErrInvalidSchema, KindOf(err))
		assert.Contains(t, err.Error(), "not valid JSON at offset")
		assert.Equal(t, 0, f.count("POST"))
	})

	t.Run("invalid schema according to the registry", func(t *testing.T) {
		_, sra := newFakeRegistry(t, with(map[string]fakeResponse{
			"POST /compatibility/subjects/s/versions/latest": {status: 422, body: `{"error_code":42201,"message":"Invalid schema: type nope"}`},
		}))

		_, err := check(t, sra, EvolutionRequest{Subject: "s", Schema: `{"type":"nope"}`})

		assert.Equal(t, ErrInvalidSchema, KindOf(err))
		assert.Contains(t, err.Error(), "type nope")
	})

	t.Run("a schema that is empty, not utf-8 or too large", func(t *testing.T) {
		_, sra := newFakeRegistry(t, with(nil))

		for _, schema := range []string{"   \n", "{\"a\":\"\xff\"}", strings.Repeat("a", MaxSchemaSize+1)} {
			_, err := check(t, sra, EvolutionRequest{Subject: "s", Schema: schema})

			assert.Equal(t, ErrInvalidSchema, KindOf(err))
		}
	})

	t.Run("a level that cannot be found out does not fail the check", func(t *testing.T) {
		_, sra := newFakeRegistry(t, map[string]fakeResponse{
			"GET /subjects/s/versions/latest":                latestJson(7, 3, avroV1),
			"POST /compatibility/subjects/s/versions/latest": {status: 200, body: `{"is_compatible":true}`},
		})

		got, err := check(t, sra, req)

		require.NoError(t, err)
		assert.Equal(t, "", got.Level)
		assert.True(t, got.Compatible)
	})

	t.Run("a bom is not part of the syntax", func(t *testing.T) {
		assert.NoError(t, ValidateSchemaText("\uFEFF"+avroV1, SchemaTypeAvro))
	})

	t.Run("a mode that makes the registry read only", func(t *testing.T) {
		_, sra := newFakeRegistry(t, with(map[string]fakeResponse{
			"GET /mode/s": {status: 200, body: `{"mode":"READONLY"}`},
			"POST /compatibility/subjects/s/versions/latest": {status: 200, body: `{"is_compatible":true}`},
		}))

		got, err := check(t, sra, req)

		require.NoError(t, err)
		assert.Equal(t, ModeReadOnly, got.Mode)
	})
}

func TestCheckEvolutionFailures(t *testing.T) {
	req := EvolutionRequest{Subject: "s", Schema: avroV2}

	t.Run("unreachable", func(t *testing.T) {
		f, sra := newFakeRegistry(t, nil)
		f.Close()

		_, err := check(t, sra, req)

		assert.Equal(t, ErrUnreachable, KindOf(err))
		assert.Contains(t, err.Error(), f.URL)
	})

	t.Run("timeout", func(t *testing.T) {
		_, sra := newFakeRegistry(t, map[string]fakeResponse{
			"GET /subjects/s/versions/latest": {status: 200, body: `{}`, delay: 2 * time.Second},
		})
		sra.timeoutOverride = 50 * time.Millisecond

		_, err := check(t, sra, req)

		assert.Equal(t, ErrTimeout, KindOf(err))
	})

	t.Run("unauthorized", func(t *testing.T) {
		_, sra := newFakeRegistry(t, map[string]fakeResponse{
			"GET /subjects/s/versions/latest": {status: 401, body: `{"error_code":401,"message":"Unauthorized"}`},
		})

		_, err := check(t, sra, req)

		assert.Equal(t, ErrAuth, KindOf(err))
	})

	t.Run("forbidden", func(t *testing.T) {
		_, sra := newFakeRegistry(t, map[string]fakeResponse{
			"GET /subjects/s/versions/latest": {status: 403, body: `{"error_code":40301,"message":"User is denied operation Read on Subject: s"}`},
		})

		_, err := check(t, sra, req)

		assert.Equal(t, ErrForbidden, KindOf(err))
	})

	t.Run("a proxy answering with a page", func(t *testing.T) {
		_, sra := newFakeRegistry(t, map[string]fakeResponse{
			"GET /subjects/s/versions/latest": {status: 502, body: `<html><body>Bad Gateway</body></html>`, contentType: "text/html"},
		})

		_, err := check(t, sra, req)

		assert.Equal(t, ErrOther, KindOf(err))
		assert.Contains(t, err.Error(), "returned 502 (bad gateway)")
		assert.NotContains(t, err.Error(), "<html>")
	})

	t.Run("a login page instead of json", func(t *testing.T) {
		_, sra := newFakeRegistry(t, map[string]fakeResponse{
			"GET /subjects/s/versions/latest": {status: 200, body: `<html>login</html>`, contentType: "text/html"},
		})

		_, err := check(t, sra, req)

		assert.Equal(t, ErrOther, KindOf(err))
		assert.Contains(t, err.Error(), "unexpected response")
	})

	t.Run("cancelled", func(t *testing.T) {
		_, sra := newFakeRegistry(t, map[string]fakeResponse{
			"GET /subjects/s/versions/latest": {status: 200, body: `{}`, delay: 2 * time.Second},
		})
		sra.timeoutOverride = 5 * time.Second

		started := sra.CheckEvolution(req).(EvolutionCheckStartedMsg)
		started.Cancel()
		msg := started.AwaitCompletion().(EvolutionCheckErrMsg)

		assert.ErrorIs(t, msg.Err, context.Canceled)
	})

	t.Run("a panic is an error", func(t *testing.T) {
		sra := &DefaultSrClient{}

		started := sra.CheckEvolution(req).(EvolutionCheckStartedMsg)
		msg, ok := started.AwaitCompletion().(EvolutionCheckErrMsg)

		assert.True(t, ok)
		assert.Contains(t, msg.Err.Error(), "internal error")
	})

	t.Run("no goroutine is left behind", func(t *testing.T) {
		_, sra := newFakeRegistry(t, map[string]fakeResponse{
			"GET /subjects/s/versions/latest": {status: 500, body: `{"error_code":50001,"message":"boom"}`},
		})
		before := runtime.NumGoroutine()

		for range 20 {
			// nobody awaits the result
			sra.CheckEvolution(req)
			sra.EvolveSchema(req)
		}

		assert.Eventually(t, func() bool {
			sra.httpClient.CloseIdleConnections()
			return runtime.NumGoroutine() <= before+2
		}, 5*time.Second, 20*time.Millisecond)
	})
}

func TestEvolveSchemaWithFakeRegistry(t *testing.T) {
	base := map[string]fakeResponse{
		"GET /subjects/s/versions/latest":                latestJson(7, 3, avroV1),
		"POST /compatibility/subjects/s/versions/latest": {status: 200, body: `{"is_compatible":true}`},
	}
	req := EvolutionRequest{Subject: "s", Schema: avroV2, Previewed: true, BaseVersion: 3, BaseID: "7"}

	t.Run("it registers the schema as typed", func(t *testing.T) {
		f, sra := newFakeRegistry(t, base)
		f.set("POST /subjects/s/versions", fakeResponse{status: 200, body: `{"id":8}`})
		go func() {
			// the registry knows the new version once it is registered
			for f.count("POST /subjects/s/versions") == 0 {
				time.Sleep(time.Millisecond)
			}
			f.set("GET /subjects/s/versions/latest", latestJson(8, 4, avroV2))
		}()

		got := evolve(t, sra, req)

		assert.IsType(t, SchemaEvolvedMsg{}, got)
		evolved := got.(SchemaEvolvedMsg)
		assert.Equal(t, 8, evolved.Id)
		assert.Equal(t, "s", evolved.Subject)
		assert.False(t, evolved.Recovered)
		assert.Equal(t, 1, f.count("POST /subjects/s/versions"))
		assert.NotContains(t, f.requests[len(f.requests)-1], "normalize")
		assert.JSONEq(t, `{"schema":`+jsonString(avroV2)+`,"schemaType":"AVRO"}`, f.bodies["POST /subjects/s/versions"])
	})

	t.Run("it does not register when the latest version moved", func(t *testing.T) {
		f, sra := newFakeRegistry(t, base)
		f.set("GET /subjects/s/versions/latest", latestJson(9, 4, avroV1))

		got := evolve(t, sra, req)

		moved, ok := got.(SchemaEvolutionBaseMovedMsg)
		require.True(t, ok, "got %#v", got)
		assert.True(t, moved.Check.BaseMoved)
		assert.Equal(t, 4, moved.Check.Base.Version)
		assert.Equal(t, 0, f.count("POST /subjects"))
	})

	t.Run("it does not register when the subject was created in the meantime", func(t *testing.T) {
		f, sra := newFakeRegistry(t, base)

		got := evolve(t, sra, EvolutionRequest{Subject: "s", Schema: avroV2, Previewed: true})

		_, ok := got.(SchemaEvolutionBaseMovedMsg)
		assert.True(t, ok)
		assert.Equal(t, 0, f.count("POST /subjects"))
	})

	t.Run("it registers a new subject", func(t *testing.T) {
		f, sra := newFakeRegistry(t, map[string]fakeResponse{
			"GET /subjects/s/versions/latest": {status: 404, body: `{"error_code":40401,"message":"not found"}`},
			"POST /subjects/s/versions":       {status: 200, body: `{"id":1}`},
		})

		got := evolve(t, sra, EvolutionRequest{Subject: "s", Schema: avroV2, Previewed: true})

		assert.IsType(t, SchemaEvolvedMsg{}, got)
		assert.Equal(t, 1, f.count("POST /subjects/s/versions"))
	})

	t.Run("a refusal for the compatibility", func(t *testing.T) {
		f, sra := newFakeRegistry(t, base)
		f.set("POST /subjects/s/versions", fakeResponse{status: 409, body: `{"error_code":409,"message":"incompatible with an earlier schema"}`})

		got := evolve(t, sra, req)

		errMsg, ok := got.(SchemaEvolutionErrMsg)
		require.True(t, ok)
		assert.Equal(t, ErrIncompatible, KindOf(errMsg.Err))
		assert.False(t, errMsg.MaybeRegistered)
	})

	t.Run("not allowed to register", func(t *testing.T) {
		f, sra := newFakeRegistry(t, base)
		f.set("POST /subjects/s/versions", fakeResponse{status: 403, body: `{"error_code":40301,"message":"User is denied operation Write on Subject: s"}`})

		got := evolve(t, sra, req)

		assert.Equal(t, ErrForbidden, KindOf(got.(SchemaEvolutionErrMsg).Err))
	})

	t.Run("a read only registry", func(t *testing.T) {
		f, sra := newFakeRegistry(t, base)
		f.set("POST /subjects/s/versions", fakeResponse{status: 422, body: `{"error_code":42205,"message":"Subject s in read-only mode"}`})

		got := evolve(t, sra, req)

		assert.Equal(t, ErrReadOnly, KindOf(got.(SchemaEvolutionErrMsg).Err))
	})

	t.Run("a timeout of a registration that did get stored", func(t *testing.T) {
		f, sra := newFakeRegistry(t, base)
		f.set("POST /subjects/s/versions", fakeResponse{status: 200, body: `{"id":8}`, delay: 2 * time.Second})
		sra.timeoutOverride = 100 * time.Millisecond
		go func() {
			for f.count("POST /subjects/s/versions") == 0 {
				time.Sleep(time.Millisecond)
			}
			f.set("GET /subjects/s/versions/latest", latestJson(8, 4, avroV2))
		}()

		got := evolve(t, sra, req)

		evolved, ok := got.(SchemaEvolvedMsg)
		require.True(t, ok, "got %#v", got)
		assert.True(t, evolved.Recovered)
		assert.Equal(t, 4, evolved.Version)
	})

	t.Run("a timeout of a registration that was not stored", func(t *testing.T) {
		f, sra := newFakeRegistry(t, base)
		f.set("POST /subjects/s/versions", fakeResponse{status: 200, body: `{"id":8}`, delay: 2 * time.Second})
		sra.timeoutOverride = 100 * time.Millisecond

		got := evolve(t, sra, req)

		errMsg, ok := got.(SchemaEvolutionErrMsg)
		require.True(t, ok, "got %#v", got)
		assert.Equal(t, ErrTimeout, KindOf(errMsg.Err))
		assert.False(t, errMsg.MaybeRegistered)
	})

	t.Run("a timeout when it cannot be found out whether the registration got stored", func(t *testing.T) {
		f, sra := newFakeRegistry(t, base)
		f.set("POST /subjects/s/versions", fakeResponse{status: 200, body: `{"id":8}`, delay: 2 * time.Second})
		sra.timeoutOverride = 100 * time.Millisecond
		go func() {
			for f.count("POST /subjects/s/versions") == 0 {
				time.Sleep(time.Millisecond)
			}
			f.set("GET /subjects/s/versions/latest", fakeResponse{status: 200, body: `{}`, delay: 2 * time.Second})
		}()

		got := evolve(t, sra, req)

		errMsg, ok := got.(SchemaEvolutionErrMsg)
		require.True(t, ok, "got %#v", got)
		assert.Equal(t, ErrTimeout, KindOf(errMsg.Err))
		assert.True(t, errMsg.MaybeRegistered)
	})

	t.Run("a panic is an error", func(t *testing.T) {
		sra := &DefaultSrClient{}

		got := evolve(t, sra, req)

		assert.Contains(t, got.(SchemaEvolutionErrMsg).Err.Error(), "internal error")
	})
}

func jsonString(s string) string {
	encoded, _ := json.Marshal(s)
	return string(encoded)
}
