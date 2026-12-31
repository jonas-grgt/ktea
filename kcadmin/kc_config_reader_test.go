package kcadmin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/config"
)

func TestReadConfig(t *testing.T) {
	read := func(t *testing.T, status int, body string) any {
		t.Helper()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "GET /connectors/my%20sink/config", r.Method+" "+r.URL.RequestURI())
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		defer srv.Close()
		started := New(srv.Client(), &config.KafkaConnectConfig{Url: srv.URL}).ReadConfig("my sink")
		require.IsType(t, ConfigReadingStartedMsg{}, started)
		msg := started.(ConfigReadingStartedMsg)
		msg.ReqID = 7
		return msg.AwaitCompletion()
	}

	t.Run("sorted and readable", func(t *testing.T) {
		assert.Equal(t, ConfigReadMsg{
			Config: "{\n  \"a.url\": \"jdbc:x?a=1&b=<2>\",\n  \"tasks.max\": \"1\"\n}",
			ReqID:  async.ReqID(7),
		}, read(t, http.StatusOK, `{"tasks.max":"1","a.url":"jdbc:x?a=1&b=<2>"}`))
	})

	t.Run("not found", func(t *testing.T) {
		msg := read(t, http.StatusNotFound, `{"error_code":404,"message":"Connector my sink not found"}`)
		require.IsType(t, ConfigReadingErrMsg{}, msg)
		assert.EqualError(t, msg.(ConfigReadingErrMsg).Err, "Connector my sink not found (404)")
		assert.Equal(t, async.ReqID(7), msg.(ConfigReadingErrMsg).ReqID)
	})
}
