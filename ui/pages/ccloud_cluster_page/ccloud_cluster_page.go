// Package ccloud_cluster_page adds a Confluent Cloud cluster using the Confluent CLI.
package ccloud_cluster_page

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/jonas-grgt/ktea/ccloud"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

const notifierTag = "ccloud-cluster-page"

var actionBack = keymap.Define("ccloud.back", "ccloud", "esc")

type step int

const (
	// waiting for the Confluent CLI
	stepLoading step = iota
	stepLogin
	stepEnv
	stepCluster
	stepSettings
	stepConfirm
	stepSaved
	stepFailed
)

type envsListedMsg struct {
	envs []ccloud.Environment
	err  error
}

type loggedInMsg struct {
	err error
}

type clustersListedMsg struct {
	clusters []ccloud.KafkaCluster
	// nil when the environment has no Schema Registry
	sr  *ccloud.SchemaRegistry
	err error
}

type savedMsg struct {
	saved ccloud.Saved
	err   error
}

type Model struct {
	navigator      tabs.ClustersTabNavigator
	ktx            *kontext.ProgramKtx
	cli            ccloud.CLI
	login          func() *exec.Cmd
	now            func() time.Time
	notifierCmdBar *cmdbar.NotifierCmdBar
	border         *border.Model

	step     step
	form     *huh.Form
	loggedIn bool
	envs     []ccloud.Environment
	clusters []ccloud.KafkaCluster
	sr       *ccloud.SchemaRegistry
	// form values
	envIdx, clusterIdx int
	useSR, confirmed   bool
	setup              ccloud.Setup
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	notifierView := m.notifierCmdBar.View(ktx, renderer)

	var mainView string
	switch {
	case m.form != nil:
		mainView = renderer.RenderWithStyle(ui.RenderForm(m.form, huh.LayoutDefault), styles.Form)
	case m.step == stepSaved:
		mainView = renderer.RenderWithStyle(fmt.Sprintf(
			"Cluster %q saved.\n\nNew API keys can take a minute or two to become active.\nPress <ESC> to go back, then select the cluster to switch to it.",
			m.setup.Name), styles.Form)
	case m.step == stepFailed:
		mainView = renderer.RenderWithStyle("Press <ESC> to go back.", styles.Form)
	}

	// the width is set, without a form the border would otherwise shrink to the text
	mainView = m.border.View(lipgloss.NewStyle().
		Width(ktx.WindowWidth - 2).
		PaddingBottom(ktx.AvailableHeight - 2).
		Render(mainView))

	return ui.JoinVertical(lipgloss.Top, notifierView, mainView)
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if keymap.Matches(msg, actionBack) {
			return m.navigator.ToClustersPage()
		}
	case envsListedMsg:
		return m.onEnvsListed(msg)
	case loggedInMsg:
		if msg.err != nil {
			return m.askLogin("Confluent login failed", msg.err.Error(), "Try again", "Go back")
		}
		m.loggedIn = true
		return m.listEnvs()
	case clustersListedMsg:
		return m.onClustersListed(msg)
	case savedMsg:
		return m.onSaved(msg)
	}

	_, msg, cmd := m.notifierCmdBar.Update(msg)
	if msg == nil || m.form == nil {
		return cmd
	}

	form, formCmd := m.form.Update(msg)
	if f, ok := form.(*huh.Form); ok {
		m.form = f
	}
	if m.form.State == huh.StateCompleted {
		return tea.Batch(cmd, m.next())
	}
	return tea.Batch(cmd, formCmd)
}

// next continues after the form of the current step has been completed.
func (m *Model) next() tea.Cmd {
	m.form = nil
	switch m.step {
	case stepLogin:
		if !m.confirmed {
			return m.navigator.ToClustersPage()
		}
		m.step = stepLoading
		login := m.login()
		// keep the error, the terminal output is gone once ktea is back
		var stderr bytes.Buffer
		login.Stderr = io.MultiWriter(os.Stderr, &stderr)
		return tea.ExecProcess(login, func(err error) tea.Msg {
			if msg := strings.TrimSpace(stderr.String()); err != nil && msg != "" {
				err = errors.New(msg)
			}
			return loggedInMsg{err}
		})
	case stepEnv:
		return m.listClusters()
	case stepCluster:
		return m.askSettings()
	case stepSettings:
		return m.askConfirmation()
	case stepConfirm:
		if !m.confirmed {
			return m.navigator.ToClustersPage()
		}
		return m.save()
	}
	return nil
}

func (m *Model) listEnvs() tea.Cmd {
	m.step = stepLoading
	return tea.Batch(
		m.notifierCmdBar.Notifier.SpinWithLoadingMsg("Listing Confluent Cloud environments"),
		func() tea.Msg {
			envs, err := m.cli.Environments()
			return envsListedMsg{envs, err}
		})
}

