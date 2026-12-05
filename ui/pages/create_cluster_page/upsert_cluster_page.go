package create_cluster_page

import (
	"errors"
	"fmt"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"reflect"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"charm.land/log/v2"
)

// actionBack is shared with the Kafka Connect tab (upsert_kcon.go), which both receive esc.
var (
	actionBack            = keymap.Define("upsert_cluster.back", "upsert_cluster", "esc")
	actionReset           = keymap.Define("upsert_cluster.reset", "upsert_cluster", "ctrl+r")
	actionClusterTab      = keymap.Define("upsert_cluster.tab_cluster", "upsert_cluster", "f4")
	actionRegistryTab     = keymap.Define("upsert_cluster.tab_registry", "upsert_cluster", "f5")
	actionKafkaConnectTab = keymap.Define("upsert_cluster.tab_kafka_connect", "upsert_cluster", "f6")
)

// ResetHint is the key that resets the cluster form, e.g. "C-r".
func ResetHint() string { return keymap.Hint(actionReset) }

type authSelection int

type formState int

type Option func(m *Model)

const (
	// which credential fields the selected auth method adds to the form
	authFieldsNone     authSelection = 0
	authFieldsUserPass authSelection = 1
	authFieldsAwsIam   authSelection = 2

	none              formState       = 6
	loading           formState       = 7
	notifierCmdbarTag                 = "upsert-cluster-page"
	cTab              border.TabLabel = "f4"
	srTab             border.TabLabel = "f5"
	kcTab             border.TabLabel = "f6"
)

type Model struct {
	navigator          tabs.ClustersTabNavigator
	form               *huh.Form // the active form
	formState          formState
	srForm             *huh.Form
	cForm              *huh.Form
	cFormValues        *clusterFormValues
	clusterToEdit      *config.Cluster
	isEditing          bool
	notifierCmdBar     *cmdbar.NotifierCmdBar
	ktx                *kontext.ProgramKtx
	clusterRegisterer  config.ClusterRegisterer
	kConnChecker       kadmin.ConnChecker
	srConnChecker      sradmin.ConnChecker
	authSelState       authSelection
	transportOption    transportOption
	verificationOption verificationOption
	preEditName        *string
	shortcuts          []statusbar.Shortcut
	title              string
	border             *border.Model
	kcModel            *UpsertKcModel
	validateCert       kadmin.CertValidationFunc
	clusterSaved       bool
}

type transportOption string

const (
	transportOptionNotSelected transportOption = ""
	transportOptionPlaintext   transportOption = "PLAINTEXT"
	transportOptionTLS         transportOption = "TLS"
)

type verificationOption string

const (
	verificationOptionNotSelected verificationOption = ""
	verificationOptionBroker      verificationOption = "BROKER"
	verificationOptionSkip        verificationOption = "SKIP"
)

type clusterFormValues struct {
	name                 string
	color                string
	host                 string
	authMethod           config.AuthMethod
	transportOption      transportOption
	verificationOption   verificationOption
	brokerCACertPath     string
	clientCertPath       string
	clientKeyPath        string
	username             string
	password             string
	awsRegion            string
	awsProfile           string
	srURL                string
	srUsername           string
	srPassword           string
	srTransportOption    transportOption
	srVerificationOption verificationOption
	srCACertPath         string
	srClientCertPath     string
	srClientKeyPath      string
}

