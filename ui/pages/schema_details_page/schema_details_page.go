package schema_details_page

import (
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/chips"
	"github.com/jonas-grgt/ktea/ui/components/confirm"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"slices"
	"sort"
	"strconv"
	"time"
)

var (
	actionCopy   = keymap.Define("schema_details.copy", "schema_details", "c")
	actionSelect = keymap.Define("schema_details.select", "schema_details", "enter")
	actionBack   = keymap.Define("schema_details.back", "schema_details", "esc")
	actionEvolve = keymap.Define("schema_details.evolve", "schema_details", "e")
)

type Model struct {
	cmdbar        *CmdBar
	confirm       *confirm.Model
	schemaDeleter sradmin.SchemaDeleter
	schemas       []sradmin.Schema
	vp            *viewport.Model
	subject       sradmin.Subject
	versionChips  *chips.Model
	schemaLister  sradmin.VersionLister
	// req is the listing the page waits for. The results of older listings,
	// also those of the page of another subject, are dropped.
	req                     async.Tracker
	activeSchema            *sradmin.Schema
	atLeastOneSchemaDeleted bool
	updatedSchemas          []sradmin.Schema
	clipWriter              clipper.Writer
	navigator               tabs.SrTabNavigator
}

// allSchemasDeletedMsg signals, after a short delay, that the last schema got deleted.
type allSchemasDeletedMsg struct{}

type SchemaCopiedMsg struct {
}

type CopyErrorMsg struct {
	Err error
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	var views []string

	views = append(views, m.cmdbar.View(ktx, renderer))

	if m.schemas != nil {
		if m.vp == nil {
			vp := viewport.New(viewport.WithWidth(ktx.WindowWidth-3), viewport.WithHeight(ktx.AvailableHeight-4))
			m.vp = &vp
			m.createVersionChipsView()
		}
		if m.vp != nil {
			if len(m.updatedSchemas) != 0 && len(m.schemas) != len(m.updatedSchemas) {
				m.schemas = m.updatedSchemas
				m.createVersionChipsView()
			}
			m.vp.SetHeight(ktx.AvailableHeight - 5)
			m.vp.SetWidth(ktx.WindowWidth - 3)
			views = append(views, lipgloss.NewStyle().
				PaddingTop(1).
				PaddingLeft(1).
				Render(m.versionChips.View(ktx, renderer)))
			views = append(views, lipgloss.JoinHorizontal(lipgloss.Top,
				lipgloss.NewStyle().
					PaddingTop(0).
					PaddingLeft(1).
					Render("ID      : "),
				lipgloss.NewStyle().
					Bold(true).
					Render(m.activeSchema.Id)))

			m.vp.SetContent(ui.PrettyPrintJson(m.activeSchema.Value))
			views = append(views, renderer.RenderWithStyle(m.vp.View(), styles.TextViewPort))
		}
	} else {
		m.versionChips = chips.New("Versions")
	}

	return m.confirm.View(ui.JoinVertical(lipgloss.Top, views...), ktx.WindowWidth, ktx.AvailableHeight)
}

func (m *Model) createVersionChipsView() {
	var versions []string
	for _, schema := range m.schemas {
		versions = append(versions, strconv.Itoa(schema.Version))
	}
	m.versionChips = chips.New("Versions", versions...)
	m.versionChips.ActivateByLabel(strconv.Itoa(m.activeSchema.Version))
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	// drop the messages of a listing this page does not wait for
	switch msg := msg.(type) {
	case sradmin.SchemaListingStarted:
		if m.req.Stale(msg.ReqID) {
			// still awaited, so the listing completes, its result is dropped below
			return msg.AwaitCompletion
		}
	case sradmin.SchemasListed:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	}

	if cmd, ok := m.confirm.Intercept(msg); ok {
		return cmd
	}

	var cmds []tea.Cmd

	if m.cmdbar.active == nil {
		cmd := m.versionChips.Update(msg)
		cmds = append(cmds, cmd)
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, actionDeleteVersion):
			if m.cmdbar.active == nil && m.schemas != nil {
				m.confirmDelete()
				return nil
			}
		case keymap.Matches(msg, actionEvolve):
			if m.cmdbar.active == nil && m.schemas != nil {
				return m.evolve()
			}
		case keymap.Matches(msg, actionBack):
			if m.cmdbar.active != nil {
				pmsg, _ := m.cmdbar.Update(msg)
				if pmsg == nil {
					return nil
				}
			}
			return m.navigator.ToSubjectsPage(m.atLeastOneSchemaDeleted)
		case keymap.Matches(msg, actionSelect):
			if m.cmdbar.active == nil {
				version, _ := strconv.Atoi(m.versionChips.SelectedLabel())
				m.activeSchema = nil
				for _, schema := range m.schemas {
					if schema.Version == version {
						m.activeSchema = &schema
					}
				}
				if m.activeSchema == nil {
					panic("No schema found that matches " + m.versionChips.SelectedLabel())
				}
			}
		case keymap.Matches(msg, actionCopy):
			err := m.clipWriter.Write(m.activeSchema.Value)
			if err != nil {
				cmds = append(cmds, ui.PublishMsg(CopyErrorMsg{Err: err}))
			} else {
				cmds = append(cmds, ui.PublishMsg(SchemaCopiedMsg{}))
			}
		}
	case sradmin.SchemasListed:
		m.schemas = msg.Schemas
		sort.Slice(m.schemas, func(i int, j int) bool {
			return m.schemas[i].Version < m.schemas[j].Version
		})
		m.activeSchema = m.latestSchema()
	case allSchemasDeletedMsg:
		return m.navigator.ToSubjectsPage(true)
	case sradmin.SchemaListingStarted:
		cmds = append(cmds, msg.AwaitCompletion)
	case sradmin.SchemaDeletionStartedMsg:
		cmds = append(cmds, msg.AwaitCompletion)
	case sradmin.SchemaDeletedMsg:
		m.atLeastOneSchemaDeleted = true
		for i, schema := range m.schemas {
			if schema.Version == msg.Version {
				m.updatedSchemas = slices.Delete(m.schemas, i, i+1)
				break
			}
		}
		if len(m.updatedSchemas) == 0 {
			cmds = append(cmds, func() tea.Msg {
				time.Sleep(5 * time.Second)
				return allSchemasDeletedMsg{}
			})
		}
	}

	msg, cmd := m.cmdbar.Update(msg)
	cmds = append(cmds, cmd)

	if m.vp != nil {
		vp, cmd := m.vp.Update(msg)
		m.vp = &vp
		cmds = append(cmds, cmd)
	}

	return tea.Batch(cmds...)
}

