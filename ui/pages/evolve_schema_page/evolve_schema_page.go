// Package evolve_schema_page registers a new version of a subject, after the registry checked it and the user saw
// how it differs from the latest version.
package evolve_schema_page

import (
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"context"
	"errors"
	"fmt"
	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/confirm"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/diff"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"slices"
	"strings"
	"time"
)

var (
	actionCheck    = keymap.Define("evolve_schema.check", "evolve_schema", "ctrl+s")
	actionConfirm  = keymap.Define("evolve_schema.confirm", "evolve_schema", "enter", "y")
	actionEdit     = keymap.Define("evolve_schema.edit", "evolve_schema", "e")
	actionRecheck  = keymap.Define("evolve_schema.recheck", "evolve_schema", "r")
	actionTop      = keymap.Define("evolve_schema.top", "evolve_schema", "g", "home")
	actionBottom   = keymap.Define("evolve_schema.bottom", "evolve_schema", "G", "end")
	actionBack     = keymap.Define("evolve_schema.back", "evolve_schema", "esc")
	actionUp       = keymap.Define("evolve_schema.up", "evolve_schema", "up", "k")
	actionDown     = keymap.Define("evolve_schema.down", "evolve_schema", "down", "j")
	actionPageUp   = keymap.Define("evolve_schema.page_up", "evolve_schema", "pgup", "b")
	actionPageDown = keymap.Define("evolve_schema.page_down", "evolve_schema", "pgdown", "f", "space")
)

// leaveDelay is how long the registered schema is shown before the page is left.
var leaveDelay = 1500 * time.Millisecond

type phase int

const (
	// editing the schema, nothing is asked of the registry
	editing phase = iota
	// checking the schema with the registry
	checking
	// previewing what the registry said and how the schema differs from the latest version
	previewing
	// submitting the schema to the registry
	submitting
	// done, the schema is registered
	done
)

// maxNotification is how long a failure is in the notification bar, the preview and the editor have all of it.
const maxNotification = 160

// leaveMsg ends the page after a schema was registered.
type leaveMsg struct{}

// backMsg leaves the page without registering, after the user confirmed to discard what they typed.
type backMsg struct{}

type Model struct {
	evolver   sradmin.SchemaEvolver
	navigator tabs.SrTabNavigator
	ktx       *kontext.ProgramKtx
	details   tabs.EvolveSchemaPageDetails
	cmdBar    *cmdbar.NotifierCmdBar
	confirm   *confirm.Model

	phase phase
	// schemaType is the type of the schema, empty as long as it is not known. The registry tells it with the check.
	schemaType string
	// initial is what the editor started with, to know whether the user changed anything.
	initial string
	editor  textarea.Model
	// problem is why the schema cannot be checked, shown above the editor.
	problem string

	// req is the check or registration the page waits for, the results of earlier ones are dropped.
	req async.Tracker
	// cancel stops the check the page waits for.
	cancel context.CancelFunc

	check   *sradmin.EvolutionCheck
	preview preview
	// notice explains why the preview changed under the user's eyes.
	notice string
	// failure is why the last registration failed, shown in the preview.
	failure string
	evolved *sradmin.SchemaEvolvedMsg
	vp      viewport.Model
	// rows are the lines of the preview, wrapped for rowsWidth.
	rows      []string
	rowsWidth int
}

