package create_schema_page

import (
	tea "charm.land/bubbletea/v2"
	"errors"
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"github.com/stretchr/testify/assert"
	"strings"
	"testing"
)

type MockSubjectCreator struct{}

func (m *MockSubjectCreator) CreateSchema(details sradmin.SubjectCreationDetails) tea.Msg {
	return details
}

func TestCreateSubjectsPage(t *testing.T) {
	t.Run("Create schema", func(t *testing.T) {
		subjectPage, _ := New(&MockSubjectCreator{}, tests.Kontext, tabs.NewMockSrTabNavigator())
		// initialize form
		subjectPage.View(tests.Kontext, tests.Renderer)

		tests.UpdateKeys(subjectPage, "subject")
		cmd := subjectPage.Update(tests.Key(tea.KeyEnter))
		// next field
		subjectPage.Update(cmd())

		tests.UpdateKeys(subjectPage, "{\"type\":\"string\"}")
		msgs := tests.Submit(subjectPage)

		assert.Len(t, msgs, 1)
		assert.IsType(t, sradmin.SubjectCreationDetails{}, msgs[0])
		assert.Equal(t, sradmin.SubjectCreationDetails{
			Subject: "subject",
			Schema:  "{\"type\":\"string\"}",
		}, msgs[0])

		t.Run("Create another schema", func(t *testing.T) {
			subjectPage.Update(sradmin.SchemaCreatedMsg{})
			// re-initialize form
			subjectPage.View(tests.Kontext, tests.Renderer)

			tests.UpdateKeys(subjectPage, "subject")
			cmd := subjectPage.Update(tests.Key(tea.KeyEnter))
			// next field
			subjectPage.Update(cmd())

			tests.UpdateKeys(subjectPage, "{\"type\":\"string\"}")
			msgs = tests.Submit(subjectPage)

			assert.Len(t, msgs, 1)
			assert.Contains(t, msgs, sradmin.SubjectCreationDetails{
				Subject: "subject",
				Schema:  "{\"type\":\"string\"}",
			})
		})
	})

	t.Run("Unable to go back when schema is being created", func(t *testing.T) {
		subjectPage, _ := New(&MockSubjectCreator{}, tests.Kontext, tabs.NewMockSrTabNavigator())
		// initialize form
		subjectPage.View(tests.Kontext, tests.Renderer)

		tests.UpdateKeys(subjectPage, "subject")
		cmd := subjectPage.Update(tests.Key(tea.KeyEnter))
		// next field
		subjectPage.Update(cmd())

		tests.UpdateKeys(subjectPage, "{\"type\":\"string\"}")
		tests.Submit(subjectPage)

		cmds := subjectPage.Update(tests.Key(tea.KeyEsc))

		assert.Nil(t, cmds)
	})

	t.Run("Esc goes back not refreshing when no schemas were created", func(t *testing.T) {
		subjectPage, _ := New(&MockSubjectCreator{}, tests.Kontext, tabs.NewMockSrTabNavigator())
		// initialize form
		subjectPage.View(tests.Kontext, tests.Renderer)

		cmds := subjectPage.Update(tests.Key(tea.KeyEsc))
		msgs := tests.ExecuteBatchCmd(cmds)

		assert.Contains(t, msgs, tabs.ToSubjectsPageCalledMsg{Refresh: false})
	})

	t.Run("Esc goes back refreshing when a schema has been created", func(t *testing.T) {
		subjectPage, _ := New(&MockSubjectCreator{}, tests.Kontext, tabs.NewMockSrTabNavigator())
		// initialize form
		subjectPage.View(tests.Kontext, tests.Renderer)

		subjectPage.Update(sradmin.SchemaCreatedMsg{})

		cmds := subjectPage.Update(tests.Key(tea.KeyEsc))
		msgs := tests.ExecuteBatchCmd(cmds)

		assert.Contains(t, msgs, tabs.ToSubjectsPageCalledMsg{Refresh: true})
	})

	t.Run("Subject is mandatory", func(t *testing.T) {
		subjectPage, _ := New(&MockSubjectCreator{}, tests.Kontext, tabs.NewMockSrTabNavigator())
		// initialize form
		subjectPage.View(tests.Kontext, tests.Renderer)

		subjectPage.Update(tests.Key(tea.KeyEnter))

		render := ansi.Strip(subjectPage.View(tests.Kontext, tests.Renderer))

		assert.Contains(t, render, "subject cannot be empty")
	})

	t.Run("Schema is mandatory", func(t *testing.T) {
		subjectPage, _ := New(&MockSubjectCreator{}, tests.Kontext, tabs.NewMockSrTabNavigator())
		// initialize form
		subjectPage.View(tests.Kontext, tests.Renderer)

		tests.UpdateKeys(subjectPage, "subject")
		cmd := subjectPage.Update(tests.Key(tea.KeyEnter))
		// next field
		subjectPage.Update(cmd())

		subjectPage.Update(tests.Key(tea.KeyEnter))

		render := ansi.Strip(subjectPage.View(tests.Kontext, tests.Renderer))

		assert.Contains(t, render, "schema cannot be empty")
	})
}

