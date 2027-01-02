package settings_page

import (
	"cmp"
	"fmt"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"
	"slices"
	"strings"

	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// sections are the scopes of the key bindings in the order they are listed, with their titles.
// Scopes that are not listed follow, title cased.
var sections = []struct{ scope, name string }{
	{"global", "Everywhere"},
	{"table", "Tables"},
	{"cmdbar", "Search, Sort & Delete"},
	{"chips", "Chips"},
	{"help", "Help"},
	{"topics", "Topics"},
	{"topic_configs", "Topic Configs"},
	{"create_topic", "Create Topic"},
	{"publish", "Produce Record"},
	{"records", "Records"},
	{"search", "Search Records"},
	{"details", "Record Details"},
	{"transform", "Transformation"},
	{"cgroups", "Consumer Groups"},
	{"cgroup_offsets", "Consumer Group Offsets"},
	{"cgroup_reset", "Reset Consumer Group Offsets"},
	{"subjects", "Schema Registry"},
	{"schema_details", "Schema Details"},
	{"create_schema", "Create Schema"},
	{"kcon_clusters", "Kafka Connect Clusters"},
	{"kcon", "Kafka Connect"},
	{"kcon_create", "Create Connector"},
	{"kcon_config", "Connector Config"},
	{"kcon_offsets", "Connector Offsets"},
	{"clusters", "Clusters"},
	{"ccloud", "Confluent Cloud"},
	{"upsert_cluster", "Edit Cluster"},
}

// sectionOrder is the position of a scope in sections, unlisted scopes come last.
func sectionOrder(scope string) int {
	for i, s := range sections {
		if s.scope == scope {
			return i
		}
	}
	return len(sections)
}

// sectionName is the title of a scope, e.g. "Record Details" for details.
func sectionName(scope string) string {
	if i := sectionOrder(scope); i < len(sections) {
		return sections[i].name
	}
	return titleCase(scope)
}

// actionName is the action without its scope, e.g. "Toggle preview" for records.toggle_preview.
func actionName(a keymap.Action) string {
	_, name, found := strings.Cut(string(a), ".")
	if !found {
		name = string(a)
	}
	name = strings.ReplaceAll(name, "_", " ")
	return strings.ToUpper(name[:1]) + name[1:]
}

func titleCase(s string) string {
	words := strings.Fields(strings.ReplaceAll(s, "_", " "))
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// keysText shows the keys of an action, e.g. "C-s, x", or that it is unbound.
func keysText(keys []string) string {
	if len(keys) == 0 {
		return "unbound"
	}
	shown := make([]string, len(keys))
	for i, k := range keys {
		shown[i] = keymap.Display(k)
	}
	return strings.Join(shown, ", ")
}

// Keys lists the key bindings grouped by the screen they apply to.
// Its own keys are fixed, so a binding can always be fixed here.
type Keys struct {
	path     string
	bindings []keymap.Binding
	table    table.Model
	border   *border.Model
	// filter narrows the bindings while filtering or once confirmed with enter
	filter    textinput.Model
	filtering bool
	// edit is the popup that changes the keys of the selected action, nil when closed
	edit *keyEdit
}

func (m *Keys) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	m.bindings = m.filtered()

	var rows []table.Row
	previous := ""
	for _, b := range m.bindings {
		marker, section := "", ""
		if b.Changed() {
			marker = "●"
		}
		// the section is shown once at the start of its group
		if b.Scope != previous {
			section = sectionName(b.Scope)
			previous = b.Scope
		}
		rows = append(rows, table.Row{marker, section, actionName(b.Action), keysText(b.Keys), keysText(b.Defaults)})
	}

	var above []string
	if err := keymap.FileError(); err != nil {
		above = append(above, styles.FG(styles.Current.Error).Width(ktx.WindowWidth).Render(" "+err.Error()))
	}
	if m.filtering || m.filter.Value() != "" {
		above = append(above, " "+m.filter.View())
	}

	keysWidth := max((ktx.WindowWidth-2-ktable.RowWidth([]table.Column{{Width: 2}, {Width: 24}, {Width: 28}}))/2-2, 10)
	m.table.SetColumns([]table.Column{
		{Title: "", Width: 2},
		{Title: "Section", Width: 24},
		{Title: "Action", Width: 28},
		{Title: "Keys", Width: keysWidth},
		{Title: "Default", Width: keysWidth},
	})
	m.table.SetWidth(ktx.WindowWidth - 2)
	m.table.SetHeight(ktx.AvailableHeight - 2 - lipgloss.Height(strings.Join(above, "\n")) + boolToInt(len(above) == 0))
	m.table.SetRows(rows)

	view := ui.JoinVertical(lipgloss.Top, append(above, m.border.View(ktable.View(&m.table)))...)
	if m.edit != nil {
		view = ui.Overlay(view, m.edit.View(ktx.WindowWidth), ktx.WindowWidth, ktx.AvailableHeight)
	}
	return renderer.Render(view)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// filtered are the bindings whose section, action or keys contain the search term.
func (m *Keys) filtered() []keymap.Binding {
	all := keymap.Bindings()
	// stable, so the actions of a section stay sorted by name
	slices.SortStableFunc(all, func(x, y keymap.Binding) int {
		return cmp.Compare(sectionOrder(x.Scope), sectionOrder(y.Scope))
	})
	term := strings.ToLower(strings.TrimSpace(m.filter.Value()))
	if term == "" {
		return all
	}
	var matching []keymap.Binding
	for _, b := range all {
		text := strings.ToLower(strings.Join([]string{
			sectionName(b.Scope), string(b.Action), actionName(b.Action), keysText(b.Keys),
		}, " "))
		if strings.Contains(text, term) {
			matching = append(matching, b)
		}
	}
	return matching
}

func (m *Keys) Update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		if m.edit != nil {
			if m.edit.Update(key) {
				m.edit = nil
			}
			return nil
		}
		if m.filtering {
			return m.updateFilter(key)
		}
		switch key.String() {
		case "/":
			m.filtering = true
			return m.filter.Focus()
		case "enter", "e":
			m.editSelected()
			return nil
		}
	}
	switch msg.(type) {
	case tea.MouseMsg:
		// the popup is drawn over the table
		if m.edit != nil {
			return nil
		}
	case ktable.RowActivatedMsg:
		m.editSelected()
		return nil
	}
	// the default keys of the table, as changed table keys could make this page impossible to navigate
	m.table.KeyMap = table.DefaultKeyMap()
	return ktable.Update(&m.table, msg)
}