func (cv *clusterFormValues) toTLSConfig() config.TLSConfig {
	if cv.transportOption == transportOptionTLS {
		skipVerify := cv.verificationOption == verificationOptionSkip
		return config.TLSConfig{
			Enable:     true,
			SkipVerify: skipVerify,
			CACertPath: cv.brokerCACertPath,
			ClientCert: cv.clientCertPath,
			ClientKey:  cv.clientKeyPath,
		}
	}
	return config.TLSConfig{
		Enable:     false,
		SkipVerify: false,
		CACertPath: "",
		ClientCert: "",
		ClientKey:  "",
	}
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	var views []string
	if !ktx.Config().HasClusters() {
		builder := strings.Builder{}
		builder.WriteString("\n")
		builder.WriteString(lipgloss.NewStyle().PaddingLeft(1).Render("No clusters configured. Please create your first cluster!"))
		builder.WriteString("\n")
		views = append(views, renderer.Render(builder.String()))
	}

	notifierView := m.notifierCmdBar.View(ktx, renderer)

	var mainView string
	if m.border.ActiveTab() == kcTab {
		mainView = renderer.Render(lipgloss.
			NewStyle().
			Width(ktx.WindowWidth - 2).
			Render(m.kcModel.View(ktx, renderer)))
	} else {
		mainView = renderer.RenderWithStyle(ui.RenderForm(m.form, huh.LayoutDefault), styles.Form)
	}

	mainView = m.border.View(lipgloss.NewStyle().
		PaddingBottom(ktx.AvailableHeight - 2).
		Render(mainView))

	views = append(views, notifierView, mainView)

	// the Kafka Connect tab asks to confirm deletes in a popup over the whole page
	return m.kcModel.confirm.View(ui.JoinVertical(lipgloss.Top, views...), ktx.WindowWidth, ktx.AvailableHeight)
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	log.Debug("Received Update", "msg", reflect.TypeOf(msg))

	var cmds []tea.Cmd

	activeTab := m.border.ActiveTab()

	if activeTab == kcTab {
		if cmd, ok := m.kcModel.confirm.Intercept(msg); ok {
			return cmd
		}
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, actionBack):
			if activeTab == kcTab {
				return m.kcModel.Update(msg)
			}
			m.title = "Clusters"
			return m.navigator.ToClustersPage()
		case keymap.Matches(msg, actionReset):
			m.cFormValues = &clusterFormValues{}
			if activeTab == cTab {
				m.authSelState = authFieldsNone
				m.transportOption = transportOptionNotSelected
				m.verificationOption = verificationOptionNotSelected
				m.cForm = m.createCForm()
				m.form = m.cForm
			} else {
				m.srForm = m.createSrForm()
				m.form = m.srForm
			}
		case keymap.Matches(msg, actionClusterTab):
			m.form = m.cForm
			m.border.GoTo("f4")
			return nil
		case keymap.Matches(msg, actionRegistryTab):
			if m.clusterSaved {
				m.form = m.srForm
				m.form.State = huh.StateNormal
				m.border.GoTo("f5")
				return nil
			}

			return tea.Batch(
				m.notifierCmdBar.Notifier.ShowError(fmt.Errorf("create a cluster before adding a schema registry")),
				m.notifierCmdBar.Notifier.AutoHideCmd(notifierCmdbarTag),
			)
		case keymap.Matches(msg, actionKafkaConnectTab):
			if m.inEditingMode() {
				m.form.State = huh.StateNormal
				m.border.GoTo("f6")
				return nil
			}

			return tea.Batch(
				m.notifierCmdBar.Notifier.ShowError(fmt.Errorf("create a cluster before adding a Kafka Connect Cluster")),
				m.notifierCmdBar.Notifier.AutoHideCmd(notifierCmdbarTag),
			)
		}
	case kadmin.ConnCheckStartedMsg:
		if m.formState != loading {
			// started elsewhere, e.g. by the clusters page before navigating here.
			// Still awaited so it completes, but its result is ignored below.
			return msg.AwaitCompletion
		}
		cmds = append(cmds, msg.AwaitCompletion)
	case kadmin.ConnCheckSucceededMsg:
		if m.formState != loading {
			// not a check this page started, registering would save a form never submitted
			return nil
		}
		m.formState = none
		cmds = append(cmds, m.registerCluster)
	case kadmin.ConnCheckErrMsg:
		if m.formState != loading {
			return nil
		}
	case sradmin.ConnCheckStartedMsg:
		if m.formState != loading {
			return msg.AwaitCompletion
		}
		cmds = append(cmds, msg.AwaitCompletion)
	case sradmin.ConnCheckSucceededMsg:
		if m.formState != loading {
			return nil
		}
		m.formState = none
		return m.registerCluster
	case sradmin.ConnCheckErrMsg:
		if m.formState != loading {
			return nil
		}
	case config.ClusterRegisteredMsg:
		m.preEditName = &msg.Cluster.Name
		m.clusterToEdit = msg.Cluster
		m.formState = none
		m.border.WithInActiveColor(styles.Current.TextMuted)
		m.clusterSaved = true
		if activeTab == cTab {
			m.cForm = m.createCForm()
			m.form = m.cForm
		} else if activeTab == srTab {
			m.srForm = m.createSrForm()
			m.form = m.srForm
		} else {
			m.kcModel.Update(msg)
		}
	}

	if activeTab == kcTab {
		cmd := m.kcModel.Update(msg)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	_, msg, cmd := m.notifierCmdBar.Update(msg)
	if cmd != nil {
		cmds = append(cmds, cmd)
	}
	if msg == nil {
		return tea.Batch(cmds...)
	}

	if activeTab == cTab || activeTab == srTab {
		form, cmd := m.form.Update(msg)
		cmds = append(cmds, cmd)
		if f, ok := form.(*huh.Form); ok {
			m.form = f
		}
	}

	if activeTab == cTab {
		t, done := m.updateClusterTab()
		if done {
			return t
		}
	}

	if activeTab == srTab {
		m.updateSrTransportOption()
		m.updateSrVO()

		if m.form.State == huh.StateCompleted && m.formState != loading {
			return m.processSrSubmission()
		}
	}

	return tea.Batch(cmds...)
}

