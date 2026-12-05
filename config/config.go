package config

import (
	"fmt"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
)

type AuthMethod string

const (
	AuthMethodNone            AuthMethod = "NONE"
	AuthMethodSASLPlaintext   AuthMethod = "SASL_PLAINTEXT"
	AuthMethodSASLSCRAMSHA256 AuthMethod = "SASL_SCRAM_SHA256"
	AuthMethodSASLSCRAMSHA512 AuthMethod = "SASL_SCRAM_SHA512"
	AuthMethodSASLOAuthBearer AuthMethod = "SASL_OAUTHBEARER"
	AuthMethodAWSMSKIAM       AuthMethod = "AWS_MSK_IAM"
)

type SASLConfig struct {
	Username   string     `yaml:"username"`
	Password   string     `yaml:"password"`
	AuthMethod AuthMethod `yaml:"authMethod"`
	// TokenURL, ClientID, ClientSecret and Scope are used by SASL_OAUTHBEARER,
	// which fetches tokens with the OAuth2 client credentials grant
	TokenURL     string `yaml:"tokenUrl"`
	ClientID     string `yaml:"clientId"`
	ClientSecret string `yaml:"clientSecret"`
	Scope        string `yaml:"scope"`
	// AWSRegion is the region of the MSK cluster. When empty, the region of the AWS profile (or AWS_REGION) is used.
	AWSRegion string `yaml:"awsRegion,omitempty"`
	// AWSProfile is optional, when empty the default AWS credential chain is used.
	AWSProfile string `yaml:"awsProfile,omitempty"`
}

type SchemaRegistryConfig struct {
	Url       string    `yaml:"url"`
	Username  string    `yaml:"username"`
	Password  string    `yaml:"password"`
	TLSConfig TLSConfig `yaml:"tls"`
}

type TLSConfig struct {
	Enable     bool   `yaml:"enable"`
	SkipVerify bool   `yaml:"skipVerify"`
	CACertPath string `yaml:"caCertPath"`
	ClientCert string `yaml:"clientCert"`
	ClientKey  string `yaml:"clientKey"`
}

type KafkaConnectConfig struct {
	Name     string  `yaml:"name"`
	Url      string  `yaml:"url"`
	Username *string `yaml:"username"`
	Password *string `yaml:"password"`
}

type Cluster struct {
	Name             string     `yaml:"name"`
	Color            string     `yaml:"color"`
	Active           bool       `yaml:"active"`
	BootstrapServers []string   `yaml:"servers"`
	SASLConfig       SASLConfig `yaml:"sasl"`
	// Schema registry is optional, hence can be nil
	SchemaRegistry *SchemaRegistryConfig `yaml:"schemaRegistry"`
	TLSConfig      TLSConfig             `yaml:"tls"`
	// Kafka Connect clusters are optional, hence can be empty
	KafkaConnectClusters []KafkaConnectConfig `yaml:"kafkaConnectClusters"`
	// Protobuf decoding is optional, hence can be nil
	Protobuf *ProtobufConfig `yaml:"protobuf,omitempty"`
}

func (c *Cluster) HasSchemaRegistry() bool {
	return c != nil && c.SchemaRegistry != nil
}

func (c *Cluster) HasKafkaConnect() bool {
	return len(c.KafkaConnectClusters) > 0
}

type Config struct {
	Clusters   []Cluster `yaml:"clusters"`
	ConfigIO   IO        `yaml:"-"`
	PlainFonts bool      `yaml:"plainFonts"`
	// Theme is a built-in theme or the name of a file in ThemesDir() (without .yaml).
	Theme string `yaml:"theme,omitempty"`
	// RecordsPreview is how the selected record is previewed next to the records, the zero value shows it on the right
	RecordsPreview RecordsPreview `yaml:"recordsPreview,omitempty"`
	// HideShortcuts hides the footer with the shortcuts of the page, the zero value shows it
	HideShortcuts bool `yaml:"hideShortcuts,omitempty"`
	// DisableMouse leaves the mouse to the terminal, e.g. to select text, the zero value lets ktea use the mouse
	DisableMouse bool `yaml:"disableMouse,omitempty"`
	// HideLogo hides the ASCII logo at the top of the screen, the zero value shows it
	HideLogo bool `yaml:"hideLogo,omitempty"`
	// TransformedColumn lists the transformed value of each record in the records table
	TransformedColumn bool `yaml:"transformedColumn,omitempty"`
	// LagMonitor tunes the sampling of the lag of consumer groups, the zero value takes the defaults
	LagMonitor LagMonitor `yaml:"lagMonitor,omitempty"`
}

const (
	DefaultLagInterval  = 5 * time.Second
	MinLagInterval      = time.Second
	DefaultLagMaxPoints = 720
	MinLagMaxPoints     = 2
	MaxLagMaxPoints     = 100_000
)

