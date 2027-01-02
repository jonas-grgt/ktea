// Package kcon_config_page shows and edits the configuration of a Kafka Connect connector.
package kcon_config_page

import (
	"context"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/connect"
	"github.com/jonas-grgt/ktea/ui/diff"
	"github.com/jonas-grgt/ktea/ui/editor"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

const notifierTag = "kcon-config-page"

var (
	actionBack    = keymap.Define("kcon_config.back", "kcon_config", "esc")
	actionCopy    = keymap.Define("kcon_config.copy", "kcon_config", "c")
	actionEdit    = keymap.Define("kcon_config.edit", "kcon_config", "e")
	actionApply   = keymap.Define("kcon_config.apply", "kcon_config", "enter")
	actionSecrets = keymap.Define("kcon_config.secrets", "kcon_config", "s")
)

// ConnectAdmin is what the page needs of Kafka Connect.
type ConnectAdmin interface {
	kcadmin.ConfigReader
	kcadmin.ConfigEditor
	kcadmin.ConnectorLister
}

type Model struct {
	notifier    *cmdbar.NotifierCmdBar
	vp          viewport.Model
	clusterName string
	connector   string
	// config is the JSON shown, empty until it is read
	config string
	// showSecrets is set to show the passwords in the config too
	showSecrets bool
	// types tell which settings are secret, those without one are hidden
	types connect.Types
	// typesOf is the config of which the types were asked last, empty to ask them again
	typesOf string
	// typesReq is the request for the types, which is pending while typesPending is set
	typesReq     async.Tracker
	typesPending bool
	typesErr     error
	// failed is set when the config could not be read, the notifier tells why
	failed     bool
	clipWriter clipper.Writer
	navigator  tabs.KConTabNavigator
	// req is the read the page waits for, the results of the page of another connector are dropped
	req async.Tracker

	kca    ConnectAdmin
	editor editor.Editor
	phase  phase
	// step is the step of the edit the page waits for, the result of a cancelled one is dropped
	step async.Tracker
	// pending is the text as it was typed, kept until it is applied or discarded
	pending string
	// edited is the config in pending
	edited string
	hunks  []diff.Hunk
	// changedMeanwhile is set when the config was changed by someone else since it was opened
	changedMeanwhile bool
	outcome          connect.Outcome
	// ctx ends following the tasks when the page is left
	ctx    context.Context
	cancel context.CancelFunc
}

// configCopiedMsg has hidden set when the copy has values that are not shown.
type configCopiedMsg struct{ hidden bool }

type copyErrMsg struct{ err error }

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if cmd, handled := m.onKey(msg); handled {
			return cmd
		}
	case editedMsg:
		if m.step.Stale(msg.id) {
			return nil
		}
		return m.onEdited(msg)
	case checkedMsg:
		if m.step.Stale(msg.id) {
			return nil
		}
		return m.onChecked(msg)
	case appliedMsg:
		if m.step.Stale(msg.id) {
			return nil
		}
		return m.onApplied(msg)
	case typesMsg:
		if m.typesReq.Stale(msg.id) {
			return nil
		}
		m.onTypes(msg)
		return nil
	case followedMsg:
		if m.step.Stale(msg.id) {
			// not waited for anymore, the connectors page still shows it
			return connect.Listed(msg.connectors)
		}
		return m.onFollowed(msg)
	case kcadmin.ConfigReadingStartedMsg:
		// also awaited when stale, so the read completes, its result is dropped below
		return msg.AwaitCompletion
	case kcadmin.ConfigReadMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
		m.config, m.failed = msg.Config, false
		m.notifier.Update(msg)
		if m.phase == opening {
			return tea.Batch(m.readTypes(), m.openEditor(m.config))
		}
		return m.readTypes()
	case kcadmin.ConfigReadingErrMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
		m.failed = m.config == ""
		m.setPhase(viewing)
	}

	_, _, notifierCmd := m.notifier.Update(msg)
	var vpCmd tea.Cmd
	m.vp, vpCmd = m.vp.Update(msg)
	return tea.Batch(notifierCmd, vpCmd)
}

