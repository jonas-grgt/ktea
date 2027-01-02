package kcadmin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListPlugins(t *testing.T) {
	plugins, err := newFakeConnect(t, map[string]answer{"GET /connector-plugins": {200,
		`[{"class":"org.acme.Sink","type":"sink","version":"1.2"},{"class":"org.acme.Old"}]`}}).ListPlugins()

	require.NoError(t, err)
	assert.Equal(t, []Plugin{{"org.acme.Sink", "sink", "1.2"}, {Class: "org.acme.Old"}}, plugins)
}

func TestConfigTemplate(t *testing.T) {
	const check = "PUT /connector-plugins/org.acme.Sink/config/validate"

	t.Run("has what is required or important and has no default", func(t *testing.T) {
		template, err := newFakeConnect(t, map[string]answer{check: {200, `{"configs":[
			{"definition":{"name":"name","required":true,"default_value":null,"importance":"HIGH"}},
			{"definition":{"name":"connector.class","required":true,"default_value":null,"importance":"HIGH"}},
			{"definition":{"name":"tasks.max","required":false,"default_value":"1","importance":"HIGH"}},
			{"definition":{"name":"topics","required":false,"default_value":"","importance":"HIGH"}},
			{"definition":{"name":"url","required":true,"default_value":null,"importance":"LOW"}},
			{"definition":{"name":"mode","required":false,"default_value":"bulk","importance":"HIGH"}},
			{"definition":{"name":"ssl.key.password","required":false,"default_value":null,"importance":"HIGH"}},
			{"definition":{"name":"retries","required":false,"default_value":null,"importance":"LOW"}}]}`}}).
			ConfigTemplate("org.acme.Sink", "")

		require.NoError(t, err)
		assert.Equal(t, `{
  "name": null,
  "connector.class": "org.acme.Sink",
  "tasks.max": "1",
  "topics": null,
  "url": null
}`, template)
	})

	t.Run("has the version", func(t *testing.T) {
		f := newFakeConnect(t, map[string]answer{check: {200, `{"configs":[]}`}})
		template, err := f.ConfigTemplate("org.acme.Sink", "1.0")

		require.NoError(t, err)
		assert.Equal(t, `{
  "name": null,
  "connector.class": "org.acme.Sink",
  "connector.plugin.version": "1.0",
  "tasks.max": "1"
}`, template)
		assert.JSONEq(t, `{"connector.class":"org.acme.Sink","connector.plugin.version":"1.0"}`, f.got[check],
			"the settings are those of that version")
	})

	t.Run("is minimal when the plugin cannot check an empty config", func(t *testing.T) {
		template, err := newFakeConnect(t, map[string]answer{check: {500, `{"message":"NullPointerException"}`}}).
			ConfigTemplate("org.acme.Sink", "")

		require.NoError(t, err)
		assert.Equal(t, "{\n  \"name\": null,\n  \"connector.class\": \"org.acme.Sink\",\n  \"tasks.max\": \"1\"\n}", template)
	})
}

func TestCloneTemplate(t *testing.T) {
	template, err := newFakeConnect(t, map[string]answer{"GET /connectors/my%20sink/config": {200,
		`{"url":"a&b","name":"my sink","connector.class":"Sink"}`}}).CloneTemplate("my sink")

	require.NoError(t, err)
	assert.Equal(t, "{\n  \"name\": null,\n  \"connector.class\": \"Sink\",\n  \"url\": \"a&b\"\n}", template)
}

func TestParseNewConfig(t *testing.T) {
	name, config, err := ParseNewConfig(`{"name": "my sink", "tasks.max": 2, "file": null}`)
	require.NoError(t, err)
	assert.Equal(t, "my sink", name)
	assert.Equal(t, "{\n  \"name\": \"my sink\",\n  \"tasks.max\": \"2\"\n}", config, "what is null is left out")

	for text, message := range map[string]string{
		"":                "the config is empty",
		`{"name": null}`:  "name is required",
		`{"name": " "}`:   "name is required",
		`{"name": "a",,}`: "invalid JSON on line 1",
	} {
		_, _, err := ParseNewConfig(text)
		assert.ErrorContains(t, err, message, text)
	}
}

func TestCreateConnector(t *testing.T) {
	f := newFakeConnect(t, map[string]answer{"POST /connectors": {201, `{}`}})
	require.NoError(t, f.CreateConnector(sinkConfig))
	assert.JSONEq(t, `{"name":"my sink","config":`+sinkConfig+`}`, f.got["POST /connectors"])

	f = newFakeConnect(t, map[string]answer{"POST /connectors": {409, `{"message":"Connector my sink already exists"}`}})
	err := f.CreateConnector(sinkConfig)
	assert.ErrorContains(t, err, "already exists")
	assert.NotErrorIs(t, err, ErrMaybeApplied)

	f = newFakeConnect(t, map[string]answer{"POST /connectors": {500, ``}})
	assert.ErrorIs(t, f.CreateConnector(sinkConfig), ErrMaybeApplied)
}