// LagMonitor tunes the sampling of the lag of consumer groups.
type LagMonitor struct {
	// Interval is the time between two polls of the lag, e.g. "5s".
	Interval time.Duration `yaml:"interval,omitempty"`
	// MaxPoints is the number of samples kept per monitor, older ones are dropped.
	MaxPoints int `yaml:"maxPoints,omitempty"`
}

// PollInterval is the interval to poll with: the default when unset, at least MinLagInterval.
func (l LagMonitor) PollInterval() time.Duration {
	if l.Interval <= 0 {
		return DefaultLagInterval
	}
	return max(l.Interval, MinLagInterval)
}

// Points is the number of samples to keep: the default when unset, within MinLagMaxPoints and MaxLagMaxPoints.
func (l LagMonitor) Points() int {
	if l.MaxPoints <= 0 {
		return DefaultLagMaxPoints
	}
	return min(max(l.MaxPoints, MinLagMaxPoints), MaxLagMaxPoints)
}

// SetTransformedColumn saves whether the records table has a column with the transformed values.
func (c *Config) SetTransformedColumn(show bool) {
	c.TransformedColumn = show
	c.flush()
}

// PreviewPosition is where the preview is shown relative to the records.
type PreviewPosition string

const (
	PreviewRight  PreviewPosition = "right"
	PreviewBottom PreviewPosition = "bottom"
)

type RecordsPreview struct {
	Hidden   bool            `yaml:"hidden,omitempty"`
	Position PreviewPosition `yaml:"position,omitempty"`
}

// AtBottom reports whether the preview is shown below the records, otherwise it is on the right.
func (p RecordsPreview) AtBottom() bool {
	return p.Position == PreviewBottom
}

// SetRecordsPreview saves how the selected record is previewed.
func (c *Config) SetRecordsPreview(p RecordsPreview) {
	c.RecordsPreview = p
	c.flush()
}

// SetHideShortcuts saves whether the footer with the shortcuts of the page is hidden.
func (c *Config) SetHideShortcuts(hide bool) {
	c.HideShortcuts = hide
	c.flush()
}

// SetDisableMouse saves whether the mouse is left to the terminal.
func (c *Config) SetDisableMouse(disable bool) {
	c.DisableMouse = disable
	c.flush()
}

// SetHideLogo saves whether the ASCII logo at the top of the screen is hidden.
func (c *Config) SetHideLogo(hide bool) {
	c.HideLogo = hide
	c.flush()
}

func (c *Config) HasClusters() bool {
	return len(c.Clusters) > 0
}

type SchemaRegistryDetails struct {
	Url       string
	Username  string
	Password  string
	TLSConfig TLSConfig
}

type KafkaConnectClusterDetails struct {
	Name     string
	Url      string
	Username *string
	Password *string
}

type RegistrationDetails struct {
	Name                 string
	Color                string
	Host                 string
	AuthMethod           AuthMethod
	TLSConfig            TLSConfig
	NewName              *string
	Username             string
	Password             string
	AWSRegion            string
	AWSProfile           string
	SchemaRegistry       *SchemaRegistryDetails
	KafkaConnectClusters []KafkaConnectClusterDetails
}

type ClusterDeletedMsg struct {
	Name string
}

type ClusterRegisteredMsg struct {
	Cluster *Cluster
}

type ConnectClusterDeleted struct {
	Name string
}

type ClusterRegisterer interface {
	RegisterCluster(d RegistrationDetails) tea.Msg
}

type ConnectClusterDeleter interface {
	DeleteKafkaConnectCluster(clusterName string, connectName string) tea.Msg
}

func (c *Config) DeleteKafkaConnectCluster(clusterName string, connectName string) tea.Msg {
	for i, cluster := range c.Clusters {
		if clusterName == cluster.Name {
			for _, connectCluster := range cluster.KafkaConnectClusters {
				if connectName == connectCluster.Name {
					c.Clusters[i].KafkaConnectClusters = deleteKafkaConnectCluster(c.Clusters[i].KafkaConnectClusters, connectName)
					c.flush()
					return ConnectClusterDeleted{connectName}
				}
			}
		}
	}
	return nil
}

func deleteKafkaConnectCluster(clusters []KafkaConnectConfig, name string) []KafkaConnectConfig {
	out := make([]KafkaConnectConfig, 0, len(clusters)-1)
	for _, c := range clusters {
		if c.Name != name {
			out = append(out, c)
		}
	}
	return out
}

