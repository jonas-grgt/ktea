package kadmin

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGlobFilter(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		value   string
		want    bool
	}{
		{"surrounding stars match a substring", "*my-key-1*", "prefix-my-key-1-suffix", true},
		{"surrounding stars match the exact value", "*my-key-1*", "my-key-1", true},
		{"surrounding stars reject a missing substring", "*my-key-1*", "my-key-2", false},
		{"trailing star matches a prefix", "order-*", "order-42", true},
		{"trailing star rejects another prefix", "order-*", "invoice-42", false},
		{"leading star matches a suffix", "*-eu", "order-42-eu", true},
		{"inner star matches anything in between", "order-*-eu", "order-42-eu", true},
		{"inner star needs both ends", "order-*-eu", "order-42-us", false},
		{"star matches nothing", "order-*-eu", "order--eu", true},
		{"star backtracks", "*ab*ab", "xabyabzab", true},
		{"star matches a slash", "a*c", "a/b/c", true},
		{"question mark matches one character", "order-?", "order-7", true},
		{"question mark does not match nothing", "order-?", "order-", false},
		{"question mark does not match two characters", "order-?", "order-42", false},
		{"without wildcards the whole value must match", "order", "order-42", false},
		{"without wildcards an equal value matches", "order", "order", true},
		{"ignores case", "*MY-key*", "my-KEY-1", true},
		{"regexp characters are literal", "a.b+[c]", "a.b+[c]", true},
		{"regexp characters do not act as regexp", "a.b", "axb", false},
		{"multi-byte characters count as one", "caf?", "café", true},
		{"lone star matches an empty value", "*", "", true},
		{"pattern does not match an empty value", "a*", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &Filter{KeyFilter: GlobFilterType, KeySearchTerm: tt.pattern}

			assert.Equal(t, tt.want, f.Matches(tt.value, ""))
		})
	}

	t.Run("filters values", func(t *testing.T) {
		f := &Filter{ValueFilter: GlobFilterType, ValueSearchTerm: `*"status":"paid"*`}

		assert.True(t, f.Matches("k", `{"id":1,"status":"paid"}`))
		assert.False(t, f.Matches("k", `{"id":1,"status":"open"}`))
	})
}
