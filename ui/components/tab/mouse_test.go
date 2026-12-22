package tab

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/jonas-grgt/ktea/tests"
)

// renderTabs draws the tab bar on the second line of the screen.
func renderTabs(t *testing.T, m *Model) []string {
	t.Helper()
	return tests.Screen(t, "logo\n"+m.View(tests.NewKontext(), tests.Renderer))
}

func TestClickingATabActivatesIt(t *testing.T) {
	tabs := New(Tab{Title: "Topics", Label: "topics"}, Tab{Title: "Groups", Label: "groups"})
	screen := renderTabs(t, &tabs)

	tabs.Update(tests.Click(t, screen, "Groups"))

	assert.Equal(t, Label("groups"), tabs.ActiveTab().Label)
	assert.False(t, tabs.HelpClicked(tests.Click(t, screen, "Groups")))
}

func TestClickingTheHelpTab(t *testing.T) {
	tabs := New(Tab{Title: "Topics", Label: "topics"}, Tab{Title: "Groups", Label: "groups"})
	screen := renderTabs(t, &tabs)
	click := tests.Click(t, screen, "help")

	tabs.Update(click)

	assert.Equal(t, Label("topics"), tabs.ActiveTab().Label, "the help is not a tab to switch to")
	assert.True(t, tabs.HelpClicked(click))
}

func TestClickingNextToTheTabsDoesNothing(t *testing.T) {
	tabs := New(Tab{Title: "Topics", Label: "topics"}, Tab{Title: "Groups", Label: "groups"})
	renderTabs(t, &tabs)

	tabs.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})

	assert.Equal(t, Label("topics"), tabs.ActiveTab().Label)
}
