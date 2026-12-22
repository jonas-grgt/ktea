package tab

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	lg "charm.land/lipgloss/v2"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/mouse"
)

// ActionHelp opens and closes the help.
var ActionHelp = keymap.Define("app.help", "global", "f1")

type Label string

type Tab struct {
	Title string
	Label
}

type Model struct {
	tabs []Tab
	// zero indexed
	activeTab int
}

var helpTab = Tab{Title: "≪ F1 » help", Label: "help"}

// helpTitle colors the help key at render time so it follows theme and key changes.
func helpTitle() string {
	return lg.NewStyle().Foreground(styles.Current.Highlight).Render("≪ "+keymap.Hint(ActionHelp)+" »") + " help"
}

func (m *Model) View(ctx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	if len(m.tabs) == 0 {
		return ""
	}
	tabsToRender := make([]string, len(m.tabs))
	for i, t := range m.tabs {
		var tab string
		if i == m.activeTab {
			tab = styles.Tab.Active.Render(t.Title)
		} else if m.lastTab(i) {
			tab = styles.Tab.Help.Render(helpTitle())
		} else {
			tab = styles.Tab.Tab.Render(t.Title)
		}
		tabsToRender = append(tabsToRender, mouse.Mark(zoneID(i), tab))
	}
	renderedTabs := lg.JoinHorizontal(lg.Top, tabsToRender...)
	tabLine := strings.Builder{}
	leftOverSpace := ctx.WindowWidth - lg.Width(renderedTabs)
	for i := 0; i < leftOverSpace; i++ {
		tabLine.WriteString("─")
	}
	s := renderedTabs + tabLine.String()
	return renderer.Render(s)
}

func (m *Model) lastTab(i int) bool {
	return i == len(m.tabs)-1
}

// zoneID identifies the mark of the i-th tab, there is one tab bar.
func zoneID(i int) string {
	return "tab-" + strconv.Itoa(i)
}

func (m *Model) Update(msg tea.Msg) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if keymap.Matches(msg, keymap.TabsPrevious) {
			m.Prev()
		} else if keymap.Matches(msg, keymap.TabsNext) {
			m.Next()
		}
	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft {
			return
		}
		// the last tab is the help, it is opened by the root
		for i := range len(m.tabs) - 1 {
			if mouse.In(zoneID(i), msg) {
				m.activeTab = i
			}
		}
	}
}

// HelpClicked reports whether msg is a click on the help tab.
func (m *Model) HelpClicked(msg tea.MouseClickMsg) bool {
	return len(m.tabs) > 0 && msg.Button == tea.MouseLeft && mouse.In(zoneID(len(m.tabs)-1), msg)
}

func (m *Model) Next() {
	if m.activeTab < m.numberOfTabs()-2 {
		m.activeTab++
	}
}

func (m *Model) Prev() {
	if m.activeTab > 0 {
		m.activeTab--
	}
}

func (m *Model) numberOfTabs() int {
	return len(m.tabs)
}

func (m *Model) GoToTab(label Label) {
	for i, t := range m.tabs {
		if t.Label == label {
			m.activeTab = i
		}
	}
}

func (m *Model) ActiveTab() Tab {
	if m.tabs == nil {
		return Tab{}
	}
	return m.tabs[m.activeTab]
}

func New(tabs ...Tab) Model {
	return Model{
		tabs: append(tabs, helpTab),
	}
}
