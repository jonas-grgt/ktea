package sr_tab

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

func TestSubjectListingReachesSubjectsPageWhileAnotherPageIsActive(t *testing.T) {
	ktx := tests.NewKontext()

	t.Run("listing error", func(t *testing.T) {
		m, _ := New(sradmin.NewMock(), ktx, statusbar.New())
		m.ToCreateSubjectPage()

		m.Update(sradmin.SubjectListingErrorMsg{Err: errors.New("registry unreachable")})

		m.ToSubjectsPage(false)
		render := ansi.Strip(m.View(ktx, tests.Renderer))
		assert.Contains(t, render, "registry unreachable")
		assert.NotContains(t, render, "Loading subjects")
	})

	t.Run("listed subjects", func(t *testing.T) {
		m, _ := New(sradmin.NewMock(), ktx, statusbar.New())
		m.ToCreateSubjectPage()

		m.Update(sradmin.SubjectsListedMsg{Subjects: []sradmin.Subject{{Name: "orders-value", Versions: []int{1}}}})

		m.ToSubjectsPage(false)
		assert.Contains(t, ansi.Strip(m.View(ktx, tests.Renderer)), "orders-value")
	})
}

type schemaListingSrClient struct {
	*sradmin.MockSrAdmin
}

func (schemaListingSrClient) ListVersions(subject string, _ []int) tea.Msg {
	return sradmin.NewSchemaListingStarted(sradmin.Schema{Id: "1", Value: `{"subject":"` + subject + `"}`, Version: 1})
}

// Open subject A, go back while its schemas load and open subject B: A's schemas must not show under B.
func TestSchemasOfAnotherSubjectAreIgnored(t *testing.T) {
	ktx := tests.NewKontext()
	m, _ := New(schemaListingSrClient{sradmin.NewMock()}, ktx, statusbar.New())

	startedA := m.ToSchemaDetailsPage(sradmin.Subject{Name: "subject-a", Versions: []int{1}})().(sradmin.SchemaListingStarted)
	m.ToSubjectsPage(false)
	startedB := m.ToSchemaDetailsPage(sradmin.Subject{Name: "subject-b", Versions: []int{1}})().(sradmin.SchemaListingStarted)
	m.Update(startedB)

	m.Update(startedA.AwaitCompletion())

	render := ansi.Strip(m.View(ktx, tests.Renderer))
	assert.NotContains(t, render, "subject-a")

	m.Update(startedB.AwaitCompletion())
	assert.Contains(t, ansi.Strip(m.View(ktx, tests.Renderer)), "subject-b")
}

func TestEvolveSchemaPageReturnsToItsOrigin(t *testing.T) {
	ktx := tests.NewKontext()
	m, _ := New(schemaListingSrClient{sradmin.NewMock()}, ktx, statusbar.New())
	started := m.ToSchemaDetailsPage(sradmin.Subject{Name: "subject-a", Versions: []int{1}})().(sradmin.SchemaListingStarted)
	m.Update(started)
	m.Update(started.AwaitCompletion())
	origin := m.active

	m.ToEvolveSchemaPage(tabs.EvolveSchemaPageDetails{Subject: sradmin.Subject{Name: "subject-a"}, Schema: "{}"})

	assert.NotSame(t, origin, m.active)
	assert.Equal(t, "Subjects / subject-a / Evolve", m.active.Title())

	m.BackFromEvolveSchemaPage()

	assert.Same(t, origin, m.active, "the page is as it was left")
	assert.Contains(t, ansi.Strip(m.View(ktx, tests.Renderer)), "subject-a")
}

func TestRegisteringPreviewsTheSchemaFirst(t *testing.T) {
	ktx := tests.NewKontext()
	admin := sradmin.NewMock(func(m *sradmin.MockSrAdmin) {
		m.CheckEvolutionFunc = func(req sradmin.EvolutionRequest) tea.Msg {
			return sradmin.NewEvolutionCheckStarted(sradmin.EvolutionCheck{
				Subject: req.Subject, Candidate: req.Schema, Type: "AVRO", NewSubject: true,
			}, nil)
		}
	})
	m, _ := New(admin, ktx, statusbar.New())
	m.ToCreateSubjectPage()
	m.active.View(ktx, tests.Renderer)
	tests.UpdateKeys(m.active, "orders-value")
	m.Update(m.active.Update(tests.Key(tea.KeyEnter))())
	tests.UpdateKeys(m.active, `{"type":"string"}`)

	// what the register page asks for is previewed
	cmd := m.Update(tests.Key(tea.KeyEnter))
	cmd = m.Update(cmd())
	cmd = m.Update(cmd())

	assert.Equal(t, "Subjects / orders-value / Evolve", m.active.Title())
	started := cmd()
	assert.IsType(t, sradmin.EvolutionCheckStartedMsg{}, started)
	for _, msg := range tests.ExecuteBatchCmd(m.Update(started)) {
		if checked, ok := msg.(sradmin.EvolutionCheckedMsg); ok {
			m.Update(checked)
		}
	}
	render := ansi.Strip(m.active.View(ktx, tests.Renderer))
	assert.Contains(t, render, "NEW SUBJECT")

	t.Run("escape returns to the register page, with what was typed", func(t *testing.T) {
		m.Update(tests.Key(tea.KeyEsc))
		assert.Equal(t, "Subjects / orders-value / Evolve", m.active.Title(), "the first escape returns to editing")

		m.Update(tests.Key(tea.KeyEsc))

		assert.Equal(t, "Subjects / Register New", m.active.Title())
		render := ansi.Strip(m.active.View(tests.NewKontext(), tests.Renderer))
		assert.Contains(t, render, "orders-value")
		assert.Contains(t, render, `{"type":"string"}`)
	})
}
