package cgroups_reset_page

import (
	"errors"
	"fmt"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeResetter struct {
	inspection kadmin.GroupInspectedMsg
	states     []kadmin.ResetPartitionState
	planErr    error
	result     kadmin.ResetAppliedMsg

	plannedTopics []string
	strategy      kadmin.ResetStrategy
	applied       []kadmin.ResetPlan
}

func (f *fakeResetter) InspectGroup(string) tea.Msg {
	result := make(chan kadmin.GroupInspectedMsg, 1)
	result <- f.inspection
	return kadmin.GroupInspectionStartedMsg{Result: result}
}

func (f *fakeResetter) PlanOffsetReset(group string, topics []string, strategy kadmin.ResetStrategy) tea.Msg {
	f.plannedTopics, f.strategy = topics, strategy
	result := make(chan kadmin.ResetPlannedMsg, 1)
	result <- kadmin.ResetPlannedMsg{Plan: kadmin.PlanReset(group, strategy, f.states), Err: f.planErr}
	return kadmin.ResetPlanStartedMsg{Result: result}
}

func (f *fakeResetter) ApplyOffsetReset(plan kadmin.ResetPlan) tea.Msg {
	f.applied = append(f.applied, plan)
	result := make(chan kadmin.ResetAppliedMsg, 1)
	result <- f.result
	return kadmin.ResetApplyStartedMsg{Result: result}
}

func emptyGroup() *fakeResetter {
	return &fakeResetter{
		inspection: kadmin.GroupInspectedMsg{
			Group: kadmin.GroupDescription{Name: "grp", State: kadmin.GroupStateEmpty},
			Committed: []kadmin.CommittedOffset{
				{Topic: "orders", Partition: 0, Offset: 5},
				{Topic: "payments", Partition: 0, Offset: 5},
			},
		},
		states: []kadmin.ResetPartitionState{
			{Topic: "orders", Partition: 0, Committed: 5, Low: 0, High: 10, AtTime: kadmin.NoOffset},
		},
		result: kadmin.ResetAppliedMsg{Outcomes: []kadmin.ResetOutcome{{Topic: "orders", Status: kadmin.ResetApplied}}},
	}
}

// drive runs a cmd and everything that follows from its messages, leaving out the spinner.
func drive(m *Model, cmd tea.Cmd) []tea.Msg {
	var unhandled []tea.Msg
	for _, msg := range tests.ExecuteBatchCmd(cmd) {
		if _, ok := msg.(spinner.TickMsg); ok {
			continue
		}
		switch msg.(type) {
		case tabs.ToCGroupTopicsPageCalledMsg:
			unhandled = append(unhandled, msg)
		default:
			unhandled = append(unhandled, drive(m, m.Update(msg))...)
		}
	}
	return unhandled
}

func open(f *fakeResetter, preselected string) *Model {
	m, cmd := New(f, "grp", preselected, clipper.NewMock(), tabs.NewMockCGroupsTabNavigator())
	drive(m, cmd)
	return m
}

func enter(m *Model) { drive(m, m.Update(tests.Key(tea.KeyEnter))) }
func esc(m *Model)   { drive(m, m.Update(tests.Key(tea.KeyEsc))) }
func down(m *Model)  { m.Update(tests.Key(tea.KeyDown)) }
func right(m *Model) { m.Update(tests.Key(tea.KeyRight)) }
func view(m *Model) string {
	ktx := tests.NewKontext()
	ktx.AvailableHeight = 30
	return ansi.Strip(m.View(ktx, tests.Renderer))
}

func typeIn(m *Model, text string) {
	for _, r := range text {
		m.Update(tests.Key(r))
	}
}

// toPreview walks the wizard for the orders topic and the target the given number of options down.
func toPreview(t *testing.T, m *Model, optionsDown int, value string) {
	t.Helper()
	require.Equal(t, stepScope, m.step)
	enter(m) // the preselected topic
	require.Equal(t, stepTopics, m.step)
	enter(m)
	require.Equal(t, stepTarget, m.step)
	for range optionsDown {
		down(m)
	}
	enter(m)
	if value != "" {
		require.Equal(t, stepValue, m.step)
		typeIn(m, value)
		enter(m)
	}
	require.Equal(t, stepPreview, m.step, view(m))
}

func TestBlockedGroupCannotBeReset(t *testing.T) {
	for name, inspection := range map[string]kadmin.GroupInspectedMsg{
		"members": {Group: kadmin.GroupDescription{State: kadmin.GroupStateStable, Members: []kadmin.GroupMember{
			{ClientId: "billing", ClientHost: "/10.0.0.7"},
		}}},
		"dead":                 {Group: kadmin.GroupDescription{State: kadmin.GroupStateDead}},
		"describe failed":      {Group: kadmin.GroupDescription{Err: errors.New("boom")}},
		"offsets unreadable":   {Group: kadmin.GroupDescription{State: kadmin.GroupStateEmpty}, Err: errors.New("boom")},
		"no committed offsets": {Group: kadmin.GroupDescription{State: kadmin.GroupStateEmpty}},
	} {
		t.Run(name, func(t *testing.T) {
			f := emptyGroup()
			f.inspection = inspection
			m := open(f, "orders")

			assert.Contains(t, view(m), "Reset blocked")
			if name == "members" {
				assert.Contains(t, view(m), "billing @ /10.0.0.7")
				assert.Contains(t, view(m), "Members: 1")
			}
			for range 8 {
				enter(m)
			}
			assert.Equal(t, stepBlocked, m.step)
			assert.Empty(t, f.applied)
			assert.Len(t, m.Shortcuts(), 2, "only back and refresh")
		})
	}
}

func TestRefreshUnblocks(t *testing.T) {
	f := emptyGroup()
	allowed := f.inspection
	f.inspection = kadmin.GroupInspectedMsg{Group: kadmin.GroupDescription{State: kadmin.GroupStateStable}}
	m := open(f, "")
	require.Equal(t, stepBlocked, m.step)

	f.inspection = allowed
	drive(m, m.Update(tests.Key(tea.KeyF5)))

	assert.Equal(t, stepScope, m.step)
}

func TestSelectingNoTopicIsRejected(t *testing.T) {
	m := open(emptyGroup(), "")
	down(m)
	enter(m)
	require.Equal(t, stepTopics, m.step)

	enter(m)

	assert.Equal(t, stepTopics, m.step)
	assert.Contains(t, view(m), "Select at least one topic")
}

func TestAllTopics(t *testing.T) {
	f := emptyGroup()
	m := open(f, "")

	enter(m) // all topics
	require.Equal(t, stepTarget, m.step)
	assert.NotContains(t, view(m), "Specific offset", "not with several topics")
	enter(m) // earliest

	assert.Equal(t, []string{"orders", "payments"}, f.plannedTopics)
	assert.Equal(t, kadmin.ResetEarliest, f.strategy.Kind)
}

func TestPreselectedTopic(t *testing.T) {
	f := emptyGroup()
	m := open(f, "payments")

	toPreview(t, m, 0, "")

	assert.Equal(t, []string{"payments"}, f.plannedTopics)
}

func TestDurationBecomesATimestamp(t *testing.T) {
	f := emptyGroup()
	m := open(f, "orders")
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }

	toPreview(t, m, 3, "7d")

	assert.Equal(t, kadmin.ResetTimestamp, f.strategy.Kind)
	assert.Equal(t, now.Add(-7*24*time.Hour), f.strategy.Timestamp)
}

