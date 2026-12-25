package create_schema_page

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

var actionBack = keymap.Define("create_schema.back", "create_schema", "esc")

type state int

const (
	entering state = 0
	creating state = 1
)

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

type Model struct {
	values
	form                    *huh.Form
	schemaCreator           sradmin.SchemaCreator
	cmdBar                  *cmdbar.NotifierCmdBar
	state                   state
	ktx                     *kontext.ProgramKtx
	schemaInput             *huh.Text
	createdAtLeastOneSchema bool
	navigator               tabs.SrTabNavigator
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	cmdbarView := m.cmdBar.View(ktx, renderer)

	if m.form == nil {
		m.form = newForm(m)
	}

	// the terminal may have been resized since the form was built; resizing
	// the textarea in place keeps whatever the user already typed
	m.schemaInput.WithHeight(schemaInputHeight(ktx))
	m.form.WithHeight(max(ktx.AvailableHeight-formChromeHeight, 1))

	return ui.JoinVertical(
		lipgloss.Top,
		cmdbarView,
		renderer.RenderWithStyle(ui.RenderForm(m.form, huh.LayoutDefault), styles.Form),
	)
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd

	if m.form != nil {
		form, cmd := m.form.Update(msg)
		cmds = append(cmds, cmd)

		if f, ok := form.(*huh.Form); ok {
			m.form = f
		}

		if m.form.State == huh.StateCompleted && m.state == entering {
			m.state = creating
			return func() tea.Msg {
				return m.schemaCreator.CreateSchema(sradmin.SubjectCreationDetails{
					Subject: m.subject,
					Schema:  m.schema,
				})
			}
		}
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		{
			switch {
			case keymap.Matches(msg, actionBack):
				if m.state == creating {
					return nil
				}
				cmds = append(cmds, m.navigator.ToSubjectsPage(m.createdAtLeastOneSchema))
			default:
				m.cmdBar.Notifier.Idle()
			}
		}
	case sradmin.SchemaCreatedMsg:
		m.createdAtLeastOneSchema = true
		m.state = entering
		m.values = values{}
		m.form = nil
	case sradmin.SchemaCreationErrMsg:
		// the form is rebuilt with what was typed, so a rejected schema can be fixed
		m.state = entering
		m.form = nil
	case sradmin.SchemaCreationStartedMsg:
		m.state = creating
		cmds = append(cmds, msg.AwaitCompletion)
	}

	_, _, cmd := m.cmdBar.Update(msg)
	cmds = append(cmds, cmd)

	return tea.Batch(cmds...)
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	return []statusbar.Shortcut{
		{"Confirm", "enter"},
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

func New(schemaCreator sradmin.SchemaCreator, ktx *kontext.ProgramKtx, navigator tabs.SrTabNavigator) (*Model, tea.Cmd) {
	model := &Model{}
	model.navigator = navigator
	model.ktx = ktx
	model.schemaCreator = schemaCreator
	model.state = entering
	notifierCmdBar := cmdbar.NewNotifierCmdBar("create-schema-page")
	cmdbar.BindNotificationHandler(notifierCmdBar, func(msg sradmin.SchemaCreationStartedMsg, m *notifier.Model) (bool, tea.Cmd) {
		cmd := m.SpinWithLoadingMsg("Creating Schema")
		return true, cmd
	})
	cmdbar.BindNotificationHandler(notifierCmdBar, func(msg sradmin.SchemaCreatedMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowSuccessMsg("Schema created")
		return true, nil
	})
	cmdbar.BindNotificationHandler(notifierCmdBar, func(msg notifier.HideNotificationMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.Idle()
		return true, nil
	})
	cmdbar.BindNotificationHandler(notifierCmdBar, func(msg sradmin.SchemaCreationErrMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowErrorMsg("Schema creation failed", msg.Err)
		return true, nil
	})
	model.cmdBar = notifierCmdBar
	return model, nil
}
