package ui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFormatSchema(t *testing.T) {
	const record = `{"type":"record","name":"R","fields":[{"name":"b","type":"string"},{"name":"a","type":"int"}]}`
	const formatted = "{\n  \"type\": \"record\",\n  \"name\": \"R\",\n  \"fields\": [\n    {\n      \"name\": \"b\",\n" +
		"      \"type\": \"string\"\n    },\n    {\n      \"name\": \"a\",\n      \"type\": \"int\"\n    }\n  ]\n}\n"

	t.Run("json is indented with two spaces, keys keep their order", func(t *testing.T) {
		assert.Equal(t, formatted, FormatSchema(record, "AVRO"))
		assert.Equal(t, formatted, FormatSchema(record, ""))
		assert.Equal(t, formatted, FormatSchema(record, "JSON"))
	})

	t.Run("an indented schema is the same as a compact one", func(t *testing.T) {
		tabbed := strings.ReplaceAll(formatted, "  ", "\t")

		assert.Equal(t, formatted, FormatSchema(tabbed, "AVRO"))
		assert.Equal(t, formatted, FormatSchema(strings.ReplaceAll(formatted, "\n", "\r\n"), "AVRO"))
	})

	t.Run("a bom, trailing whitespace and blank lines at the end", func(t *testing.T) {
		assert.Equal(t, formatted, FormatSchema("\xef\xbb\xbf"+record+"  \n\n\n", "AVRO"))
	})

	t.Run("protobuf is not reindented", func(t *testing.T) {
		proto := "syntax = \"proto3\";\r\nmessage M {  \r\n\tstring id = 1;\r\n}\r\n\r\n"

		assert.Equal(t, "syntax = \"proto3\";\nmessage M {\n\tstring id = 1;\n}\n", FormatSchema(proto, "PROTOBUF"))
	})

	t.Run("what is not json is only normalised as text", func(t *testing.T) {
		assert.Equal(t, "{\"type\":\n", FormatSchema("{\"type\": \r\n", "AVRO"))
	})

	t.Run("nothing stays nothing", func(t *testing.T) {
		assert.Equal(t, "", FormatSchema("", "AVRO"))
		assert.Equal(t, "", FormatSchema(" \n\t\n", "PROTOBUF"))
	})

	t.Run("the escapes of a string are kept", func(t *testing.T) {
		assert.Equal(t, "{\n  \"doc\": \"say \\\"hi\\\"\\n\"\n}\n", FormatSchema(`{"doc":"say \"hi\"\n"}`, "AVRO"))
	})

	t.Run("a non breaking space is content", func(t *testing.T) {
		assert.Contains(t, FormatSchema("message M {}", "PROTOBUF"), " ")
	})
}