// evolve opens the page to register a new version, starting from the latest one.
func (m *Model) evolve() tea.Cmd {
	latest := m.latestSchema()
	if latest == nil || latest.Err != nil {
		return nil
	}
	subject := m.subject
	subject.Versions = nil
	for _, schema := range m.schemas {
		subject.Versions = append(subject.Versions, schema.Version)
	}
	return m.navigator.ToEvolveSchemaPage(tabs.EvolveSchemaPageDetails{
		Subject: subject,
		Schema:  ui.FormatSchema(latest.Value, latest.Type),
		Type:    latest.Type,
	})
}

func (m *Model) confirmDelete() {
	version, err := strconv.Atoi(m.versionChips.SelectedLabel())
	if err != nil {
		panic(fmt.Sprintf("Version (%s) cannot be converted to int", m.versionChips.SelectedLabel()))
	}
	subject := m.subject.Name
	m.confirm.Open(
		"Delete Schema Version",
		lipgloss.NewStyle().Foreground(styles.Current.Accent).Bold(true).Render("Delete version ")+
			lipgloss.NewStyle().Bold(true).Render(strconv.Itoa(version))+
			lipgloss.NewStyle().Foreground(styles.Current.Accent).Bold(true).Render(" of schema?"),
		func() tea.Msg { return m.schemaDeleter.DeleteSchema(subject, version) },
	)
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	if m.confirm.IsOpen() {
		return m.confirm.Shortcuts()
	}
	return []statusbar.Shortcut{
		{
			Name:       "Prev Version",
			Keybinding: chips.PreviousHint(),
		},
		{
			Name:       "Next Version",
			Keybinding: chips.NextHint(),
		},
		{
			Name:       "Select Version",
			Keybinding: keymap.Hint(actionSelect),
		},
		{
			Name:       "Delete Version",
			Keybinding: keymap.Hint(actionDeleteVersion),
		},
		{
			Name:       "Copy Schema",
			Keybinding: keymap.Hint(actionCopy),
		},
		{
			Name:       "Evolve",
			Keybinding: keymap.Hint(actionEvolve),
		},
		{
			Name:       "Go Back",
			Keybinding: keymap.Hint(actionBack),
		},
	}
}

func (m *Model) Title() string {
	schema := m.latestSchema()
	if schema != nil {
		// wait until schemas have been loaded
		return "Subjects / " + m.subject.Name + " / Versions / " + strconv.Itoa(schema.Version)
	}
	return ""
}

func (m *Model) latestSchema() *sradmin.Schema {
	if m.schemas == nil {
		return nil
	}
	var latest = slices.MaxFunc(m.schemas, func(a sradmin.Schema, b sradmin.Schema) int {
		if a.Version >= b.Version {
			return a.Version
		}
		return b.Version
	})
	return &latest
}

func New(
	schemaLister sradmin.VersionLister,
	schemaDeleter sradmin.SchemaDeleter,
	subject sradmin.Subject,
	clipWriter clipper.Writer,
	navigator tabs.SrTabNavigator,
) (*Model, tea.Cmd) {

	model := &Model{
		subject:      subject,
		schemaLister: schemaLister,
		clipWriter:   clipWriter,
		navigator:    navigator,
	}

	schemaDeletedMsg := func(msg sradmin.SchemaDeletedMsg, m *notifier.Model) (bool, tea.Cmd) {
		if len(model.updatedSchemas) == 0 {
			m.ShowSuccessMsg(fmt.Sprintf("Deleted last schema with version %d of subject, returning to subjects list.", msg.Version))
		} else {
			m.ShowSuccessMsg(fmt.Sprintf("Schema with version %d has been deleted", msg.Version))
		}
		return true, m.AutoHideCmd("schema-details-cmd-bar")
	}

	model.cmdbar = NewCmdBar(schemaDeletedMsg)
	model.confirm = confirm.New()
	model.schemaDeleter = schemaDeleter

	return model, model.listVersions()
}

// listVersions starts a new listing of the subject's schemas, replacing the one the page waits for.
// The listing is tagged here, a Cmd runs on its own goroutine.
func (m *Model) listVersions() tea.Cmd {
	id := m.req.Start()
	lister := m.schemaLister
	subject := m.subject
	return func() tea.Msg {
		msg := lister.ListVersions(subject.Name, subject.Versions)
		if started, ok := msg.(sradmin.SchemaListingStarted); ok {
			started.ReqID = id
			return started
		}
		return msg
	}
}
