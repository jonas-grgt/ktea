package kcon_config_page

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

const (
	current = "{\n  \"name\": \"my-sink\",\n  \"tasks.max\": \"1\"\n}"
	edited  = "{\n  \"name\": \"my-sink\",\n  \"tasks.max\": \"3\"\n}"
)

// flow is a page of which the editor saves the texts in saves, one per time it is opened.
type flow struct {
	*Model
	saves  []string
	opened []string
}

func newFlow(kca *kcadmin.MockKcAdmin, saves ...string) *flow {
	followInterval = time.Millisecond
	f := &flow{saves: saves}
	edit := func(text string, done func(string, error) tea.Msg) tea.Cmd {
		f.opened = append(f.opened, text)
		save := f.saves[0]
		f.saves = f.saves[1:]
		return func() tea.Msg { return done(save, nil) }
	}
	f.Model, _ = New(tabs.NewMockKConTabNavigator(), kca, clipper.NewMock(), edit, "my-connect", "my-sink", false)
	f.Update(kcadmin.ConfigReadMsg{Config: current})
	f.Update(typesMsg{types: map[string]string{"tasks.max": "INT"}})
	return f
}

// edit presses e and lets the editor save, up to the answer of Connect.
func (f *flow) edit() {
	cmd := f.Update(tests.Key('e'))
	if f.phase == opening {
		cmd = f.Update(kcadmin.ConfigReadMsg{Config: current})
	}
	if cmd = f.Update(cmd()); cmd != nil {
		f.Update(cmd())
	}
}

func (f *flow) apply() tea.Cmd {
	return f.Update(f.Update(tests.Key(tea.KeyEnter))())
}

func (f *flow) screen() string { return ansi.Strip(render(f.Model)) }

func listingOf(state string, tasks ...string) kcadmin.Option {
	return kcadmin.WithListActiveConnectorsFunc(func() tea.Msg {
		status := kcadmin.ConnectorStatus{Connector: kcadmin.ConnectorState{State: state}}
		for i, task := range tasks {
			t := kcadmin.TaskState{ID: i, State: task}
			if task == "FAILED" {
				t.Trace = "java.io.IOException: disk full"
			}
			status.Tasks = append(status.Tasks, t)
		}
		return kcadmin.ConnectorsListedMsg{Connectors: kcadmin.Connectors{"my-sink": {Status: status}}}
	})
}

func TestEditIsReviewedBeforeItIsApplied(t *testing.T) {
	var applied []string
	f := newFlow(kcadmin.NewMock(listingOf("RUNNING", "RUNNING", "RUNNING", "RUNNING"),
		kcadmin.WithApplyConfigFunc(func(name, base, config string) error {
			applied = append(applied, name, base, config)
			return nil
		})), edited)

	f.edit()

	assert.Equal(t, []string{current}, f.opened)
	assert.Empty(t, applied, "nothing is applied before it is confirmed")
	assert.Contains(t, f.screen(), "Not applied yet")
	assert.Contains(t, f.screen(), `-   "tasks.max": "1"`)
	assert.Contains(t, f.screen(), `+   "tasks.max": "3"`)

	follow := f.apply()
	assert.Equal(t, []string{"my-sink", current, edited}, applied)
	assert.Contains(t, f.screen(), "waiting for the tasks")
	assert.Contains(t, f.screen(), `+   "tasks.max": "3"`, "the difference stays in view")

	msgs := tests.ExecuteBatchCmd(f.Update(follow()))
	assert.Contains(t, f.screen(), "✔ Applied, 3/3 tasks running")
	assert.Contains(t, f.screen(), `"tasks.max": "3"`)
	require.Len(t, msgs, 1)
	assert.IsType(t, kcadmin.ConnectorsListedMsg{}, msgs[0], "the connectors page is updated")

	f.Update(tests.Key(tea.KeyEsc))
	assert.NotContains(t, f.screen(), "Applied")
}

