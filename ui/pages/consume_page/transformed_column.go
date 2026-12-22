package consume_page

import (
	"bytes"
	"encoding/json"
	"strings"

	"charm.land/bubbles/v2/table"
)

// transformedColumnTitle is the title of the column with the transformed values.
const transformedColumnTitle = "Transformed"

// withTransformed inserts the transformed column, which is in front of the match column.
func (m *Model) withTransformed(rows []table.Row, cursor, matchWidth, width int) []table.Row {
	result := make([]table.Row, len(rows))
	for i, row := range rows {
		cell := m.transformedCell(rowKey{partition: row[2], offset: row[3]})
		// what matched is shown, the value may only match once transformed
		if filter := m.readDetails.Filter; filter != nil && cell != "" {
			if snippet := valueSnippet(cell, filter, width, i == cursor); snippet != "" {
				cell = snippet
			}
		}
		// the row without match cell ends with the offset
		display := append(table.Row{}, row[:4]...)
		display = append(display, cell)
		if matchWidth > 0 {
			match := ""
			if len(row) > 4 {
				match = row[4]
			}
			display = append(display, match)
		}
		result[i] = display
	}
	return result
}

// transformedCell is the transformed value of the record on one line, empty without transformation.
// The transformation runs once per record.
func (m *Model) transformedCell(id rowKey) string {
	transformer := m.preview.transformer
	if transformer == nil {
		return ""
	}
	if version := transformer.Version(); m.transformed == nil || version != m.transformedVersion {
		m.transformed, m.transformedVersion = map[rowKey]string{}, version
	}
	if cell, ok := m.transformed[id]; ok {
		return cell
	}
	record := m.records[m.recordIdx[id]]
	cell := ""
	out, ok, err := transformer.Transform(m.preview.topic, record.Payload.RuleID, record.Payload.Value)
	switch {
	case err != nil:
		cell = "error: " + strings.ReplaceAll(err.Error(), "\n", " ")
	case ok:
		var compact bytes.Buffer
		if json.Compact(&compact, []byte(out)) == nil {
			cell = compact.String()
		}
	}
	m.transformed[id] = cell
	return cell
}