// editSelected opens the popup to change the keys of the selected binding.
func (m *Keys) editSelected() {
	if b := m.selected(); b != nil {
		m.edit = newKeyEdit(*b, m.path)
	}
}

// updateFilter edits the filter: enter keeps it, esc clears it.
func (m *Keys) updateFilter(key tea.KeyPressMsg) tea.Cmd {
	switch key.String() {
	case "enter":
		m.filtering = false
		m.filter.Blur()
		return nil
	case "esc":
		m.filtering = false
		m.filter.Blur()
		m.filter.SetValue("")
		return nil
	}
	var cmd tea.Cmd
	m.filter, cmd = m.filter.Update(key)
	m.table.GotoTop()
	return cmd
}

// CapturesEsc reports whether esc belongs to the page: it closes the popup or the filter instead of leaving the page.
func (m *Keys) CapturesEsc() bool {
	return m.edit != nil || m.filtering
}

// selected is the binding under the cursor, nil when no binding is shown.
func (m *Keys) selected() *keymap.Binding {
	i := m.table.Cursor()
	if i < 0 || i >= len(m.bindings) {
		return nil
	}
	return &m.bindings[i]
}

func (m *Keys) Shortcuts() []statusbar.Shortcut {
	if m.edit != nil {
		return m.edit.Shortcuts()
	}
	if m.filtering {
		return []statusbar.Shortcut{
			{Name: "Keep Filter", Keybinding: "enter"},
			{Name: "Clear Filter", Keybinding: "esc"},
		}
	}
	return []statusbar.Shortcut{
		{Name: "Edit", Keybinding: "enter/e"},
		{Name: "Filter", Keybinding: "/"},
		{Name: "Go Back", Keybinding: "esc"},
	}
}

func (m *Keys) Title() string {
	return "Settings / Key Bindings"
}

// NewKeys lists the key bindings, changes are saved to the file at path.
func NewKeys(path string) *Keys {
	filter := textinput.New()
	filter.Prompt = "/ "
	filter.Placeholder = "section, action or key"
	m := &Keys{
		path:   path,
		table:  ktable.NewDefaultTable(),
		filter: filter,
	}
	m.border = border.New(border.WithTitleFn(func() string {
		return border.Title(fmt.Sprintf("Key Bindings (%d)", len(m.bindings)), true)
	}))
	return m
}