func TestInvalidValueDoesNotPreview(t *testing.T) {
	f := emptyGroup()
	m := open(f, "orders")
	enter(m)
	enter(m)
	down(m)
	down(m)
	enter(m)
	typeIn(m, "yesterday")

	enter(m)

	assert.Equal(t, stepValue, m.step)
	assert.Contains(t, view(m), "RFC3339")
	assert.Nil(t, f.plannedTopics)
}

func TestConfirmWithoutSkipping(t *testing.T) {
	t.Run("cancel is preselected and commits nothing", func(t *testing.T) {
		f := emptyGroup()
		m := open(f, "orders")
		toPreview(t, m, 0, "") // earliest skips nothing
		enter(m)
		require.Equal(t, stepConfirm, m.step)

		enter(m)

		assert.Equal(t, stepPreview, m.step)
		assert.Empty(t, f.applied)
	})

	t.Run("selecting reset applies the previewed plan", func(t *testing.T) {
		f := emptyGroup()
		m := open(f, "orders")
		toPreview(t, m, 0, "")
		enter(m)
		right(m)

		enter(m)

		require.Len(t, f.applied, 1)
		assert.Equal(t, m.plan, f.applied[0])
		assert.Equal(t, int64(0), f.applied[0].Partitions[0].Target)
		assert.Equal(t, stepResult, m.step)
		assert.Contains(t, view(m), "Applied: 1")
	})
}