func (m *Model) updateClusterTab() (tea.Cmd, bool) {
	m.updateTransportOption()

	m.updateVO()

	if fields := m.cFormValues.authFields(); fields != m.authSelState {
		// the selected auth method needs different credential fields
		m.authSelState = fields
		m.cForm = m.createCForm()
		m.form = m.cForm
		// move focus back to the auth method field
		if m.cFormValues.selectedTLSTransportOption() {
			if m.cFormValues.selectedBrokerVerificationOption() {
				m.nextField(8)
			} else {
				m.nextField(7)
			}
		} else {
			m.nextField(4)
		}
	}

	if m.form.State == huh.StateCompleted && m.formState != loading {
		return m.processClusterSubmission(), true
	}
	return nil, false
}

func (m *Model) updateTransportOption() {
	if m.cFormValues.selectedTLSTransportOption() && m.prevSelPlaintextOrNoTO() {
		m.cForm = m.createCForm()
		m.form = m.cForm
		m.transportOption = m.cFormValues.transportOption
		m.nextField(3)
	} else if m.cFormValues.selectedPlainTextTransportOption() && m.prevSelTlsTO() {
		m.transportOption = m.cFormValues.transportOption

		m.verificationOption = verificationOptionNotSelected
		m.cFormValues.verificationOption = verificationOptionNotSelected

		m.cForm = m.createCForm()
		m.form = m.cForm
		m.nextField(3)
	}
}

func (m *Model) updateVO() {
	if m.cFormValues.selectedBrokerVerificationOption() && m.verificationOption != verificationOptionBroker {
		// verification got its default because TLS was just selected: keep
		// focus on transport. Otherwise the user changed it: keep focus there.
		focus := 4
		if m.prevSelNoVO() {
			focus = 3
		}
		m.cForm = m.createCForm()
		m.form = m.cForm
		m.verificationOption = verificationOptionBroker
		m.nextField(focus)
	} else if !m.cFormValues.selectedBrokerVerificationOption() && m.verificationOption == verificationOptionBroker {
		m.cForm = m.createCForm()
		m.form = m.cForm
		m.verificationOption = m.cFormValues.verificationOption
		m.nextField(4)
	}
}

func (m *Model) updateSrTransportOption() {
	if m.cFormValues.srTransportOption == transportOptionTLS && m.cFormValues.srTransportOption != m.transportOption {
		m.srForm = m.createSrForm()
		m.form = m.srForm
		m.nextField(3)
	} else if m.cFormValues.srTransportOption == transportOptionPlaintext && m.transportOption == transportOptionTLS {
		m.srForm = m.createSrForm()
		m.form = m.srForm
		m.nextField(3)
	}
	m.transportOption = m.cFormValues.srTransportOption
}

func (m *Model) updateSrVO() {
	if m.cFormValues.srVerificationOption == verificationOptionBroker && m.verificationOption != verificationOptionBroker {
		m.srForm = m.createSrForm()
		m.form = m.srForm
		m.verificationOption = verificationOptionBroker
		m.nextField(4)
		m.nextField(1)
	} else if m.cFormValues.srVerificationOption == verificationOptionSkip && m.verificationOption == verificationOptionBroker {
		m.srForm = m.createSrForm()
		m.form = m.srForm
		m.verificationOption = verificationOptionSkip
		m.nextField(5)
	}
}

func (m *Model) prevSelPlaintextOrNoTO() bool {
	return m.transportOption == transportOptionNotSelected || m.transportOption == transportOptionPlaintext
}

