package connect

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHideSecrets(t *testing.T) {
	for line, shown := range map[string]string{
		`"connection.password": "s3cret"`:                                    `"connection.password": "••••••"`,
		`"a.basic.auth.user.info": "me:s3cret"`:                              `"a.basic.auth.user.info": "••••••"`,
		`"aws.secret.access.key": "s3cret"`:                                  `"aws.secret.access.key": "••••••"`,
		`"producer.override.sasl.jaas.config": "x password=\"s3cret\";"`:     `"producer.override.sasl.jaas.config": "••••••"`,
		`"connection.uri": "mongodb://me:s3cret@host/db"`:                    `"connection.uri": "mongodb://me:••••••@host/db"`,
		`"connection.url": "jdbc:mysql://h:3306/d?user=me&password=s3c&a=b"`: `"connection.url": "jdbc:mysql://h:3306/d?user=me&password=••••••&a=b"`,
		// nothing to hide
		`"connection.password": "${file:/secrets:password}"`: `"connection.password": "${file:/secrets:password}"`,
		`"connection.password": ""`:                          `"connection.password": ""`,
		`"key.converter": "StringConverter"`:                 `"key.converter": "StringConverter"`,
		`"url": "http://host:8081/a@b"`:                      `"url": "http://host:8081/a@b"`,
		`"partition.key": "id"`:                              `"partition.key": "id"`,
		`"some.token": null`:                                 `"some.token": null`,
	} {
		assert.Equal(t, "{\n  "+shown+",\n  \"z\": \"1\"\n}", HideSecrets("{\n  "+line+",\n  \"z\": \"1\"\n}"))
	}
}

func TestChangedSecretsAreMarked(t *testing.T) {
	base := "{\n  \"a.password\": \"one\",\n  \"b.password\": \"two\"\n}"

	shown := HideSecretsSince(base, strings.Replace(base, "two", "three", 1))

	assert.Equal(t, "{\n  \"a.password\": \"••••••\",\n  \"b.password\": \"•••••• (changed)\"\n}", shown)
}
