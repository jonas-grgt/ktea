package sradmin

import (
	"context"
	"errors"
	"fmt"
	"github.com/jonas-grgt/ktea/config"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const registryJson = "application/vnd.schemaregistry.v1+json"

func createFailingWith(t *testing.T, status int, contentType, body string) error {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	defer server.Close()

	sra := New(&config.SchemaRegistryConfig{Url: server.URL})
	started := sra.CreateSchema(SubjectCreationDetails{Subject: "s", Schema: `{"type":"string"}`}).(SchemaCreationStartedMsg)
	msg, ok := started.AwaitCompletion().(SchemaCreationErrMsg)
	require.True(t, ok, "expected the creation to fail")
	return msg.Err
}

func TestCreateSchemaErrors(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		contentType string
		body        string
		kind        ErrKind
		contains    string
	}{
		{"unauthorized", 401, registryJson, `{"error_code":401,"message":"Unauthorized"}`, ErrAuth, "authentication failed"},
		{"forbidden", 403, registryJson, `{"error_code":40301,"message":"User cannot access subject"}`, ErrForbidden, "not authorised"},
		{"read only", 422, registryJson, `{"error_code":42205,"message":"Subject s in read-only mode"}`, ErrReadOnly, "read-only mode"},
		{"invalid schema", 422, registryJson, `{"error_code":42201,"message":"Invalid schema: unexpected token"}`, ErrInvalidSchema, "unexpected token"},
		{"incompatible", 409, registryJson, `{"error_code":409,"message":"Schema being registered is incompatible"}`, ErrIncompatible, "incompatible"},
		{"subject not found", 404, registryJson, `{"error_code":40401,"message":"Subject 's' not found."}`, ErrSubjectNotFound, "not found"},
		{"proxy page", 502, "text/html", `<html><body>Bad Gateway</body></html>`, ErrOther, "returned 502 (bad gateway)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := createFailingWith(t, tt.status, tt.contentType, tt.body)

			assert.Equal(t, tt.kind, KindOf(err))
			assert.Contains(t, err.Error(), tt.contains)
			assert.NotContains(t, err.Error(), "<html>")
		})
	}

	t.Run("unreachable", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		url := server.URL
		server.Close()

		sra := New(&config.SchemaRegistryConfig{Url: url})
		started := sra.CreateSchema(SubjectCreationDetails{Subject: "s", Schema: `{"type":"string"}`}).(SchemaCreationStartedMsg)
		msg := started.AwaitCompletion().(SchemaCreationErrMsg)

		assert.Equal(t, ErrUnreachable, KindOf(msg.Err))
		assert.Contains(t, msg.Err.Error(), url)
	})

	t.Run("a panic is an error", func(t *testing.T) {
		sra := &DefaultSrClient{}
		started := sra.CreateSchema(SubjectCreationDetails{Subject: "s", Schema: `{"type":"string"}`}).(SchemaCreationStartedMsg)

		msg, ok := started.AwaitCompletion().(SchemaCreationErrMsg)

		assert.True(t, ok)
		assert.Contains(t, msg.Err.Error(), "internal error")
	})

	t.Run("the goroutine ends when nobody awaits it", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer server.Close()
		sra := New(&config.SchemaRegistryConfig{Url: server.URL})

		started := sra.CreateSchema(SubjectCreationDetails{Subject: "s", Schema: `{"type":"string"}`}).(SchemaCreationStartedMsg)

		// the buffered channel takes the result without a receiver
		assert.Eventually(t, func() bool { return len(started.err) == 1 }, 5*time.Second, 10*time.Millisecond)
	})
}

func TestStackTraceIsNotShown(t *testing.T) {
	err := createFailingWith(t, 404, registryJson,
		`{"error_code":40401,"message":"Subject 's' not found.\nio.confluent.rest.exceptions.RestNotFoundException: Subject 's' not found.\n\tat io.confluent.Errors"}`)

	assert.Equal(t, "subject not found: Subject 's' not found.", err.Error())
}

func TestClassifyError(t *testing.T) {
	t.Run("a deadline is a timeout", func(t *testing.T) {
		err := classifyError("http://sr", fmt.Errorf("get: %w", context.DeadlineExceeded))

		assert.Equal(t, ErrTimeout, KindOf(err))
	})

	t.Run("a cancellation is not a failure", func(t *testing.T) {
		err := classifyError("http://sr", context.Canceled)

		assert.True(t, errors.Is(err, context.Canceled))
		assert.Equal(t, ErrOther, KindOf(err))
	})

	t.Run("a long message is cut", func(t *testing.T) {
		err := classifyError("http://sr", errors.New(strings.Repeat("x", 1000)))

		assert.Less(t, len(err.Error()), 400)
	})

	t.Run("a registry error is kept", func(t *testing.T) {
		re := &RegistryError{Kind: ErrAuth}

		err := classifyError("http://sr", fmt.Errorf("wrapped: %w", re))

		assert.True(t, errors.Is(err, re))
		assert.Equal(t, ErrAuth, KindOf(err))
	})
}
