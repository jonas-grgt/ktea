package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/linkedin/goavro/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFeedbackEventsEncodeAndSpanManyPages(t *testing.T) {
	codec, err := goavro.NewCodec(feedbackSchemaV2)
	require.NoError(t, err)

	longest := 0
	for range 200 {
		_, event := newFeedbackEvent("id-1")
		binary, err := codec.BinaryFromNative(nil, event)
		require.NoError(t, err)

		native, _, err := codec.NativeFromBinary(binary)
		require.NoError(t, err)
		textual, err := json.MarshalIndent(native, "", "\t")
		require.NoError(t, err)
		longest = max(longest, strings.Count(string(textual), "\n"))
	}

	assert.Greater(t, longest, 500, "a payload is long enough to scroll through several pages")
}
