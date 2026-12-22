package consume_page

import (
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/ui"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/table"
)

// matchColumnTitle is the title of the column showing where a value matched.
const matchColumnTitle = "Match"

// showMatchColumn reports whether the search has criteria on the value or headers. The key
// column shows what matched in the key, this column shows what matched in the rest of the record.
func (m *Model) showMatchColumn() bool {
	f := m.readDetails.Filter
	return f != nil && (f.Term != "" || f.ValueSearchTerm != "" || f.HeaderSearchTerm != "")
}

// matchCells are the cells of a row with the parts that matched the search marked.
type matchCells struct {
	key, match string
}

// displayRows returns the rows to draw: the key cell has what matched marked and,
// when the match column is shown, a cell with the value match is added.
func (m *Model) displayRows(cursor, matchWidth, transformedWidth int) []table.Row {
	if transformedWidth > 0 {
		return m.withTransformed(m.matchRows(cursor, matchWidth), cursor, matchWidth, transformedWidth)
	}
	return m.matchRows(cursor, matchWidth)
}

// matchRows are the rows with what matched the search marked.
func (m *Model) matchRows(cursor, matchWidth int) []table.Row {
	filter := m.readDetails.Filter
	withMatch := matchWidth > 0
	if filter == nil || (!withMatch && filter.Term == "" && filter.KeySearchTerm == "") {
		return m.rows
	}
	if m.cells == nil || m.cellsWidth != matchWidth {
		m.cells, m.cellsWidth = map[rowKey]matchCells{}, matchWidth
	}
	rows := make([]table.Row, len(m.rows))
	for i, row := range m.rows {
		id := rowKey{partition: row[2], offset: row[3]}
		record := &m.records[m.recordIdx[id]]
		cells, ok := m.cells[id]
		if !ok || i == cursor {
			// the selected row can't be cached, it is drawn differently
			cells = matchCellsOf(record, filter, matchWidth, i == cursor)
			if i != cursor {
				m.cells[id] = cells
			}
		}
		display := append(table.Row{}, row...)
		if record.Key != "" {
			display[0] = cells.key
		}
		if withMatch {
			display = append(display, cells.match)
		}
		rows[i] = display
	}
	return rows
}

func matchCellsOf(record *kadmin.ConsumerRecord, filter *kadmin.Filter, matchWidth int, selected bool) matchCells {
	cells := matchCells{key: ui.HighlightSpans(record.Key, filter.KeySpans(record.Key), selected)}
	if matchWidth > 0 && record.Err == nil {
		cells.match = valueSnippet(record.Payload.Value, filter, matchWidth, selected)
	}
	// a header is shown when the value has nothing to show
	if matchWidth > 0 && cells.match == "" {
		cells.match = headerSnippet(record.Headers, filter, matchWidth, selected)
	}
	return cells
}

// valueSnippet is the part of value around its first match, at most width
// bytes long, with the matches in it marked. It is empty when the value didn't match.
func valueSnippet(value string, filter *kadmin.Filter, width int, selected bool) string {
	spans := filter.ValueSpans(value)
	if len(spans) == 0 {
		return ""
	}
	from := max(0, spans[0].Start-width/4)
	to := min(len(value), from+width)
	for from > 0 && !utf8.RuneStart(value[from]) {
		from--
	}
	for to < len(value) && !utf8.RuneStart(value[to]) {
		to++
	}

	var inside []kadmin.Span
	for _, sp := range spans {
		if sp.Start >= to {
			break
		}
		inside = append(inside, kadmin.Span{Start: max(sp.Start, from) - from, End: min(sp.End, to) - from})
	}
	// the control characters are one byte, so the spans stay valid
	oneLine := strings.NewReplacer("\n", " ", "\r", " ", "\t", " ").Replace(value[from:to])
	snippet := ui.HighlightSpans(oneLine, inside, selected)
	if from > 0 {
		snippet = "…" + snippet
	}
	if to < len(value) {
		snippet += "…"
	}
	return snippet
}

// headerSnippet is the first header that matched as "key: value", with the matches marked,
// at most width bytes long. It is empty when no header matched.
func headerSnippet(headers []kadmin.Header, filter *kadmin.Filter, width int, selected bool) string {
	for _, h := range headers {
		keySpans, valueSpans := filter.HeaderSpans(h)
		if len(keySpans) == 0 && len(valueSpans) == 0 {
			continue
		}
		value := h.Value.String()
		// the value starts after "key: ", the spans shift with it
		line := h.Key + ": " + value
		spans := keySpans
		for _, sp := range valueSpans {
			spans = append(spans, kadmin.Span{Start: sp.Start + len(h.Key) + 2, End: sp.End + len(h.Key) + 2})
		}
		oneLine := strings.NewReplacer("\n", " ", "\r", " ", "\t", " ").Replace(line)
		// cut at width, keeping the spans that are left whole or partly
		to := min(len(oneLine), width)
		for to < len(oneLine) && !utf8.RuneStart(oneLine[to]) {
			to++
		}
		var inside []kadmin.Span
		for _, sp := range spans {
			if sp.Start < to {
				inside = append(inside, kadmin.Span{Start: sp.Start, End: min(sp.End, to)})
			}
		}
		snippet := ui.HighlightSpans(oneLine[:to], inside, selected)
		if to < len(oneLine) {
			snippet += "…"
		}
		return snippet
	}
	return ""
}
