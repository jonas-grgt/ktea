package kcon_create_page

import (
	"errors"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/ui/components/banner"
	"github.com/jonas-grgt/ktea/ui/connect"
	"github.com/jonas-grgt/ktea/ui/editor"
)

type phase int

const (
	// loading the plugins, or the settings of the picked one
	loading phase = iota
	// picking a plugin
	picking
	// editing in the editor of the user
	editing
	// checking the config with Connect
	checking
	// reviewing the config, before the connector is created
	reviewing
	// creating the connector
	creating
	// following how its tasks start
	following
	// finished, the outcome is shown until it is dismissed
	finished
)

var followInterval = 500 * time.Millisecond

// result is the result of a step.
type result interface{ step() async.ReqID }

// background is a tabs.KConBackgroundMsg, id is the step it is the result of.
type background struct{ id async.ReqID }

func (background) KConBackground()     {}
func (b background) step() async.ReqID { return b.id }

type pluginsMsg struct {
	background
	plugins []kcadmin.Plugin
	err     error
}

type templateMsg struct {
	background
	template string
	err      error
}

type editedMsg struct {
	background
	text string
	err  error
	took time.Duration
}

type checkedMsg struct {
	background
	check kcadmin.ConfigCheck
	err   error
}

type createdMsg struct {
	background
	err error
}

type followedMsg struct {
	background
	connectors *kcadmin.Connectors
	err        error
}

func (m *Model) listPlugins() tea.Cmd {
	m.setPhase(loading)
	id, kca := m.step.Start(), m.kca
	return func() tea.Msg {
		plugins, err := kca.ListPlugins()
		return pluginsMsg{background{id}, plugins, err}
	}
}

func (m *Model) onPlugins(msg pluginsMsg) tea.Cmd {
	if msg.err != nil {
		return m.finish(banner.Failure, "Unable to list the installed plugins", msg.err.Error())
	}
	m.plugins = append([]kcadmin.Plugin{}, sorted(msg.plugins)...)
	m.setPhase(picking)
	m.showPlugins()
	return nil
}

// pick opens a config to fill in for the selected plugin.
func (m *Model) pick() tea.Cmd {
	cursor := m.table.Cursor()
	if cursor < 0 || cursor >= len(m.shown) {
		return nil
	}
	kca, picked := m.kca, m.shown[cursor]
	version := ""
	if slices.ContainsFunc(m.plugins, func(p kcadmin.Plugin) bool {
		return p.Class == picked.Class && p.Version != picked.Version
	}) {
		// without it Connect uses the latest
		version = picked.Version
	}
	return m.openTemplate(func() (string, error) { return kca.ConfigTemplate(picked.Class, version) })
}

// openTemplate reads a config to fill in and opens it.
func (m *Model) openTemplate(read func() (string, error)) tea.Cmd {
	m.setPhase(loading)
	id := m.step.Start()
	return func() tea.Msg {
		template, err := read()
		return templateMsg{background{id}, template, err}
	}
}

func (m *Model) onTemplate(msg templateMsg) tea.Cmd {
	if msg.err != nil {
		if m.cloned != "" {
			return m.finish(banner.Failure, "Unable to read the config of "+m.cloned, msg.err.Error())
		}
		return m.finish(banner.Failure, "Unable to read the settings of the plugin", msg.err.Error())
	}
	m.template = msg.template
	return m.openEditor(m.template)
}

func (m *Model) openEditor(text string) tea.Cmd {
	m.setPhase(editing)
	id, opened := m.step.Start(), time.Now()
	return m.editor(text, func(edited string, err error) tea.Msg {
		return editedMsg{background{id}, edited, err, time.Since(opened)}
	})
}

func (m *Model) onEdited(msg editedMsg) tea.Cmd {
	if msg.err != nil {
		return m.finish(banner.Failure, "Not created, the editor failed", msg.err.Error())
	}
	if strings.TrimSpace(msg.text) == strings.TrimSpace(m.template) {
		m.pending = ""
		return m.finish(banner.Warning, "Nothing was filled in, nothing was created"+editor.WaitHint(msg.took), "")
	}
	m.pending = msg.text
	name, config, err := kcadmin.ParseNewConfig(msg.text)
	if err != nil {
		return m.finish(banner.Failure, "Not created, the config is invalid", err.Error())
	}
	if masked := kcadmin.MaskedSettings(config); len(masked) > 0 {
		return m.finish(banner.Failure, "Not created, some values are masked",
			"Fill in the real value of:\n\n"+strings.Join(masked, "\n"))
	}
	// it can be for another plugin now
	m.name, m.config, m.types = name, config, nil
	m.setPhase(checking)
	id, kca := m.step.Start(), m.kca
	return func() tea.Msg {
		check, err := kca.CheckConfig(config)
		return checkedMsg{background{id}, check, err}
	}
}

func (m *Model) onChecked(msg checkedMsg) tea.Cmd {
	if msg.err != nil {
		return m.finish(banner.Failure, "Not created, the config could not be checked", msg.err.Error())
	}
	m.types.Add(msg.check.Types)
	if len(msg.check.Problems) > 0 {
		return m.finishWith(connect.Refused("Not created", msg.check.Problems))
	}
	m.setPhase(reviewing)
	return nil
}

func (m *Model) create() tea.Cmd {
	m.setPhase(creating)
	id, kca, config := m.step.Start(), m.kca, m.config
	return func() tea.Msg {
		return createdMsg{background{id}, kca.CreateConnector(config)}
	}
}

func (m *Model) onCreated(msg createdMsg) tea.Cmd {
	switch {
	case errors.Is(msg.err, kcadmin.ErrMaybeApplied):
		// what was typed is kept: creating it again is safe, Connect refuses a connector that exists
		m.unclear = true
		return m.finish(banner.Warning, "Unclear whether "+m.name+" was created, the connectors show it", msg.err.Error())
	case msg.err != nil:
		return m.finish(banner.Failure, "Not created, Connect refused the connector", msg.err.Error())
	}

	m.created, m.pending = true, ""
	m.setPhase(following)
	id, kca, ctx, name := m.step.Start(), m.kca, m.ctx, m.name
	deadline := time.Now().Add(connect.FollowTimeout)
	return func() tea.Msg {
		connectors, err := kcadmin.Follow(
			ctx, kca, name, kcadmin.WholeConnector, connect.FollowSteadyPolls, followInterval, deadline)
		return followedMsg{background{id}, connectors, err}
	}
}

func (m *Model) onFollowed(msg followedMsg) tea.Cmd {
	if msg.err != nil {
		return m.finish(banner.Warning, "Created, but the state of the tasks could not be read", msg.err.Error())
	}
	m.finishWith(connect.Started("Created", (*msg.connectors)[m.name].Status))
	return connect.Listed(msg.connectors)
}

func (m *Model) finish(level banner.Level, title, details string) tea.Cmd {
	return m.finishWith(connect.Outcome{Level: level, Title: title, Details: details})
}

func (m *Model) finishWith(o connect.Outcome) tea.Cmd {
	m.outcome = o
	m.setPhase(finished)
	return nil
}

// discard returns to the plugins and drops what was typed and the step the page waits for.
func (m *Model) discard() {
	m.step.Start()
	m.pending, m.config = "", ""
	m.setPhase(picking)
}

func (m *Model) setPhase(p phase) {
	m.phase = p
	m.vp.GotoTop()
}