func TestInputIsKeptWhenCreationFails(t *testing.T) {
	// given
	page, _ := New(&MockSubjectCreator{}, tests.Kontext, tabs.NewMockSrTabNavigator())
	page.View(tests.Kontext, tests.Renderer)
	tests.UpdateKeys(page, "subject")
	cmd := page.Update(tests.Key(tea.KeyEnter))
	page.Update(cmd())
	tests.UpdateKeys(page, "{\"type\":\"string\"}")
	tests.Submit(page)

	// when
	page.Update(sradmin.SchemaCreationErrMsg{Err: errors.New("invalid schema")})

	// then
	render := ansi.Strip(page.View(tests.Kontext, tests.Renderer))
	assert.Contains(t, render, "subject")
	assert.Contains(t, render, "{\"type\":\"string\"}")

	t.Run("it can be submitted again", func(t *testing.T) {
		// the form starts at the subject again
		cmd := page.Update(tests.Key(tea.KeyEnter))
		page.Update(cmd())
		msgs := tests.Submit(page)

		assert.Equal(t, []tea.Msg{sradmin.SubjectCreationDetails{
			Subject: "subject",
			Schema:  "{\"type\":\"string\"}",
		}}, msgs)
	})

	t.Run("it is cleared once a schema is created", func(t *testing.T) {
		page.Update(sradmin.SchemaCreatedMsg{})

		render := ansi.Strip(page.View(tests.Kontext, tests.Renderer))
		assert.NotContains(t, render, "{\"type\":\"string\"}")
	})
}

func TestSchemaFormStaysVisibleWhileSubmitting(t *testing.T) {
	// given
	// the shared kontext is drained by the cmdbar of earlier tests
	ktx := tests.NewKontext()
	page, _ := New(&MockSubjectCreator{}, ktx, tabs.NewMockSrTabNavigator())
	page.View(ktx, tests.Renderer)
	tests.UpdateKeys(page, "subject")
	cmd := page.Update(tests.Key(tea.KeyEnter))
	page.Update(cmd())
	tests.UpdateKeys(page, "{\"type\":\"string\"}")

	// when
	tests.Submit(page)
	page.Update(sradmin.SchemaCreationStartedMsg{})

	// then
	render := ansi.Strip(page.View(ktx, tests.Renderer))
	assert.Contains(t, render, "subject")
	assert.Contains(t, render, "{\"type\":\"string\"}")
}

func TestSchemaInputFollowsResize(t *testing.T) {
	ktx := *tests.NewKontext()
	ktx.AvailableHeight = 40
	page, _ := New(&MockSubjectCreator{}, &ktx, tabs.NewMockSrTabNavigator())
	page.View(&ktx, tests.Renderer)

	tests.UpdateKeys(page, "subject")
	cmd := page.Update(tests.Key(tea.KeyEnter))
	page.Update(cmd())
	tests.UpdateKeys(page, "{\"type\":\"string\"}")

	small := ansi.Strip(page.View(&ktx, tests.Renderer))
	ktx.AvailableHeight = 20
	smaller := ansi.Strip(page.View(&ktx, tests.Renderer))

	assert.Less(t, len(strings.Split(smaller, "\n")), len(strings.Split(small, "\n")))
	assert.Contains(t, smaller, "subject")
	assert.Contains(t, smaller, "{\"type\":\"string\"}")
}
