// Package cgroups_reset_page is the wizard that resets the offsets of a consumer group:
// check the group, pick topics and a target, preview, confirm and apply.
package cgroups_reset_page

import (
	"errors"
	"fmt"
	"image/color"
	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	lg "charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	actionBack     = keymap.Define("cgroup_reset.back", "cgroup_reset", "esc")
	actionContinue = keymap.Define("cgroup_reset.continue", "cgroup_reset", "enter")
	actionRefresh  = keymap.Define("cgroup_reset.refresh", "cgroup_reset", "f5")
	actionCopy     = keymap.Define("cgroup_reset.copy", "cgroup_reset", "c")
)

type step int

const (
	stepInspecting step = iota
	stepBlocked
	stepScope
	stepTopics
	stepTarget
	stepValue
	stepPlanning
	stepPreview
	stepConfirm
	stepApplying
	stepResult
)

type scope int

const (
	allTopics scope = iota
	selectedTopics
)

type target int

const (
	toEarliest target = iota
	toLatest
	toTimestamp
	toDurationAgo
	toShift
	toOffset
)

type Model struct {
	resetter  kadmin.OffsetResetter
	navigator tabs.CGroupsTabNavigator
	clip      clipper.Writer
	group     string
	now       func() time.Time

	step step
	// req is the request the page waits for, the results of older ones are dropped
	req      async.Tracker
	notifier *notifier.Model

	inspected *kadmin.GroupInspectedMsg
	// topics are those with committed offsets
	topics []string

	scope  scope
	chosen []string
	target target
	// input is the value of targets that need one
	input string

	form        *huh.Form
	topicsField *huh.MultiSelect[string]
	confirm     *huh.Confirm
	typed       string
	answer      bool

	plan kadmin.ResetPlan
	// label describes the target of the plan
	label    string
	outcomes []kadmin.ResetOutcome
	table    table.Model

	// err is what stopped the user from continuing, info what they should know
	err  string
	info string
}

// New opens the wizard and starts checking the group. preselected is a topic to select, "" for none.
func New(
	resetter kadmin.OffsetResetter,
	group string,
	preselected string,
	clip clipper.Writer,
	navigator tabs.CGroupsTabNavigator,
) (*Model, tea.Cmd) {
	m := &Model{
		resetter:  resetter,
		navigator: navigator,
		clip:      clip,
		group:     group,
		now:       time.Now,
		notifier:  notifier.New(),
		table:     ktable.NewDefaultTable(),
	}
	if preselected != "" {
		m.scope, m.chosen = selectedTopics, []string{preselected}
	}
	return m, m.inspect()
}

func (m *Model) loading() bool {
	return m.step == stepInspecting || m.step == stepPlanning || m.step == stepApplying
}

func (m *Model) loadingMsg() string {
	switch m.step {
	case stepInspecting:
		return "Checking the group"
	case stepPlanning:
		return "Working out the new offsets"
	default:
		return "Resetting the offsets, please wait"
	}
}

func (m *Model) spin() tea.Cmd {
	return m.notifier.SpinWithLoadingMsg(m.loadingMsg())
}

// request tags the Started message of a call with a new ReqID.
func (m *Model) request(call func() tea.Msg) tea.Cmd {
	id := m.req.Start()
	return tea.Batch(m.spin(), func() tea.Msg {
		switch msg := call().(type) {
		case kadmin.GroupInspectionStartedMsg:
			msg.ReqID = id
			return msg
		case kadmin.ResetPlanStartedMsg:
			msg.ReqID = id
			return msg
		case kadmin.ResetApplyStartedMsg:
			msg.ReqID = id
			return msg
		default:
			return msg
		}
	})
}

func (m *Model) inspect() tea.Cmd {
	m.step, m.inspected, m.err = stepInspecting, nil, ""
	resetter, group := m.resetter, m.group
	return m.request(func() tea.Msg { return resetter.InspectGroup(group) })
}

