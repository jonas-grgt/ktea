package consume_page

import (
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/transformation"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"strings"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// minWidthForPreview is the window width from which the selected record is previewed on the right
	minWidthForPreview = 140
	previewWidthRatio  = 0.4
	// minHeightForPreview is the available height from which the selected record is previewed at the bottom
	minHeightForPreview = 20
	previewHeightRatio  = 0.4
	// previewMaxLines is the number of payload lines rendered, more never fit into the preview
	previewMaxLines = 200
	// previewCacheSize is the number of rendered previews kept
	previewCacheSize = 64
)

// previewSize returns the outer width and height of the preview of the selected record,
// both 0 when it is hidden or there is not enough space.
func previewSize(settings config.RecordsPreview, windowWidth, availableHeight int) (width, height int) {
	switch {
	case settings.Hidden:
		return 0, 0
	case settings.AtBottom():
		if availableHeight < minHeightForPreview {
			return 0, 0
		}
		return windowWidth, int(float64(availableHeight) * previewHeightRatio)
	default:
		if windowWidth < minWidthForPreview {
			return 0, 0
		}
		// the height follows the table
		return int(float64(windowWidth) * previewWidthRatio), 0
	}
}

// recordPreview renders the payload of the selected record. Rendering large payloads takes a while,
// so it is done in the background while a spinner is shown, and the result is cached.
//
// Records with a transformation are shown transformed, unless the user toggles the original.
type recordPreview struct {
	border *border.Model
	record *kadmin.ConsumerRecord

	cache map[previewKey]string
	// order of the cached keys, the oldest first
	order []previewKey
	// rendering is the key rendered in the background, nil when nothing is rendered
	rendering *previewKey
	spinner   spinner.Model

	// filter is the search of the records, what it matched in the payload is marked
	filter *kadmin.Filter

	// copyStatus is shown in the title after copying the record until another record is selected
	copyStatus    string
	copyStatusKey previewKey

	// transformer applies the transformations of the topic, nil when there are none
	transformer  *transformation.Transformer
	topic        string
	showOriginal bool
}

type previewKey struct {
	partition, offset int64
	value             string
	syntax            string
	// transformed reports whether the transformed value is shown
	transformed bool
	// version of the transformations, saving one changes the rendered value
	version uint64
}

// previewRenderedMsg is the result of rendering a preview in the background.
type previewRenderedMsg struct {
	key      previewKey
	rendered string
}

func newRecordPreview() *recordPreview {
	p := &recordPreview{
		cache:   map[previewKey]string{},
		spinner: spinner.New(spinner.WithSpinner(spinner.Dot)),
	}
	p.border = border.New(
		border.WithTitleFn(func() string {
			if p.record == nil {
				return border.Title("Preview", false)
			}
			title := "Preview · " + p.record.PayloadType()
			if p.hasTransformation(p.record) {
				if p.showOriginal {
					title += " · original"
				} else {
					title += " · transformed"
				}
			}
			return border.Title(title+p.copyStatusOf(p.record), false)
		}))
	p.border.Focused = false
	return p
}

// renderPreview formats and highlights the part of the payload shown in the preview.
func renderPreview(value string) string {
	// tabs have no defined width in the terminal
	return strings.ReplaceAll(ui.PrettyPrintJsonLines(value, previewMaxLines), "\t", "  ")
}

// hasTransformation reports whether the decoder of the record has a transformation.
func (p *recordPreview) hasTransformation(record *kadmin.ConsumerRecord) bool {
	return p.transformer != nil && record != nil && p.transformer.Has(p.topic, record.Payload.RuleID)
}

// toggleOriginal switches between the transformed and the original value.
func (p *recordPreview) toggleOriginal(record *kadmin.ConsumerRecord) {
	if p.hasTransformation(record) {
		p.showOriginal = !p.showOriginal
	}
}

// displayed is the value shown for the record, the original one when the transformation fails.
func (p *recordPreview) displayed(record *kadmin.ConsumerRecord, transformed bool) string {
	if transformed {
		if out, ok, err := p.transformer.Transform(p.topic, record.Payload.RuleID, record.Payload.Value); err == nil && ok {
			return out
		}
	}
	return record.Payload.Value
}

// key identifies the rendered preview of a record.
func (p *recordPreview) key(record *kadmin.ConsumerRecord) previewKey {
	var version uint64
	if p.transformer != nil {
		version = p.transformer.Version()
	}
	return previewKey{
		partition:   record.Partition,
		offset:      record.Offset,
		value:       record.Payload.Value,
		syntax:      styles.Current.Syntax,
		transformed: !p.showOriginal && p.hasTransformation(record),
		version:     version,
	}
}

