package connect

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jonas-grgt/ktea/kcadmin"
)

func TestHide(t *testing.T) {
	var types Types
	types.Add(map[string]string{"login": kcadmin.TypePassword, "db.password": "STRING", "name": "STRING"})

	for line, shown := range map[string]string{
		`"login": "s3cret"`:           `"login": "••••••"`,
		`"login": "a \"quoted\" one"`: `"login": "••••••"`,
		`"login": "${file:/s:p}"`:     `"login": "••••••"`,
		`"no.type": "x"`:              `"no.type": "••••••"`,
		// nothing to hide
		`"db.password": "x"`:        `"db.password": "x"`,
		`"login": ""`:               `"login": ""`,
		`"login": null`:             `"login": null`,
		`"name": "my-sink"`:         `"name": "my-sink"`,
		`"connector.class": "Sink"`: `"connector.class": "Sink"`,
	} {
		assert.Equal(t, "{\n  "+shown+",\n  \"z\": \"\"\n}", types.Hide("{\n  "+line+",\n  \"z\": \"\"\n}"))
	}
}

func TestAPasswordStaysOne(t *testing.T) {
	var types Types
	types.Add(map[string]string{"a": kcadmin.TypePassword, "b": "STRING"})
	types.Add(map[string]string{"a": "STRING", "b": kcadmin.TypePassword})

	assert.Equal(t, Types{"a": kcadmin.TypePassword, "b": kcadmin.TypePassword}, types)
}

func TestChangedSecretsAreMarked(t *testing.T) {
	base := "{\n  \"a\": \"one\",\n  \"b\": \"two\"\n}"

	shown := Types{"a": kcadmin.TypePassword}.HideSince(base, strings.Replace(base, "two", "three", 1))

	assert.Equal(t, "{\n  \"a\": \"••••••\",\n  \"b\": \"•••••• (changed)\"\n}", shown)
}
