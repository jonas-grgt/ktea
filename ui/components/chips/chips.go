package chips

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"image/color"
	"strings"
)

type Model struct {
	label        string
	elems        []string
	activateElem int
	selectedIdx  int
}

func (m *Model) View(_ *kontext.ProgramKtx, _ *ui.Renderer) string {
	builder := strings.Builder{}
	builder.WriteString(m.label + ":")

	for i, elem := range m.elems {
		var (
			style   lipgloss.Style
			bgColor color.Color
		)

		if m.activateElem == i {
			if m.selectedIdx == i {
				bgColor = styles.Current.Primary
			} else {
				bgColor = styles.Current.Text
			}
			style = lipgloss.NewStyle().
				Background(bgColor).
				Foreground(styles.Current.OnPrimary).
				Bold(true)
			elem = fmt.Sprintf("«%s»", elem)
		} else if m.selectedIdx == i {
			style = lipgloss.NewStyle().
				Background(styles.Current.Primary).
				Foreground(styles.Current.OnPrimary)
			elem = fmt.Sprintf(" %s ", elem)
		} else {
			style = lipgloss.NewStyle().
				Background(styles.Current.TextMuted).
				Foreground(styles.Current.OnPrimary)
			elem = fmt.Sprintf(" %s ", elem)
		}

		builder.WriteString(
			style.
				Padding(0, 1).
				MarginLeft(1).
				MarginRight(0).
				Render(elem),
		)
	}

	return builder.String()
}

var (
	actionChipsPrevious = keymap.Define("chips.previous", "chips", "h", "left")
	actionChipsNext     = keymap.Define("chips.next", "chips", "l", "right")
	actionChipsActivate = keymap.Define("chips.activate", "chips", "enter")
)

// PreviousHint is the key that selects the previous chip, e.g. "h/←".
func PreviousHint() string { return keymap.Hint(actionChipsPrevious) }

// NextHint is the key that selects the next chip, e.g. "l/→".
func NextHint() string { return keymap.Hint(actionChipsNext) }

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if keymap.Matches(msg, actionChipsPrevious) {
			m.prevElem()
		} else if keymap.Matches(msg, actionChipsNext) {
			m.nextElem()
		} else if keymap.Matches(msg, actionChipsActivate) {
			m.activateElem = m.selectedIdx
		}
	}
	return nil
}

func (m *Model) ActivateByLabel(label string) {
	for i, elem := range m.elems {
		if elem == label {
			m.activateElem = i
			m.selectedIdx = i
		}
	}
}

func (m *Model) prevElem() {
	if m.selectedIdx >= 1 {
		m.selectedIdx--
	}
}

func (m *Model) nextElem() {
	if m.selectedIdx < len(m.elems)-1 {
		m.selectedIdx++
	}
}

func (m *Model) SelectedLabel() string {
	if m == nil || len(m.elems) == 0 {
		return ""
	}
	return m.elems[m.selectedIdx]
}

func New(
	label string,
	elems ...string,
) *Model {
	return &Model{
		label,
		elems,
		0,
		0,
	}
}