func (m *Model) preview() tea.Cmd {
	m.step, m.err = stepPlanning, ""
	resetter, group, topics, strategy := m.resetter, m.group, m.chosenTopics(), m.plan.Strategy
	return m.request(func() tea.Msg { return resetter.PlanOffsetReset(group, topics, strategy) })
}

func (m *Model) apply() tea.Cmd {
	m.step, m.err, m.info = stepApplying, "", ""
	resetter, plan := m.resetter, m.plan
	return m.request(func() tea.Msg { return resetter.ApplyOffsetReset(plan) })
}

func (m *Model) chosenTopics() []string {
	if m.scope == allTopics {
		return slices.Clone(m.topics)
	}
	return slices.Clone(m.chosen)
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case kadmin.GroupInspectionStartedMsg:
		return msg.AwaitCompletion
	case kadmin.ResetPlanStartedMsg:
		return msg.AwaitCompletion
	case kadmin.ResetApplyStartedMsg:
		return msg.AwaitCompletion
	case kadmin.GroupInspectedMsg:
		if m.req.Stale(msg.ReqID) || m.step != stepInspecting {
			return nil
		}
		m.onInspected(msg)
		return nil
	case kadmin.ResetPlannedMsg:
		if m.req.Stale(msg.ReqID) || m.step != stepPlanning {
			return nil
		}
		m.onPlanned(msg)
		return nil
	case kadmin.ResetAppliedMsg:
		if m.req.Stale(msg.ReqID) || m.step != stepApplying {
			return nil
		}
		return m.onApplied(msg)
	case spinner.TickMsg:
		return m.notifier.Update(msg)
	case ui.RegainedFocusMsg:
		// the spinner stopped ticking while the page was not on screen
		if m.loading() {
			return m.spin()
		}
		return nil
	case tea.KeyPressMsg:
		return m.keyPressed(msg)
	case tea.MouseMsg:
		if m.step == stepPreview || m.step == stepResult {
			return ktable.Update(&m.table, msg)
		}
		return nil
	}
	return m.updateFields(msg)
}

// updateFields passes on what the fields send themselves, e.g. the blinking of a cursor.
func (m *Model) updateFields(msg tea.Msg) tea.Cmd {
	switch m.step {
	case stepScope, stepTopics, stepTarget, stepValue:
		return m.updateForm(msg)
	case stepConfirm:
		if m.typedConfirmation() {
			return m.updateForm(msg)
		}
	}
	return nil
}

func (m *Model) updateForm(msg tea.Msg) tea.Cmd {
	form, cmd := m.form.Update(msg)
	if f, ok := form.(*huh.Form); ok {
		m.form = f
	}
	return cmd
}

func (m *Model) filtering() bool {
	switch m.step {
	case stepScope, stepTopics, stepTarget:
		f, ok := m.form.GetFocusedField().(interface{ GetFiltering() bool })
		return ok && f.GetFiltering()
	}
	return false
}

func (m *Model) keyPressed(msg tea.KeyPressMsg) tea.Cmd {
	// nothing interrupts or repeats a commit
	if m.step == stepApplying {
		return nil
	}
	if m.filtering() {
		return m.updateForm(msg)
	}
	switch {
	case keymap.Matches(msg, actionBack):
		return m.back()
	case keymap.Matches(msg, actionContinue):
		return m.next()
	case keymap.Matches(msg, actionRefresh) && m.step == stepBlocked:
		return m.inspect()
	case keymap.Matches(msg, actionRefresh) && m.step == stepPreview:
		return m.preview()
	case keymap.Matches(msg, actionCopy) && m.step == stepPreview:
		m.copyCurrent()
		return nil
	}

	switch m.step {
	case stepScope, stepTopics, stepTarget, stepValue:
		// a form of one field completes on these, the page decides when to move on
		if s := msg.String(); s == "enter" || s == "tab" || s == "shift+tab" {
			return nil
		}
		m.err = ""
		return m.updateForm(msg)
	case stepConfirm:
		m.err = ""
		if m.typedConfirmation() {
			if s := msg.String(); s == "enter" || s == "tab" || s == "shift+tab" {
				return nil
			}
			return m.updateForm(msg)
		}
		if msg.String() == "enter" {
			return nil
		}
		choice, _ := m.confirm.Update(msg)
		if c, ok := choice.(*huh.Confirm); ok {
			m.confirm = c
		}
		return nil
	case stepPreview, stepResult:
		return ktable.Update(&m.table, msg)
	}
	return nil
}

