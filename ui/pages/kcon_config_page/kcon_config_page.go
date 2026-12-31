// Package kcon_config_page shows the configuration of a Kafka Connect connector.
package kcon_config_page

import (
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

const notifierTag = "kcon-config-page"

var (
	actionBack = keymap.Define("kcon_config.back", "kcon_config", "esc")
	actionCopy = keymap.Define("kcon_config.copy", "kcon_config", "c")
)

type Model struct {
	notifier    *cmdbar.NotifierCmdBar
	vp          viewport.Model
	clusterName string
	connector   string
	// config is the JSON shown, empty until it is read
	config string
	// failed is set when the config could not be read, the notifier tells why
	failed     bool
	clipWriter clipper.Writer
	navigator  tabs.KConTabNavigator
	// req is the read the page waits for, the results of the page of another connector are dropped
	req async.Tracker
}

type configCopiedMsg struct{}

type copyErrMsg struct{ err error }

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	notifierView := m.notifier.View(ktx, renderer)

	// the box has its full size while the config is read, so the page does not jump when it arrives
	m.vp.SetWidth(ktx.WindowWidth - 3)
	m.vp.SetHeight(ktx.AvailableHeight - 2)
	switch {
	case m.config != "":
		// highlighted on every render to follow the theme
		m.vp.SetContent(ui.PrettyPrintJson(m.config))
	case m.failed:
		m.vp.SetContent("")
	default:
		m.vp.SetContent(styles.FG(styles.Current.TextMuted).Render("Loading config…"))
	}
	return ui.JoinVertical(lipgloss.Top, notifierView, renderer.RenderWithStyle(m.vp.View(), styles.TextViewPort))
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, actionBack):
			return m.navigator.ToConnectorsPage()
		case keymap.Matches(msg, actionCopy):
			return m.copyConfig()
		}
	case kcadmin.ConfigReadingStartedMsg:
		// also awaited when stale, so the read completes, its result is dropped below
		return msg.AwaitCompletion
	case kcadmin.ConfigReadMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
		m.config = msg.Config
	case kcadmin.ConfigReadingErrMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
		m.failed = true
	}

	_, _, notifierCmd := m.notifier.Update(msg)
	var vpCmd tea.Cmd
	m.vp, vpCmd = m.vp.Update(msg)
	return tea.Batch(notifierCmd, vpCmd)
}

func (m *Model) copyConfig() tea.Cmd {
	if m.config == "" {
		return nil
	}
	if err := m.clipWriter.Write(m.config); err != nil {
		return ui.PublishMsg(copyErrMsg{err})
	}
	return ui.PublishMsg(configCopiedMsg{})
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	return []statusbar.Shortcut{
		{Name: "Copy Config", Keybinding: keymap.Hint(actionCopy)},
		{Name: "Go Back", Keybinding: keymap.Hint(actionBack)},
	}
}

func (m *Model) Title() string {
	return "Kafka Connect Clusters / " + m.clusterName + " / " + m.connector + " / Config"
}

// New creates the page and returns the command reading the config of connector.
func New(
	navigator tabs.KConTabNavigator,
	reader kcadmin.ConfigReader,
	clipWriter clipper.Writer,
	clusterName string,
	connector string,
) (*Model, tea.Cmd) {
	m := &Model{
		notifier:    newNotifier(),
		vp:          viewport.New(),
		clusterName: clusterName,
		connector:   connector,
		clipWriter:  clipWriter,
		navigator:   navigator,
	}
	// values such as queries can be much longer than a line
	m.vp.SoftWrap = true

	// tagged here, a Cmd runs on its own goroutine
	id := m.req.Start()
	return m, func() tea.Msg {
		switch msg := reader.ReadConfig(connector).(type) {
		case kcadmin.ConfigReadingStartedMsg:
			msg.ReqID = id
			return msg
		case kcadmin.ConfigReadingErrMsg:
			msg.ReqID = id
			return msg
		default:
			return msg
		}
	}
}

func newNotifier() *cmdbar.NotifierCmdBar {
	n := cmdbar.NewNotifierCmdBar(notifierTag)
	cmdbar.BindNotificationHandler(n, func(msg kcadmin.ConfigReadingErrMsg, m *notifier.Model) (bool, tea.Cmd) {
		return true, m.ShowErrorMsg("Unable to read config", msg.Err)
	})
	cmdbar.BindNotificationHandler(n, func(_ configCopiedMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowSuccessMsg("Config copied")
		return true, m.AutoHideCmd(notifierTag)
	})
	cmdbar.BindNotificationHandler(n, func(msg copyErrMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowErrorMsg("Copy failed", msg.err)
		return true, m.AutoHideCmd(notifierTag)
	})
	return n
}
