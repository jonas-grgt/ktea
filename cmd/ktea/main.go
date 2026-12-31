package main

import (
	"flag"
	"fmt"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/lagmon"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/transformation"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/help"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/components/tab"
	"github.com/jonas-grgt/ktea/ui/mouse"
	"github.com/jonas-grgt/ktea/ui/pages/clusters_page"
	"github.com/jonas-grgt/ktea/ui/pages/kcon_config_page"
	"github.com/jonas-grgt/ktea/ui/pages/kcon_page"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"github.com/jonas-grgt/ktea/ui/tabs/cgroups_tab"
	"github.com/jonas-grgt/ktea/ui/tabs/clusters_tab"
	"github.com/jonas-grgt/ktea/ui/tabs/kcon_tab"
	"github.com/jonas-grgt/ktea/ui/tabs/loading_tab"
	"github.com/jonas-grgt/ktea/ui/tabs/settings_tab"
	"github.com/jonas-grgt/ktea/ui/tabs/sr_tab"
	"github.com/jonas-grgt/ktea/ui/tabs/topics_tab"
	"image/color"
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/log/v2"
	"github.com/IBM/sarama"
)

var version string

// lagStopTimeout is how long the lag monitors get to stop before the connections of their cluster are closed.
const lagStopTimeout = 2 * time.Second

const (
	topicsTabLbl    tab.Label = "topics"
	cgroupsTabLbl             = "cgroups"
	schemaRegTabLbl           = "schemaReg"
	clustersTabLbl            = "clusters"
	kconnectTabLbl            = "kconnect"
	settingsTabLbl            = "settings"
)

var (
	topicsTab    = tab.Tab{Title: "Topics", Label: topicsTabLbl}
	cgroupsTab   = tab.Tab{Title: "Consumer Groups", Label: cgroupsTabLbl}
	schemaRegTab = tab.Tab{Title: "Schema Registry", Label: schemaRegTabLbl}
	kconnectTab  = tab.Tab{Title: "Kafka Connect", Label: kconnectTabLbl}
	clustersTab  = tab.Tab{Title: "Clusters", Label: clustersTabLbl}
	settingsTab  = tab.Tab{Title: "Settings", Label: settingsTabLbl}
)

type Model struct {
	tabs                  tab.Model
	activeTab             tab.Tab
	tabCtrl               tabs.TabController
	ktx                   *kontext.ProgramKtx
	topicsTabCtrl         *topics_tab.Model
	cgroupsTabCtrl        *cgroups_tab.Model
	kaInstantiator        kadmin.Instantiator
	ka                    kadmin.Kadmin
	sra                   sradmin.Client
	renderer              *ui.Renderer
	schemaRegistryTabCtrl *sr_tab.Model
	clustersTabCtrl       *clusters_tab.Model
	kconTabCtrl           *kcon_tab.Model
	settingsTabCtrl       *settings_tab.Model
	configIO              config.IO
	switchingCluster      bool
	startupConnErr        bool
	statusbar             *statusbar.Model
	showHelp              bool
	// isDark reports whether the terminal background is dark; it picks the theme variant.
	isDark   bool
	startErr error
	// the terminal's own colors, restored after a theme painted the background
	termBg, termFg color.Color
	painted        bool
	quitting       bool
	// addConfluentCluster opens the Confluent Cloud page once the config is loaded
	addConfluentCluster bool
	// logoless hides the ASCII logo at the top of the screen
	logoless bool
	// lagMonitors holds the lag monitors of the active cluster, nil until it is connected
	lagMonitors *lagmon.Registry
}

// RetryClusterConnectionMsg is an internal Msg
// to actually retry the cluster connection
type RetryClusterConnectionMsg struct {
	Cluster *config.Cluster
}

func (m *Model) Init() tea.Cmd {
	// Ask for the text color before loading the config: the terminal answers
	// queries in order, so the reply comes before any theme color is set.
	return tea.Batch(tea.Sequence(tea.RequestForegroundColor, func() tea.Msg {
		return config.LoadedMsg{Config: config.New(m.configIO)}
	}), tea.RequestWindowSize)
}