func (m *Model) back() tea.Cmd {
	m.err, m.info = "", ""
	switch m.step {
	case stepTopics:
		m.toScope()
	case stepTarget:
		if m.scope == selectedTopics {
			m.toTopics()
		} else {
			m.toScope()
		}
	case stepValue:
		m.toTarget()
	case stepPlanning, stepPreview:
		// a plan still being worked out is dropped
		m.req.Start()
		m.notifier.Idle()
		if m.target == toEarliest || m.target == toLatest {
			m.toTarget()
		} else {
			m.toValue()
		}
	case stepConfirm:
		m.step = stepPreview
	default:
		return m.navigator.ToCGroupTopicsPage(m.group)
	}
	return nil
}

func (m *Model) next() tea.Cmd {
	m.err = ""
	switch m.step {
	case stepScope:
		if m.scope == selectedTopics {
			m.toTopics()
		} else {
			m.toTarget()
		}
	case stepTopics:
		if len(m.chosen) == 0 {
			m.err = "Select at least one topic"
			return nil
		}
		m.toTarget()
	case stepTarget:
		if m.target == toEarliest || m.target == toLatest {
			return m.startPreview()
		}
		m.input = ""
		m.toValue()
	case stepValue:
		return m.startPreview()
	case stepPreview:
		if m.plan.Totals().Changed == 0 {
			m.err = "Nothing to reset: no offset changes"
			return nil
		}
		m.toConfirm()
	case stepConfirm:
		if m.typedConfirmation() {
			if m.typed != m.group {
				m.err = "That is not the name of the group, nothing is reset"
				return nil
			}
			return m.apply()
		}
		if !m.answer {
			m.step = stepPreview
			return nil
		}
		return m.apply()
	}
	return nil
}

func (m *Model) startPreview() tea.Cmd {
	strategy, label, err := m.strategy()
	if err != nil {
		m.err = err.Error()
		return nil
	}
	m.plan = kadmin.ResetPlan{Group: m.group, Strategy: strategy}
	m.label = label
	m.info = ""
	return m.preview()
}

// strategy turns the chosen target into a strategy and its description. A duration becomes a
// timestamp here, so what is previewed is what gets committed.
func (m *Model) strategy() (kadmin.ResetStrategy, string, error) {
	input := strings.TrimSpace(m.input)
	switch m.target {
	case toEarliest:
		return kadmin.ResetStrategy{Kind: kadmin.ResetEarliest}, "earliest available offset", nil
	case toLatest:
		return kadmin.ResetStrategy{Kind: kadmin.ResetLatest}, "latest, the end of each partition", nil
	case toTimestamp:
		t, err := time.Parse(time.RFC3339, input)
		if err != nil || t.UnixMilli() < 0 {
			return kadmin.ResetStrategy{}, "", errors.New("not an RFC3339 date time, e.g. 2026-01-16T23:20:50Z")
		}
		return kadmin.ResetStrategy{Kind: kadmin.ResetTimestamp, Timestamp: t},
			"first record at or after " + t.Format(time.RFC3339), nil
	case toDurationAgo:
		d, err := parseDuration(input)
		if err != nil {
			return kadmin.ResetStrategy{}, "", err
		}
		t := m.now().Add(-d).Truncate(time.Second)
		return kadmin.ResetStrategy{Kind: kadmin.ResetTimestamp, Timestamp: t},
			fmt.Sprintf("first record at or after %s (%s ago)", t.Format(time.RFC3339), input), nil
	case toShift:
		shift, err := strconv.ParseInt(input, 10, 64)
		if err != nil || shift == 0 {
			return kadmin.ResetStrategy{}, "", errors.New("enter a number of offsets other than 0, e.g. -100 or +5")
		}
		return kadmin.ResetStrategy{Kind: kadmin.ResetShift, Shift: shift},
			fmt.Sprintf("shift by %+d per partition", shift), nil
	default:
		offset, err := strconv.ParseInt(input, 10, 64)
		if err != nil || offset < 0 {
			return kadmin.ResetStrategy{}, "", errors.New("enter an offset of 0 or higher")
		}
		return kadmin.ResetStrategy{Kind: kadmin.ResetOffset, Offset: offset},
			fmt.Sprintf("offset %d", offset), nil
	}
}

