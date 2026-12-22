package cmdbar

import (
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"

	tea "charm.land/bubbletea/v2"
)

var (
	actionSearch = keymap.Define("cmdbar.search", "cmdbar", "/")
	// ActionDelete opens the delete confirmation of the selected row on the pages with a table.
	ActionDelete = keymap.Define("cmdbar.delete", "cmdbar", "f2")
	actionSort   = keymap.Define("cmdbar.sort", "cmdbar", "f3")
)

// SearchHint is the key that opens the search, e.g. "/".
func SearchHint() string { return keymap.Hint(actionSearch) }

// DeleteHint is the key that opens the delete confirmation, e.g. "F2".
func DeleteHint() string { return keymap.Hint(ActionDelete) }

// SortHint is the key that opens the sort bar, e.g. "F3".
func SortHint() string { return keymap.Hint(actionSort) }

type TableCmdsBar struct {
	notifierCBar     CmdBar
	searchCBar       *SearchCmdBar
	sortByCBar       *SortByCmdBar
	activeCBar       CmdBar
	searchPrevActive bool
}

type NotifierConfigurerFunc func(notifier *NotifierCmdBar)

func (m *TableCmdsBar) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	if m.activeCBar != nil {
		return m.activeCBar.View(ktx, renderer)
	}
	return ""
}

func (m *TableCmdsBar) Update(msg tea.Msg) (tea.Msg, tea.Cmd) {
	// when the notifier is active
	if m.activeCBar == m.notifierCBar {
		// and has priority (because of a loading spinner) it should handle all msgs
		if m.notifierCBar.(*NotifierCmdBar).Notifier.HasPriority() {
			active, pmsg, cmd := m.activeCBar.Update(msg)
			if !active {
				m.activeCBar = nil
			}
			return pmsg, cmd
		}
	}

	// notifier was not actively spinning
	// if it is able to handle the msg it will return nil and the processing can stop
	active, pmsg, cmd := m.notifierCBar.Update(msg)
	if active && pmsg == nil {
		m.activeCBar = m.notifierCBar
		return msg, cmd
	}

	if _, ok := m.activeCBar.(*SearchCmdBar); ok {
		m.searchPrevActive = true
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, actionSearch):
			return m.handleSlash(msg)
		case keymap.Matches(msg, actionSort):
			if m.sortByCBar != nil {
				return m.handleF3(msg)
			}
			return pmsg, cmd
		}
	}

	if m.activeCBar != nil {
		active, pmsg, cmd := m.activeCBar.Update(msg)
		if !active {
			if m.searchPrevActive {
				m.searchPrevActive = false
				m.activeCBar = m.searchCBar
			} else {
				m.activeCBar = nil
			}
		}
		return pmsg, cmd
	}

	return msg, nil
}

func (m *TableCmdsBar) handleSlash(msg tea.Msg) (tea.Msg, tea.Cmd) {
	active, pmsg, cmd := m.searchCBar.Update(msg)
	if active {
		m.activeCBar = m.searchCBar
		if m.sortByCBar != nil {
			m.sortByCBar.Active = false
		}
	} else {
		m.activeCBar = nil
	}
	return pmsg, cmd
}

func (m *TableCmdsBar) handleF3(msg tea.Msg) (tea.Msg, tea.Cmd) {
	active, pmsg, cmd := m.sortByCBar.Update(msg)
	if !active {
		m.activeCBar = nil
	} else {
		m.activeCBar = m.sortByCBar
		m.searchCBar.Hide()
	}
	return pmsg, cmd
}

func (m *TableCmdsBar) HasSearchedAtLeastOneChar() bool {
	return m.searchCBar.IsSearching() && len(m.GetSearchTerm()) > 0
}

func (m *TableCmdsBar) IsFocussed() bool {
	return m.activeCBar != nil && m.activeCBar.IsFocussed()
}

func (m *TableCmdsBar) GetSearchTerm() string {
	return m.searchCBar.GetSearchTerm()
}

func (m *TableCmdsBar) Shortcuts() []statusbar.Shortcut {
	if m.activeCBar == nil {
		return nil
	}
	return m.activeCBar.Shortcuts()
}

func (m *TableCmdsBar) ResetSearch() {
	m.searchCBar.Reset()
}

func (m *TableCmdsBar) Hide() {
	m.searchCBar.state = hidden
	if m.sortByCBar != nil {
		m.sortByCBar.Active = false
	}
	m.activeCBar = nil
}

func NewTableCmdsBar(
	searchCmdBar *SearchCmdBar,
	notifierCmdBar *NotifierCmdBar,
	sortByCmdBar *SortByCmdBar,
) *TableCmdsBar {
	return &TableCmdsBar{
		notifierCBar: notifierCmdBar,
		searchCBar:   searchCmdBar,
		sortByCBar:   sortByCmdBar,
		activeCBar:   notifierCmdBar,
	}
}
