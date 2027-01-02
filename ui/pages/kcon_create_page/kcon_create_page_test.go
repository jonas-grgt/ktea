package kcon_create_page

import (
	"errors"
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

const filledIn = `{"name": "my-sink", "connector.class": "org.acme.Sink", "topics": "orders", "file": null}`

type fakeConnect struct {
	*kcadmin.MockKcAdmin
	plugins    []kcadmin.Plugin
	pluginsErr error
	problems   []kcadmin.ConfigProblem
	createErr  error
	tasks      []string
	picked     string
	version    string
	created    []string
	listings   int
}

func (f *fakeConnect) ListPlugins() ([]kcadmin.Plugin, error) { return f.plugins, f.pluginsErr }

func (f *fakeConnect) ConfigTemplate(class, version string) (string, error) {
	f.picked, f.version = class, version
	return fmt.Sprintf(`{"name": null, "connector.class": %q}`, class), nil
}

func (f *fakeConnect) CloneTemplate(name string) (string, error) {
	f.picked = name
	return `{"name": null, "topics": "orders"}`, f.pluginsErr
}

func (f *fakeConnect) CheckConfig(string) (kcadmin.ConfigCheck, error) {
	return kcadmin.ConfigCheck{Problems: f.problems, Types: map[string]string{
		"topics": "LIST", "db.login": kcadmin.TypePassword,
	}}, nil
}

func (f *fakeConnect) CreateConnector(config string) error {
	f.created = append(f.created, config)
	return f.createErr
}

func (f *fakeConnect) ListActiveConnectors() tea.Msg {
	status := kcadmin.ConnectorStatus{Connector: kcadmin.ConnectorState{State: "RUNNING"}}
	f.listings++
	for i, t := range f.tasks {
		if f.listings == 1 {
			// tasks run before they fail
			t = "RUNNING"
		}
		status.Tasks = append(status.Tasks, kcadmin.TaskState{ID: i, State: t, Trace: "disk full"})
	}
	return kcadmin.ConnectorsListedMsg{Connectors: kcadmin.Connectors{"my-sink": {Status: status}}}
}

func newConnect() *fakeConnect {
	return &fakeConnect{tasks: []string{"RUNNING", "RUNNING"}, plugins: []kcadmin.Plugin{
		{Class: "org.acme.Source", Type: "source", Version: "2.0"},
		{Class: "org.acme.Sink", Type: "sink", Version: "1.0"},
	}}
}

// flow is a page of which the editor saves the texts in saves, one per time it is opened.
type flow struct {
	*Model
	saves  []string
	opened []string
	// others are the messages for other pages
	others []tea.Msg
}

func newFlow(kca *fakeConnect, saves ...string) *flow { return newFlowOf(kca, "", saves...) }

func newFlowOf(kca *fakeConnect, cloned string, saves ...string) *flow {
	followInterval = time.Millisecond
	f := &flow{saves: saves}
	edit := func(text string, done func(string, error) tea.Msg) tea.Cmd {
		f.opened = append(f.opened, text)
		save := f.saves[0]
		f.saves = f.saves[1:]
		return func() tea.Msg { return done(save, nil) }
	}
	var cmd tea.Cmd
	f.Model, cmd = New(tabs.NewMockKConTabNavigator(), kca, edit, "my-connect", cloned)
	f.run(cmd)
	return f
}

// run carries out cmd and what follows from it.
func (f *flow) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			f.run(c)
		}
	case result:
		f.run(f.Update(msg))
	default:
		f.others = append(f.others, msg)
	}
}

func (f *flow) press(key any) *flow {
	switch key := key.(type) {
	case rune:
		f.run(f.Update(tests.Key(key)))
	case int:
		f.run(f.Update(tests.Key(key)))
	}
	return f
}

func (f *flow) screen() string { return ansi.Strip(f.View(tests.NewKontext(), tests.Renderer)) }