// parseDuration reads a positive duration such as 15m, 24h or 7d.
func parseDuration(s string) (time.Duration, error) {
	invalid := errors.New("not a duration, e.g. 15m, 24h or 7d")
	var d time.Duration
	if days, ok := strings.CutSuffix(s, "d"); ok {
		n, err := strconv.Atoi(days)
		if err != nil || n <= 0 || n > 36500 {
			return 0, invalid
		}
		d = time.Duration(n) * 24 * time.Hour
	} else {
		var err error
		if d, err = time.ParseDuration(s); err != nil || d <= 0 {
			return 0, invalid
		}
	}
	return d, nil
}

func (m *Model) onInspected(msg kadmin.GroupInspectedMsg) {
	m.notifier.Idle()
	m.inspected = &msg
	m.topics = nil
	for _, c := range msg.Committed {
		if !slices.Contains(m.topics, c.Topic) {
			m.topics = append(m.topics, c.Topic)
		}
	}
	slices.Sort(m.topics)
	m.chosen = slices.DeleteFunc(m.chosen, func(t string) bool { return !slices.Contains(m.topics, t) })
	if m.blockReason() != "" {
		m.step = stepBlocked
		return
	}
	m.toScope()
}

func (m *Model) blockReason() string {
	if m.inspected == nil {
		return ""
	}
	if reason := kadmin.ResetBlockReason(m.inspected.Group); reason != "" {
		return reason
	}
	if m.inspected.Err != nil {
		return "The committed offsets could not be read: " + m.inspected.Err.Error()
	}
	if len(m.topics) == 0 {
		return "The group has no committed offsets, there is nothing to reset."
	}
	return ""
}

func (m *Model) onPlanned(msg kadmin.ResetPlannedMsg) {
	m.notifier.Idle()
	if msg.Err != nil {
		if m.target == toEarliest || m.target == toLatest {
			m.toTarget()
		} else {
			m.toValue()
		}
		m.err = "No preview, nothing is reset: " + msg.Err.Error()
		return
	}
	m.plan = msg.Plan
	m.step = stepPreview
	m.table = ktable.NewDefaultTable()
}

func (m *Model) onApplied(msg kadmin.ResetAppliedMsg) tea.Cmd {
	m.notifier.Idle()
	if msg.Aborted != "" {
		m.info = "Nothing was committed. " + msg.Aborted
		if msg.Blocked {
			return m.inspect()
		}
		return m.preview()
	}
	m.step = stepResult
	m.outcomes = msg.Outcomes
	m.table = ktable.NewDefaultTable()
	return nil
}

func (m *Model) newForm(field huh.Field) {
	m.form = huh.NewForm(huh.NewGroup(field)).WithTheme(styles.Huh).WithShowHelp(false)
	m.form.Init()
}

func (m *Model) toScope() {
	m.step = stepScope
	m.newForm(huh.NewSelect[scope]().
		Title("Which topics?").
		Options(
			huh.NewOption(fmt.Sprintf("All topics (%d with committed offsets)", len(m.topics)), allTopics),
			huh.NewOption("Select topics", selectedTopics),
		).
		Value(&m.scope))
}

