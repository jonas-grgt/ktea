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
}

type ClustersTabNavigator interface {
	ToClustersPage() tea.Cmd
}

type KConTabNavigator interface {
	ToKConsPage() tea.Cmd
}