func (m *Model) prevSelNoVO() bool {
	return m.verificationOption == verificationOptionNotSelected
}

func (m *Model) prevSelTlsTO() bool {
	return m.transportOption == transportOptionTLS
}

func (m *Model) registerCluster() tea.Msg {
	details := m.getRegistrationDetails()
	return m.clusterRegisterer.RegisterCluster(details)
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	if m.border.ActiveTab() == kcTab {
		return m.kcModel.Shortcuts()
	}
	return m.shortcuts
}

func (m *Model) Title() string {
	if m.title == "" {
		return "Clusters / Create"
	}
	return m.title
}

func (m *Model) processSrSubmission() tea.Cmd {
	m.formState = loading
	details := m.getRegistrationDetails()

	cluster := config.ToCluster(details)
	return func() tea.Msg {
		return m.srConnChecker(cluster.SchemaRegistry)
	}
}

func (m *Model) processClusterSubmission() tea.Cmd {
	m.formState = loading
	details := m.getRegistrationDetails()

	cluster := config.ToCluster(details)
	return func() tea.Msg {
		return m.kConnChecker(&cluster)
	}
}

func (m *Model) getRegistrationDetails() config.RegistrationDetails {
	var name string
	var newName *string
	if m.preEditName == nil { // When creating a cluster
		name = m.cFormValues.name
		newName = nil
	} else { // When updating a cluster.
		name = *m.preEditName
		if m.cFormValues.name != *m.preEditName {
			newName = &m.cFormValues.name
		}
	}

	authMethod := m.cFormValues.authMethod
	if m.cFormValues.authFields() == authFieldsNone {
		authMethod = config.AuthMethodNone
	}

	details := config.RegistrationDetails{
		Name:       name,
		NewName:    newName,
		Color:      m.cFormValues.color,
		Host:       m.cFormValues.host,
		AuthMethod: authMethod,
		TLSConfig:  m.cFormValues.toTLSConfig(),
		Username:   m.cFormValues.username,
		Password:   m.cFormValues.password,
		AWSRegion:  strings.TrimSpace(m.cFormValues.awsRegion),
		AWSProfile: strings.TrimSpace(m.cFormValues.awsProfile),
	}
	if m.cFormValues.schemaRegistryEnabled() {
		details.SchemaRegistry = &config.SchemaRegistryDetails{
			Url:      m.cFormValues.srURL,
			Username: m.cFormValues.srUsername,
			Password: m.cFormValues.srPassword,
		}
		if m.cFormValues.srTransportOption == transportOptionTLS {
			details.SchemaRegistry.TLSConfig = config.TLSConfig{
				Enable:     true,
				SkipVerify: m.cFormValues.srVerificationOption == verificationOptionSkip,
				CACertPath: m.cFormValues.srCACertPath,
				ClientCert: m.cFormValues.srClientCertPath,
				ClientKey:  m.cFormValues.srClientKeyPath,
			}
		}
	}

	details.KafkaConnectClusters = m.kcModel.clusterDetails()

	return details
}

func (cv *clusterFormValues) authFields() authSelection {
	switch cv.authMethod {
	case config.AuthMethodSASLPlaintext,
		config.AuthMethodSASLSCRAMSHA256,
		config.AuthMethodSASLSCRAMSHA512:
		return authFieldsUserPass
	case config.AuthMethodAWSMSKIAM:
		return authFieldsAwsIam
	default:
		return authFieldsNone
	}
}

func (cv *clusterFormValues) schemaRegistryEnabled() bool {
	return len(cv.srURL) > 0
}

func (cv *clusterFormValues) selectedBrokerVerificationOption() bool {
	return cv.verificationOption == verificationOptionBroker
}

func (cv *clusterFormValues) selectedTLSTransportOption() bool {
	return cv.transportOption == transportOptionTLS
}

func (cv *clusterFormValues) selectedPlainTextTransportOption() bool {
	return cv.transportOption == transportOptionPlaintext
}

func (m *Model) nextField(count int) {
	for i := 0; i < count; i++ {
		m.form.NextField()
	}
}

// awsRegionPattern matches region codes such as eu-west-1, us-gov-west-1 or eusc-de-east-1.
var awsRegionPattern = regexp.MustCompile(`^[a-z]{2,}(-[a-z]+)+-[0-9]+$`)

