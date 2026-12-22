package kadmin

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPickSubject(t *testing.T) {
	assert.Equal(t, "orders-value", pickSubject([]string{"a", "orders-key", "orders-value"}, "orders"))
	assert.Equal(t, "orders-key", pickSubject([]string{"a", "orders-key"}, "orders"))
	assert.Equal(t, "a", pickSubject([]string{"a", "b"}, "orders"))
}
