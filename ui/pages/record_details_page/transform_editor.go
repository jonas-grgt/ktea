package record_details_page

import (
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/transformation"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	lg "charm.land/lipgloss/v2"
)

// Actions of the transformation editor.
var (
	transformSave  = keymap.Define("transform.save", "transform", "ctrl+s")
	transformClose = keymap.Define("transform.close", "transform", "esc")
)

const (
	// editorChrome is the number of lines the dialog takes besides the filter field
	editorChrome = 8
	// previewDelay is how long the filter must stay unchanged before its result is computed
	previewDelay = 200 * time.Millisecond
)

// transformEditor edits the jq filter that transforms the records of one decoder.
// The result of the filter on the shown record is displayed while typing.
type transformEditor struct {
	payload string
	filter  string
	// filterText is the field of the filter, its height adapts to the window
	filterText *huh.Text
	form       *huh.Form

	// previewText and previewErr are the result of the filter, computed by computePreview so that
	// rendering never runs the filter
	previewOut  string
	previewText string
	previewErr  error
	// previewSeq identifies the latest filter change, a delayed computation is only run if it
	// still matches
	previewSeq int
}

// previewDueMsg asks to compute the result of the filter, sent previewDelay after a change.
type previewDueMsg struct {
	seq int
}

func newTransformEditor(payload, filter string) *transformEditor {
	e := &transformEditor{payload: payload, filter: filter}
	// enter inserts a new line, the filter is saved with its own key
	keys := huh.NewDefaultKeyMap()
	keys.Text.Submit = key.NewBinding(key.WithKeys())
	keys.Text.Next = key.NewBinding(key.WithKeys())
	keys.Text.NewLine = key.NewBinding(key.WithKeys("enter", "alt+enter", "ctrl+j"), key.WithHelp("enter", "new line"))
	keys.Text.Editor = key.NewBinding(key.WithKeys())

	e.filterText = huh.NewText().
		Value(&e.filter).
		Title("Transformation (jq filter)").
		ShowLineNumbers(true)
	e.form = huh.NewForm(huh.NewGroup(e.filterText)).WithTheme(styles.Huh).WithShowHelp(false)
	// the form applies its own keymap to the fields when it is created, so the field gets its own afterwards
	e.filterText.WithKeyMap(keys)
	e.form.Init()
	e.computePreview()
	return e
}

// computePreview applies the filter to the payload and keeps the result for rendering. The result
// is formatted here, rendering only lays out the lines that are shown.
func (e *transformEditor) computePreview() {
	e.previewOut, e.previewErr = transformation.Transform(strings.TrimSpace(e.filter), e.payload)
	e.previewText = ""
	if e.previewErr == nil {
		e.previewText = ui.FormatPayload(e.previewOut)
	}
}

// update passes the message to the form. A changed filter computes its result after a delay,
// so that a burst of key presses runs the filter once.
func (e *transformEditor) update(msg tea.Msg) tea.Cmd {
	before := e.filter
	form, cmd := e.form.Update(msg)
	if f, ok := form.(*huh.Form); ok {
		e.form = f
	}
	if e.filter == before {
		return cmd
	}
	e.previewSeq++
	seq := e.previewSeq
	return tea.Batch(cmd, tea.Tick(previewDelay, func(time.Time) tea.Msg {
		return previewDueMsg{seq: seq}
	}))
}

// handlePreviewDue computes the result unless the filter changed again since the message was sent.
func (e *transformEditor) handlePreviewDue(msg previewDueMsg) {
	if msg.seq == e.previewSeq {
		e.computePreview()
	}
}

// View renders the dialog within the given width and height: the filter on the left, its result
// on the right.
func (e *transformEditor) View(windowWidth, maxHeight int) string {
	width := max(40, windowWidth-4)
	maxHeight = max(12, maxHeight)
	leftWidth := width * 2 / 5
	rightWidth := width - leftWidth - 3
	lines := max(3, maxHeight-editorChrome)

	e.form.WithWidth(leftWidth)
	e.filterText.WithHeight(lines)
	e.filterText.WithWidth(leftWidth)

	result := e.previewText
	if e.previewErr != nil {
		result = styles.Notifier.Error.UnsetMarginLeft().Render(e.previewErr.Error())
	}
	// only the visible lines are wrapped, the full result is in the record view
	resultLines := visibleLines(result, rightWidth, lines)
	if len(resultLines) > lines {
		resultLines = append(resultLines[:lines-1], styles.Help.Footer.Render("… truncated"))
	}

	columns := lg.JoinHorizontal(lg.Top,
		lg.NewStyle().Width(leftWidth).Render(e.form.View()),
		"   ",
		lg.NewStyle().Width(rightWidth).Render(lg.JoinVertical(lg.Left,
			styles.Help.Key.Render("Result"), strings.Join(resultLines, "\n"))),
	)
	return clipLines(styles.Help.Modal.Render(lg.JoinVertical(lg.Left,
		styles.Help.Title.Render("Transform records"),
		"",
		columns,
		"",
		styles.Help.Footer.Width(width).Render(keymap.Hint(transformSave)+" save · "+
			keymap.Hint(transformClose)+" cancel · save . to remove the transformation"),
	)), maxHeight)
}

// clipLines cuts the view to at most height lines.
func clipLines(view string, height int) string {
	return lg.NewStyle().MaxHeight(height).Render(view)
}

// visibleLines wraps the text to the width line by line and stops once there are more than
// limit lines, so that a long result is not wrapped in full on every frame.
func visibleLines(text string, width, limit int) []string {
	var lines []string
	for _, raw := range strings.Split(text, "\n") {
		for _, line := range strings.Split(lg.NewStyle().Width(width).Render(raw), "\n") {
			lines = append(lines, line)
			if len(lines) > limit {
				return lines
			}
		}
	}
	return lines
}

func (e *transformEditor) Shortcuts() []statusbar.Shortcut {
	return []statusbar.Shortcut{
		{Name: "Save", Keybinding: keymap.Hint(transformSave)},
		{Name: "Close", Keybinding: keymap.Hint(transformClose)},
	}
}

// transformEditorFilter is the filter shown when editing, the saved one or the identity filter.
func transformEditorFilter(saved []transformation.Entry) string {
	if len(saved) == 0 {
		return "."
	}
	return saved[len(saved)-1].Filter
}