func TestSkippingNeedsTheGroupName(t *testing.T) {
	f := emptyGroup()
	m := open(f, "orders")
	toPreview(t, m, 1, "") // latest skips five offsets
	enter(m)
	require.Equal(t, stepConfirm, m.step)
	assert.Contains(t, view(m), "Type the group name")

	enter(m)
	typeIn(m, "gr")
	enter(m)

	assert.Equal(t, stepConfirm, m.step)
	assert.Contains(t, view(m), "nothing is reset")
	assert.Empty(t, f.applied)

	typeIn(m, "p")
	enter(m)

	assert.Len(t, f.applied, 1)
}

func TestNothingToChange(t *testing.T) {
	f := emptyGroup()
	f.states[0].Committed = 0
	m := open(f, "orders")
	toPreview(t, m, 0, "")

	enter(m)

	assert.Equal(t, stepPreview, m.step)
	assert.Contains(t, view(m), "unchanged")
}

func TestFailedPlanResetsNothing(t *testing.T) {
	f := emptyGroup()
	f.planErr = errors.New("orders/0: the topic or partition does not exist")
	m := open(f, "orders")
	enter(m)
	enter(m)

	enter(m)

	assert.Equal(t, stepTarget, m.step)
	assert.Contains(t, view(m), "orders/0")
}

func TestStaleResultsAreDropped(t *testing.T) {
	f := emptyGroup()
	m := open(f, "orders")
	enter(m)
	enter(m)
	// earliest, its result has not arrived when the user goes back
	cmd := m.Update(tests.Key(tea.KeyEnter))
	require.Equal(t, stepPlanning, m.step)
	esc(m)

	drive(m, cmd)

	assert.Equal(t, stepTarget, m.step)

	m.Update(kadmin.GroupInspectedMsg{ReqID: 999999, Group: kadmin.GroupDescription{State: kadmin.GroupStateStable}})
	m.Update(kadmin.ResetAppliedMsg{ReqID: 999999})
	assert.Equal(t, stepTarget, m.step)
}

func TestKeysAreIgnoredWhileApplying(t *testing.T) {
	f := emptyGroup()
	m := open(f, "orders")
	toPreview(t, m, 0, "")
	enter(m)
	right(m)
	cmd := m.Update(tests.Key(tea.KeyEnter))
	require.Equal(t, stepApplying, m.step)

	assert.Nil(t, m.Update(tests.Key(tea.KeyEsc)))
	assert.Nil(t, m.Update(tests.Key(tea.KeyEnter)))
	assert.Nil(t, m.Update(tests.Key(tea.KeyF5)))
	assert.Equal(t, stepApplying, m.step)
	assert.NotNil(t, m.Update(ui.RegainedFocusMsg{}), "the spinner is restarted")

	drive(m, cmd)

	assert.Equal(t, stepResult, m.step)
	assert.Len(t, f.applied, 1)
}

