package consume_page

import (
	"ktea/kadmin"
	"ktea/ui"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/table"
)

// matchColumnTitle is the title of the column showing where a value matched.
const matchColumnTitle = "Match"

// showMatchColumn reports whether the search has criteria on the value. The key
// column shows what matched in the key, this column shows what matched in the value.
func (m *Model) showMatchColumn() bool {
	f := m.readDetails.Filter
	return f != nil && (f.Term != "" || f.ValueSearchTerm != "")
}

// matchCells are the cells of a row with the parts that matched the search marked.
type matchCells struct {
	key, match string
}

// displayRows returns the rows to draw: the key cell has what matched marked and,
// when the match column is shown, a cell with the value match is added.
func (m *Model) displayRows(cursor, matchWidth int) []table.Row {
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
