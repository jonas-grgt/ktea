package sradmin

import tea "charm.land/bubbletea/v2"

type SubjectLister interface {
	// ListSubjects returns a sradmin.SubjectListingStartedMsg
	ListSubjects() tea.Msg
}

type SubjectCreationDetails struct {
	Subject string
	Schema  string
	// Type is the schema type, Avro when empty
	Type string
}

// SchemaCreator registers a schema
type SchemaCreator interface {
	CreateSchema(details SubjectCreationDetails) tea.Msg
}

type SubjectDeleter interface {
	HardDeleteSubject(subject string) tea.Msg

	SoftDeleteSubject(subject string) tea.Msg
}

type SchemaDeleter interface {
	DeleteSchema(subject string, version int) tea.Msg
}

type VersionLister interface {
	ListVersions(subject string, versions []int) tea.Msg
}

type GlobalCompatibilityLister interface {
	ListGlobalCompatibility() tea.Msg
}
