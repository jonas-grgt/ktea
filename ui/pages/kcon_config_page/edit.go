package kcon_config_page

import (
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/kcadmin"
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

const (
	followTimeout = 10 * time.Second
	// followSteadyPolls is how many listings in a row the tasks have to be up, their restart can take a moment to begin.
	followSteadyPolls = 8
	// instantClose is how soon an editor returns when it does not wait for its window to be closed.
	instantClose = time.Second
)

var followInterval = 500 * time.Millisecond

type level int

const (
	success level = iota
	warning
	failure
)

// outcome is how an edit ended.
type outcome struct {
	level level
	title string
	// details are shown below the title, the config when empty
	details string
}

// BackgroundMsg is the result of a step of an edit, it has to reach the page also when another tab is viewed.
type BackgroundMsg interface{ background() }

type background struct{ id async.ReqID }

func (background) background() {}

type editedMsg struct {
	background
	text string
	err  error
	took time.Duration
}

type checkedMsg struct {
	background
	problems []kcadmin.ConfigProblem
	err      error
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
		return m.finish(failure, "Not applied, the editor failed", msg.err.Error()+"\n\nNothing was sent to Kafka Connect.")
	}
	m.pending = msg.text
	edited, err := kcadmin.ParseConfig(m.connector, msg.text)
	if err != nil {
		return m.finish(failure, "Not applied, the config is invalid", err.Error())
	}
	if edited == m.config {
		m.pending = ""
		title := "No changes, nothing was applied"
		if msg.took < instantClose {
			title += ". An editor with its own window has to wait for it, such as EDITOR=\"code --wait\""
		}
		return m.finish(warning, title, "")
	}
	if masked := kcadmin.MaskedSettings(edited); len(masked) > 0 {
		return m.finish(failure, "Not applied, Connect masked values that would be lost",
			"Fill in the real value of:\n\n"+strings.Join(masked, "\n"))
	}
	m.edited = edited
	m.changedMeanwhile = false
	m.setPhase(checking)
	id, kca := m.step.Start(), m.kca
	return func() tea.Msg {
		problems, err := kca.CheckConfig(edited)
		return checkedMsg{background{id}, problems, err}
	}
}

func (m *Model) onChecked(msg checkedMsg) tea.Cmd {
	if msg.err != nil {
		return m.finish(failure, "Not applied, the config could not be checked", msg.err.Error())
	}
	if len(msg.problems) > 0 {
		var details []string
		for _, p := range msg.problems {
			details = append(details, p.Setting+"\n    "+p.Message)
		}
		return m.finish(failure, fmt.Sprintf("Not applied, Connect found %s", count(len(msg.problems), "problem")),
			strings.Join(details, "\n\n"))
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
			return m.finish(warning, "Someone else already applied the same config", "")
		}
		// review it again, now against what it became
		m.changedMeanwhile = true
		m.setPhase(reviewing)
		return nil
	case errors.Is(msg.err, kcadmin.ErrMaybeApplied):
		// read it again on the next edit, it is not known what the config is
		m.pending = ""
		return m.finish(warning, "Unclear whether the config was applied, open it again to see", msg.err.Error())
	case msg.err != nil:
		return m.finish(failure, "Not applied, Connect refused the config", msg.err.Error())
	}

	m.config, m.pending = m.edited, ""
	m.setPhase(following)
	id, kca, ctx, name := m.step.Start(), m.kca, m.ctx, m.connector
	deadline := time.Now().Add(followTimeout)
	return func() tea.Msg {
		connectors, err := kcadmin.Follow(
			ctx, kca, name, kcadmin.WholeConnector, followSteadyPolls, followInterval, deadline)
		return followedMsg{background{id}, connectors, err}
	}
}

func (m *Model) onFollowed(msg followedMsg) tea.Cmd {
	if msg.err != nil {
		return m.finish(warning, "Applied, but the state of the tasks could not be read", msg.err.Error())
	}
	o := outcomeOf((*msg.connectors)[m.connector].Status)
	m.finish(o.level, o.title, o.details)
	return listed(msg.connectors)
}

// listed updates the connectors page with connectors.
func listed(connectors *kcadmin.Connectors) tea.Cmd {
	if connectors == nil {
		return nil
	}
	return func() tea.Msg { return kcadmin.ConnectorsListedMsg{Connectors: *connectors} }
}

// outcomeOf tells how the connector does with the config that was applied to it.
func outcomeOf(status kcadmin.ConnectorStatus) outcome {
	if status.Connector.State == "FAILED" {
		return outcome{failure, "Applied, but the connector failed", status.Connector.Trace}
	}
	running, failed, trace := 0, 0, ""
	for _, t := range status.Tasks {
		switch t.State {
		case "RUNNING":
			running++
		case "FAILED":
			failed++
			if trace == "" {
				trace = fmt.Sprintf("Task %d:\n%s", t.ID, t.Trace)
			}
		}
	}
	tasks := fmt.Sprintf("%d/%d tasks running", running, len(status.Tasks))
	switch {
	case failed > 0:
		return outcome{failure, fmt.Sprintf("Applied, but %s failed", count(failed, "task")), trace}
	case status.Connector.State != "RUNNING":
		return outcome{warning, "Applied, the connector is " + status.Connector.State, ""}
	case len(status.Tasks) == 0:
		return outcome{warning, "Applied, but there are no tasks yet", ""}
	case running < len(status.Tasks):
		return outcome{warning, fmt.Sprintf("Applied, %s after %s", tasks, followTimeout), ""}
	default:
		return outcome{success, "Applied, " + tasks, ""}
	}
}

func (m *Model) finish(l level, title, details string) tea.Cmd {
	m.outcome = outcome{l, title, details}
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

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