func TestMovedOffsetsArePreviewedAgain(t *testing.T) {
	f := emptyGroup()
	f.result = kadmin.ResetAppliedMsg{Aborted: "Offsets changed since the preview: orders/0"}
	m := open(f, "orders")
	toPreview(t, m, 0, "")
	enter(m)
	right(m)

	enter(m)

	assert.Equal(t, stepPreview, m.step)
	assert.Contains(t, view(m), "Nothing was committed")
}

func TestCopyCurrentOffsets(t *testing.T) {
	var copied string
	clip := &clipper.MockClipper{WriteFunc: func(text string) error { copied = text; return nil }}
	m, cmd := New(emptyGroup(), "grp", "orders", clip, tabs.NewMockCGroupsTabNavigator())
	drive(m, cmd)
	toPreview(t, m, 0, "")

	m.Update(tests.Key('c'))

	assert.Equal(t, "topic,partition,offset\norders,0,5\n", copied)
}

func TestEscLeavesTheWizard(t *testing.T) {
	m := open(emptyGroup(), "")

	msgs := drive(m, m.Update(tests.Key(tea.KeyEsc)))

	assert.Equal(t, []tea.Msg{tabs.ToCGroupTopicsPageCalledMsg{Group: "grp"}}, msgs)
}

func TestFitsANarrowWindow(t *testing.T) {
	f := emptyGroup()
	f.states = nil
	for p := range int32(30) {
		f.states = append(f.states, kadmin.ResetPartitionState{
			Topic: "a-rather-long-topic-name-that-does-not-fit-in-a-column", Partition: p,
			Committed: 1_000_000_000, Low: 2_000_000_000, High: 9_000_000_000, AtTime: kadmin.NoOffset,
		})
	}
	m := open(f, "orders")
	toPreview(t, m, 1, "")

	ktx := tests.NewKontext(tests.WithWindowWidth(80))
	ktx.AvailableHeight = 14
	rendered := ansi.Strip(m.View(ktx, ui.NewRenderer(ktx)))

	lines := strings.Split(rendered, "\n")
	assert.LessOrEqual(t, len(lines), 14)
	for _, line := range lines {
		assert.LessOrEqual(t, ansi.StringWidth(line), 80, line)
	}
	assert.Contains(t, rendered, "9000000000")
	assert.Contains(t, rendered, "data already expired")
}

func TestEveryTopicIsListed(t *testing.T) {
	f := emptyGroup()
	f.inspection.Committed = []kadmin.CommittedOffset{{Topic: "one"}, {Topic: "two"}, {Topic: "three"}}
	m := open(f, "two")

	enter(m)

	require.Equal(t, stepTopics, m.step)
	for _, topic := range f.inspection.Committed {
		assert.Contains(t, view(m), topic.Topic)
	}
	assert.Contains(t, view(m), "✓ two", "the preselected topic is ticked")
}

func TestManyTopicsScroll(t *testing.T) {
	f := emptyGroup()
	f.inspection.Committed = nil
	for i := range 40 {
		f.inspection.Committed = append(f.inspection.Committed, kadmin.CommittedOffset{Topic: fmt.Sprintf("topic-%02d", i)})
	}
	m := open(f, "")
	down(m)
	enter(m)

	render := func() string {
		ktx := tests.NewKontext()
		ktx.AvailableHeight = 14
		return ansi.Strip(m.View(ktx, ui.NewRenderer(ktx)))
	}
	render()
	for range 39 {
		down(m)
		render()
	}
	rendered := render()
	assert.Contains(t, rendered, "> • topic-39")
	assert.LessOrEqual(t, strings.Count(rendered, "\n")+1, 14)
}