// terminalColors returns the terminal background and text color the view should set.
// A theme with a background also sets the text color, so unstyled text stays
// readable, e.g. Catppuccin Latte on a dark terminal.
func (m *Model) terminalColors() (bg, fg color.Color) {
	if bg := styles.Current.Background; bg != nil && !m.quitting {
		m.painted = true
		return bg, styles.Current.Text
	}
	if m.painted {
		// Some terminals ignore the "reset color" sequence bubbletea sends for a
		// nil color, so set the original colors back explicitly.
		return m.termBg, m.termFg
	}
	return nil, nil
}

func (m *Model) View() tea.View {
	var content string
	if m.windowTooSmall() {
		content = m.tooSmallView()
	} else {
		content = m.render()
		if m.showHelp && m.statusbar != nil {
			content = m.withHelpModal(content)
		}
	}
	v := tea.NewView(mouse.Scan(content))
	v.AltScreen = true
	if cfg := m.ktx.Config(); cfg == nil || !cfg.DisableMouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	v.BackgroundColor, v.ForegroundColor = m.terminalColors()
	return v
}

func (m *Model) render() string {
	m.ktx = kontext.WithNewAvailableDimensions(m.ktx)
	if m.renderer == nil {
		m.renderer = ui.NewRenderer(m.ktx)
	}

	var views []string
	hideLogo := m.logoless || (m.ktx.Config() != nil && m.ktx.Config().HideLogo)
	if !hideLogo {
		logoView := m.renderer.Render("   ___        \n |/ |  _   _.\n |\\ | (/_ (_|  " + version)
		views = append(views, logoView)
	}

	tabsView := m.tabs.View(m.ktx, m.renderer)
	views = append(views, tabsView)

	// rendered before the body, so the body gets the height left over by the footer
	var footer string
	if m.statusbar != nil && !m.ktx.Config().HideShortcuts {
		footer = m.renderer.Render(statusbar.Footer(m.statusbar.Shortcuts(), m.ktx.WindowWidth, keymap.Hint(tab.ActionHelp)))
	}

	if m.tabCtrl != nil {
		view := m.tabCtrl.View(m.ktx, m.renderer)
		// a page taller than the space left would push the footer out of the window, so it is cut instead
		room := m.ktx.WindowHeight - lipgloss.Height(tabsView) - lipgloss.Height(footer)
		if footer != "" && room >= 0 && lipgloss.Height(view) > room {
			view = strings.Join(strings.Split(view, "\n")[:room], "\n")
		}
		views = append(views, view)
	}

	if footer != "" {
		views = append(views, footer)
	}

	return ui.JoinVertical(lipgloss.Top, views...)
}

// withHelpModal draws the keybindings modal centered on top of content.
func (m *Model) withHelpModal(content string) string {
	modal := help.View(m.statusbar.Title(), m.statusbar.Shortcuts(), m.ktx.WindowHeight)
	return ui.Overlay(content, modal, m.ktx.WindowWidth, m.ktx.WindowHeight)
}

