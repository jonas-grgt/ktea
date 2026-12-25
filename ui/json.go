package ui

import (
	"bytes"
	"encoding/json"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	chrome_styles "github.com/alecthomas/chroma/v2/styles"
	"github.com/jonas-grgt/ktea/styles"
	"strings"
)

func PrettyPrintJson(text string) string {
	formatted, lexer := formatPayload(text)
	return highlight(formatted, lexer)
}

// FormatPayload formats the payload like PrettyPrintJson, without highlighting it.
func FormatPayload(text string) string {
	formatted, _ := formatPayload(text)
	return formatted
}

// PrettyPrintJsonLines pretty prints like PrettyPrintJson but highlights only the first maxLines
// lines, which is much faster for large payloads, e.g. for previews.
func PrettyPrintJsonLines(text string, maxLines int) string {
	formatted, lexer := formatPayload(text)
	if lines := strings.SplitN(formatted, "\n", maxLines+1); len(lines) > maxLines {
		formatted = strings.Join(lines[:maxLines], "\n")
	}
	return highlight(formatted, lexer)
}

// formatPayload indents JSON payloads and chooses the lexer for highlighting them.
func formatPayload(text string) (string, chroma.Lexer) {
	if strings.Contains(text, "{") &&
		strings.Contains(text, "}") {
		var prettyJSON bytes.Buffer
		if err := json.Indent(&prettyJSON, []byte(text), "", "\t"); err != nil {
			// not JSON after all, highlight it as is
			return text, lexers.Get("json")
		}
		return prettyJSON.String(), lexers.Get("json")
	} else if strings.Contains(text, "/>") {
		return text, lexers.Get("XML")
	}
	return text, lexers.Fallback
}

// FormatSchema normalises a schema so that two versions of it can be compared line by line. A line ending is
// a newline, a byte order mark and trailing whitespace are dropped and the text ends in one newline. Avro and JSON
// schemas, which is everything but protobuf, are indented with two spaces: the order of their keys is kept,
// it is meaningful in an Avro record. A schema that is not JSON is only normalised as text.
func FormatSchema(text, schemaType string) string {
	text = strings.TrimPrefix(text, "\xef\xbb\xbf")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if !strings.EqualFold(schemaType, "PROTOBUF") {
		var indented bytes.Buffer
		if err := json.Indent(&indented, []byte(text), "", "  "); err == nil {
			text = indented.String()
		}
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	text = strings.TrimRight(strings.Join(lines, "\n"), "\n")
	if text == "" {
		return ""
	}
	return text + "\n"
}

func highlight(text string, lexer chroma.Lexer) string {
	builder := &strings.Builder{}
	iterator, _ := lexer.Tokenise(nil, text)
	formatters.TTY256.Format(builder, chrome_styles.Get(styles.Current.Syntax), iterator)
	return builder.String()
}