// preview is the candidate set against the latest version.
type preview struct {
	hunks []diff.Hunk
	// lines is the candidate, for a subject that has no latest version to compare with.
	lines          []string
	added, removed int
	// unchanged is set when the candidate is the latest version, apart from its formatting.
	unchanged bool
	// formattingOnly is set when it is not the same text, but the same schema.
	formattingOnly bool
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	// drop the results of what the page does not wait for anymore
	switch msg := msg.(type) {
	case sradmin.EvolutionCheckStartedMsg:
		if m.req.Stale(msg.ReqID) {
			// still awaited, so the check ends, its result is dropped below
			msg.Cancel()
			return msg.AwaitCompletion
		}
		m.cancel = msg.Cancel
	case sradmin.SchemaEvolutionStartedMsg:
		if m.req.Stale(msg.ReqID) {
			return msg.AwaitCompletion
		}
	case sradmin.EvolutionCheckedMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	case sradmin.EvolutionCheckErrMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	case sradmin.SchemaEvolvedMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	case sradmin.SchemaEvolutionBaseMovedMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	case sradmin.SchemaEvolutionErrMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	}

	if cmd, ok := m.confirm.Intercept(msg); ok {
		return cmd
	}

	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if m.phase != checking && m.phase != submitting {
			m.cmdBar.Notifier.Idle()
		}
		return tea.Batch(m.onKey(msg), m.notify(msg))
	case sradmin.EvolutionCheckStartedMsg:
		cmds = append(cmds, msg.AwaitCompletion)
	case sradmin.SchemaEvolutionStartedMsg:
		cmds = append(cmds, msg.AwaitCompletion)
	case sradmin.EvolutionCheckedMsg:
		m.onChecked(msg.Check)
	case sradmin.EvolutionCheckErrMsg:
		if errors.Is(msg.Err, context.Canceled) {
			break
		}
		m.phase = editing
		if sradmin.IsKind(msg.Err, sradmin.ErrInvalidSchema) {
			m.problem = msg.Err.Error()
		}
		cmds = append(cmds, m.focusEditor())
	case sradmin.SchemaEvolvedMsg:
		m.phase = done
		m.evolved = &msg
		m.failure = ""
		cmds = append(cmds, tea.Tick(leaveDelay, func(time.Time) tea.Msg { return leaveMsg{} }))
	case sradmin.SchemaEvolutionBaseMovedMsg:
		m.onChecked(msg.Check)
		m.notice = fmt.Sprintf("Version %d was registered by someone else. The preview is refreshed, check it and confirm again.", baseVersion(&msg.Check))
		if msg.Check.NewSubject {
			m.notice = "The subject was deleted by someone else. The preview is refreshed, check it and confirm again."
		}
	case sradmin.SchemaEvolutionErrMsg:
		cmds = append(cmds, m.onSubmitFailed(msg))
	case submitMsg:
		cmds = append(cmds, m.startSubmit())
	case backMsg:
		return m.navigator.BackFromEvolveSchemaPage()
	case leaveMsg:
		if m.phase == done {
			return m.leave()
		}
	}

	cmds = append(cmds, m.notify(msg))

	switch m.phase {
	case editing:
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(msg)
		cmds = append(cmds, cmd)
	case previewing:
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(msg)
		cmds = append(cmds, cmd)
	}

	return tea.Batch(cmds...)
}

func (m *Model) notify(msg tea.Msg) tea.Cmd {
	_, _, cmd := m.cmdBar.Update(msg)
	return cmd
}

func (m *Model) onKey(msg tea.KeyPressMsg) tea.Cmd {
	switch m.phase {
	case editing:
		switch {
		case keymap.Matches(msg, actionCheck):
			return m.startCheck()
		case keymap.Matches(msg, actionBack):
			return m.back()
		}
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(msg)
		return cmd
	case checking:
		if keymap.Matches(msg, actionBack) {
			return m.cancelCheck()
		}
	case previewing:
		switch {
		case keymap.Matches(msg, actionConfirm):
			return m.confirmSubmit()
		case keymap.Matches(msg, actionEdit), keymap.Matches(msg, actionBack):
			m.phase = editing
			m.notice, m.failure = "", ""
			return m.focusEditor()
		case keymap.Matches(msg, actionRecheck):
			return m.startCheck()
		case keymap.Matches(msg, actionTop):
			m.vp.GotoTop()
		case keymap.Matches(msg, actionBottom):
			m.vp.GotoBottom()
		case keymap.Matches(msg, actionUp):
			m.vp.ScrollUp(1)
		case keymap.Matches(msg, actionDown):
			m.vp.ScrollDown(1)
		case keymap.Matches(msg, actionPageUp):
			m.vp.PageUp()
		case keymap.Matches(msg, actionPageDown):
			m.vp.PageDown()
		}
	case done:
		return m.leave()
	}
	return nil
}

