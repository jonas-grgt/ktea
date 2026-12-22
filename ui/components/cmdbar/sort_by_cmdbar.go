package cmdbar

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"image/color"
	"strings"
)

var (
	actionSortPrevious = keymap.Define("cmdbar.sort_previous", "cmdbar", "h", "left")
	actionSortNext     = keymap.Define("cmdbar.sort_next", "cmdbar", "l", "right")
)

// SortMoveHint is the keys that select the previous and the next sorting column, e.g. "h/←/l/→".
func SortMoveHint() string { return keymap.Hints(actionSortPrevious, actionSortNext) }

const (
	Asc       Direction = true
	Desc      Direction = false
	AscLabel            = "▲"
	DescLabel           = "▼"
)

type SortByCmdBar struct {
	sorts                []SortLabel
	selectedIdx          int
	activeIdx            int
	Active               bool
	sortSelectedCallback SortSelectedCallback
}

type Direction bool

type SortByCmdBarOption func(*SortByCmdBar)

type SortLabel struct {
	Label     string
	Direction Direction
}

type SortSelectedCallback func(label SortLabel)

func (d Direction) String() string {
	if d == Asc {
		return AscLabel
	}
	return DescLabel
}

func (m *SortByCmdBar) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	builder := strings.Builder{}

	for i, sort := range m.sorts {
		var (
			style   lipgloss.Style
			bgColor color.Color
			render  string
			arrow   string
		)

		if sort.Direction == Asc {
			arrow = AscLabel
		} else {
			arrow = DescLabel
		}

		if m.activeIdx == i {
			if m.selectedIdx == i {
				bgColor = styles.Current.PrimaryMuted
			} else {
				bgColor = styles.Current.Text
			}
			style = lipgloss.NewStyle().
				Background(bgColor).
				Foreground(styles.Current.OnPrimary)

			render = fmt.Sprintf(" %s %s ", sort.Label, arrow)
		} else if m.selectedIdx == i {
			style = lipgloss.NewStyle().
				Background(styles.Current.Primary).
				Foreground(styles.Current.OnPrimary)
			render = fmt.Sprintf(" %s %s ", sort.Label, arrow)
		} else {
			style = lipgloss.NewStyle().
				Background(styles.Current.SurfaceAlt).
				Foreground(styles.Current.Text)
			render = fmt.Sprintf(" %s %s ", sort.Label, arrow)
		}

		builder.WriteString(
			style.
				Padding(0, 1).
				MarginLeft(1).
				MarginRight(0).
				Render(render),
		)
	}

	return renderer.RenderWithStyle(builder.String(), styles.CmdBarWithWidth(ktx.WindowWidth-BorderedPadding))
}

func (m *SortByCmdBar) Update(msg tea.Msg) (bool, tea.Msg, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, actionSort):
			m.Active = !m.Active
		case keymap.Matches(msg, actionSortPrevious):
			m.prevElem()
		case keymap.Matches(msg, actionSortNext):
			m.nextElem()
		case keymap.Matches(msg, actionCancel):
			m.Active = false
			return m.Active, nil, nil
		case keymap.Matches(msg, actionConfirm):
			if m.activeIdx == m.selectedIdx {
				m.sorts[m.selectedIdx].Direction = !m.sorts[m.selectedIdx].Direction
			} else {
				m.activeIdx = m.selectedIdx
			}
			if m.sortSelectedCallback != nil {
				m.sortSelectedCallback(m.sorts[m.selectedIdx])
			}
		}
	}
	return m.Active, nil, nil
}

func (m *SortByCmdBar) Shortcuts() []statusbar.Shortcut {
	return []statusbar.Shortcut{
		{"Move", SortMoveHint()},
		{"Select sorting", keymap.Hint(actionConfirm)},
		{"Toggle direction", keymap.Hint(actionConfirm)},
		{"Cancel", keymap.Hints(actionCancel, actionSort)},
	}
}

func (m *SortByCmdBar) IsFocussed() bool {
	return true
}

func (m *SortByCmdBar) prevElem() {
	if m.selectedIdx >= 1 {
		m.selectedIdx--
	}
}

func (m *SortByCmdBar) nextElem() {
	if m.selectedIdx < len(m.sorts)-1 {
		m.selectedIdx++
	}
}

func (m *SortByCmdBar) SortedBy() SortLabel {
	return m.sorts[m.activeIdx]
}

func (m *SortByCmdBar) PrefixSortIcon(title string) string {
	sb := m.SortedBy()
	if sb.Label == title {
		return lipgloss.NewStyle().
			Foreground(styles.Current.Primary).
			Bold(true).
			Render(sb.Direction.String()) + " " + lipgloss.NewStyle().Bold(true).Render(title)
	}
	return lipgloss.NewStyle().Bold(true).Render(title)
}

func WithSortSelectedCallback(callback SortSelectedCallback) SortByCmdBarOption {
	return func(bar *SortByCmdBar) {
		bar.sortSelectedCallback = callback
	}
}

func WithInitialSortColumn(column string, direction Direction) SortByCmdBarOption {
	return func(bar *SortByCmdBar) {
		for i, sort := range bar.sorts {
			if sort.Label == column {
				bar.selectedIdx = i
				bar.activeIdx = i
				bar.sorts[i].Direction = direction
				return
			}
		}
	}
}

func NewSortByCmdBar(
	sorts []SortLabel,
	options ...SortByCmdBarOption,
) *SortByCmdBar {
	bar := SortByCmdBar{
		sorts:  sorts,
		Active: false,
	}

	for _, option := range options {
		option(&bar)
	}

	return &bar
}