func TestPickFillInReviewAndCreate(t *testing.T) {
	kca := newConnect()
	f := newFlow(kca, filledIn)
	assert.Contains(t, f.screen(), "Installed Plugins: 2/2")
	assert.Contains(t, f.screen(), "org.acme.Source")

	f.press(tea.KeyEnter)
	assert.Equal(t, "org.acme.Sink", kca.picked, "the plugins are sorted")
	assert.Equal(t, []string{`{"name": null, "connector.class": "org.acme.Sink"}`}, f.opened)
	assert.Contains(t, f.screen(), "Not created yet: enter creates my-sink and starts it")
	assert.NotContains(t, f.screen(), "file", "what is not filled in is left out")
	assert.Empty(t, kca.created)

	f.press(tea.KeyEnter)
	require.Len(t, kca.created, 1)
	assert.Contains(t, f.screen(), "✔ Created, 2/2 tasks running")
	require.Len(t, f.others, 1)
	assert.IsType(t, kcadmin.ConnectorsListedMsg{}, f.others[0], "the connectors page shows it")

	f.others = nil
	f.press('e')
	assert.Equal(t, []tea.Msg{
		tabs.ToConnectorsPageCalledMsg{Refresh: true},
		tabs.ToConnectorConfigPageCalledMsg{Connector: "my-sink", Edit: true},
	}, f.others, "the connectors behind the config are listed again")
}

func TestPickAVersion(t *testing.T) {
	kca := newConnect()
	newFlow(kca, filledIn).press(tea.KeyEnter)
	assert.Empty(t, kca.version, "there is only one")

	kca.plugins = append(kca.plugins, kcadmin.Plugin{Class: "org.acme.Sink", Type: "sink", Version: "2.0"})
	newFlow(kca, filledIn).press(tea.KeyEnter)
	assert.Equal(t, "org.acme.Sink", kca.picked)
	assert.Equal(t, "1.0", kca.version)
}

func TestCreatedButNotListedYet(t *testing.T) {
	f := newFlow(newConnect(), filledIn)
	f.press(tea.KeyEnter)
	// as when following ends at the deadline
	f.Update(followedMsg{background{f.step.Current()}, &kcadmin.Connectors{}, nil})
	assert.Contains(t, f.screen(), "! Created, but Connect does not tell its state yet")
}

func TestSearchPlugins(t *testing.T) {
	kca := newConnect()
	f := newFlow(kca, filledIn)
	f.press('/')
	for _, r := range "source" {
		f.press(r)
	}
	assert.NotContains(t, f.screen(), "org.acme.Sink")

	f.press(tea.KeyEnter).press(tea.KeyEnter)
	assert.Equal(t, "org.acme.Source", kca.picked)
}

func TestWhatConnectRefusesCanBeEditedAgain(t *testing.T) {
	kca := newConnect()
	kca.problems = []kcadmin.ConfigProblem{{Setting: "file", Message: "is required"}}
	f := newFlow(kca, filledIn, filledIn)
	f.press(tea.KeyEnter)
	assert.Contains(t, f.screen(), "✘ Not created, Connect found 1 problem")
	assert.Contains(t, f.screen(), "is required")

	kca.problems = nil
	kca.createErr = &kcadmin.ResponseError{Status: 409, Message: "Connector my-sink already exists"}
	f.press('e')
	assert.Equal(t, filledIn, f.opened[1], "it continues with what was typed")
	f.press(tea.KeyEnter)
	assert.Contains(t, f.screen(), "✘ Not created, Connect refused the connector")
	assert.Contains(t, f.screen(), "already exists")

	f.press(tea.KeyEsc)
	assert.Equal(t, picking, f.phase)
	assert.Empty(t, f.others)
}

func TestNothingIsCreated(t *testing.T) {
	for saved, message := range map[string]string{
		`{"name": null, "connector.class": "org.acme.Sink"}`: "! Nothing was filled in, nothing was created",
		`{"topics": "orders"}`:                               "✘ Not created, the config is invalid",
		`{"name": "a", "password": "********"}`:              "✘ Not created, some values are masked",
	} {
		kca := newConnect()
		f := newFlow(kca, saved)
		f.press(tea.KeyEnter)
		assert.Contains(t, f.screen(), message)
		f.press(tea.KeyEnter)
		assert.Empty(t, kca.created)
	}
}