// back leaves the page, after the user confirmed that what they typed is dropped.
func (m *Model) back() tea.Cmd {
	if m.editor.Value() == m.initial {
		return m.navigator.BackFromEvolveSchemaPage()
	}
	m.confirm.OpenWithAction(
		"Discard Changes",
		"Leave without checking and registering the schema you typed?",
		"Discard",
		func() tea.Msg { return backMsg{} },
	)
	return nil
}

func (m *Model) focusEditor() tea.Cmd {
	return m.editor.Focus()
}

// startCheck asks the registry about the schema in the editor. A schema that cannot be right is not sent.
func (m *Model) startCheck() tea.Cmd {
	text := m.editor.Value()
	if err := sradmin.ValidateSchemaText(text, m.schemaType); err != nil {
		m.phase = editing
		m.problem = err.Error()
		m.notice, m.failure = "", ""
		m.cmdBar.Notifier.ShowErrorMsg("Schema is not valid", err)
		return m.focusEditor()
	}

	m.phase = checking
	m.problem, m.notice, m.failure = "", "", ""
	m.editor.Blur()
	id := m.req.Start()
	evolver := m.evolver
	req := sradmin.EvolutionRequest{Subject: m.details.Subject.Name, Schema: text, Type: m.schemaType}
	return func() tea.Msg {
		msg := evolver.CheckEvolution(req)
		if started, ok := msg.(sradmin.EvolutionCheckStartedMsg); ok {
			started.ReqID = id
			return started
		}
		return msg
	}
}

// cancelCheck stops waiting for the check and returns to editing, what the check finds out is dropped.
func (m *Model) cancelCheck() tea.Cmd {
	m.req.Start()
	if m.cancel != nil {
		m.cancel()
	}
	m.phase = editing
	m.cmdBar.Notifier.Idle()
	return m.focusEditor()
}

func (m *Model) onChecked(check sradmin.EvolutionCheck) {
	m.check = &check
	m.schemaType = check.Type
	m.notice, m.failure = "", ""
	m.phase = previewing
	m.preview = newPreview(check)
	m.rows, m.rowsWidth = nil, 0
	m.vp.GotoTop()
}

func newPreview(check sradmin.EvolutionCheck) preview {
	candidate := ui.FormatSchema(check.Candidate, check.Type)
	if check.Base == nil {
		return preview{lines: lines(candidate)}
	}
	base := ui.FormatSchema(check.Base.Value, check.Type)
	hunks := diff.Lines(base, candidate)
	added, removed := diff.Counts(hunks)
	return preview{
		hunks:          hunks,
		added:          added,
		removed:        removed,
		unchanged:      len(hunks) == 0,
		formattingOnly: len(hunks) == 0 && check.Candidate != check.Base.Value,
	}
}

func lines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// blocked is why the previewed schema cannot be registered, empty when it can.
func (m *Model) blocked() string {
	switch {
	case m.check == nil:
		return "nothing was checked"
	case m.preview.unchanged:
		return fmt.Sprintf("there are no changes compared to version %d", m.check.Base.Version)
	case readOnly(m.check.Mode):
		return fmt.Sprintf("the schema registry is in %s mode", m.check.Mode)
	case m.check.NewSubject, m.check.CompatibilityUnsupported:
		return ""
	case !m.check.CompatibilityKnown:
		return "the registry did not say whether it is compatible"
	case !m.check.Compatible:
		return "the schema is not compatible"
	}
	return ""
}

func readOnly(mode string) bool {
	switch mode {
	case sradmin.ModeReadOnly, sradmin.ModeReadOnlyOver, sradmin.ModeImport:
		return true
	}
	return false
}

// confirmSubmit registers the previewed schema, after a confirmation when the registry could not verify it.
func (m *Model) confirmSubmit() tea.Cmd {
	if reason := m.blocked(); reason != "" {
		m.cmdBar.Notifier.ShowErrorMsg("Cannot register", errors.New(reason))
		return nil
	}
	if m.check.CompatibilityUnsupported {
		m.confirm.OpenWithAction(
			"Register Unverified Schema",
			"This schema registry cannot check compatibility. Register the schema without it being verified?",
			"Register",
			func() tea.Msg { return submitMsg{} },
		)
		return nil
	}
	return m.startSubmit()
}

