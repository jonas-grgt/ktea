package kcadmin

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const offsetsPath = "/connectors/my%20sink/offsets"

func readOffsets(t *testing.T, body string) string {
	t.Helper()
	read, err := newFakeConnect(t, map[string]answer{"GET " + offsetsPath: {200, body}}).ReadOffsets("my sink")
	require.NoError(t, err)
	return read
}

func TestReadOffsetsSortsPartitionsByNumber(t *testing.T) {
	read := readOffsets(t, `{"offsets":[
		{"partition":{"kafka_topic":"b","kafka_partition":0},"offset":{"kafka_offset":1}},
		{"partition":{"kafka_topic":"a","kafka_partition":10},"offset":{"kafka_offset":2}},
		{"partition":{"kafka_partition":9,"kafka_topic":"a"},"offset":{"kafka_offset":3}}]}`)

	var order []string
	for _, line := range strings.Split(read, "\n") {
		if strings.Contains(line, "kafka_offset") {
			order = append(order, strings.TrimSpace(line))
		}
	}
	assert.Equal(t, []string{`"kafka_offset": 3`, `"kafka_offset": 2`, `"kafka_offset": 1`}, order)
	assert.Contains(t, readOffsets(t, `{"offsets":[]}`), `"offsets": []`)
}

// The seed of a datagen connector does not fit a float64, it must not be rounded.
func TestLargeNumbersAreKept(t *testing.T) {
	base := readOffsets(t, `{"offsets":[{"partition":{"task.id":0},"offset":{"random.seed":-5869379371428383764,"current.iteration":26042}}]}`)
	require.Contains(t, base, "-5869379371428383764")

	edited, changes, count, err := ParseOffsets(base, strings.Replace(base, "26042", "5", 1))

	require.NoError(t, err)
	assert.Equal(t, 1, count)
	assert.Contains(t, edited, "-5869379371428383764")
	assert.Equal(t, `{"offsets":[{"partition":{"task.id":0},"offset":{"current.iteration":5,"random.seed":-5869379371428383764}}]}`, changes)
}

func TestParseOffsets(t *testing.T) {
	entry := func(partition, offset string) string {
		return `{"partition":{"kafka_topic":"o","kafka_partition":` + partition + `},"offset":` + offset + `}`
	}
	list := func(entries ...string) string { return `{"offsets":[` + strings.Join(entries, ",") + `]}` }
	base := list(entry("0", `{"kafka_offset":7}`), entry("1", `{"kafka_offset":8}`))

	t.Run("only what changed", func(t *testing.T) {
		_, changes, count, err := ParseOffsets(base, list(entry("1", "null"), entry("0", `{ "kafka_offset": 7 }`), entry("2", `{"kafka_offset":1}`)))
		require.NoError(t, err)
		assert.Equal(t, 2, count)
		assert.Equal(t, `{"offsets":[{"partition":{"kafka_partition":1,"kafka_topic":"o"},"offset":null},`+
			`{"partition":{"kafka_partition":2,"kafka_topic":"o"},"offset":{"kafka_offset":1}}]}`, changes)
	})

	t.Run("nothing changed", func(t *testing.T) {
		_, _, count, err := ParseOffsets(base, list(entry("1", `{"kafka_offset":8}`), entry("0", `{"kafka_offset":7}`)))
		require.NoError(t, err)
		assert.Zero(t, count)
	})

	for text, message := range map[string]string{
		"":                       "empty",
		"{\n\"offsets\": [\n}":   "line 3",
		list() + " x":            "invalid JSON",
		`[]`:                     "expected",
		`{"offset":[]}`:          "expected",
		list(entry("0", "null")): "was removed, set its offset to null",
		list(entry("0", "null"), entry("0", "{}")): "there twice",
		list(entry("0", "5")):                      "has to be an object or null",
		`{"offsets":[{"partition":{"a":1}}]}`:      "has no offset",
		`{"offsets":[{"offset":null}]}`:            "has no partition",
	} {
		_, _, _, err := ParseOffsets(base, text)
		assert.ErrorContains(t, err, message, text)
	}
}

func TestChangeOffsets(t *testing.T) {
	f := newFakeConnect(t, map[string]answer{"PATCH " + offsetsPath: {200, `{"message":"altered"}`}})
	message, err := f.ChangeOffsets("my sink", `{"offsets":[]}`)
	require.NoError(t, err)
	assert.Equal(t, "altered", message)
	assert.JSONEq(t, `{"offsets":[]}`, f.got["PATCH "+offsetsPath])

	f = newFakeConnect(t, map[string]answer{"PATCH " + offsetsPath: {405, `{"message":"HTTP 405 Method Not Allowed"}`}})
	_, err = f.ChangeOffsets("my sink", `{}`)
	assert.ErrorContains(t, err, "needs Kafka Connect 3.6")
}