func (m *Model) toTopics() {
	m.step = stepTopics
	var options []huh.Option[string]
	for _, t := range m.topics {
		options = append(options, huh.NewOption(t, t))
	}
	m.topicsField = huh.NewMultiSelect[string]().
		Title("Topics with committed offsets").
		Options(options...).
		Value(&m.chosen).
		// the title and every topic, without a height huh leaves the last one out
		Height(len(options) + 1)
	m.newForm(m.topicsField)
}

func (m *Model) toTarget() {
	m.step = stepTarget
	options := []huh.Option[target]{
		huh.NewOption("Earliest", toEarliest),
		huh.NewOption("Latest", toLatest),
		huh.NewOption("Timestamp", toTimestamp),
		huh.NewOption("Duration ago", toDurationAgo),
		huh.NewOption("Shift by a number of offsets", toShift),
	}
	// an offset means something else in every topic
	if len(m.chosenTopics()) == 1 {
		options = append(options, huh.NewOption("Specific offset", toOffset))
	} else if m.target == toOffset {
		m.target = toEarliest
	}
	m.newForm(huh.NewSelect[target]().
		Title("Reset to").
		Options(options...).
		Value(&m.target))
}

func (m *Model) toValue() {
	m.step = stepValue
	var title, description, placeholder string
	switch m.target {
	case toTimestamp:
		title, description = "Timestamp", "RFC3339, the first record at or after it"
		placeholder = "2026-01-16T23:20:50Z"
	case toDurationAgo:
		title, description, placeholder = "Duration ago", "The first record at or after now minus this", "15m, 24h, 7d"
	case toShift:
		title, description, placeholder = "Shift by", "Negative goes back, positive skips ahead", "-100"
	default:
		title, description, placeholder = "Offset", "The same offset for every partition of the topic", "0"
	}
	m.newForm(huh.NewInput().
		Title(title).
		Description(description).
		Placeholder(placeholder).
		Value(&m.input))
}

// typedConfirmation is required when the reset moves past offsets that were not consumed.
func (m *Model) typedConfirmation() bool {
	return m.plan.Totals().Skipped > 0
}

func (m *Model) toConfirm() {
	m.step, m.info = stepConfirm, ""
	m.typed, m.answer = "", false
	if m.typedConfirmation() {
		m.newForm(huh.NewInput().
			Title("Offsets get skipped. Type the group name to confirm").
			Value(&m.typed))
		return
	}
	// cancel is selected initially, so a stray enter never resets
	c := huh.NewConfirm().
		Inline(true).
		Affirmative("Reset offsets").
		Negative("Cancel").
		Value(&m.answer).
		WithButtonAlignment(lg.Left).
		WithKeyMap(&huh.KeyMap{
			Confirm: huh.ConfirmKeyMap{
				Toggle: key.NewBinding(key.WithKeys("h", "l", "right", "left")),
			},
		}).(*huh.Confirm)
	c.WithTheme(styles.Huh)
	c.Focus()
	m.confirm = c
}

