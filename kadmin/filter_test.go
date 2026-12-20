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

			assert.Equal(t, tt.want, f.Matches(tt.value, "", nil))
		})
	}

	t.Run("filters values", func(t *testing.T) {
		f := &Filter{ValueFilter: GlobFilterType, ValueSearchTerm: `*"status":"paid"*`}

		assert.True(t, f.Matches("k", `{"id":1,"status":"paid"}`, nil))
		assert.False(t, f.Matches("k", `{"id":1,"status":"open"}`, nil))
	})
}

func TestSpans(t *testing.T) {
	text := func(s string, spans []Span) []string {
		var out []string
		for _, sp := range spans {
			out = append(out, s[sp.Start:sp.End])
		}
		return out
	}

	t.Run("term matches every occurrence ignoring case", func(t *testing.T) {
		f := &Filter{Term: "ab"}
		assert.Equal(t, []string{"aB", "AB"}, text("xaBx-AB", f.KeySpans("xaBx-AB")))
	})
	t.Run("contains is case sensitive", func(t *testing.T) {
		f := &Filter{KeyFilter: ContainsFilterType, KeySearchTerm: "ab"}
		assert.Equal(t, []string{"ab", "ab"}, text("abxAbxab", f.KeySpans("abxAbxab")))
	})
	t.Run("starts with marks the prefix", func(t *testing.T) {
		f := &Filter{ValueFilter: StartsWithFilterType, ValueSearchTerm: "ord"}
		assert.Equal(t, []string{"ord"}, text("order-1", f.ValueSpans("order-1")))
	})
	t.Run("glob marks the text between wildcards", func(t *testing.T) {
		f := &Filter{KeyFilter: GlobFilterType, KeySearchTerm: "*ORDER-?42*"}
		assert.Equal(t, []string{"order-X42"}, text("my-order-X42-end", f.KeySpans("my-order-X42-end")))
		f = &Filter{KeyFilter: GlobFilterType, KeySearchTerm: "a*b*c"}
		assert.Equal(t, []string{"a", "b", "c"}, text("a--b--c", f.KeySpans("a--b--c")))
	})
	t.Run("glob without wildcards marks everything", func(t *testing.T) {
		f := &Filter{KeyFilter: GlobFilterType, KeySearchTerm: "k-?"}
		assert.Equal(t, []string{"k-1"}, text("k-1", f.KeySpans("k-1")))
	})
	t.Run("overlapping spans are merged", func(t *testing.T) {
		f := &Filter{Term: "ab", KeyFilter: ContainsFilterType, KeySearchTerm: "bc"}
		assert.Equal(t, []Span{{0, 3}}, f.KeySpans("abc"))
	})
	t.Run("offsets are bytes of the original text", func(t *testing.T) {
		f := &Filter{Term: "é"}
		assert.Equal(t, []Span{{1, 3}}, f.KeySpans("aÉb"))
	})
	t.Run("no filter and no match give no spans", func(t *testing.T) {
		var nilFilter *Filter
		assert.Empty(t, nilFilter.KeySpans("abc"))
		assert.Empty(t, (&Filter{KeyFilter: GlobFilterType, KeySearchTerm: "x*"}).KeySpans("abc"))
		assert.Empty(t, (&Filter{}).ValueSpans("abc"))
	})
}

func TestValueSpansIn(t *testing.T) {
	f := &Filter{Term: "fail", ValueFilter: GlobFilterType, ValueSearchTerm: "*Order-?1*"}
	text := "{\n\t\"id\": \"order-X1\",\n\t\"status\": \"FAILED\"\n}"
	var got []string
	for _, sp := range f.ValueSpansIn(text) {
		got = append(got, text[sp.Start:sp.End])
	}
	assert.Equal(t, []string{"order-X1", "FAIL"}, got, "the value need not match as a whole")
}

func TestHeaderSpans(t *testing.T) {
	f := &Filter{HeaderFilter: ContainsFilterType, HeaderSearchTerm: "id"}

	key, value := f.HeaderSpans(Header{Key: "trace-id", Value: NewHeaderValue("id=42, other id")})

	assert.Equal(t, []Span{{6, 8}}, key)
	assert.Equal(t, []Span{{0, 2}, {13, 15}}, value)
	key, value = (*Filter)(nil).HeaderSpans(Header{Key: "a"})
	assert.Empty(t, key)
	assert.Empty(t, value)
}