// submitMsg starts the registration once the user confirmed it.
type submitMsg struct{}

func (m *Model) startSubmit() tea.Cmd {
	if m.phase != previewing {
		return nil
	}
	m.phase = submitting
	m.failure = ""
	id := m.req.Start()
	evolver := m.evolver
	req := sradmin.EvolutionRequest{
		Subject:     m.details.Subject.Name,
		Schema:      m.check.Candidate,
		Type:        m.check.Type,
		Previewed:   true,
		BaseVersion: baseVersion(m.check),
		BaseID:      baseID(m.check),
	}
	return func() tea.Msg {
		msg := evolver.EvolveSchema(req)
		if started, ok := msg.(sradmin.SchemaEvolutionStartedMsg); ok {
			started.ReqID = id
			return started
		}
		return msg
	}
}

func baseVersion(check *sradmin.EvolutionCheck) int {
	if check.Base == nil {
		return 0
	}
	return check.Base.Version
}

func baseID(check *sradmin.EvolutionCheck) string {
	if check.Base == nil {
		return ""
	}
	return check.Base.Id
}

// onSubmitFailed returns to the preview, with why the registration failed.
func (m *Model) onSubmitFailed(msg sradmin.SchemaEvolutionErrMsg) tea.Cmd {
	m.phase = previewing
	m.failure = msg.Err.Error()
	switch {
	case msg.MaybeRegistered:
		m.failure += ". The schema may have been registered anyway, check again to find out."
	case sradmin.IsKind(msg.Err, sradmin.ErrIncompatible):
		// the registry has a different opinion than the check had, e.g. the level changed
		m.failure += ". Checking the schema again."
		return m.startCheck()
	case sradmin.IsKind(msg.Err, sradmin.ErrReadOnly):
		check := *m.check
		check.Mode = sradmin.ModeReadOnly
		m.check = &check
	case sradmin.IsKind(msg.Err, sradmin.ErrForbidden):
		m.failure = fmt.Sprintf("not authorised to register in %s: %s", m.details.Subject.Name, msg.Err)
	}
	return nil
}

// leave returns to the page of the subject, which then lists the new version.
func (m *Model) leave() tea.Cmd {
	if m.evolved == nil {
		return m.navigator.BackFromEvolveSchemaPage()
	}
	subject := m.details.Subject
	if m.evolved.Version > 0 && (len(subject.Versions) > 0 || m.check.NewSubject) {
		subject.Versions = append(slices.Clone(subject.Versions), m.evolved.Version)
		return m.navigator.ToSchemaDetailsPage(subject)
	}
	return m.navigator.ToSubjectsPage(true)
}

// brief is err in a line, the notification bar is not the place for what a registry has to say about a schema.
func brief(err error) error {
	text, _, _ := strings.Cut(err.Error(), "\n")
	if runes := []rune(text); len(runes) > maxNotification {
		text = string(runes[:maxNotification-3]) + "..."
	}
	return errors.New(text)
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	if m.confirm.IsOpen() {
		return m.confirm.Shortcuts()
	}
	switch m.phase {
	case editing:
		return []statusbar.Shortcut{
			{Name: "Check", Keybinding: keymap.Hint(actionCheck)},
			{Name: "Go Back", Keybinding: keymap.Hint(actionBack)},
		}
	case checking:
		return []statusbar.Shortcut{
			{Name: "Cancel", Keybinding: keymap.Hint(actionBack)},
		}
	case previewing:
		var shortcuts []statusbar.Shortcut
		if m.blocked() == "" {
			shortcuts = append(shortcuts, statusbar.Shortcut{Name: "Register", Keybinding: keymap.Hint(actionConfirm)})
		}
		return append(shortcuts,
			statusbar.Shortcut{Name: "Edit", Keybinding: keymap.Hint(actionEdit) + "/" + keymap.Hint(actionBack)},
			statusbar.Shortcut{Name: "Check Again", Keybinding: keymap.Hint(actionRecheck)},
			statusbar.Shortcut{Name: "Scroll", Keybinding: keymap.Hints(actionUp, actionDown)},
			statusbar.Shortcut{Name: "Top/Bottom", Keybinding: keymap.Hints(actionTop, actionBottom)},
		)
	case done:
		return []statusbar.Shortcut{{Name: "Continue", Keybinding: keymap.Hint(actionConfirm)}}
	}
	return nil
}

