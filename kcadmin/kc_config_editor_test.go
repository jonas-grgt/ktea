package kcadmin

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/config"
)

const sinkConfig = "{\n  \"connector.class\": \"Sink\",\n  \"name\": \"my sink\"\n}"

func TestParseConfig(t *testing.T) {
	parsed, err := ParseConfig("my sink", `{"tasks.max": 3, "name": "my sink", "flag": true, "none": null, "q": "a<b"}`)
	require.NoError(t, err)
	assert.Equal(t, "{\n  \"flag\": \"true\",\n  \"name\": \"my sink\",\n  \"none\": null,\n  \"q\": \"a<b\",\n  \"tasks.max\": \"3\"\n}", parsed)

	for text, message := range map[string]string{
		" \n":                               "the config is empty",
		"null":                              "has to be a JSON object",
		"[1]":                               "has to be a JSON object",
		"{\n\"name\": \"my sink\"\n\"a\":1": "invalid JSON on line 3",
		`{"name": "my sink"} x`:             "invalid JSON on line 1",
		`{"name": "my sink", "a": ["b"]}`:   "a has to be a single value",
		`{"name": "other"}`:                 "cannot be renamed",
		`{"a": "b"}`:                        "cannot be renamed",
	} {
		_, err := ParseConfig("my sink", text)
		assert.ErrorContains(t, err, message, text)
	}
}

func TestMaskedSettings(t *testing.T) {
	assert.Equal(t, []string{"a.password", "z.password"},
		MaskedSettings(`{"z.password":"[hidden]","a.password":"********","topics.regex":"*","b":"x****"}`))
}

// fakeConnect answers method and path with a status and body, and records the bodies it got.
type fakeConnect struct {
	*DefaultKcAdmin
	answers map[string]answer
	got     map[string]string
}

type answer struct {
	status int
	body   string
}

func newFakeConnect(t *testing.T, answers map[string]answer) *fakeConnect {
	f := &fakeConnect{answers: answers, got: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := r.Method + " " + r.URL.RequestURI()
		body, _ := io.ReadAll(r.Body)
		f.got[request] = string(body)
		a, ok := f.answers[request]
		if !ok {
			t.Errorf("unexpected request %s", request)
		}
		w.WriteHeader(a.status)
		_, _ = w.Write([]byte(a.body))
	}))
	t.Cleanup(srv.Close)
	f.DefaultKcAdmin = New(srv.Client(), &config.KafkaConnectConfig{Url: srv.URL})
	return f
}

func TestCheckConfig(t *testing.T) {
	const validate = "PUT /connector-plugins/Sink/config/validate"
	f := newFakeConnect(t, map[string]answer{validate: {200,
		`{"error_count":1,"configs":[
			{"definition":{"name":"name","type":"STRING"},"value":{"name":"name","errors":[]}},
			{"definition":{"name":"db.password","type":"PASSWORD"},"value":{"name":"db.password","errors":[]}},
			{"definition":{"name":"topics","type":"LIST"},"value":{"name":"topics","errors":["is missing"]}}]}`}})

	check, err := f.CheckConfig(sinkConfig)

	require.NoError(t, err)
	assert.Equal(t, []ConfigProblem{{"topics", "is missing"}}, check.Problems)
	assert.Equal(t, map[string]string{"name": "STRING", "db.password": TypePassword, "topics": "LIST"}, check.Types)
	assert.JSONEq(t, sinkConfig, f.got[validate])

	const versioned = `{"name":"my sink","connector.class":"Sink","connector.plugin.version":"1.0"}`
	check, err = f.CheckConfig(versioned)
	require.NoError(t, err)
	require.Len(t, check.Problems, 2)
	assert.Equal(t, "connector.plugin.version", check.Problems[1].Setting, "a Connect without it would ignore it")

	check, err = newFakeConnect(t, map[string]answer{validate: {200, `{"configs":[
		{"definition":{"name":"connector.plugin.version"},"value":{"name":"connector.plugin.version","errors":[]}}]}`}}).
		CheckConfig(versioned)
	require.NoError(t, err)
	assert.Empty(t, check.Problems)

	check, err = f.CheckConfig(`{"name":"my sink"}`)
	require.NoError(t, err)
	assert.Equal(t, []ConfigProblem{{"connector.class", "is required"}}, check.Problems)
}

func TestApplyConfig(t *testing.T) {
	const get, put = "GET /connectors/my%20sink/config", "PUT /connectors/my%20sink/config"
	const edited = `{"connector.class":"Sink","name":"my sink","tasks.max":"3"}`

	t.Run("replaces the config", func(t *testing.T) {
		f := newFakeConnect(t, map[string]answer{get: {200, sinkConfig}, put: {200, `{"name":"my sink"}`}})
		require.NoError(t, f.ApplyConfig("my sink", sinkConfig, edited))
		assert.JSONEq(t, edited, f.got[put])
	})

	t.Run("not when it was changed in the meantime", func(t *testing.T) {
		f := newFakeConnect(t, map[string]answer{get: {200, `{"name":"my sink"}`}})
		var changed *ConfigChangedError
		require.ErrorAs(t, f.ApplyConfig("my sink", sinkConfig, edited), &changed)
		assert.Equal(t, "{\n  \"name\": \"my sink\"\n}", changed.Current)
		assert.NotContains(t, f.got, put)
	})

	t.Run("refused", func(t *testing.T) {
		f := newFakeConnect(t, map[string]answer{get: {200, sinkConfig}, put: {409, `{"message":"rebalance"}`}})
		err := f.ApplyConfig("my sink", sinkConfig, edited)
		assert.EqualError(t, err, "rebalance (409)")
		assert.NotErrorIs(t, err, ErrMaybeApplied)
	})

	t.Run("timed out", func(t *testing.T) {
		f := newFakeConnect(t, map[string]answer{get: {200, sinkConfig}, put: {500, `{"message":"Request timed out"}`}})
		assert.ErrorIs(t, f.ApplyConfig("my sink", sinkConfig, edited), ErrMaybeApplied)
	})
}
