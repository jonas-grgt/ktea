package evolve_schema_page

import (
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/diff"
	"strings"
)

const (
	// minWidth and minHeight are what the page needs to be of use, below that it says so
	minWidth  = 60
	minHeight = 10
	// maxDetailLines is how many lines of reasons and errors are shown, the rest is counted
	maxDetailLines = 8
	// minPreviewRows is how many rows of the diff are always shown
	minPreviewRows = 3
	// frame is what the border and padding of a text view take: columns and rows
	frameWidth  = 3
	frameHeight = 2
)

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	// the bar takes its height from ktx
	cmdbarView := m.cmdBar.View(ktx, renderer)

	var body string
	switch {
	case ktx.WindowWidth < minWidth || ktx.AvailableHeight < minHeight:
		body = lipgloss.NewStyle().Padding(1, 1).Render("Terminal too small to evolve a schema, enlarge it.")
	case m.phase == editing || m.phase == checking:
		body = m.editView(ktx, renderer)
	default:
		body = m.previewView(ktx, renderer)
	}

	return m.confirm.View(ui.JoinVertical(lipgloss.Top, cmdbarView, body), ktx.WindowWidth, ktx.AvailableHeight)
}

func (m *Model) editView(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	title := lipgloss.NewStyle().Bold(true).Render(m.details.Subject.Name)
	if m.schemaType != "" {
		title += " " + muted("["+m.schemaType+"]")
	}
	top := []string{pad(title)}
	if m.problem != "" {
		top = append(top, pad(m.errorText(m.problem, ktx.WindowWidth-2)))
	}
	head := ui.JoinVertical(lipgloss.Left, top...)

	m.editor.SetWidth(ktx.WindowWidth - frameWidth - 1)
	m.editor.SetHeight(ktx.AvailableHeight - lipgloss.Height(head) - frameHeight)
	return ui.JoinVertical(lipgloss.Left, head, renderer.RenderWithStyle(m.editor.View(), styles.TextViewPort))
}

func (m *Model) previewView(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	width := ktx.WindowWidth - 2
	head := m.fit(ui.JoinVertical(lipgloss.Left, m.header(width)...), ktx.AvailableHeight)

	// a preview that was scrolled to its end stays there when the terminal is resized
	atBottom := m.rows != nil && m.vp.AtBottom()
	m.vp.SetWidth(ktx.WindowWidth - frameWidth)
	m.vp.SetHeight(max(ktx.AvailableHeight-lipgloss.Height(head)-frameHeight, 1))
	// the diff is only wrapped again when the width changes
	if m.rows == nil || m.rowsWidth != m.vp.Width() {
		m.rows = m.render(m.vp.Width() - 1)
		m.rowsWidth = m.vp.Width()
		m.vp.SetContent(strings.Join(m.rows, "\n"))
	}
	if atBottom {
		m.vp.GotoBottom()
	}
	m.vp.SetYOffset(m.vp.YOffset())
	return ui.JoinVertical(lipgloss.Left, head, renderer.RenderWithStyle(m.vp.View(), styles.TextViewPort))
}

// fit cuts the header to what leaves room for the preview, the verdict and the facts come first.
func (m *Model) fit(head string, height int) string {
	rows := strings.Split(head, "\n")
	limit := max(height-frameHeight-minPreviewRows, minPreviewRows)
	if len(rows) <= limit {
		return head
	}
	return strings.Join(append(rows[:limit-1], pad(muted("..."))), "\n")
}

// render is the body of the preview, wrapped to width.
func (m *Model) render(width int) []string {
	if m.check.Base == nil {
		rows := make([]string, 0, len(m.preview.lines))
		for _, line := range m.preview.lines {
			rows = append(rows, strings.ReplaceAll(line, "\t", "    "))
		}
		return rows
	}
	if m.preview.unchanged {
		return []string{styles.DiffContext.Render(fmt.Sprintf("The schema is the same as version %d.", m.check.Base.Version))}
	}
	return diff.Render(m.preview.hunks, width)
}