func (m *Model) Title() string {
	return "Subjects / " + m.details.Subject.Name + " / Evolve"
}

func New(
	evolver sradmin.SchemaEvolver,
	ktx *kontext.ProgramKtx,
	navigator tabs.SrTabNavigator,
	details tabs.EvolveSchemaPageDetails,
) (*Model, tea.Cmd) {
	editor := textarea.New()
	editor.Prompt = ""
	editor.ShowLineNumbers = true
	editor.CharLimit = sradmin.MaxSchemaSize
	editor.MaxHeight = 0
	editorStyles := textarea.DefaultStyles(styles.Current.IsDark)
	editorStyles.Cursor.Blink = false
	editor.SetStyles(editorStyles)
	editor.SetValue(details.Schema)
	editor.MoveToBegin()

	model := &Model{
		evolver:    evolver,
		navigator:  navigator,
		ktx:        ktx,
		details:    details,
		confirm:    confirm.New(),
		editor:     editor,
		initial:    details.Schema,
		schemaType: details.Type,
		vp:         viewport.New(),
	}
	// the keys of the preview are the actions of the page
	model.vp.KeyMap = viewport.KeyMap{}

	bar := cmdbar.NewNotifierCmdBar("evolve-schema-page")
	cmdbar.BindNotificationHandler(bar, func(msg sradmin.EvolutionCheckStartedMsg, m *notifier.Model) (bool, tea.Cmd) {
		return true, m.SpinWithLoadingMsg("Checking compatibility")
	})
	cmdbar.BindNotificationHandler(bar, func(msg sradmin.SchemaEvolutionStartedMsg, m *notifier.Model) (bool, tea.Cmd) {
		return true, m.SpinWithLoadingMsg("Registering schema")
	})
	cmdbar.BindNotificationHandler(bar, func(msg sradmin.EvolutionCheckedMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.Idle()
		return false, nil
	})
	cmdbar.BindNotificationHandler(bar, func(msg sradmin.EvolutionCheckErrMsg, m *notifier.Model) (bool, tea.Cmd) {
		if errors.Is(msg.Err, context.Canceled) {
			m.Idle()
			return false, nil
		}
		return true, m.ShowErrorMsg("Schema check failed", brief(msg.Err))
	})
	cmdbar.BindNotificationHandler(bar, func(msg sradmin.SchemaEvolvedMsg, m *notifier.Model) (bool, tea.Cmd) {
		text := fmt.Sprintf("Schema registered as version %d (id %d)", msg.Version, msg.Id)
		if msg.Version == 0 {
			text = fmt.Sprintf("Schema registered (id %d)", msg.Id)
		}
		if msg.Recovered {
			text += ", the registry took long to answer"
		}
		return true, m.ShowSuccessMsg(text)
	})
	cmdbar.BindNotificationHandler(bar, func(msg sradmin.SchemaEvolutionBaseMovedMsg, m *notifier.Model) (bool, tea.Cmd) {
		return true, m.ShowErrorMsg("Schema not registered", errors.New("the latest version changed, the preview is refreshed"))
	})
	cmdbar.BindNotificationHandler(bar, func(msg sradmin.SchemaEvolutionErrMsg, m *notifier.Model) (bool, tea.Cmd) {
		return true, m.ShowErrorMsg("Registering the schema failed", brief(msg.Err))
	})
	cmdbar.BindNotificationHandler(bar, func(msg notifier.HideNotificationMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.Idle()
		return true, nil
	})
	model.cmdBar = bar

	if details.Check {
		return model, model.startCheck()
	}
	return model, model.focusEditor()
}