// validateAWSRegion checks the region the MSK IAM token is signed for. A
// malformed region signs for a host the broker does not accept, which only
// shows up later as an authentication failure.
func validateAWSRegion(v string) error {
	v = strings.TrimSpace(v)
	if v == "" {
		return errors.New("AWS region cannot be empty")
	}
	if !awsRegionPattern.MatchString(v) {
		return fmt.Errorf("%q is not an AWS region, expected e.g. eu-west-1", v)
	}
	return nil
}

// validateOptionalCert accepts an empty path, in which case the system CAs
// are used to verify the server certificate.
func (m *Model) validateOptionalCert(certFile string) error {
	if certFile == "" {
		return nil
	}
	return m.validateCert(certFile)
}

func (m *Model) createCForm() *huh.Form {
	name := huh.NewInput().
		Value(&m.cFormValues.name).
		Title("Name").
		Placeholder("local").
		Validate(func(v string) error {
			if v == "" {
				return errors.New("name cannot be empty")
			}
			if m.preEditName != nil {
				// When updating.
				if m.ktx.Config().FindClusterByName(v) != nil && v != *m.preEditName {
					return errors.New("cluster " + v + " already exists, name most be unique")
				}
			} else {
				// When creating a new cluster
				if m.ktx.Config().FindClusterByName(v) != nil {
					return errors.New("cluster " + v + " already exists, name most be unique")
				}
			}
			return nil
		})
	color := huh.NewSelect[string]().
		Value(&m.cFormValues.color).
		Title("Color ").
		Options(
			huh.NewOption(styles.Env.Colors.Green.Render("green"), styles.ColorGreen),
			huh.NewOption(styles.Env.Colors.Blue.Render("blue"), styles.ColorBlue),
			huh.NewOption(styles.Env.Colors.Orange.Render("orange"), styles.ColorOrange),
			huh.NewOption(styles.Env.Colors.Purple.Render("purple"), styles.ColorPurple),
			huh.NewOption(styles.Env.Colors.Yellow.Render("yellow"), styles.ColorYellow),
			huh.NewOption(styles.Env.Colors.Red.Render("red"), styles.ColorRed),
		).Inline(true)
	host := huh.NewInput().
		Value(&m.cFormValues.host).
		Title("Host").
		Placeholder("broker:9092").
		Validate(func(v string) error {
			if v == "" {
				return errors.New("host cannot be empty")
			}
			return nil
		})

	transport := huh.NewSelect[transportOption]().
		Value(&m.cFormValues.transportOption).
		Title("Transport").
		Options(
			huh.NewOption("Plaintext", transportOptionPlaintext),
			huh.NewOption("TLS", transportOptionTLS),
		)

	var clusterFields []huh.Field
	clusterFields = append(clusterFields, name, color, host, transport)

	if m.cFormValues.selectedTLSTransportOption() {
		tlsVerification := huh.NewSelect[verificationOption]().
			Value(&m.cFormValues.verificationOption).
			Title("Verification").
			Options(
				huh.NewOption("Verify Broker Certificate", verificationOptionBroker),
				huh.NewOption("Skip verification (INSECURE)", verificationOptionSkip),
			)
		clusterFields = append(clusterFields, tlsVerification)
	}

	if m.cFormValues.selectedBrokerVerificationOption() {
		caCert := huh.NewInput().
			Value(&m.cFormValues.brokerCACertPath).
			Title("Path to Broker CA Certificate (optional, defaults to system CAs)").
			Placeholder("/path/to/ca.pem").
			Validate(m.validateOptionalCert)
		clusterFields = append(clusterFields, caCert)
	}

	if m.cFormValues.selectedTLSTransportOption() {
		clientCert := huh.NewInput().
			Value(&m.cFormValues.clientCertPath).
			Title("Path to Client Certificate (optional)").
			Placeholder("/path/to/client.pem")
		clientKey := huh.NewInput().
			Value(&m.cFormValues.clientKeyPath).
			Title("Path to Client Key (optional)").
			Placeholder("/path/to/client.key")
		clusterFields = append(clusterFields, clientCert, clientKey)
	}

	auth := huh.NewSelect[config.AuthMethod]().
		Value(&m.cFormValues.authMethod).
		Title("Authentication method").
		Options(
			huh.NewOption("NONE", config.AuthMethodNone),
			huh.NewOption("SASL_PLAINTEXT", config.AuthMethodSASLPlaintext),
			huh.NewOption("SASL_SCRAM_SHA256", config.AuthMethodSASLSCRAMSHA256),
			huh.NewOption("SASL_SCRAM_SHA512", config.AuthMethodSASLSCRAMSHA512),
			huh.NewOption("AWS_MSK_IAM", config.AuthMethodAWSMSKIAM),
		).
		Validate(func(v config.AuthMethod) error {
			if v == config.AuthMethodAWSMSKIAM && !m.cFormValues.selectedTLSTransportOption() {
				return errors.New("AWS_MSK_IAM requires TLS transport")
			}
			return nil
		})

	clusterFields = append(clusterFields, auth)

	switch m.cFormValues.authFields() {
	case authFieldsAwsIam:
		region := huh.NewInput().
			Value(&m.cFormValues.awsRegion).
			Title("AWS region").
			Validate(validateAWSRegion)
		profile := huh.NewInput().
			Value(&m.cFormValues.awsProfile).
			Title("AWS profile (optional)")
		clusterFields = append(clusterFields, region, profile)
	case authFieldsUserPass:
		username := huh.NewInput().
			Value(&m.cFormValues.username).
			Title("SASL username")
		pwd := huh.NewInput().
			Value(&m.cFormValues.password).
			EchoMode(huh.EchoModePassword).
			Title("SASL password")
		clusterFields = append(clusterFields, username, pwd)
	}

	form := huh.NewForm(
		huh.NewGroup(clusterFields...).
			Title("Cluster").
			WithWidth(max(20, m.ktx.WindowWidth-3)), // huh panics on placeholders when the input width goes negative
	).WithTheme(styles.Huh)
	form.Init()
	return form
}

