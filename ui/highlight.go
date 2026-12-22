package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/styles"
)

const sgrReset = "\x1b[m"

// matchOn is the escape sequence that starts the match style.
func matchOn() string {
	on, _, _ := strings.Cut(styles.Match.Render("x"), "x")
	return on
}

// HighlightSpans marks the spans of plain text as search matches.
//
// A selected table row has a background of its own, which the reset ending a
// match style would end for the rest of the row. In a selected row the spans
// are underlined instead, which can be switched off without touching it.
func HighlightSpans(text string, spans []kadmin.Span, selected bool) string {
	if len(spans) == 0 {
		return text
	}
	on, off := matchOn(), sgrReset
	if selected {
		on, off = "\x1b[4m", "\x1b[24m"
	}
	var b strings.Builder
	last := 0
	for _, sp := range spans {
		b.WriteString(text[last:sp.Start])
		b.WriteString(on + text[sp.Start:sp.End] + off)
		last = sp.End
	}
	b.WriteString(text[last:])
	return b.String()
}

// HighlightValue marks where the value criteria of filter occur in the rendered,
// possibly syntax highlighted, text of a value.
func HighlightValue(rendered string, filter *kadmin.Filter) string {
	if filter == nil {
		return rendered
	}
	return highlightANSI(rendered, filter.ValueSpansIn(ansi.Strip(rendered)))
}

// highlightANSI marks spans, which are offsets in the text without its escape
// sequences, as search matches. The colors of the text are kept around the matches.
func highlightANSI(s string, spans []kadmin.Span) string {
	if len(spans) == 0 {
		return s
	}
	on := matchOn()
	var (
		b      strings.Builder
		plain  int    // offset in the text without escape sequences
		active bool   // inside a match
		colors string // escape sequences in effect, restored after a match
	)
	start := func() { b.WriteString(on); active = true }
	end := func() { b.WriteString(sgrReset + colors); active = false }

	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			j = min(j+1, len(s))
			seq := s[i:j]
			b.WriteString(seq)
			if seq == sgrReset || seq == "\x1b[0m" {
				colors = ""
			} else {
				colors += seq
			}
			if active {
				// the sequence may have reset the match style
				b.WriteString(on)
			}
			i = j
			continue
		}
		if len(spans) > 0 && active && plain == spans[0].End {
			end()
			spans = spans[1:]
		}
		if len(spans) > 0 && !active && plain == spans[0].Start {
			start()
		}
		if s[i] == '\n' && active {
			// a match ends with its line
			b.WriteString(sgrReset + "\n")
			i++
			plain++
			b.WriteString(on)
			continue
		}
		b.WriteByte(s[i])
		i++
		plain++
	}
	if active {
		end()
	}
	return b.String()
}