func TestUnclearOrFailedCreation(t *testing.T) {
	kca := newConnect()
	kca.createErr = fmt.Errorf("%w: timeout", kcadmin.ErrMaybeApplied)
	f := newFlow(kca, filledIn)
	f.press(tea.KeyEnter).press(tea.KeyEnter)
	assert.Contains(t, f.screen(), "! Unclear whether my-sink was created")
	f.press(tea.KeyEsc)
	assert.Equal(t, []tea.Msg{tabs.ToConnectorsPageCalledMsg{Refresh: true}}, f.others, "the connectors are listed again")

	kca = newConnect()
	kca.tasks = []string{"RUNNING", "FAILED"}
	f = newFlow(kca, filledIn)
	f.press(tea.KeyEnter).press(tea.KeyEnter)
	assert.Contains(t, f.screen(), "✘ Created, but 1 task failed")
	assert.Contains(t, f.screen(), "disk full")
}

func TestUnclearCreationCanBeTriedAgain(t *testing.T) {
	kca := newConnect()
	kca.createErr = fmt.Errorf("%w: connection refused", kcadmin.ErrMaybeApplied)
	f := newFlow(kca, filledIn, filledIn, filledIn)
	f.press(tea.KeyEnter).press(tea.KeyEnter)
	assert.Equal(t, "Edit Again", f.Shortcuts()[0].Name)

	// it was created after all
	kca.createErr = &kcadmin.ResponseError{Status: 409, Message: "Connector my-sink already exists"}
	f.press('e')
	require.Len(t, f.opened, 2)
	assert.Equal(t, filledIn, f.opened[1], "it continues with what was typed")
	f.press(tea.KeyEnter)
	assert.Contains(t, f.screen(), "already exists")

	kca.createErr = nil
	f.press('e').press(tea.KeyEnter)
	assert.Contains(t, f.screen(), "✔ Created, 2/2 tasks running")
	assert.Equal(t, "Edit Config", f.Shortcuts()[0].Name)
}

func TestPluginsThatCannotBeListed(t *testing.T) {
	kca := newConnect()
	kca.pluginsErr = errors.New("connection refused")
	f := newFlow(kca)
	assert.Contains(t, f.screen(), "✘ Unable to list the installed plugins")
	assert.Contains(t, f.screen(), "connection refused")
	assert.Equal(t, tabs.ToConnectorsPageCalledMsg{}, f.Update(tests.Key(tea.KeyEsc))())
}

func TestClone(t *testing.T) {
	kca := newConnect()
	f := newFlowOf(kca, "old-sink", filledIn)
	assert.Equal(t, "old-sink", kca.picked)
	assert.Equal(t, []string{`{"name": null, "topics": "orders"}`}, f.opened, "it is opened right away")
	assert.Contains(t, f.screen(), "Not created yet: enter creates my-sink")

	f.press(tea.KeyEnter)
	assert.Contains(t, f.screen(), "✔ Created, 2/2 tasks running")

	f = newFlowOf(kca, "old-sink", filledIn)
	f.press(tea.KeyEsc)
	assert.Equal(t, []tea.Msg{tabs.ToConnectorsPageCalledMsg{}}, f.others, "there are no plugins to return to")
	assert.Len(t, kca.created, 1)

	kca.pluginsErr = errors.New("connection refused")
	f = newFlowOf(kca, "old-sink")
	assert.Contains(t, f.screen(), "✘ Unable to read the config of old-sink")
}

func TestSecretsAreHiddenInTheReview(t *testing.T) {
	kca := newConnect()
	f := newFlow(kca, `{"name": "my-sink", "topics": "orders", "db.login": "s3cret", "no.type": "unkn0wn"}`)
	f.press(tea.KeyEnter)
	assert.Contains(t, f.screen(), "orders")
	assert.NotContains(t, f.screen(), "s3cret")
	assert.NotContains(t, f.screen(), "unkn0wn", "Connect does not tell that it is no secret")

	f.press('s')
	assert.Contains(t, f.screen(), "s3cret")

	f.press(tea.KeyEnter)
	assert.Contains(t, kca.created[0], "s3cret", "the real value is sent")
}