func (m *Model) createSrForm() *huh.Form {
	var fields []huh.Field
	srUrl := huh.NewInput().
		Value(&m.cFormValues.srURL).
		Title("Schema Registry URL").
		Placeholder("http://localhost:8081")
	srUsername := huh.NewInput().
		Value(&m.cFormValues.srUsername).
		Title("Schema Registry Username")
	srPwd := huh.NewInput().
		Value(&m.cFormValues.srPassword).
		EchoMode(huh.EchoModePassword).
		Title("Schema Registry Password")
	fields = append(fields, srUrl, srUsername, srPwd)

	transport := huh.NewSelect[transportOption]().
		Value(&m.cFormValues.srTransportOption).
		Title("Transport").
		Options(
			huh.NewOption("Plaintext", transportOptionPlaintext),
			huh.NewOption("TLS", transportOptionTLS),
		)
	fields = append(fields, transport)

	if m.cFormValues.srTransportOption == transportOptionTLS {
		tlsVerification := huh.NewSelect[verificationOption]().
			Value(&m.cFormValues.srVerificationOption).
			Title("Verification").
			Options(
				huh.NewOption("Verify Certificate", verificationOptionBroker),
				huh.NewOption("Skip verification (INSECURE)", verificationOptionSkip),
			)
		fields = append(fields, tlsVerification)

		if m.cFormValues.srVerificationOption == verificationOptionBroker {
			caCert := huh.NewInput().
				Value(&m.cFormValues.srCACertPath).
				Title("Path to CA Certificate (optional, defaults to system CAs)").
				Placeholder("/path/to/ca.pem").
				Validate(m.validateOptionalCert)
			fields = append(fields, caCert)
		}

		clientCert := huh.NewInput().
			Value(&m.cFormValues.srClientCertPath).
			Title("Path to Client Certificate (optional)").
			Placeholder("/path/to/client.pem")
		clientKey := huh.NewInput().
			Value(&m.cFormValues.srClientKeyPath).
			Title("Path to Client Key (optional)").
			Placeholder("/path/to/client.key")
		fields = append(fields, clientCert, clientKey)
	}

	form := huh.NewForm(
		huh.NewGroup(fields...).
			Title("Schema Registry").
			WithWidth(max(20, m.ktx.WindowWidth-3)), // huh panics on placeholders when the input width goes negative
	).WithTheme(styles.Huh)
	form.Init()

	return form
}

