package main

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/sradmin"
)

func TestEncodeWithSchemaIDInHeader(t *testing.T) {
	schema := sradmin.Schema{
		Id:    "7",
		Value: `{"type":"record","name":"Sale","fields":[{"name":"id","type":"string"}]}`,
		Type:  sradmin.SchemaTypeAvro,
	}
	guid := []byte{0x29, 0x1b, 0x3d, 0x2b, 0x16, 0x61, 0x8a, 0x1b, 0xd2, 0x4e, 0xb3, 0x58, 0x8b, 0x13, 0x48, 0x58}
	sra := sradmin.NewMock()
	sra.GetSchemaByGuidFunc = func(g string) tea.Msg {
		assert.Equal(t, "291b3d2b-1661-8a1b-d24e-b3588b134858", g)
		return sradmin.SchemaByIdReceived{Schema: schema}
	}

	record := encode("topic", "s-1", map[string]interface{}{"id": "s-1"}, schema, guid)

	assert.Equal(t, string(append([]byte{1}, guid...)), record.Headers["__value_schema_id"])
	data, err := serdes.NewAvroDeserializer(sra).DeserializeRecord(
		[]serdes.Header{{Key: "__value_schema_id", Value: []byte(record.Headers["__value_schema_id"])}}, record.Value)
	require.NoError(t, err)
	assert.JSONEq(t, `{"id": "s-1"}`, data.Value)

	t.Run("has the id in front of the value without a guid", func(t *testing.T) {
		classic := encode("topic", "s-1", map[string]interface{}{"id": "s-1"}, schema, nil)

		assert.Equal(t, []byte{0, 0, 0, 0, 7}, classic.Value[:5])
		assert.NotContains(t, classic.Headers, "__value_schema_id")
	})
}
