// Package kcon_offsets_page shows how far a Kafka Connect connector is, and changes it.
package kcon_offsets_page

import (
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/banner"
	"github.com/jonas-grgt/ktea/ui/editor"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

var (
	actionBack    = keymap.Define("kcon_offsets.back", "kcon_offsets", "esc")
	actionCopy    = keymap.Define("kcon_offsets.copy", "kcon_offsets", "c")
	actionRefresh = keymap.Define("kcon_offsets.refresh", "kcon_offsets", "f5")
	actionEdit    = keymap.Define("kcon_offsets.edit", "kcon_offsets", "e")
	actionApply   = keymap.Define("kcon_offsets.apply", "kcon_offsets", "enter")
	actionStart   = keymap.Define("kcon_offsets.start", "kcon_offsets", "R")
)

// ConnectAdmin is what the page needs of Kafka Connect.
type ConnectAdmin interface {
	kcadmin.OffsetEditor
	kcadmin.ConnectorLister
}

type Model struct {
	kca         ConnectAdmin
	editor      editor.Editor
	clipWriter  clipper.Writer
	navigator   tabs.KConTabNavigator
	vp          viewport.Model
	clusterName string
	connector   string

	phase phase
	// step is what the page waits for, the results of earlier steps are dropped
	step async.Tracker
	// offsets is the JSON shown, empty until it is read
	offsets string
	// pending is the text as it was typed, kept until it is applied or discarded
	pending string
	// edited are the offsets in pending, changes is what differs, in count partitions
	edited  string
	changes string
	count   int

	// before is the state the connector had, it is brought back after the change
	before string
	// status is the last known one while the connector stops and starts
	status kcadmin.ConnectorStatus
	// connectors is the listing status is from
	connectors *kcadmin.Connectors
	since      time.Time
	deadline   time.Time
	// upPolls is how many listings in a row the tasks were running
	upPolls int
	// change is how changing the offsets ended, before the connector is started again
	change outcome
	// stopFailed is set when the connector did not stop, so nothing was changed
	stopFailed bool
	// stillStopped is set when the connector could not be started again
	stillStopped bool
	outcome      outcome
	notice       *outcome
}

// outcome is how a change ended.
type outcome struct {
	level banner.Level
	title string
	// details are shown below the title, the offsets when empty
	details string
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if result, ok := msg.(result); ok && m.step.Stale(result.step()) {
		return nil
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if cmd, handled := m.onKey(msg); handled {
			return cmd
		}
	case readMsg:
		return m.onRead(msg)
	case editedMsg:
		return m.onEdited(msg)
	case tickMsg:
		return m.onTick()
	case stopRequestedMsg:
		return m.onStopRequested(msg)
	case polledMsg:
		return m.onPolled(msg)
	case changedMsg:
		return m.onChanged(msg)
	case startRequestedMsg:
		return m.onStartRequested(msg)
	}
	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	return cmd
}

func (m *Model) onKey(msg tea.KeyPressMsg) (cmd tea.Cmd, handled bool) {
	switch {
	case keymap.Matches(msg, actionBack):
		switch {
		case m.phase == viewing:
			return m.navigator.ToConnectorsPage(false), true
		case m.phase == editing || m.changing():
			// the connector is stopped, it has to be started again first
			return nil, true
		case m.phase == finished && m.pending == "":
			// the offsets shown can be from before the change
			m.discard()
			return m.read(viewing), true
		}
		m.discard()
		return nil, true
	case keymap.Matches(msg, actionEdit):
		if m.phase == viewing || m.phase == reviewing || (m.phase == finished && !m.stillStopped) {
			return m.startEditing(), true
		}
		return nil, true
	case keymap.Matches(msg, actionApply):
		if m.phase == reviewing {
			return m.apply(), true
		}
		return nil, true
	case keymap.Matches(msg, actionStart):
		if m.phase == finished && m.stillStopped {
			return m.start(), true
		}
		return nil, true
	case keymap.Matches(msg, actionRefresh):
		if m.phase == viewing {
			return m.read(viewing), true
		}
		return nil, true
	case keymap.Matches(msg, actionCopy):
		if m.phase == viewing && m.offsets != "" {
			return m.copyOffsets(), true
		}
		return nil, true
	}
	return nil, false
}

func (m *Model) copyOffsets() tea.Cmd {
	m.notice = &outcome{level: banner.Success, title: "Offsets copied"}
	if err := m.clipWriter.Write(m.offsets); err != nil {
		m.notice = &outcome{level: banner.Failure, title: "Copy failed: " + err.Error()}
	}
	return nil
}

func (m *Model) Title() string {
	return "Kafka Connect Clusters / " + m.clusterName + " / " + m.connector + " / Offsets"
}

// New creates the page and returns the command reading the offsets of connector.
func New(
	navigator tabs.KConTabNavigator,
	kca ConnectAdmin,
	clipWriter clipper.Writer,
	edit editor.Editor,
	clusterName string,
	connector string,
) (*Model, tea.Cmd) {
	m := &Model{
		kca:         kca,
		editor:      edit,
		clipWriter:  clipWriter,
		navigator:   navigator,
		vp:          viewport.New(),
		clusterName: clusterName,
		connector:   connector,
	}
	m.vp.SoftWrap = true
	return m, m.read(viewing)
}