func (m *Model) createNotifierCmdBar() {
	m.notifierCmdBar = cmdbar.NewNotifierCmdBar(notifierCmdbarTag)
	cmdbar.BindNotificationHandler(m.notifierCmdBar, func(msg kadmin.ConnCheckStartedMsg, m *notifier.Model) (bool, tea.Cmd) {
		return true, m.SpinWithLoadingMsg("Testing cluster connectivity")
	})
	cmdbar.BindNotificationHandler(m.notifierCmdBar, func(msg kadmin.ConnCheckSucceededMsg, m *notifier.Model) (bool, tea.Cmd) {
		return true, m.SpinWithLoadingMsg("Connection success creating cluster")
	})
	cmdbar.BindNotificationHandler(m.notifierCmdBar, func(msg kadmin.ConnCheckErrMsg, nm *notifier.Model) (bool, tea.Cmd) {
		m.cForm = m.createCForm()
		m.form = m.cForm
		m.formState = none
		nMsg := "Failed to Create Cluster"
		if m.inEditingMode() {
			nMsg = "Failed to Update Cluster"
		}
		return true, nm.ShowErrorMsg(nMsg, msg.Err)
	})
	cmdbar.BindNotificationHandler(m.notifierCmdBar, func(msg config.ClusterRegisteredMsg, nm *notifier.Model) (bool, tea.Cmd) {
		if m.form == m.srForm {
			nm.ShowSuccessMsg("Schema registry registered! <ESC> to go back.")
		} else if m.form == m.cForm {
			if m.inEditingMode() {
				nm.ShowSuccessMsg("Cluster updated!")
			} else {
				nm.ShowSuccessMsg("Cluster registered! <ESC> to go back or <F5> to add a schema registry.")
			}
		} else {
			nm.ShowSuccessMsg("Cluster registered!")
		}
		return true, nm.AutoHideCmd(notifierCmdbarTag)
	})
	cmdbar.BindNotificationHandler(m.notifierCmdBar, func(msg sradmin.ConnCheckErrMsg, nm *notifier.Model) (bool, tea.Cmd) {
		m.srForm = m.createSrForm()
		m.form = m.srForm
		m.formState = none
		nm.ShowErrorMsg("Failed to register schema registry", msg.Err)
		return true, nm.AutoHideCmd(notifierCmdbarTag)
	})
}

func (m *Model) inEditingMode() bool {
	return m.isEditing
}

func WithTitle(title string) Option {
	return func(m *Model) {
		m.title = title
	}
}

func initBorder(options ...border.Option) *border.Model {
	return border.New(
		append([]border.Option{
			border.WithTabs(
				border.Tab{Title: "Cluster ≪ " + keymap.Hint(actionClusterTab) + " »", TabLabel: cTab},
				border.Tab{Title: "Schema Registry ≪ " + keymap.Hint(actionRegistryTab) + " »", TabLabel: srTab},
				border.Tab{Title: "Kafka Connect ≪ " + keymap.Hint(actionKafkaConnectTab) + " »", TabLabel: kcTab},
			),
		}, options...)...)
}

func NewCreateClusterPage(
	navigator tabs.ClustersTabNavigator,
	kConnChecker kadmin.ConnChecker,
	srConnChecker sradmin.ConnChecker,
	registerer config.ClusterRegisterer,
	ktx *kontext.ProgramKtx,
	shortcuts []statusbar.Shortcut,
	certValidator kadmin.CertValidationFunc,
	options ...Option,
) *Model {
	formValues := &clusterFormValues{}
	model := Model{
		navigator:     navigator,
		cFormValues:   formValues,
		kConnChecker:  kConnChecker,
		srConnChecker: srConnChecker,
		shortcuts:     shortcuts,
		validateCert:  certValidator,
		isEditing:     false,
	}

	model.ktx = ktx

	model.border = initBorder(border.WithInactiveColor(styles.Current.SurfaceAlt))

	model.cForm = model.createCForm()
	model.srForm = model.createSrForm()
	model.form = model.cForm

	model.createNotifierCmdBar()

	model.kcModel = NewUpsertKcModel(
		navigator,
		ktx,
		nil,
		[]config.KafkaConnectConfig{},
		kcadmin.CheckKafkaConnectClustersConn,
		model.notifierCmdBar,
		model.registerCluster,
	)

	model.clusterRegisterer = registerer

	model.authSelState = model.cFormValues.authFields()
	model.transportOption = transportOptionNotSelected
	model.verificationOption = verificationOptionNotSelected
	model.formState = none

	for _, option := range options {
		option(&model)
	}

	return &model
}