func (m *Model) copyCurrent() {
	var b strings.Builder
	b.WriteString("topic,partition,offset\n")
	for _, p := range m.plan.Partitions {
		if p.Committed != kadmin.NoOffset {
			fmt.Fprintf(&b, "%s,%d,%d\n", p.Topic, p.Partition, p.Committed)
		}
	}
	if err := m.clip.Write(b.String()); err != nil {
		m.info, m.err = "", "Copying failed: "+err.Error()
		return
	}
	m.info = "Current offsets copied to the clipboard"
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	width := max(ktx.WindowWidth-4, 20)
	// the two lines of the border
	height := max(ktx.AvailableHeight-2, 1)

	title, number := m.stepTitle()
	lines := []string{styles.FG(styles.Current.Primary).Bold(true).Render(
		ansi.Truncate(fmt.Sprintf("%d/5 %s · %s", number, title, m.group), width, "…"))}
	if state := m.stateLine(); state != "" {
		lines = append(lines, styles.FG(styles.Current.Accent).Render(ansi.Truncate(state, width, "…")))
	}

	var footer []string
	if m.info != "" {
		footer = append(footer, wrapped(m.info, width, styles.Current.Accent))
	}
	if m.err != "" {
		footer = append(footer, wrapped(m.err, width, styles.Current.Error))
	}

	room := height - lg.Height(strings.Join(append(slices.Clone(lines), footer...), "\n"))
	body := m.body(width, max(room, 1))

	lines = append(lines, body)
	lines = append(lines, footer...)
	content := strings.Split(strings.Join(lines, "\n"), "\n")
	for len(content) < height {
		content = append(content, "")
	}
	content = content[:height]
	for i := range content {
		content[i] = " " + ansi.Truncate(content[i], width, "…")
	}
	// pad one line to the full width, the border is as wide as its widest line
	content[0] += strings.Repeat(" ", max(width+2-lg.Width(content[0]), 0))

	return renderer.Render(border.New(border.WithTitle("Reset Offsets")).View(strings.Join(content, "\n")))
}

func wrapped(text string, width int, c color.Color) string {
	return styles.FG(c).Width(width).Render(strings.TrimSpace(text))
}

func (m *Model) stepTitle() (string, int) {
	switch m.step {
	case stepInspecting, stepBlocked:
		return "Check group", 1
	case stepScope, stepTopics:
		return "Topics", 2
	case stepTarget, stepValue:
		return "Target", 3
	case stepPlanning, stepPreview:
		return "Preview", 4
	case stepConfirm:
		return "Confirm", 5
	case stepApplying:
		return "Applying", 5
	default:
		return "Result", 5
	}
}

func (m *Model) stateLine() string {
	if m.inspected == nil || m.inspected.Group.Err != nil {
		return ""
	}
	g := m.inspected.Group
	return fmt.Sprintf("Group state: %s · Members: %d", g.State, len(g.Members))
}

func (m *Model) body(width, height int) string {
	text := lg.NewStyle().Width(width).Foreground(styles.Current.Text)
	switch m.step {
	case stepInspecting, stepPlanning, stepApplying:
		// on a renderer of its own, the height of the body is accounted for as a whole
		ktx := &kontext.ProgramKtx{WindowWidth: width}
		return m.notifier.View(ktx, ui.NewRenderer(ktx))
	case stepBlocked:
		return m.blockedView(width, height)
	case stepScope, stepTopics, stepTarget, stepValue:
		m.form.WithWidth(width)
		// all topics, or as many as fit and then they scroll
		if m.step == stepTopics {
			rows := min(height, len(m.topics)+1)
			m.topicsField.Height(rows)
			m.form.WithHeight(rows)
		}
		view := m.form.View()
		if m.step == stepScope {
			view += "\n" + text.Foreground(styles.Current.TextMuted).Render(
				"All topics: "+strings.Join(m.topics, ", "))
		}
		return view
	case stepPreview:
		return m.previewView(width, height)
	case stepConfirm:
		return m.confirmView(width)
	default:
		return m.resultView(width, height)
	}
}

