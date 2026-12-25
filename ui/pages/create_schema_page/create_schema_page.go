package create_schema_page

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"fmt"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

var actionBack = keymap.Define("create_schema.back", "create_schema", "esc")

// schemaInputChromeHeight is the number of rows the page needs besides the
// schema textarea: the subject field, titles, validation errors and padding.
const schemaInputChromeHeight = 9

// formChromeHeight is the number of rows around the form that the form's own
// viewport must not claim.
const formChromeHeight = 3

type values struct {
	subject string
	schema  string
}

// Model asks for the subject and the schema to register. It does not register anything itself: the evolve
// schema page checks the schema with the registry and shows how it differs from the latest version of the subject,
// or that the subject is new, before it registers it.
type Model struct {
	values
	form        *huh.Form
	ktx         *kontext.ProgramKtx
	schemaInput *huh.Text
	navigator   tabs.SrTabNavigator
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	if m.form == nil {
		m.form = newForm(m)
	}

	// the terminal may have been resized since the form was built; resizing
	// the textarea in place keeps whatever the user already typed
	m.schemaInput.WithHeight(schemaInputHeight(ktx))
	m.form.WithHeight(max(ktx.AvailableHeight-formChromeHeight, 1))

	return renderer.RenderWithStyle(ui.RenderForm(m.form, huh.LayoutDefault), styles.Form)
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	if m.form != nil {
		var form huh.Model
		form, cmd = m.form.Update(msg)
		if f, ok := form.(*huh.Form); ok {
			m.form = f
		}

		if m.form.State == huh.StateCompleted {
			// the form is rebuilt with what was typed when the user comes back to fix it
			m.form = nil
			return m.navigator.ToEvolveSchemaPage(tabs.EvolveSchemaPageDetails{
				Subject:      sradmin.Subject{Name: m.subject},
				Schema:       m.schema,
				Check:        true,
				FromRegister: true,
			})
		}
	}

	if key, ok := msg.(tea.KeyPressMsg); ok && keymap.Matches(key, actionBack) {
		return tea.Batch(cmd, m.navigator.ToSubjectsPage(false))
	}
	return cmd
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	return []statusbar.Shortcut{
		{"Preview", "enter"},
		{"Next Field", "tab"},
		{"Prev. Field", "s-tab"},
		{"Go Back", keymap.Hint(actionBack)},
	}
}

func (m *Model) Title() string {
	return "Subjects / Register New"
}

func schemaInputHeight(ktx *kontext.ProgramKtx) int {
	return max(ktx.AvailableHeight-schemaInputChromeHeight, 1)
}

// newForm builds a form holding the values of the model.
func newForm(model *Model) *huh.Form {
	schemaInput := huh.NewText().
		Value(&model.values.schema).
		Title("Schema").
		Placeholder(`{"type": "record", "name": "Order", "fields": [{"name": "id", "type": "string"}]}`).
		Validate(func(v string) error {
			if v == "" {
				return fmt.Errorf("schema cannot be empty")
			}
			return nil
		}).
		WithHeight(schemaInputHeight(model.ktx)).(*huh.Text)
	model.schemaInput = schemaInput
	form := huh.NewForm(huh.NewGroup(
		huh.NewInput().
			Value(&model.values.subject).
			Title("Subject").
			Placeholder("orders-value").
			Validate(func(v string) error {
				if v == "" {
					return fmt.Errorf("subject cannot be empty")
				}
				return nil
			}),
		schemaInput,
	)).WithTheme(styles.Huh)
	form.Init()
	return form
}

func New(ktx *kontext.ProgramKtx, navigator tabs.SrTabNavigator) (*Model, tea.Cmd) {
	return &Model{navigator: navigator, ktx: ktx}, nil
}