func NewEditClusterPage(
	navigator tabs.ClustersTabNavigator,
	kConnChecker kadmin.ConnChecker,
	srConnChecker sradmin.ConnChecker,
	registerer config.ClusterRegisterer,
	connectClusterDeleter config.ConnectClusterDeleter,
	ktx *kontext.ProgramKtx,
	cluster config.Cluster,
	certValidator kadmin.CertValidationFunc,
	options ...Option,
) *Model {
	formValues := &clusterFormValues{
		name:  cluster.Name,
		color: cluster.Color,
		host:  cluster.BootstrapServers[0],
	}
	formValues.authMethod = cluster.SASLConfig.AuthMethod
	formValues.username = cluster.SASLConfig.Username
	formValues.password = cluster.SASLConfig.Password
	formValues.awsRegion = cluster.SASLConfig.AWSRegion
	formValues.awsProfile = cluster.SASLConfig.AWSProfile
	if cluster.TLSConfig.Enable {
		formValues.transportOption = transportOptionTLS
		if cluster.TLSConfig.SkipVerify {
			formValues.verificationOption = verificationOptionSkip
		} else {
			formValues.verificationOption = verificationOptionBroker
			formValues.brokerCACertPath = cluster.TLSConfig.CACertPath
		}
		formValues.clientCertPath = cluster.TLSConfig.ClientCert
		formValues.clientKeyPath = cluster.TLSConfig.ClientKey
	} else if cluster.SASLConfig.AuthMethod == config.AuthMethodAWSMSKIAM {
		// MSK IAM implies TLS verified against the system CAs, see kadmin.ToSaramaCfg
		formValues.transportOption = transportOptionTLS
		formValues.verificationOption = verificationOptionBroker
	} else {
		formValues.transportOption = transportOptionPlaintext
	}

	if cluster.SchemaRegistry != nil {
		formValues.srURL = cluster.SchemaRegistry.Url
		formValues.srUsername = cluster.SchemaRegistry.Username
		formValues.srPassword = cluster.SchemaRegistry.Password
		if cluster.SchemaRegistry.TLSConfig.Enable {
			formValues.srTransportOption = transportOptionTLS
			if cluster.SchemaRegistry.TLSConfig.SkipVerify {
				formValues.srVerificationOption = verificationOptionSkip
			} else {
				formValues.srVerificationOption = verificationOptionBroker
				formValues.srCACertPath = cluster.SchemaRegistry.TLSConfig.CACertPath
			}
			formValues.srClientCertPath = cluster.SchemaRegistry.TLSConfig.ClientCert
			formValues.srClientKeyPath = cluster.SchemaRegistry.TLSConfig.ClientKey
		} else {
			formValues.srTransportOption = transportOptionPlaintext
		}
	}
	model := Model{
		transportOption:    formValues.transportOption,
		verificationOption: formValues.verificationOption,
		navigator:          navigator,
		clusterToEdit:      &cluster,
		isEditing:          true,
		cFormValues:        formValues,
		kConnChecker:       kConnChecker,
		srConnChecker:      srConnChecker,
		shortcuts: []statusbar.Shortcut{
			{"Confirm", "enter"},
			{"Next Field", "tab"},
			{"Prev. Field", "s-tab"},
			{"Reset Form", keymap.Hint(actionReset)},
			{"Go Back", keymap.Hint(actionBack)},
		},
		validateCert: certValidator,
		clusterSaved: true,
	}
	if cluster.Name != "" {
		// copied to prevent model.preEditedName to follow the formValues.Name pointer
		preEditedName := cluster.Name
		model.preEditName = &preEditedName
	}
	model.ktx = ktx

	model.border = initBorder(border.WithInactiveColor(styles.Current.TextMuted))

	model.cForm = model.createCForm()
	model.srForm = model.createSrForm()
	model.form = model.cForm

	model.createNotifierCmdBar()

	model.kcModel = NewUpsertKcModel(
		navigator,
		ktx,
		func(name string) tea.Msg {
			return connectClusterDeleter.DeleteKafkaConnectCluster(cluster.Name, name)
		},
		cluster.KafkaConnectClusters,
		kcadmin.CheckKafkaConnectClustersConn,
		model.notifierCmdBar,
		model.registerCluster,
	)

	model.clusterRegisterer = registerer
	model.authSelState = model.cFormValues.authFields()
	model.formState = none

	for _, o := range options {
		o(&model)
	}

	return &model
}
