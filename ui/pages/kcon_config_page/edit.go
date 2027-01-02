package kcon_config_page

import (
	"errors"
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
	// viewing the config
	viewing phase = iota
	// opening reads the config again, to edit what it is now
	opening
	// editing in the editor of the user
	editing
	// checking the edited config with Connect
	checking
	// reviewing the difference with the current config, before it is applied
	reviewing
	// applying the config
	applying
	// following how the tasks start with the applied config
	following
	// finished, the outcome is shown until it is dismissed
	finished
)

var followInterval = 500 * time.Millisecond

// background is a tabs.KConBackgroundMsg, id is the step it is the result of.
type background struct{ id async.ReqID }

func (background) KConBackground() {}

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

// typesMsg has the types of the settings in the config that is shown.
type typesMsg struct {
	background
	types map[string]string
	err   error
}

type appliedMsg struct {
	background
	err error
}

type followedMsg struct {
	background
	connectors *kcadmin.Connectors
	err        error
}

// startEditing reads the config again and opens it, or continues with the text that was not applied.
func (m *Model) startEditing() tea.Cmd {
	if m.pending != "" {
		return m.openEditor(m.pending)
	}
	m.setPhase(opening)
	return m.read()
}

func (m *Model) openEditor(text string) tea.Cmd {
	m.setPhase(editing)
	id := m.step.Start()
	opened := time.Now()
	return m.editor(text, func(edited string, err error) tea.Msg {
		return editedMsg{background{id}, edited, err, time.Since(opened)}
	})
}

func (m *Model) onEdited(msg editedMsg) tea.Cmd {
	if msg.err != nil {
		return m.finish(banner.Failure, "Not applied, the editor failed", msg.err.Error()+"\n\nNothing was sent to Kafka Connect.")
	}
	m.pending = msg.text
	edited, err := kcadmin.ParseConfig(m.connector, msg.text)
	if err != nil {
		return m.finish(banner.Failure, "Not applied, the config is invalid", err.Error())
	}
	if edited == m.config {
		m.pending = ""
		return m.finish(banner.Warning, "No changes, nothing was applied"+editor.WaitHint(msg.took), "")
	}
	if masked := kcadmin.MaskedSettings(edited); len(masked) > 0 {
		return m.finish(banner.Failure, "Not applied, Connect masked values that would be lost",
			"Fill in the real value of:\n\n"+strings.Join(masked, "\n"))
	}
	m.edited = edited
	m.changedMeanwhile = false
	m.setPhase(checking)
	id, kca := m.step.Start(), m.kca
	return func() tea.Msg {
		check, err := kca.CheckConfig(edited)
		return checkedMsg{background{id}, check, err}
	}
}

func (m *Model) onChecked(msg checkedMsg) tea.Cmd {
	if msg.err != nil {
		return m.finish(banner.Failure, "Not applied, the config could not be checked", msg.err.Error())
	}
	m.types.Add(msg.check.Types)
	if len(msg.check.Problems) > 0 {
		return m.finishWith(connect.Refused("Not applied", msg.check.Problems))
	}
	m.setPhase(reviewing)
	return nil
}

func (m *Model) apply() tea.Cmd {
	m.setPhase(applying)
	id, kca := m.step.Start(), m.kca
	name, base, edited := m.connector, m.config, m.edited
	return func() tea.Msg {
		return appliedMsg{background{id}, kca.ApplyConfig(name, base, edited)}
	}
}

func (m *Model) onApplied(msg appliedMsg) tea.Cmd {
	var changed *kcadmin.ConfigChangedError
	switch {
	case errors.As(msg.err, &changed):
		m.config = changed.Current
		if m.config == m.edited {
			m.pending = ""
			return m.finish(banner.Warning, "Someone else already applied the same config", "")
		}
		// review it again, now against what it became
		m.changedMeanwhile = true
		m.setPhase(reviewing)
		return nil
	case errors.Is(msg.err, kcadmin.ErrMaybeApplied):
		// read it again on the next edit, it is not known what the config is
		m.pending = ""
		return m.finish(banner.Warning, "Unclear whether the config was applied, open it again to see", msg.err.Error())
	case msg.err != nil:
		return m.finish(banner.Failure, "Not applied, Connect refused the config", msg.err.Error())
	}

	m.config, m.pending = m.edited, ""
	m.setPhase(following)
	id, kca, ctx, name := m.step.Start(), m.kca, m.ctx, m.connector
	deadline := time.Now().Add(connect.FollowTimeout)
	return func() tea.Msg {
		connectors, err := kcadmin.Follow(
			ctx, kca, name, kcadmin.WholeConnector, connect.FollowSteadyPolls, followInterval, deadline)
		return followedMsg{background{id}, connectors, err}
	}
}

func (m *Model) onFollowed(msg followedMsg) tea.Cmd {
	if msg.err != nil {
		return m.finish(banner.Warning, "Applied, but the state of the tasks could not be read", msg.err.Error())
	}
	m.finishWith(connect.Started("Applied", (*msg.connectors)[m.connector].Status))
	return connect.Listed(msg.connectors)
}

func (m *Model) finish(l banner.Level, title, details string) tea.Cmd {
	return m.finishWith(connect.Outcome{Level: l, Title: title, Details: details})
}

func (m *Model) finishWith(o connect.Outcome) tea.Cmd {
	m.outcome = o
	m.setPhase(finished)
	return nil
}

// stopEditing returns to the config and drops the edit and its pending step.
func (m *Model) stopEditing() {
	m.step.Start()
	m.pending = ""
	m.setPhase(viewing)
}

func (m *Model) setPhase(p phase) {
	m.phase = p
	m.vp.GotoTop()
}