func TestOutcomes(t *testing.T) {
	for want, listing := range map[string]kcadmin.Option{
		"✘ Applied, but 1 task failed":         listingOf("RUNNING", "RUNNING", "FAILED"),
		"✘ Applied, but 2 tasks failed":        listingOf("RUNNING", "FAILED", "FAILED"),
		"! Applied, the connector is PAUSED":   listingOf("PAUSED", "PAUSED"),
		"! Applied, but there are no tasks":    listingOf("RUNNING"),
		"! Applied, 1/2 tasks running after":   listingOf("RUNNING", "RUNNING", "UNASSIGNED"),
		"✔ Applied, 1/1 tasks running":         listingOf("RUNNING", "RUNNING"),
		"✘ Applied, but the connector failed":  listingOf("FAILED"),
		"! Applied, but the state of the task": kcadmin.WithListActiveConnectorsResponse(kcadmin.ConnectorListingErrMsg{Err: errors.New("gone")}),
	} {
		t.Run(want, func(t *testing.T) {
			f := newFlow(kcadmin.NewMock(listing), edited)
			f.edit()
			f.apply()
			// as when following ends at the deadline
			connectors, err := kcadmin.Follow(f.ctx, f.kca, "my-sink", kcadmin.WholeConnector, 1, time.Millisecond, time.Now())
			f.Update(followedMsg{background{f.step.Current()}, connectors, err})

			assert.Contains(t, f.screen(), want)
		})
	}

	f := newFlow(kcadmin.NewMock(listingOf("RUNNING", "FAILED")), edited)
	f.edit()
	f.apply()
	connectors, _ := kcadmin.Follow(f.ctx, f.kca, "my-sink", kcadmin.WholeConnector, 1, time.Millisecond, time.Now())
	f.Update(followedMsg{background{f.step.Current()}, connectors, nil})
	assert.Contains(t, f.screen(), "java.io.IOException: disk full")
}

func TestARefusedEditCanBeContinued(t *testing.T) {
	refused := []kcadmin.ConfigProblem{{Setting: "tasks.max", Message: "Not a number"}}
	const wrong = `{"name": "my-sink", "tasks.max": "abc"}`
	f := newFlow(kcadmin.NewMock(kcadmin.WithCheckConfigFunc(func(config string) (kcadmin.ConfigCheck, error) {
		if config == edited {
			return kcadmin.ConfigCheck{}, nil
		}
		return kcadmin.ConfigCheck{Problems: refused}, nil
	})), wrong, edited)

	f.edit()
	assert.Contains(t, f.screen(), "✘ Not applied, Connect found 1 problem")
	assert.Contains(t, f.screen(), "tasks.max")
	assert.Contains(t, f.screen(), "Not a number")

	f.edit()
	assert.Equal(t, wrong, f.opened[1], "the text is as it was typed")
	assert.Contains(t, f.screen(), "Not applied yet")
}

func TestInvalidJsonIsNotSent(t *testing.T) {
	f := newFlow(kcadmin.NewMock(kcadmin.WithCheckConfigFunc(func(string) (kcadmin.ConfigCheck, error) {
		t.Fatal("sent to Connect")
		return kcadmin.ConfigCheck{}, nil
	})), "{\n\"name\" \"my-sink\"}", `{"name": "my-sink", "password": "********"}`)

	f.edit()
	assert.Contains(t, f.screen(), "✘ Not applied, the config is invalid")
	assert.Contains(t, f.screen(), "line 2")

	f.edit()
	assert.Contains(t, f.screen(), "Connect masked values")
	assert.Contains(t, f.screen(), "password")
}

func TestNoChanges(t *testing.T) {
	f := newFlow(kcadmin.NewMock(), `{"tasks.max": "1", "name": "my-sink"}`)

	f.edit()

	assert.Contains(t, f.screen(), "No changes, nothing was applied")
	assert.Contains(t, f.screen(), "code --wait")
}

func TestConfigChangedInTheMeantimeIsReviewedAgain(t *testing.T) {
	const other = "{\n  \"name\": \"my-sink\",\n  \"tasks.max\": \"2\"\n}"
	var bases []string
	f := newFlow(kcadmin.NewMock(listingOf("RUNNING", "RUNNING"),
		kcadmin.WithApplyConfigFunc(func(_, base, _ string) error {
			bases = append(bases, base)
			if base != other {
				return &kcadmin.ConfigChangedError{Current: other}
			}
			return nil
		})), edited)
	f.edit()

	f.apply()
	assert.Contains(t, f.screen(), "changed in the meantime")
	assert.Contains(t, f.screen(), `-   "tasks.max": "2"`)

	f.apply()
	assert.Equal(t, []string{current, other}, bases)
	assert.Equal(t, following, f.phase)
}

func TestApplyErrors(t *testing.T) {
	for want, err := range map[string]error{
		"✘ Not applied, Connect refused": errors.New("rebalance (409)"),
		"! Unclear whether":              fmt.Errorf("%w: timeout", kcadmin.ErrMaybeApplied),
	} {
		f := newFlow(kcadmin.NewMock(kcadmin.WithApplyConfigFunc(func(_, _, _ string) error { return err })), edited)
		f.edit()
		f.apply()
		assert.Contains(t, f.screen(), want)
		assert.Contains(t, f.screen(), err.Error())
	}
}