// request starts rendering the record in the background unless it is rendered already.
func (p *recordPreview) request(record *kadmin.ConsumerRecord) tea.Cmd {
	if record == nil || record.Err != nil {
		return nil
	}
	key := p.key(record)
	if _, ok := p.cache[key]; ok {
		return nil
	}
	if p.rendering != nil && *p.rendering == key {
		return nil
	}
	startSpinner := p.rendering == nil
	p.rendering = &key
	// copied, as the selection can change while rendering
	rendered := *record
	render := func() tea.Msg {
		return previewRenderedMsg{key: key, rendered: renderPreview(p.displayed(&rendered, key.transformed))}
	}
	if startSpinner {
		return tea.Batch(render, p.spinner.Tick)
	}
	return render
}

// Update handles the background rendering, it reports whether msg was handled.
func (p *recordPreview) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case previewRenderedMsg:
		p.store(msg.key, msg.rendered)
		if p.rendering != nil && *p.rendering == msg.key {
			p.rendering = nil
		}
		return nil, true
	case spinner.TickMsg:
		if msg.ID != p.spinner.ID() {
			return nil, false
		}
		// the spinner stops when nothing is rendered anymore
		if p.rendering == nil {
			return nil, true
		}
		var cmd tea.Cmd
		p.spinner, cmd = p.spinner.Update(msg)
		return cmd, true
	}
	return nil, false
}

func (p *recordPreview) store(key previewKey, rendered string) {
	if _, ok := p.cache[key]; ok {
		return
	}
	p.cache[key] = rendered
	p.order = append(p.order, key)
	if len(p.order) > previewCacheSize {
		delete(p.cache, p.order[0])
		p.order = p.order[1:]
	}
}

// copyStatusOf is " · <status>" when the record was copied last, otherwise empty.
func (p *recordPreview) copyStatusOf(record *kadmin.ConsumerRecord) string {
	if record == nil || p.copyStatus == "" || p.copyStatusKey != p.key(record) {
		return ""
	}
	return " · " + p.copyStatus
}

// copied shows the result of copying the given record in the title.
func (p *recordPreview) copied(record *kadmin.ConsumerRecord, err error) {
	p.copyStatusKey = p.key(record)
	if err != nil {
		p.copyStatus = "copy failed: " + err.Error()
	} else {
		p.copyStatus = "copied ✓"
	}
}

// View renders the preview with the given outer width and height.
func (p *recordPreview) View(record *kadmin.ConsumerRecord, width, height int) string {
	p.record = record
	// border and padding take two columns each
	innerWidth, innerHeight := max(width-4, 1), max(height-2, 1)
	muted := lipgloss.NewStyle().Foreground(styles.Current.TextMuted)

	var content string
	switch {
	case record == nil:
		content = muted.Render("No record selected")
	case record.Err != nil:
		content = muted.Width(innerWidth).Render("Unable to render payload: " + record.Err.Error())
	default:
		content = p.payload(record)
	}

	lines := strings.Split(content, "\n")
	if len(lines) > innerHeight {
		lines = lines[:innerHeight]
	}
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, innerWidth, "…")
	}
	return p.border.View(lipgloss.NewStyle().
		Width(innerWidth+2).
		Height(innerHeight).
		MaxHeight(innerHeight).
		Padding(0, 1).
		Render(strings.Join(lines, "\n")))
}

func (p *recordPreview) payload(record *kadmin.ConsumerRecord) string {
	key := p.key(record)
	if rendered, ok := p.cache[key]; ok {
		return ui.HighlightValue(rendered, p.filter)
	}
	if p.rendering != nil {
		return p.spinner.View() + lipgloss.NewStyle().Foreground(styles.Current.TextMuted).Render(" Rendering …")
	}
	// not requested, e.g. the selection changed while rendering the page; rendering only the
	// visible lines is fast enough to be done right away
	rendered := renderPreview(p.displayed(record, key.transformed))
	p.store(key, rendered)
	return ui.HighlightValue(rendered, p.filter)
}

// copyable is the value as copied to the clipboard: the one shown, the same as in the record details.
func (p *recordPreview) copyable(record *kadmin.ConsumerRecord) string {
	return ui.FormatPayload(p.displayed(record, p.key(record).transformed))
}
