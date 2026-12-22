package ui

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/styles"
)

func TestHighlightSpans(t *testing.T) {
	spans := []kadmin.Span{{1, 3}, {5, 6}}

	t.Run("marks the spans with the match style", func(t *testing.T) {
		got := HighlightSpans("abcdefg", spans, false)

		assert.Equal(t, "abcdefg", ansi.Strip(got))
		assert.Equal(t, "a"+styles.Match.Render("bc")+"de"+styles.Match.Render("f")+"g", got)
	})
	t.Run("underlines the spans of a selected row", func(t *testing.T) {
		assert.Equal(t, "a\x1b[4mbc\x1b[24mde\x1b[4mf\x1b[24mg", HighlightSpans("abcdefg", spans, true))
	})
	t.Run("without spans the text is kept", func(t *testing.T) {
		assert.Equal(t, "abc", HighlightSpans("abc", nil, false))
	})
}

func TestHighlightValue(t *testing.T) {
	filter := &kadmin.Filter{ValueFilter: kadmin.ContainsFilterType, ValueSearchTerm: "FAIL"}

	t.Run("the text is not changed, matches inside colored tokens are marked", func(t *testing.T) {
		rendered := "\x1b[32m\"status\"\x1b[0m: \x1b[33m\"FAILED\"\x1b[0m"

		got := HighlightValue(rendered, filter)

		assert.Equal(t, ansi.Strip(rendered), ansi.Strip(got))
		assert.Contains(t, got, matchOn()+"FAIL"+sgrReset+"\x1b[33m", "the token color is restored after the match")
	})
	t.Run("a match is closed at the end of its line", func(t *testing.T) {
		got := HighlightValue("ab\ncd", &kadmin.Filter{Term: "b\nc"})

		assert.Equal(t, "ab\ncd", ansi.Strip(got))
	})
	t.Run("no filter keeps the text", func(t *testing.T) {
		assert.Equal(t, "abc", HighlightValue("abc", nil))
	})
}