func TestFailedEditorAppliesNothing(t *testing.T) {
	f := newFlow(kcadmin.NewMock(), edited)
	f.Update(tests.Key('e'))
	f.Update(kcadmin.ConfigReadMsg{Config: current})
	f.Update(editedMsg{background{f.step.Current()}, "", errors.New("exit status 1"), time.Minute})

	assert.Contains(t, f.screen(), "Not applied, the editor failed")
}

func TestCancelledCheckIsDropped(t *testing.T) {
	f := newFlow(kcadmin.NewMock(), edited)
	f.Update(tests.Key('e'))
	check := f.Update(f.Update(kcadmin.ConfigReadMsg{Config: current})())
	require.Equal(t, checking, f.phase)

	f.Update(tests.Key(tea.KeyEsc))
	f.Update(check())

	assert.Equal(t, viewing, f.phase)
}

func TestApplyingCannotBeLeft(t *testing.T) {
	f := newFlow(kcadmin.NewMock(), edited)
	f.edit()
	f.Update(tests.Key(tea.KeyEnter))

	assert.Nil(t, f.Update(tests.Key(tea.KeyEsc)))
	assert.Equal(t, applying, f.phase)
}

func TestTheReviewFitsTheSameSpace(t *testing.T) {
	f := newFlow(kcadmin.NewMock(), edited)
	height := lipgloss.Height(render(f.Model))
	f.edit()
	assert.Equal(t, height, lipgloss.Height(render(f.Model)))
}

func TestReadErrorIsGoneAfterARetry(t *testing.T) {
	f := newFlow(kcadmin.NewMock(), edited)
	f.Update(tests.Key('e'))
	f.Update(kcadmin.ConfigReadingErrMsg{Err: errors.New("unreachable")})
	assert.Contains(t, f.screen(), "unreachable")
	assert.Contains(t, f.screen(), "tasks.max", "the config stays in view")

	f.edit()
	assert.NotContains(t, f.screen(), "unreachable")
}

// secret has a password, a setting that is none, and one of which Connect does not tell.
const secret = "{\n  \"db.login\": \"s3cret\",\n  \"name\": \"my-sink\",\n  \"no.type\": \"unkn0wn\",\n  \"topics\": \"orders\"\n}"

func checksSecret(string) (kcadmin.ConfigCheck, error) {
	return kcadmin.ConfigCheck{Types: map[string]string{
		"db.login": kcadmin.TypePassword, "name": "STRING", "topics": "LIST",
	}}, nil
}

func TestSecretsAreHiddenUntilShown(t *testing.T) {
	f := newFlow(kcadmin.NewMock(kcadmin.WithCheckConfigFunc(checksSecret)), strings.Replace(secret, "s3cret", "n3w", 1))

	types := f.Update(kcadmin.ConfigReadMsg{Config: secret})
	assert.Contains(t, f.screen(), "Asking Connect which values are secret")
	assert.NotContains(t, f.screen(), "orders", "everything is hidden until it is known")
	assert.Contains(t, f.screen(), "my-sink")

	f.Update(types())
	assert.NotContains(t, f.screen(), "Asking Connect")
	assert.Contains(t, f.screen(), "orders")
	assert.NotContains(t, f.screen(), "s3cret")
	assert.NotContains(t, f.screen(), "unkn0wn")
	f.Update(tests.Key('s'))
	assert.Contains(t, f.screen(), "s3cret")
	assert.Contains(t, f.screen(), "unkn0wn")
	f.Update(tests.Key('s'))

	f.Update(tests.Key('e'))
	cmd := f.Update(kcadmin.ConfigReadMsg{Config: secret})
	assert.Equal(t, secret, f.opened[0], "the editor has the real value")
	f.Update(f.Update(cmd())())
	assert.NotContains(t, f.screen(), "s3cret")
	assert.NotContains(t, f.screen(), "n3w")
	assert.Contains(t, f.screen(), "•••••• (changed)", "a changed secret is part of the diff")
}

func TestEverythingIsHiddenWhenTheTypesAreUnknown(t *testing.T) {
	f := newFlow(kcadmin.NewMock(kcadmin.WithCheckConfigFunc(func(string) (kcadmin.ConfigCheck, error) {
		return kcadmin.ConfigCheck{}, errors.New("plugin not found (500)")
	})))

	f.Update(f.Update(kcadmin.ConfigReadMsg{Config: secret})())
	assert.Contains(t, f.screen(), "plugin not found (500)")
	assert.NotContains(t, f.screen(), "s3cret")
	assert.NotContains(t, f.screen(), "orders")

	f.Update(tests.Key('s'))
	assert.Contains(t, f.screen(), "s3cret")
	assert.NotContains(t, f.screen(), "plugin not found")

	assert.NotNil(t, f.Update(kcadmin.ConfigReadMsg{Config: secret}), "they are asked again")
}
