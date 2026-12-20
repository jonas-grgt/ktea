package kadmin

import (
	"slices"
	"strings"
	"unicode"
)

// Span is the byte range [Start, End) of a text that matched a filter.
type Span struct{ Start, End int }

// KeySpans returns the parts of key the filter matched, sorted and not overlapping.
func (f *Filter) KeySpans(key string) []Span {
	if f == nil {
		return nil
	}
	return mergeSpans(append(termSpans(key, f.Term), f.KeyFilter.spans(key, f.KeySearchTerm)...))
}

// ValueSpans returns the parts of value the filter matched, sorted and not overlapping.
func (f *Filter) ValueSpans(value string) []Span {
	if f == nil {
		return nil
	}
	return mergeSpans(append(termSpans(value, f.Term), f.ValueFilter.spans(value, f.ValueSearchTerm)...))
}

// ValueSpansIn returns where in text, e.g. the formatted value, the value criteria
// of the filter occur. Unlike ValueSpans the text doesn't have to match them as
// a whole, only their literal parts are looked for.
func (f *Filter) ValueSpansIn(text string) []Span {
	if f == nil {
		return nil
	}
	spans := termSpans(text, f.Term)
	if term := f.ValueSearchTerm; term != "" {
		switch f.ValueFilter {
		case ContainsFilterType, StartsWithFilterType:
			spans = append(spans, exactSpans(text, term)...)
		case GlobFilterType:
			spans = append(spans, globSegmentSpans(text, term)...)
		}
	}
	return mergeSpans(spans)
}

// globSegmentSpans finds every occurrence of the text between the * of the pattern,
// ignoring case. A ? matches any rune.
func globSegmentSpans(text, pattern string) []Span {
	value, offs := folded(text)
	var spans []Span
	for _, part := range strings.Split(strings.ToLower(pattern), "*") {
		seg := []rune(part)
		for i := 0; len(seg) > 0 && i+len(seg) <= len(value); {
			if segmentAt(value, seg, i) {
				spans = append(spans, Span{offs[i], offs[i+len(seg)]})
				i += len(seg)
			} else {
				i++
			}
		}
	}
	return spans
}

// exactSpans finds every occurrence of term, respecting case.
func exactSpans(text, term string) []Span {
	var spans []Span
	for from := 0; ; {
		i := strings.Index(text[from:], term)
		if i < 0 {
			return spans
		}
		spans = append(spans, Span{from + i, from + i + len(term)})
		from += i + len(term)
	}
}

// termSpans finds every occurrence of the term, ignoring case.
func termSpans(text, term string) []Span {
	if term == "" {
		return nil
	}
	value, offs := folded(text)
	var spans []Span
	pattern := []rune(strings.ToLower(term))
	for i := 0; i+len(pattern) <= len(value); {
		if slices.Equal(value[i:i+len(pattern)], pattern) {
			spans = append(spans, Span{offs[i], offs[i+len(pattern)]})
			i += len(pattern)
		} else {
			i++
		}
	}
	return spans
}

// spans returns the parts of value that make it match term, none if it doesn't match.
func (t FilterType) spans(value, term string) []Span {
	if term == "" || !t.matches(value, term) {
		return nil
	}
	switch t {
	case ContainsFilterType:
		return exactSpans(value, term)
	case StartsWithFilterType:
		return []Span{{0, len(term)}}
	case GlobFilterType:
		return globSpans(value, term)
	}
	return nil
}

// globSpans returns the parts of value matched by the text between the * of the
// pattern, a ? is part of the text around it. The value must match the pattern.
func globSpans(text, pattern string) []Span {
	value, offs := folded(text)
	parts := strings.Split(strings.ToLower(pattern), "*")
	var spans []Span
	add := func(from, n int) { spans = append(spans, Span{offs[from], offs[from+n]}) }

	lo, hi := 0, len(value)
	if len(parts) == 1 {
		add(0, len(value))
		return spans
	}
	if first := []rune(parts[0]); len(first) > 0 {
		add(0, len(first))
		lo = len(first)
	}
	if last := []rune(parts[len(parts)-1]); len(last) > 0 {
		hi -= len(last)
		add(hi, len(last))
	}
	for _, part := range parts[1 : len(parts)-1] {
		seg := []rune(part)
		if len(seg) == 0 {
			continue
		}
		for i := lo; i+len(seg) <= hi; i++ {
			if segmentAt(value, seg, i) {
				add(i, len(seg))
				lo = i + len(seg)
				break
			}
		}
	}
	return spans
}

// segmentAt reports whether the segment, where ? matches any rune, is in value at i.
func segmentAt(value, seg []rune, i int) bool {
	for j, r := range seg {
		if r != '?' && r != value[i+j] {
			return false
		}
	}
	return true
}

// folded lowercases s rune by rune. offs[i] is the byte offset of rune i in s,
// the last one is len(s), so a span of runes converts to a span of bytes.
func folded(s string) (runes []rune, offs []int) {
	for i, r := range s {
		runes = append(runes, unicode.ToLower(r))
		offs = append(offs, i)
	}
	return runes, append(offs, len(s))
}

// mergeSpans sorts spans and joins the ones that overlap or touch.
func mergeSpans(spans []Span) []Span {
	if len(spans) == 0 {
		return nil
	}
	slices.SortFunc(spans, func(a, b Span) int { return a.Start - b.Start })
	merged := []Span{spans[0]}
	for _, s := range spans[1:] {
		if last := &merged[len(merged)-1]; s.Start <= last.End {
			last.End = max(last.End, s.End)
		} else {
			merged = append(merged, s)
		}
	}
	return merged
}

// HeaderSpans returns the parts of the key and the value of a header the filter matched.
func (f *Filter) HeaderSpans(h Header) (key, value []Span) {
	if f == nil {
		return nil, nil
	}
	return f.HeaderFilter.spans(h.Key, f.HeaderSearchTerm), f.HeaderFilter.spans(h.Value.String(), f.HeaderSearchTerm)
}
