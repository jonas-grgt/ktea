// Package kcon_create_page creates a Kafka Connect connector: pick a plugin, fill in its config and review it.
package kcon_create_page

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"
	"github.com/jonas-grgt/ktea/ui/connect"
	"github.com/jonas-grgt/ktea/ui/editor"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

var (
	actionBack    = keymap.Define("kcon_create.back", "kcon_create", "esc")
	actionPick    = keymap.Define("kcon_create.pick", "kcon_create", "enter")
	actionEdit    = keymap.Define("kcon_create.edit", "kcon_create", "e")
	actionCreate  = keymap.Define("kcon_create.create", "kcon_create", "enter")
	actionSecrets = keymap.Define("kcon_create.secrets", "kcon_create", "s")
)

// ConnectAdmin is what the page needs of Kafka Connect.
type ConnectAdmin interface {
	kcadmin.ConnectorCreator
	kcadmin.ConfigEditor
	kcadmin.ConnectorLister
}

type Model struct {
	kca         ConnectAdmin
	editor      editor.Editor
	navigator   tabs.KConTabNavigator
	clusterName string
	// cloned is the connector whose config is the start of the new one, empty to pick a plugin
	cloned string

	cmdBar *cmdbar.TableCmdsBar
	border *border.Model
	table  table.Model
	vp     viewport.Model

	phase phase
	// step is what the page waits for, the results of earlier steps are dropped
	step async.Tracker
	// plugins are nil until they are listed
	plugins []kcadmin.Plugin
	// shown are the plugins in the table
	shown []kcadmin.Plugin
	// template is the config to fill in, as it was opened
	template string
	// pending is the text as it was typed, kept until the connector is created or discarded
	pending string
	// name and config are those in pending
	name   string
	config string
	// showSecrets is set to show the passwords in the config too
	showSecrets bool
	// types tell which settings are secret, those without one are hidden
	types connect.Types
	// created is set when the connector exists
	created bool
	// unclear is set when Connect gave no clear answer to creating a connector, so one can exist
	unclear bool
	outcome connect.Outcome
	// ctx ends following the tasks when the page is left
	ctx    context.Context
	cancel context.CancelFunc
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if result, ok := msg.(result); ok && m.step.Stale(result.step()) {
		return nil
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if m.cmdBar.IsFocussed() {
			break
		}
		if cmd, handled := m.onKey(msg); handled {
			return cmd
		}
	case ktable.RowActivatedMsg:
		if m.phase == picking {
			return m.pick()
		}
	case pluginsMsg:
		return m.onPlugins(msg)
	case templateMsg:
		return m.onTemplate(msg)
	case editedMsg:
		return m.onEdited(msg)
	case checkedMsg:
		return m.onChecked(msg)
	case createdMsg:
		return m.onCreated(msg)
	case followedMsg:
		return m.onFollowed(msg)
	}

	if m.phase != picking {
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		return cmd
	}
	_, cmd := m.cmdBar.Update(msg)
	m.border.Focused = !m.cmdBar.IsFocussed()
	m.showPlugins()
	if m.cmdBar.IsFocussed() {
		return cmd
	}
	return tea.Batch(cmd, ktable.Update(&m.table, msg))
}

func (m *Model) onKey(msg tea.KeyPressMsg) (cmd tea.Cmd, handled bool) {
	switch {
	case keymap.Matches(msg, actionBack):
		switch {
		case m.phase == editing || m.phase == creating:
			// Connect is creating it, the outcome has to be seen
			return nil, true
		case m.phase == picking || m.created || m.unclear || m.plugins == nil:
			// without plugins there is nothing to return to, as when a connector is cloned
			return m.leave(), true
		}
		m.discard()
		return nil, true
	case m.phase == picking && keymap.Matches(msg, actionPick):
		return m.pick(), true
	case m.phase == reviewing && keymap.Matches(msg, actionCreate):
		return m.create(), true
	case m.phase != picking && keymap.Matches(msg, actionSecrets):
		m.showSecrets = !m.showSecrets
		return nil, true
	case m.phase != picking && keymap.Matches(msg, actionEdit):
		switch {
		case m.phase == finished && m.created:
			// the connectors are behind the config
			return tea.Batch(m.leave(), m.navigator.ToConnectorConfigPage(m.name, true)), true
		case m.phase == reviewing || (m.phase == finished && m.pending != ""):
			return m.openEditor(m.pending), true
		}
		return nil, true
	}
	return nil, false
}

// leave returns to the connectors, which are listed again when there can be a new one.
func (m *Model) leave() tea.Cmd {
	m.step.Start()
	m.cancel()
	return m.navigator.ToConnectorsPage(m.created || m.unclear)
}

// showPlugins puts the plugins that match the search in the table.
func (m *Model) showPlugins() {
	term := strings.ToLower(m.cmdBar.GetSearchTerm())
	m.shown = nil
	var rows []table.Row
	for _, p := range m.plugins {
		if strings.Contains(strings.ToLower(p.Class+" "+p.Type), term) {
			m.shown = append(m.shown, p)
			rows = append(rows, table.Row{p.Class, p.Type, p.Version})
		}
	}
	m.table.SetRows(rows)
	if m.table.Cursor() >= len(rows) || m.table.Cursor() < 0 {
		m.table.SetCursor(max(min(m.table.Cursor(), len(rows)-1), 0))
	}
}

func (m *Model) Title() string {
	if m.cloned != "" {
		return "Kafka Connect Clusters / " + m.clusterName + " / Clone " + m.cloned
	}
	return "Kafka Connect Clusters / " + m.clusterName + " / Create Connector"
}

// New creates the page and returns the command listing the plugins, or with cloned the one reading the config of
// that connector.
func New(
	navigator tabs.KConTabNavigator,
	kca ConnectAdmin,
	edit editor.Editor,
	clusterName string,
	cloned string,
) (*Model, tea.Cmd) {
	m := &Model{
		kca:         kca,
		editor:      edit,
		navigator:   navigator,
		clusterName: clusterName,
		cloned:      cloned,
		table:       ktable.NewDefaultTable(),
		vp:          viewport.New(),
		cmdBar: cmdbar.NewTableCmdsBar(
			cmdbar.NewSearchCmdBar("Search plugins by class or type"),
			cmdbar.NewNotifierCmdBar("kcon-create-page"),
			nil,
		),
	}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	m.vp.SoftWrap = true
	m.border = border.New(border.WithTitleFn(func() string {
		return border.KeyValueTitle("Installed Plugins", fmt.Sprintf("%d/%d", len(m.shown), len(m.plugins)), true)
	}))
	if cloned != "" {
		return m, m.openTemplate(func() (string, error) { return kca.CloneTemplate(cloned) })
	}
	return m, m.listPlugins()
}

func sorted(plugins []kcadmin.Plugin) []kcadmin.Plugin {
	slices.SortFunc(plugins, func(a, b kcadmin.Plugin) int {
		return strings.Compare(a.Class+" "+a.Version, b.Class+" "+b.Version)
	})
	return plugins
}