// header is what the preview says about the schema: what version it becomes, what the registry thinks of it
// and why it cannot be registered.
func (m *Model) header(width int) []string {
	check := m.check
	title := lipgloss.NewStyle().Bold(true).Render(m.details.Subject.Name)
	if check.Base != nil {
		title += muted(fmt.Sprintf("  version %d -> %d", check.Base.Version, check.Base.Version+1))
	} else {
		title += muted("  version 1")
	}
	title += muted("  [" + check.Type + "]")
	if m.phase == submitting {
		title += muted("  registering...")
	}
	rows := []string{pad(title), pad(m.verdict(width))}

	var facts []string
	if check.Level != "" {
		facts = append(facts, "level "+check.Level+" ("+check.LevelSource+")")
	} else {
		facts = append(facts, "level unknown")
	}
	if check.Mode != "" {
		facts = append(facts, "mode "+check.Mode)
	}
	if check.Base != nil && !m.preview.unchanged {
		facts = append(facts, fmt.Sprintf("+%d -%d lines", m.preview.added, m.preview.removed))
	}
	rows = append(rows, pad(muted(strings.Join(facts, " · "))))

	if notes := m.notes(width); notes != "" {
		rows = append(rows, pad(notes))
	}
	return rows
}

// verdict is a line with what is decisive for registering the schema.
func (m *Model) verdict(width int) string {
	check := m.check
	good := lipgloss.NewStyle().Bold(true).Foreground(styles.Current.Success)
	bad := lipgloss.NewStyle().Bold(true).Foreground(styles.Current.Error)
	warn := lipgloss.NewStyle().Bold(true).Foreground(styles.Current.Accent)

	var text string
	switch {
	case m.phase == done:
		return good.Render("REGISTERED")
	case m.preview.unchanged:
		text = bad.Render("NO CHANGES") + fmt.Sprintf(" compared to version %d", check.Base.Version)
		if m.preview.formattingOnly {
			text += ", only the formatting differs"
		}
	case readOnly(check.Mode):
		text = bad.Render("READ ONLY") + fmt.Sprintf(" the schema registry is in %s mode, registering is disabled", check.Mode)
	case check.NewSubject:
		text = warn.Render("NEW SUBJECT") + " first version, there is nothing to be compatible with. The registry validates the schema when it is registered."
		if check.SoftDeleted {
			text = warn.Render("NEW SUBJECT") + " all versions of the subject were deleted, this becomes its next version. The registry validates the schema when it is registered."
		}
	case check.CompatibilityUnsupported:
		text = warn.Render("NOT VERIFIED") + " this schema registry cannot check compatibility. Registering needs a confirmation."
	case check.Compatible:
		text = good.Render("COMPATIBLE") + levelSuffix(check)
		if check.Level == sradmin.CompatibilityNone {
			text = warn.Render("COMPATIBILITY NOT VERIFIED") + " level NONE accepts any valid schema"
		}
	default:
		text = bad.Render("INCOMPATIBLE") + levelSuffix(check) + ", registering is disabled"
	}
	return wrap(text, width)
}

func levelSuffix(check *sradmin.EvolutionCheck) string {
	if check.Level == "" {
		return ""
	}
	return " with " + check.Level
}

// notes are the lines under the verdict: the reasons the registry gave, what changed under the user's feet
// and what went wrong when registering.
func (m *Model) notes(width int) string {
	var parts []string
	check := m.check
	if m.notice != "" {
		parts = append(parts, lipgloss.NewStyle().Foreground(styles.Current.Accent).Render(wrap(m.notice, width)))
	}
	if m.failure != "" {
		parts = append(parts, m.errorText(m.failure, width))
	}
	if check.CompatibilityKnown && !check.Compatible && !m.preview.unchanged {
		if len(check.Messages) == 0 {
			parts = append(parts, muted("incompatible, the registry gave no details"))
		} else {
			parts = append(parts, m.errorText("• "+strings.Join(check.Messages, "\n• "), width))
		}
	}
	return strings.Join(parts, "\n")
}

// errorText shows a long text, such as the reasons of a registry, in at most maxDetailLines lines.
func (m *Model) errorText(text string, width int) string {
	rows := strings.Split(wrap(text, width), "\n")
	if len(rows) > maxDetailLines {
		more := len(rows) - maxDetailLines + 1
		rows = append(rows[:maxDetailLines-1], fmt.Sprintf("... %d more lines", more))
	}
	return lipgloss.NewStyle().Foreground(styles.Current.Error).Render(strings.Join(rows, "\n"))
}

func wrap(text string, width int) string {
	return lipgloss.NewStyle().Width(max(width, 1)).Render(text)
}

func pad(text string) string {
	return lipgloss.NewStyle().PaddingLeft(1).Render(text)
}

func muted(text string) string {
	return lipgloss.NewStyle().Foreground(styles.Current.TextMuted).Render(text)
}