func (m *Model) blockedView(width, height int) string {
	lines := strings.Split(wrapped("✗ Reset blocked. "+m.blockReason(), width, styles.Current.Error), "\n")
	if m.inspected == nil {
		return strings.Join(lines, "\n")
	}
	members := m.inspected.Group.Members
	for i, member := range members {
		// keep a line to tell how many are not listed
		if len(lines) >= height-1 && i < len(members)-1 {
			lines = append(lines, fmt.Sprintf("  …and %d more", len(members)-i))
			break
		}
		line := fmt.Sprintf("  %s @ %s", member.ClientId, member.ClientHost)
		if member.InstanceId != "" {
			line += " (static: " + member.InstanceId + ")"
		}
		lines = append(lines, ansi.Truncate(line, width, "…"))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) totalsLine() string {
	t := m.plan.Totals()
	return fmt.Sprintf("Partitions changed: %d · Offsets re-read: %d · skipped: %d", t.Changed, t.Reread, t.Skipped)
}

func (m *Model) previewView(width, height int) string {
	head := []string{
		ansi.Truncate("To: "+m.label, width, "…"),
		ansi.Truncate(m.totalsLine(), width, "…"),
	}

	var rows [][]string
	for _, p := range m.plan.Partitions {
		delta := "-"
		if p.Committed != kadmin.NoOffset && p.Target != kadmin.NoOffset {
			delta = fmt.Sprintf("%+d", p.Target-p.Committed)
			if p.Target == p.Committed {
				delta = "0"
			}
		}
		rows = append(rows, []string{
			p.Topic,
			strconv.Itoa(int(p.Partition)),
			formatOffset(p.Committed),
			formatOffset(p.Target),
			delta,
			shortNotes(p.Notes),
		})
	}

	// the detail line tells in full what the columns abbreviate
	var detail string
	if c := max(m.table.Cursor(), 0); c < len(m.plan.Partitions) {
		p := m.plan.Partitions[c]
		detail = fmt.Sprintf("%s/%d [%d, %d]", p.Topic, p.Partition, p.Low, p.High)
		if notes := longNotes(p.Notes); notes != "" {
			detail += ": " + notes
		}
	}
	detail = wrapped(detail, width, styles.Current.TextMuted)

	tableHeight := height - len(head) - lg.Height(detail)
	return strings.Join([]string{
		strings.Join(head, "\n"),
		m.tableView([]string{"Topic", "Part", "Current", "Target", "Delta", "Note"}, rows, width, tableHeight),
		detail,
	}, "\n")
}

// tableView sizes the columns to their content. The first column gets what is left, and the
// last one gives way when that would be too little.
func (m *Model) tableView(titles []string, rows [][]string, width, height int) string {
	widths := make([]int, len(titles))
	for i, title := range titles {
		widths[i] = lg.Width(title)
		for _, row := range rows {
			widths[i] = max(widths[i], lg.Width(row[i]))
		}
	}
	const minFirst = 20
	last := len(titles) - 1
	rest := 0
	for _, w := range widths[1:] {
		rest += w
	}
	available := width - 2*len(titles)
	if over := minFirst + rest - available; over > 0 {
		cut := min(over, max(widths[last]-8, 0))
		widths[last] -= cut
		rest -= cut
	}
	widths[0] = max(available-rest, 4)

	columns := make([]table.Column, len(titles))
	for i := range titles {
		columns[i] = table.Column{Title: titles[i], Width: widths[i]}
	}
	tableRows := make([]table.Row, len(rows))
	for i, row := range rows {
		tableRows[i] = row
	}
	m.table.SetColumns(columns)
	m.table.SetRows(tableRows)
	if m.table.Cursor() < 0 {
		m.table.SetCursor(0)
	}
	m.table.SetWidth(width)
	m.table.SetHeight(max(height, 3))
	return ktable.View(&m.table)
}

func formatOffset(offset int64) string {
	if offset == kadmin.NoOffset {
		return "-"
	}
	return strconv.FormatInt(offset, 10)
}

var notes = []struct {
	note        kadmin.ResetNote
	short, long string
}{
	{kadmin.NoteNew, "new", "new, the group has no committed offset yet"},
	{kadmin.NoteNewSkipped, "no offset, skipped", "no committed offset, a shift leaves it alone"},
	{kadmin.NoteExpired, "data expired", "data already expired, the current offset is below the first available"},
	{kadmin.NoteNoLaterRecord, "no later record", "no record at or after that time, the end of the partition is used"},
	{kadmin.NoteClamped, "clamped", "clamped to the available offsets"},
	{kadmin.NoteUnchanged, "unchanged", "unchanged, not committed"},
}

func shortNotes(n kadmin.ResetNote) string {
	var s []string
	for _, note := range notes {
		if n.Has(note.note) {
			s = append(s, note.short)
		}
	}
	return strings.Join(s, ", ")
}

func longNotes(n kadmin.ResetNote) string {
	var s []string
	for _, note := range notes {
		if n.Has(note.note) {
			s = append(s, note.long)
		}
	}
	return strings.Join(s, "; ")
}

func (m *Model) confirmView(width int) string {
	topics := strings.Join(m.chosenTopics(), ", ")
	lines := []string{
		ansi.Truncate("Reset group "+m.group, width, "…"),
		ansi.Truncate("To: "+m.label, width, "…"),
		ansi.Truncate("Topics: "+topics, width, "…"),
		ansi.Truncate(m.totalsLine(), width, "…"),
		wrapped("Apps keeping their own checkpoints (Flink, Spark) or using manual assign() "+
			"may ignore or overwrite this reset.", width, styles.Current.TextMuted),
	}
	if m.typedConfirmation() {
		m.form.WithWidth(width)
		lines = append(lines, m.form.View())
	} else {
		lines = append(lines, m.confirm.View())
	}
	return strings.Join(lines, "\n")
}

func (m *Model) resultView(width, height int) string {
	counts := map[kadmin.ResetStatus]int{}
	var rows [][]string
	for _, o := range m.outcomes {
		counts[o.Status]++
		rows = append(rows, []string{
			o.Topic,
			strconv.Itoa(int(o.Partition)),
			strconv.FormatInt(o.Target, 10),
			statusText(o.Status),
			o.Reason,
		})
	}
	summary := fmt.Sprintf("Applied: %d · Failed: %d · Unknown: %d",
		counts[kadmin.ResetApplied], counts[kadmin.ResetFailed], counts[kadmin.ResetUnknown])

	var detail string
	if c := max(m.table.Cursor(), 0); c < len(m.outcomes) {
		o := m.outcomes[c]
		detail = fmt.Sprintf("%s/%d %s", o.Topic, o.Partition, statusText(o.Status))
		if o.Reason != "" {
			detail += ": " + o.Reason
		}
	}
	detail = wrapped(detail, width, styles.Current.TextMuted)

	// a reason can be long, the table shows the start of it and the detail line all of it
	for _, row := range rows {
		row[4] = ansi.Truncate(row[4], 30, "…")
	}
	return strings.Join([]string{
		summary,
		m.tableView([]string{"Topic", "Part", "Offset", "Result", "Reason"}, rows, width, height-1-lg.Height(detail)),
		detail,
	}, "\n")
}

func statusText(s kadmin.ResetStatus) string {
	switch s {
	case kadmin.ResetApplied:
		return "applied"
	case kadmin.ResetFailed:
		return "failed"
	default:
		return "unknown"
	}
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	back := statusbar.Shortcut{Name: "Go Back", Keybinding: keymap.Hint(actionBack)}
	next := statusbar.Shortcut{Name: "Continue", Keybinding: keymap.Hint(actionContinue)}
	refresh := statusbar.Shortcut{Name: "Refresh", Keybinding: keymap.Hint(actionRefresh)}
	switch m.step {
	case stepBlocked:
		return []statusbar.Shortcut{back, refresh}
	case stepScope, stepTarget, stepValue:
		return []statusbar.Shortcut{back, next}
	case stepTopics:
		return []statusbar.Shortcut{back, next, {Name: "Toggle", Keybinding: "space"}}
	case stepPreview:
		return []statusbar.Shortcut{back, next,
			{Name: "Copy", Keybinding: keymap.Hint(actionCopy)}, refresh}
	case stepConfirm:
		next.Name = "Confirm"
		if !m.typedConfirmation() {
			return []statusbar.Shortcut{back, next, {Name: "Select", Keybinding: "←/→"}}
		}
		return []statusbar.Shortcut{back, next}
	case stepApplying:
		return nil
	default:
		return []statusbar.Shortcut{back}
	}
}

func (m *Model) Title() string {
	return "Consumer Groups / " + m.group + " / Reset Offsets"
}