func (m *Model) onEnvsListed(msg envsListedMsg) tea.Cmd {
	if msg.err != nil {
		if m.loggedIn {
			return m.fail("Unable to list Confluent Cloud environments", msg.err)
		}
		// most likely the session expired
		return m.askLogin("Log in to Confluent Cloud",
			msg.err.Error()+"\n\nktea runs `confluent login` in this terminal.", "Continue", "Stop")
	}
	if len(msg.envs) == 0 {
		return m.fail("Unable to add a Confluent Cloud cluster", errors.New("no Confluent Cloud environments found"))
	}
	m.envs = msg.envs
	if len(m.envs) == 1 {
		m.envIdx = 0
		return m.listClusters()
	}
	m.step = stepEnv
	m.envIdx = preselect(m.envs, func(e ccloud.Environment) bool { return e.IsCurrent })
	m.form = newForm(m.ktx, selectField("Environment", m.envs, &m.envIdx, func(e ccloud.Environment) string {
		return fmt.Sprintf("%s (%s)", e.Name, e.ID)
	}))
	m.notifierCmdBar.Notifier.Idle()
	return nil
}

func (m *Model) askLogin(title, reason, login, stop string) tea.Cmd {
	m.step = stepLogin
	m.confirmed = true
	m.form = newForm(m.ktx, huh.NewConfirm().
		Title(title).
		Description(reason).
		Affirmative(login).
		Negative(stop).
		Value(&m.confirmed))
	m.notifierCmdBar.Notifier.Idle()
	return nil
}

func (m *Model) listClusters() tea.Cmd {
	m.step = stepLoading
	m.setup.Env = m.envs[m.envIdx]
	env := m.setup.Env
	return tea.Batch(
		m.notifierCmdBar.Notifier.SpinWithLoadingMsg("Listing Kafka clusters of "+env.Name),
		func() tea.Msg {
			clusters, err := m.cli.KafkaClusters(env.ID)
			if err != nil {
				return clustersListedMsg{err: err}
			}
			msg := clustersListedMsg{clusters: clusters}
			if sr, err := m.cli.SchemaRegistry(env.ID); err == nil {
				msg.sr = &sr
			}
			return msg
		})
}

func (m *Model) onClustersListed(msg clustersListedMsg) tea.Cmd {
	if msg.err != nil {
		return m.fail("Unable to list Kafka clusters", msg.err)
	}
	if len(msg.clusters) == 0 {
		return m.fail("Unable to add a Confluent Cloud cluster",
			fmt.Errorf("environment %s has no Kafka clusters", m.setup.Env.Name))
	}
	m.clusters = msg.clusters
	m.sr = msg.sr
	if len(m.clusters) == 1 {
		m.clusterIdx = 0
		return m.askSettings()
	}
	m.step = stepCluster
	m.clusterIdx = preselect(m.clusters, func(c ccloud.KafkaCluster) bool { return c.IsCurrent })
	m.form = newForm(m.ktx, selectField("Kafka cluster", m.clusters, &m.clusterIdx, func(c ccloud.KafkaCluster) string {
		return fmt.Sprintf("%s (%s, %s %s)", c.Name, c.ID, c.Cloud, c.Region)
	}))
	m.notifierCmdBar.Notifier.Idle()
	return nil
}

func (m *Model) askSettings() tea.Cmd {
	m.step = stepSettings
	m.setup.Cluster = m.clusters[m.clusterIdx]
	m.setup.Name = m.setup.Cluster.Name
	m.setup.Color = styles.ColorGreen
	m.useSR = m.sr != nil

	fields := []huh.Field{
		huh.NewInput().
			Title("Name in ktea").
			Value(&m.setup.Name).
			Validate(func(name string) error {
				if strings.TrimSpace(name) == "" {
					return errors.New("name cannot be empty")
				}
				return nil
			}),
		huh.NewSelect[string]().
			Title("Color").
			Value(&m.setup.Color).
			Options(
				huh.NewOption(styles.Env.Colors.Green.Render("green"), styles.ColorGreen),
				huh.NewOption(styles.Env.Colors.Blue.Render("blue"), styles.ColorBlue),
				huh.NewOption(styles.Env.Colors.Orange.Render("orange"), styles.ColorOrange),
				huh.NewOption(styles.Env.Colors.Purple.Render("purple"), styles.ColorPurple),
				huh.NewOption(styles.Env.Colors.Yellow.Render("yellow"), styles.ColorYellow),
				huh.NewOption(styles.Env.Colors.Red.Render("red"), styles.ColorRed),
			),
	}
	if m.sr != nil {
		fields = append(fields, huh.NewConfirm().
			Title("Configure Schema Registry "+m.sr.ID+"?").
			Description("Creates a second API key").
			Affirmative("Configure").
			Negative("Skip").
			Value(&m.useSR))
	}
	m.form = newForm(m.ktx, fields...)
	m.notifierCmdBar.Notifier.Idle()
	return nil
}

