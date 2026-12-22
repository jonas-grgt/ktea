package kadmin

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConsumerRecordSize(t *testing.T) {
	record := ConsumerRecord{
		Key:      "key",
		RawValue: []byte("value"),
		Headers:  []Header{{Key: "h1", Value: NewHeaderValue("abcd")}},
	}

	assert.Equal(t, 3+5+2+4, record.Size())
	assert.Zero(t, (&ConsumerRecord{}).Size())
}
