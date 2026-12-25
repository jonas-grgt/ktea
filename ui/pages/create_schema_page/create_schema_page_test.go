package create_schema_page

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"github.com/stretchr/testify/assert"
	"strings"
	"testing"
)

func newPage() *Model {
	page, _ := New(tests.NewKontext(), tabs.NewMockSrTabNavigator())
	// initialize form
	page.View(tests.NewKontext(), tests.Renderer)
	return page
}

func fill(page *Model, subject, schema string) {
	tests.UpdateKeys(page, subject)
	cmd := page.Update(tests.Key(tea.KeyEnter))
	// next field
	page.Update(cmd())
	tests.UpdateKeys(page, schema)
}

func TestCreateSubjectsPage(t *testing.T) {
	t.Run("The schema is previewed, not registered right away", func(t *testing.T) {
		page := newPage()
		fill(page, "subject", "{\"type\":\"string\"}")

		msgs := tests.Submit(page)

		assert.Equal(t, []tea.Msg{tabs.ToEvolveSchemaPageCalledMsg{Details: tabs.EvolveSchemaPageDetails{
			Subject:      sradmin.Subject{Name: "subject"},
			Schema:       "{\"type\":\"string\"}",
			Check:        true,
			FromRegister: true,
		}}}, msgs)
	})

	t.Run("What was typed is still there when the user comes back", func(t *testing.T) {
		page := newPage()
		fill(page, "subject", "{\"type\":\"string\"}")
		tests.Submit(page)

		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "subject")
		assert.Contains(t, render, "{\"type\":\"string\"}")

		t.Run("and can be previewed again", func(t *testing.T) {
			// the form starts at the subject again
			cmd := page.Update(tests.Key(tea.KeyEnter))
			page.Update(cmd())

			msgs := tests.Submit(page)

			assert.Equal(t, []tea.Msg{tabs.ToEvolveSchemaPageCalledMsg{Details: tabs.EvolveSchemaPageDetails{
				Subject:      sradmin.Subject{Name: "subject"},
				Schema:       "{\"type\":\"string\"}",
				Check:        true,
				FromRegister: true,
			}}}, msgs)
		})
	})

	t.Run("Esc goes back without refreshing", func(t *testing.T) {
		page := newPage()

		cmds := page.Update(tests.Key(tea.KeyEsc))
		msgs := tests.ExecuteBatchCmd(cmds)

		assert.Contains(t, msgs, tabs.ToSubjectsPageCalledMsg{Refresh: false})
	})

	t.Run("Subject is mandatory", func(t *testing.T) {
		page := newPage()

		page.Update(tests.Key(tea.KeyEnter))

		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
		assert.Contains(t, render, "subject cannot be empty")
	})

	t.Run("Schema is mandatory", func(t *testing.T) {
		page := newPage()
		tests.UpdateKeys(page, "subject")
		cmd := page.Update(tests.Key(tea.KeyEnter))
		// next field
		page.Update(cmd())

		page.Update(tests.Key(tea.KeyEnter))

		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
		assert.Contains(t, render, "schema cannot be empty")
	})

	t.Run("The shortcuts", func(t *testing.T) {
		page := newPage()

		var names []string
		for _, s := range page.Shortcuts() {
			names = append(names, s.Name)
		}

		assert.Equal(t, []string{"Preview", "Next Field", "Prev. Field", "Go Back"}, names)
	})
}

func TestSchemaInputFollowsResize(t *testing.T) {
	ktx := *tests.NewKontext()
	ktx.AvailableHeight = 40
	page, _ := New(&ktx, tabs.NewMockSrTabNavigator())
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