func (m *Model) onKey(msg tea.KeyPressMsg) (cmd tea.Cmd, handled bool) {
	switch {
	case keymap.Matches(msg, actionBack):
		switch m.phase {
		case viewing:
			m.cancel()
			return m.navigator.ToConnectorsPage(false), true
		case editing, applying:
			// Connect is changing the config, the outcome has to be seen
		default:
			m.stopEditing()
		}
		return nil, true
	case keymap.Matches(msg, actionEdit):
		if m.phase == viewing || m.phase == reviewing || m.phase == finished {
			return m.startEditing(), true
		}
		return nil, true
	case keymap.Matches(msg, actionApply):
		if m.phase == reviewing {
			return m.apply(), true
		}
		return nil, true
	case keymap.Matches(msg, actionSecrets):
		if m.phase == viewing || m.phase == reviewing || m.phase == finished {
			m.showSecrets = !m.showSecrets
		}
		return nil, true
	case keymap.Matches(msg, actionCopy):
		if m.phase == viewing {
			return m.copyConfig(), true
		}
		return nil, true
	}
	return nil, false
}

func (m *Model) copyConfig() tea.Cmd {
	if m.config == "" {
		return nil
	}
	if err := m.clipWriter.Write(m.config); err != nil {
		return ui.PublishMsg(copyErrMsg{err})
	}
	return ui.PublishMsg(configCopiedMsg{m.hidesSecrets()})
}

func (m *Model) Title() string {
	return "Kafka Connect Clusters / " + m.clusterName + " / " + m.connector + " / Config"
}

// New creates the page and returns the command reading the config of connector, which is opened in the
// editor right away with startEditing.
func New(
	navigator tabs.KConTabNavigator,
	kca ConnectAdmin,
	clipWriter clipper.Writer,
	edit editor.Editor,
	clusterName string,
	connector string,
	startEditing bool,
) (*Model, tea.Cmd) {
	m := &Model{
		notifier:    newNotifier(),
		vp:          viewport.New(),
		clusterName: clusterName,
		connector:   connector,
		clipWriter:  clipWriter,
		navigator:   navigator,
		kca:         kca,
		editor:      edit,
	}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	// values such as queries can be much longer than a line
	m.vp.SoftWrap = true

	if startEditing {
		return m, m.startEditing()
	}
	return m, m.read()
}

// read starts reading the config, replacing the read the page waits for.
// It is tagged here, a Cmd runs on its own goroutine.
func (m *Model) read() tea.Cmd {
	id, kca, connector := m.req.Start(), m.kca, m.connector
	return func() tea.Msg {
		switch msg := kca.ReadConfig(connector).(type) {
		case kcadmin.ConfigReadingStartedMsg:
			msg.ReqID = id
			return msg
		case kcadmin.ConfigReadingErrMsg:
			msg.ReqID = id
			return msg
		default:
			return msg
		}
	}
}

// readTypes asks Connect for the types of the settings in the config, unless that was done already.
func (m *Model) readTypes() tea.Cmd {
	if m.typesOf == m.config {
		return nil
	}
	m.typesOf, m.typesPending, m.typesErr = m.config, true, nil
	id, kca, config := m.typesReq.Start(), m.kca, m.config
	return func() tea.Msg {
		check, err := kca.CheckConfig(config)
		return typesMsg{background{id}, check.Types, err}
	}
}

func (m *Model) onTypes(msg typesMsg) {
	m.typesPending, m.typesErr = false, msg.err
	if msg.err != nil {
		m.typesOf = ""
		return
	}
	m.types.Add(msg.types)
}

func newNotifier() *cmdbar.NotifierCmdBar {
	n := cmdbar.NewNotifierCmdBar(notifierTag)
	cmdbar.BindNotificationHandler(n, func(_ kcadmin.ConfigReadMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.Idle()
		return true, nil
	})
	cmdbar.BindNotificationHandler(n, func(msg kcadmin.ConfigReadingErrMsg, m *notifier.Model) (bool, tea.Cmd) {
		return true, m.ShowErrorMsg("Unable to read config", msg.Err)
	})
	cmdbar.BindNotificationHandler(n, func(msg configCopiedMsg, m *notifier.Model) (bool, tea.Cmd) {
		text := "Config copied"
		if msg.hidden {
			text += ", with the values that are hidden here"
		}
		m.ShowSuccessMsg(text)
		return true, m.AutoHideCmd(notifierTag)
	})
	cmdbar.BindNotificationHandler(n, func(msg copyErrMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowErrorMsg("Copy failed", msg.err)
		return true, m.AutoHideCmd(notifierTag)
	})
	return n
}