// Update repaints the whole screen when the theme changes the terminal colors.
// bubbletea only redraws cells whose content changed, and many terminals keep
// the old background on cells that are not redrawn.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	bg := styles.Current.Background
	model, cmd := m.update(msg)
	if styles.Current.Background != bg {
		cmd = tea.Batch(cmd, tea.ClearScreen)
	}
	return model, cmd
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.ForegroundColorMsg:
		m.termFg = msg.Color
		return m, nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.quitting = true
			m.stopLagMonitors()
			return m, tea.Quit
		}
		// the UI is hidden while the window is too small, so it must not react to keys
		if m.windowTooSmall() {
			return m, nil
		}
		if keymap.Matches(msg, tab.ActionHelp) {
			m.showHelp = !m.showHelp && m.statusbar != nil
			return m, nil
		}

		// the help modal captures all key presses while open
		if m.showHelp {
			if keymap.Matches(msg, help.ActionClose) {
				m.showHelp = false
			}
			return m, nil
		}

	case tea.MouseClickMsg:
		if m.windowTooSmall() {
			return m, nil
		}
		// a click closes the help modal, wherever it lands
		if m.showHelp {
			m.showHelp = false
			return m, nil
		}
		if m.tabs.HelpClicked(msg) {
			m.showHelp = m.statusbar != nil
			return m, nil
		}
	case tea.MouseMsg:
		if m.windowTooSmall() {
			return m, nil
		}
		// the help modal is drawn over the page
		if m.showHelp {
			return m, nil
		}

		// Make sure the events, because of their async nature,
		// are explicitly captured and properly propagated
		// in the case when the tabCtrl hence the page isn't focussed anymore
	case kadmin.TopicsListedMsg,
		kadmin.TopicListingStartedMsg,
		kadmin.TopicListedErrorMsg:
		if m.topicsTabCtrl != nil {
			return m, m.topicsTabCtrl.Update(msg)
		}
	// reading records continues while another tab is viewed
	case kadmin.ConsumerRecordReceived,
		kadmin.ConsumptionEndedMsg,
		kadmin.EmptyTopicMsg,
		kadmin.NoRecordsFound,
		kadmin.ReadingErrorMsg:
		if m.topicsTabCtrl != nil && m.tabCtrl != m.topicsTabCtrl {
			return m, m.topicsTabCtrl.ReadInBackground(msg)
		}
	case kadmin.ConsumerGroupsListedMsg,
		kadmin.ConsumerGroupListingStartedMsg,
		kadmin.ConsumerGroupListingErrorMsg:
		return m, m.cgroupsTabCtrl.Update(msg)
	// a reset of offsets continues while another tab is viewed
	case kadmin.GroupInspectionStartedMsg,
		kadmin.GroupInspectedMsg,
		kadmin.ResetPlanStartedMsg,
		kadmin.ResetPlannedMsg,
		kadmin.ResetApplyStartedMsg,
		kadmin.ResetAppliedMsg:
		if m.cgroupsTabCtrl != nil {
			return m, m.cgroupsTabCtrl.Update(msg)
		}
	case sradmin.SubjectsListedMsg,
		sradmin.SubjectListingErrorMsg,
		sradmin.GlobalCompatibilityListingStartedMsg,
		sradmin.GlobalCompatibilityListedMsg,
		sradmin.SubjectDeletedMsg:
		if m.schemaRegistryTabCtrl != nil {
			return m, m.schemaRegistryTabCtrl.Update(msg)
		}
	case sradmin.SubjectListingStartedMsg:
		if m.schemaRegistryTabCtrl != nil {
			cmd := m.schemaRegistryTabCtrl.Update(msg)
			cmds = append(cmds, cmd)
			return m, tea.Batch(cmds...)
		}
	case kcadmin.ConnectorListingStartedMsg,
		kcadmin.ConnectorsListedMsg,
		kcadmin.ConnectorListingErrMsg:
		return m, m.kconTabCtrl.Update(msg)
	// changing a connector or its config continues while another tab is viewed
	case kcadmin.PausingStartedMsg, kcadmin.PauseRequestedMsg, kcadmin.PausingErrMsg,
		kcadmin.ResumingStartedMsg, kcadmin.ResumeRequestedMsg, kcadmin.ResumingErrMsg,
		kcadmin.StoppingStartedMsg, kcadmin.StopRequestedMsg, kcadmin.StoppingErrMsg,
		kcadmin.RestartStartedMsg, kcadmin.RestartRequestedMsg, kcadmin.RestartErrMsg,
		kcadmin.ConfigReadingStartedMsg, kcadmin.ConfigReadMsg, kcadmin.ConfigReadingErrMsg,
		kcon_page.ConnectorStateChanged,
		kcon_config_page.BackgroundMsg:
		if m.kconTabCtrl != nil {
			return m, m.kconTabCtrl.Update(msg)
		}

	case kadmin.ConnCheckStartedMsg:
		m.switchingCluster = true
	case kadmin.ConnCheckErrMsg, kadmin.ConnCheckSucceededMsg:
		m.switchingCluster = false

	case config.ClusterRegisteredMsg:
		// if the active cluster has been updated it needs to be reloaded
		if msg.Cluster.Active {
			cmd := m.boostrapUI(msg.Cluster)
			cmds = append(cmds, cmd)

			// keep clusters tab focussed after recreating tabs
			m.tabs.GoToTab(clustersTabLbl)
			m.tabCtrl = m.clustersTabCtrl
			// TODO navigate to active cluster form
		}

	case RetryClusterConnectionMsg:
		c := m.boostrapUI(msg.Cluster)
		return m, c

	case kadmin.ClusterConfigMsg, kadmin.ClusterConfigStartedMsg:
		if m.clustersTabCtrl != nil {
			return m, m.clustersTabCtrl.Update(msg)
		}
	case config.LoadedMsg:
		// an invalid file falls back to the defaults, the status bar shows why
		if err := keymap.LoadFile(config.KeymapPath()); err != nil {
			log.Warn("key bindings not applied", "err", err)
		}
		scheme, err := styles.Load(msg.Config.Theme, config.ThemesDir(), m.isDark)
		if err != nil {
			m.startErr = err
			return m, tea.Quit
		}
		styles.Apply(scheme)
		m.ktx.RegisterConfig(msg.Config)
		if m.ktx.Config().HasClusters() {
			cmd := m.boostrapUI(msg.Config.ActiveCluster())
			cmds = append(cmds, cmd)

			if m.addConfluentCluster {
				m.tabs.GoToTab(clustersTabLbl)
				m.tabCtrl = m.clustersTabCtrl
				cmds = append(cmds, m.clustersTabCtrl.ToCCloudClusterPage())
			} else {
				m.tabs.GoToTab(topicsTabLbl)
			}

			return m, tea.Batch(cmds...)
		} else {
			m.statusbar = statusbar.New()
			var cmd tea.Cmd
			// kept, otherwise the next message recreates the tab losing its page
			m.clustersTabCtrl, cmd = clusters_tab.New(m.ktx, kadmin.CheckKafkaConnectivity, sradmin.CheckSchemaRegistryConn, m.statusbar)
			m.tabCtrl = m.clustersTabCtrl
			m.tabs = tab.New(clustersTab, settingsTab)
			if m.addConfluentCluster {
				cmd = tea.Batch(cmd, m.clustersTabCtrl.ToCCloudClusterPage())
			}
			return m, cmd
		}

	case clusters_page.ClusterSwitchedMsg:
		cmd := m.boostrapUI(msg.Cluster)
		cmds = append(cmds, cmd)

		if m.startupConnErr {
			m.startupConnErr = false
			m.tabs.GoToTab(topicsTabLbl)
			m.tabCtrl = m.topicsTabCtrl
		} else {
			// tabs were recreated due to cluster switch,
			// make sure we stay on the clusters tab because,
			// which might have introduced or removed the schema-registry tab
			m.tabs.GoToTab(clustersTabLbl)
			m.tabCtrl = m.clustersTabCtrl
		}

	case tea.WindowSizeMsg:
		m.onWindowSizeUpdated(msg)
	}

	if !m.switchingCluster {
		m.tabs.Update(msg)

		if m.tabs.ActiveTab() != m.activeTab {
			m.activeTab = m.tabs.ActiveTab()
			switch m.activeTab.Label {
			case topicsTabLbl:
				m.tabCtrl = m.topicsTabCtrl
			case cgroupsTabLbl:
				m.tabCtrl = m.cgroupsTabCtrl
			case schemaRegTabLbl:
				if m.ktx.Config().ActiveCluster().HasSchemaRegistry() {
					m.tabCtrl = m.schemaRegistryTabCtrl
					break
				}
				fallthrough
			case clustersTabLbl:
				if m.clustersTabCtrl == nil {
					var cmd tea.Cmd
					m.clustersTabCtrl, cmd = clusters_tab.New(m.ktx, kadmin.CheckKafkaConnectivity, sradmin.CheckSchemaRegistryConn, m.statusbar)
					cmds = append(cmds, cmd)
				}
				m.tabCtrl = m.clustersTabCtrl
			case kconnectTabLbl:
				m.tabCtrl = m.kconTabCtrl
			case settingsTabLbl:
				if m.settingsTabCtrl == nil {
					m.settingsTabCtrl = settings_tab.New(m.ktx, config.ThemesDir(), m.isDark, m.statusbar)
				}
				m.tabCtrl = m.settingsTabCtrl
			}
			// can only be nil when ktea has not been fully loaded yet (config.LoadedMsg not been processed)
			if m.tabCtrl != nil {
				cmds = append(cmds, m.tabCtrl.Update(ui.RegainedFocusMsg{}))
			}
		}
	}

	if m.tabCtrl == nil {
		var cmd tea.Cmd
		m.tabCtrl, cmd = loading_tab.New()
		cmds = append(cmds, cmd)
	}

	var cmd tea.Cmd
	cmd = m.tabCtrl.Update(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

func (m *Model) recreateTabs(cluster *config.Cluster) {
	titles := []tab.Tab{topicsTab, cgroupsTab, clustersTab, settingsTab}

	if cluster.HasSchemaRegistry() {
		titles = slices.Insert(titles, 2, schemaRegTab)
	}

	if cluster.HasKafkaConnect() {
		titles = slices.Insert(titles, len(titles)-2, kconnectTab)
	}

	m.tabs = tab.New(titles...)
}

// recreateAdminClients (re)creates the kadmin.Model and kadmin.SrAdmin
// based on the given cluster
func (m *Model) recreateAdminClients(cluster *config.Cluster) error {
	ka, err := m.kaInstantiator(cluster)
	if err != nil {
		return err
	}
	m.ka = ka

	protoDecoders := serdes.NewProtobufDecoders(cluster.Protobuf)
	m.ktx.SetProtoDecoders(protoDecoders)
	m.ka.SetProtoDecoders(protoDecoders)
	transformer := transformation.NewTransformer(transformation.Store{Dir: config.TransformationsDir()}, cluster.Name)
	m.ktx.SetTransformer(transformer)
	m.ka.SetTransformer(transformer)

	if cluster.HasSchemaRegistry() {
		m.sra = sradmin.New(m.ktx.Config().ActiveCluster().SchemaRegistry)
		m.ka.SetSra(m.sra)
	}

	return nil
}

func (m *Model) onWindowSizeUpdated(msg tea.WindowSizeMsg) {
	m.ktx.WindowWidth = msg.Width
	m.ktx.WindowHeight = msg.Height
	m.ktx.AvailableHeight = msg.Height
}

// stopLagMonitors stops the lag monitors of the active cluster, before its connections are closed.
func (m *Model) stopLagMonitors() {
	if m.lagMonitors == nil {
		return
	}
	if !m.lagMonitors.StopAll(lagStopTimeout) {
		log.Warn("lag monitors did not stop in time")
	}
	m.lagMonitors = nil
}

// releaseCluster stops the lag monitors of a previous cluster and then closes its connections.
// It blocks up to lagStopTimeout, so it must not run in the update loop.
func releaseCluster(monitors *lagmon.Registry, ka kadmin.Kadmin) {
	if monitors != nil && !monitors.StopAll(lagStopTimeout) {
		log.Warn("lag monitors did not stop in time")
	}
	if ka != nil {
		if err := ka.Close(); err != nil {
			log.Error("Unable to close previous cluster connection", "err", err)
		}
	}
}

func (m *Model) boostrapUI(cluster *config.Cluster) tea.Cmd {
	var cmd tea.Cmd
	m.statusbar = statusbar.New()
	m.settingsTabCtrl = nil // bound to the old statusbar
	// the monitors poll with the connections of the previous cluster, which are closed once they stopped
	previousKa, previousMonitors := m.ka, m.lagMonitors
	m.lagMonitors = nil
	if err := m.recreateAdminClients(cluster); err != nil {
		// the previous connections stay in use, only its monitors are gone
		go releaseCluster(previousMonitors, nil)
		m.tabs = tab.New(clustersTab, settingsTab)
		m.clustersTabCtrl, cmd = clusters_tab.New(m.ktx, kadmin.CheckKafkaConnectivity, sradmin.CheckSchemaRegistryConn, m.statusbar)
		m.startupConnErr = true
		m.tabCtrl = m.clustersTabCtrl
		return tea.Batch(cmd, func() tea.Msg {
			return kadmin.ConnErrMsg{
				Err: err,
			}
		})
	} else {
		go releaseCluster(previousMonitors, previousKa)
		var cmds []tea.Cmd
		m.recreateTabs(cluster)
		m.topicsTabCtrl, cmd = topics_tab.New(m.ktx, m.ka, m.statusbar)
		cmds = append(cmds, cmd)
		lagCfg := m.ktx.Config().LagMonitor
		m.lagMonitors = lagmon.NewRegistry(cluster.Name, m.ka, lagmon.Options{
			Interval:  lagCfg.PollInterval(),
			MaxPoints: lagCfg.Points(),
		})
		m.cgroupsTabCtrl, cmd = cgroups_tab.New(m.ka, m.ka, m.ka, m.ka, m.lagMonitors, m.statusbar)
		cmds = append(cmds, cmd)
		m.clustersTabCtrl, cmd = clusters_tab.New(m.ktx, kadmin.CheckKafkaConnectivity, sradmin.CheckSchemaRegistryConn, m.statusbar)
		cmds = append(cmds, cmd)
		m.kconTabCtrl, cmd = kcon_tab.New(m.ktx.Config().ActiveCluster(), m.statusbar)
		cmds = append(cmds, cmd)

		if m.ktx.Config().ActiveCluster().HasSchemaRegistry() {
			m.schemaRegistryTabCtrl, cmd = sr_tab.New(m.sra, m.ktx, m.statusbar)
			cmds = append(cmds, cmd)
		}

		m.tabCtrl = m.topicsTabCtrl

		return tea.Batch(cmds...)
	}
}

func NewModel(
	disableNerdFonts *bool,
	kai kadmin.Instantiator,
	configIO config.IO,
) *Model {
	return &Model{
		kaInstantiator: kai,
		ktx:            kontext.New(disableNerdFonts),
		configIO:       configIO,
		isDark:         true,
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "key-map" {
		if err := keymap.WriteDefaults(os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "ktea:", err)
			os.Exit(1)
		}
		return
	}

	addConfluentCluster := len(os.Args) > 1 && os.Args[1] == "confluent"
	if addConfluentCluster {
		// parse the flags following the subcommand
		os.Args = append(os.Args[:1], os.Args[2:]...)
	}

	var (
		debugParam      debugFlag
		plainFontsParam bool
		versionParam    bool
		logolessParam   bool
	)
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage:\n  ktea [flags]\n  ktea confluent [flags]    start by adding a Confluent Cloud cluster using the Confluent CLI\n  ktea key-map              print the default keys for key-map.yaml\n\nFlags:\n")
		flag.PrintDefaults()
	}
	flag.Var(&debugParam, "debug", "enable debug logging: --debug writes ./debug.log, --debug=PATH writes to PATH\n(a directory gets PATH/debug.log); --debug PATH with a space is not supported")
	flag.BoolVar(&plainFontsParam, "plain-fonts", false, "disable NerdFonts (if you see weird icons)")
	flag.BoolVar(&logolessParam, "logoless", false, "hide the ktea logo")
	flag.BoolVar(&versionParam, "version", false, "print the version and exit")
	flag.Parse()

	if versionParam {
		fmt.Println("ktea " + resolveVersion())
		return
	}

	plainFontParamSet := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "plain-fonts" {
			plainFontParamSet = true
		}
	})

	var disableNerdFonts *bool
	if plainFontParamSet {
		disableNerdFonts = &plainFontsParam
	}

	model := NewModel(
		disableNerdFonts,
		kadmin.SaramaInstantiator(),
		config.NewDefaultIO(),
	)
	// Ask the terminal before the TUI takes over stdin.
	if bg, err := lipgloss.BackgroundColor(os.Stdin, os.Stdout); err == nil && bg != nil {
		model.termBg = bg
		model.isDark = tea.BackgroundColorMsg{Color: bg}.IsDark()
	}
	model.addConfluentCluster = addConfluentCluster
	model.logoless = logolessParam
	p := tea.NewProgram(model)

	if debugParam.enabled {
		logPath := resolveDebugLogPath(debugParam.path)
		debugFile, err := os.OpenFile(logPath, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0666)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ktea: cannot open debug log %s: %v\n", logPath, err)
			os.Exit(1)
		}
		log.SetOutput(debugFile)
		log.SetTimeFormat(time.Kitchen)
		log.SetReportCaller(true)
		log.SetLevel(log.DebugLevel)
		log.Debug("Logging to " + logPath)
		log.Info("started")
		// Kafka client logs: connections, authentication, broker errors
		sarama.Logger = log.Default().WithPrefix("sarama").
			StandardLog(log.StandardLogOptions{ForceLevel: log.DebugLevel})
	} else {
		log.SetOutput(os.Stderr)
		log.SetLevel(log.FatalLevel)
	}

	if _, err := p.Run(); err != nil {
		log.Fatal("Failed starting the TUI", err)
	}
	if model.startErr != nil {
		fmt.Fprintln(os.Stderr, "ktea:", model.startErr)
		os.Exit(1)
	}
}