func (m *Model) askConfirmation() tea.Cmd {
	m.step = stepConfirm
	m.setup.Name = strings.TrimSpace(m.setup.Name)
	m.setup.SchemaRegistry = nil
	if m.useSR {
		m.setup.SchemaRegistry = m.sr
	}
	m.setup.Description = ccloud.KeyDescription(m.now())
	m.confirmed = true
	m.form = newForm(m.ktx, huh.NewConfirm().
		Title("Create API key(s) and save the cluster").
		Description(m.summary()).
		Affirmative("Continue").
		Negative("Stop").
		Value(&m.confirmed))
	return nil
}

func (m *Model) summary() string {
	s := m.setup
	lines := []string{fmt.Sprintf("API key %q for Kafka cluster %s", s.Description, s.Cluster.ID)}
	if s.SchemaRegistry != nil {
		lines = append(lines, fmt.Sprintf("API key %q for Schema Registry %s", s.Description, s.SchemaRegistry.ID))
	}
	if m.ktx.Config().FindClusterByName(s.Name) != nil {
		lines = append(lines, fmt.Sprintf("Updates the existing cluster %q", s.Name))
	} else {
		lines = append(lines, fmt.Sprintf("Adds the cluster %q", s.Name))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) save() tea.Cmd {
	m.step = stepLoading
	s := m.setup
	cfg := m.ktx.Config()
	return tea.Batch(
		m.notifierCmdBar.Notifier.SpinWithLoadingMsg("Creating API key(s) and saving cluster "+s.Name),
		func() tea.Msg {
			saved, err := ccloud.Save(m.cli, s, cfg)
			return savedMsg{saved, err}
		})
}

func (m *Model) onSaved(msg savedMsg) tea.Cmd {
	if msg.err != nil {
		return m.fail("Unable to create API key", msg.err)
	}
	m.step = stepSaved
	var cmd tea.Cmd
	if msg.saved.SchemaRegistryErr != nil {
		cmd = m.notifierCmdBar.Notifier.ShowErrorMsg("Saved without Schema Registry", msg.saved.SchemaRegistryErr)
	} else {
		cmd = m.notifierCmdBar.Notifier.ShowSuccessMsg("Cluster saved!")
	}
	registered := msg.saved.Registered
	// let the program pick up the cluster, e.g. to connect to it when it is the first one
	return tea.Batch(cmd, func() tea.Msg { return registered })
}

func (m *Model) fail(title string, err error) tea.Cmd {
	m.step = stepFailed
	m.form = nil
	return m.notifierCmdBar.Notifier.ShowErrorMsg(title, err)
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	return []statusbar.Shortcut{
		{"Confirm", "enter"},
		{"Go Back", keymap.Hint(actionBack)},
	}
}

func (m *Model) Title() string {
	return "Clusters / Confluent Cloud"
}

func newForm(ktx *kontext.ProgramKtx, fields ...huh.Field) *huh.Form {
	// one question at a time, shift+tab goes back
	var groups []*huh.Group
	for _, f := range fields {
		groups = append(groups, huh.NewGroup(f).WithWidth(ktx.WindowWidth-3))
	}
	// y/n would contradict the labels of the confirm buttons
	keymap := huh.NewDefaultKeyMap()
	keymap.Confirm.Accept = key.NewBinding(key.WithDisabled())
	keymap.Confirm.Reject = key.NewBinding(key.WithDisabled())
	form := huh.NewForm(groups...).WithTheme(styles.Huh).WithKeyMap(keymap)
	form.Init()
	return form
}

func selectField[T any](title string, items []T, selected *int, label func(T) string) huh.Field {
	var options []huh.Option[int]
	for i, item := range items {
		options = append(options, huh.NewOption(label(item), i))
	}
	return huh.NewSelect[int]().
		Title(title).
		Options(options...).
		Height(min(len(options)+2, 15)).
		Value(selected)
}

func preselect[T any](items []T, current func(T) bool) int {
	for i, item := range items {
		if current(item) {
			return i
		}
	}
	return 0
}

// New starts adding a Confluent Cloud cluster, the returned command lists the environments.
func New(
	navigator tabs.ClustersTabNavigator,
	ktx *kontext.ProgramKtx,
	cli ccloud.CLI,
	login func() *exec.Cmd,
	now func() time.Time,
) (*Model, tea.Cmd) {
	m := &Model{
		navigator:      navigator,
		ktx:            ktx,
		cli:            cli,
		login:          login,
		now:            now,
		notifierCmdBar: cmdbar.NewNotifierCmdBar(notifierTag),
		border:         border.New(border.WithTitle("Confluent Cloud")),
	}
	return m, m.listEnvs()
}