// RegisterCluster registers a new cluster or updates an existing one in the Config.
//
// If a cluster with the same name exists, it updates its details while retaining the "Active" status (the active param
// in that case is ignored) and optionally renaming it. Otherwise, it adds the cluster to the Config.
//
// It returns a ClusterRegisteredMsg with the registered cluster.
func (c *Config) RegisterCluster(details RegistrationDetails) tea.Msg {
	cluster := ToCluster(details)

	// When no clusters exist yet, the first one created becomes the active one by default.
	if len(c.Clusters) == 0 {
		cluster.Active = true
	}

	// did the newly registered cluster update an existing one
	var isUpdated bool

	for i := range c.Clusters {
		if c.Clusters[i].Name == details.Name {
			isActive := c.Clusters[i].Active
			cluster.Active = isActive
			// protobuf decoders are not part of the cluster form, keep them
			cluster.Protobuf = c.Clusters[i].Protobuf
			c.Clusters[i] = cluster
			if details.NewName != nil {
				c.Clusters[i].Name = *details.NewName
			}
			isUpdated = true
			break
		}
	}

	// not updated, add new cluster
	if !isUpdated {
		c.Clusters = append(c.Clusters, cluster)
	}

	c.flush()

	return ClusterRegisteredMsg{&cluster}
}

func ToCluster(details RegistrationDetails) Cluster {
	cluster := Cluster{
		Name:             details.Name,
		Color:            details.Color,
		BootstrapServers: []string{details.Host},
		TLSConfig:        details.TLSConfig,
	}

	// keep only the credentials that belong to the auth method
	switch details.AuthMethod {
	case AuthMethodSASLPlaintext, AuthMethodSASLSCRAMSHA256, AuthMethodSASLSCRAMSHA512:
		cluster.SASLConfig = SASLConfig{
			AuthMethod: details.AuthMethod,
			Username:   details.Username,
			Password:   details.Password,
		}
	case AuthMethodAWSMSKIAM:
		cluster.SASLConfig = SASLConfig{
			AuthMethod: details.AuthMethod,
			AWSRegion:  details.AWSRegion,
			AWSProfile: details.AWSProfile,
		}
	default:
		cluster.SASLConfig = SASLConfig{AuthMethod: details.AuthMethod}
	}

	if details.SchemaRegistry != nil {
		cluster.SchemaRegistry = &SchemaRegistryConfig{
			Url:       details.SchemaRegistry.Url,
			Username:  details.SchemaRegistry.Username,
			Password:  details.SchemaRegistry.Password,
			TLSConfig: details.SchemaRegistry.TLSConfig,
		}
	}

	if details.KafkaConnectClusters != nil {
		for _, connectCluster := range details.KafkaConnectClusters {
			cluster.KafkaConnectClusters = append(cluster.KafkaConnectClusters, KafkaConnectConfig{
				Name:     connectCluster.Name,
				Url:      connectCluster.Url,
				Username: connectCluster.Username,
				Password: connectCluster.Password,
			})
		}
	}

	return cluster
}

func (c *Config) ActiveCluster() *Cluster {
	for _, c := range c.Clusters {
		if c.Active {
			return &c
		}
	}
	if len(c.Clusters) > 0 {
		return &c.Clusters[0]
	}
	return nil
}

// SetTheme saves name as the active theme.
func (c *Config) SetTheme(name string) {
	c.Theme = name
	c.flush()
}

func (c *Config) flush() {
	if err := c.ConfigIO.write(c); err != nil {
		fmt.Println("Unable to write config file")
		os.Exit(-1)
	}
	log.Debug("flushed config")
}

func (c *Config) SwitchCluster(name string) *Cluster {
	var activeCluster *Cluster

	for i := range c.Clusters {
		// deactivate all clusters
		c.Clusters[i].Active = false
		if c.Clusters[i].Name == name {
			c.Clusters[i].Active = true
			activeCluster = &c.Clusters[i]
			log.Debug("switched to cluster " + name)
		}
	}

	c.flush()

	return activeCluster
}

func (c *Config) DeleteCluster(name string) {
	// Find the index of the cluster to delete
	index := -1
	for i, cluster := range c.Clusters {
		if cluster.Name == name {
			index = i
			break
		}
	}

	if index == -1 {
		log.Warn("cluster not found: " + name)
		return
	}

	// Check if the cluster to delete is active
	isActive := c.Clusters[index].Active

	// Remove the cluster
	c.Clusters = append(c.Clusters[:index], c.Clusters[index+1:]...)

	// Reactivate the first cluster if needed
	if isActive && len(c.Clusters) > 0 {
		c.Clusters[0].Active = true
	}

	c.flush()

	log.Debug("deleted cluster: " + name)
}

func (c *Config) FindClusterByName(name string) *Cluster {
	for _, cluster := range c.Clusters {
		if cluster.Name == name {
			return &cluster
		}
	}
	return nil
}

type LoadedMsg struct {
	Config *Config
}

func New(configIO IO) *Config {
	config, err := configIO.read()
	if err != nil {
		fmt.Println("Error reading config file:", err)
		os.Exit(-1)
	}
	config.ConfigIO = configIO
	return config
}
