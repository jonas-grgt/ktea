package tabs

import (
	tea "charm.land/bubbletea/v2"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/sradmin"
)

type TopicsTabNavigator interface {
	// ToTopicsPage activates the topics page, reloading the topics when refresh is true.
	ToTopicsPage(refresh bool) tea.Cmd

	ToCreateTopicPage() tea.Cmd

	ToTopicConfigPage(topic string) tea.Cmd

	ToPublishPage(topic *kadmin.ListedTopic) tea.Cmd

	// BackFromPublishPage returns to the page the publish page was opened from.
	BackFromPublishPage() tea.Cmd

	ToConsumePage(ConsumePageDetails) tea.Cmd

	// ToCachedConsumptionPage returns to the last opened consume page without re-reading.
	ToCachedConsumptionPage() tea.Cmd

	ToRecordDetailsPage(RecordDetailsPageDetails) tea.Cmd
}

type ConsumePageDetails struct {
	ReadDetails kadmin.ReadDetails
	Topic       *kadmin.ListedTopic
	// OpenSearch opens the expanded search and only starts reading once it is submitted.
	OpenSearch bool
}

type RecordDetailsPageDetails struct {
	Record *kadmin.ConsumerRecord
	// Topic is the topic of the records, a record can be produced to it from the details
	Topic   *kadmin.ListedTopic
	Records []kadmin.ConsumerRecord
	Index   int
	// Filter is the search the records were found with, what it matched is marked.
	Filter *kadmin.Filter
}

type CGroupsTabNavigator interface {
	ToCGroupsPage() tea.Cmd

	ToCGroupTopicsPage(group string) tea.Cmd

	// ToCGroupResetPage opens the reset of the group's offsets, topic is preselected when not "".
	ToCGroupResetPage(group, topic string) tea.Cmd

	// ToCGroupLagPage opens the lag chart of the group, of only topic when it is not "".
	ToCGroupLagPage(group, topic string) tea.Cmd

	// BackFromLagPage returns to the page the lag chart was opened from.
	BackFromLagPage() tea.Cmd
}

// LagMonitorRefusedMsg reports that the lag chart did not open because its monitor could not be started,
// e.g. because too many lags are monitored already.
type LagMonitorRefusedMsg struct {
	Err error
}

type SrTabNavigator interface {
	// ToSubjectsPage activates the subjects page, reloading the subjects when refresh is true.
	ToSubjectsPage(refresh bool) tea.Cmd

	ToCreateSubjectPage() tea.Cmd

	ToSchemaDetailsPage(subject sradmin.Subject) tea.Cmd

	// ToEvolveSchemaPage opens the page that checks a new version of a subject, and registers it.
	ToEvolveSchemaPage(details EvolveSchemaPageDetails) tea.Cmd

	// BackFromEvolveSchemaPage returns to the page the evolve schema page was opened from, as it was left.
	BackFromEvolveSchemaPage() tea.Cmd
}

type EvolveSchemaPageDetails struct {
	// Subject is the subject to evolve. Its Versions are empty when it is not known which there are,
	// e.g. when the user typed its name.
	Subject sradmin.Subject
	// Schema is the text to start from.
	Schema string
	// Type is the schema type of Schema, empty when it is not known.
	Type string
	// Check starts checking Schema right away instead of letting the user edit it first.
	Check bool
	// FromRegister is set when the page is opened to register what was typed in the register page.
	FromRegister bool
}

type ClustersTabNavigator interface {
	ToClustersPage() tea.Cmd
}

// KConBackgroundMsg is the result of a step of changing a connector. It has to reach the page that waits for it also
// when another tab is viewed.
type KConBackgroundMsg interface{ KConBackground() }

type KConTabNavigator interface {
	ToKConsPage() tea.Cmd
	// ToConnectorsPage returns to the connectors of the Connect cluster that was opened last, listing them
	// again when refresh is true.
	ToConnectorsPage(refresh bool) tea.Cmd
	// ToConnectorConfigPage shows the config of the connector, opened in the editor with edit.
	ToConnectorConfigPage(connector string, edit bool) tea.Cmd
	ToConnectorOffsetsPage(connector string) tea.Cmd
	// ToCreateConnectorPage creates a connector from a plugin, or from the config of the connector cloned.
	ToCreateConnectorPage(cloned string) tea.Cmd
}
