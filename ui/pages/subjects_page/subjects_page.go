package subjects_page

import (
	"charm.land/log/v2"
	"fmt"
	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/confirm"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var (
	actionSwitchTab = keymap.Define("subjects.switch_tab", "subjects", "tab")
	actionRefresh   = keymap.Define("subjects.refresh", "subjects", "f5")
	actionCreate    = keymap.Define("subjects.create", "subjects", "ctrl+n")
	actionView      = keymap.Define("subjects.view", "subjects", "enter")
)

type state int

const (
	initialized state = iota
	subjectsLoaded
	loading
	noSubjectsFound
	deleting
	activeTabLbl  = border.TabLabel("active")
	deletedTabLbl = border.TabLabel("deleted")
)

type Model struct {
	table           table.Model
	rows            []table.Row
	tcb             *cmdbar.TableCmdsBar
	confirm         *confirm.Model
	deleter         sradmin.SubjectDeleter
	border          *border.Model
	subjects        []sradmin.Subject
	visibleSubjects []sradmin.Subject
	tableFocussed   bool
	lister          sradmin.SubjectLister
	// req is the listing the page waits for, the results of older listings are dropped
	req         async.Tracker
	gCompLister sradmin.GlobalCompatibilityLister
	state       state
	// when last subject in table is deleted no subject is focussed anymore
	deletedLast     bool
	sort            cmdbar.SortLabel
	globalCompLevel string
	goToTop         bool
	navigator       tabs.SrTabNavigator
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {

	if m.state == noSubjectsFound {
		return m.border.View(lipgloss.NewStyle().
			Width(ktx.WindowWidth - 2).
			Height(ktx.AvailableHeight - 3).
			AlignVertical(lipgloss.Center).
			AlignHorizontal(lipgloss.Center).
			Render("No Subjects Found"))
	}

	cmdBarView := m.tcb.View(ktx, renderer)

	available := ktx.WindowWidth - 8
	subjCol := int(float64(available) * 0.8)
	versionCol := int(float64(available) * 0.08)
	compCol := available - subjCol - versionCol
	m.table.SetColumns([]table.Column{
		{m.columnTitle("Subject Name"), subjCol},
		{m.columnTitle("Versions"), versionCol},
		{m.columnTitle("Compatibility"), compCol},
	})
	m.table.SetHeight(ktx.AvailableHeight - 3)
	m.table.SetWidth(ktx.WindowWidth - 2)
	m.table.SetRows(m.rows)

	if m.deletedLast && m.table.SelectedRow() == nil {
		m.table.GotoBottom()
		m.deletedLast = false
	}
	if m.table.SelectedRow() == nil && len(m.table.Rows()) > 0 {
		m.table.GotoTop()
	}
	if m.goToTop {
		m.table.GotoTop()
		m.goToTop = false
	}

	content := ui.JoinVertical(lipgloss.Top, cmdBarView, m.border.View(ktable.View(&m.table)))
	return m.confirm.View(content, ktx.WindowWidth, ktx.AvailableHeight)
}

func (m *Model) columnTitle(title string) string {
	if m.sort.Label == title {
		return lipgloss.NewStyle().
			Foreground(styles.Current.Primary).
			Bold(true).
			Render(m.sort.Direction.String()) + " " + title
	}
	return title
}

// viewSelected shows the schemas of the selected subject, when the table is focussed and subjects are loaded.
func (m *Model) viewSelected() tea.Cmd {
	if m.tcb.IsFocussed() || m.state != subjectsLoaded || len(m.subjects) == 0 {
		return nil
	}
	return m.navigator.ToSchemaDetailsPage(*m.SelectedSubject())
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {

	log.Debug("Received Update", "msg", reflect.TypeOf(msg))

	// drop the messages of a listing that has been replaced by a newer one
	switch msg := msg.(type) {
	case sradmin.SubjectListingStartedMsg:
		if m.req.Stale(msg.ReqID) {
			// still awaited, so the listing completes, its result is dropped below
			return msg.AwaitCompletion
		}
	case sradmin.SubjectsListedMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	case sradmin.SubjectListingErrorMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	}

	if cmd, ok := m.confirm.Intercept(msg); ok {
		return cmd
	}

	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, cmdbar.ActionDelete):
			if !m.tcb.IsFocussed() && m.SelectedSubject() != nil {
				m.confirmDelete(m.SelectedSubject().Name)
				return nil
			}
		case keymap.Matches(msg, actionSwitchTab):
			m.border.NextTab()
			m.table.GotoTop()
			m.tcb.ResetSearch()
			m.tcb.Hide()
		case keymap.Matches(msg, actionRefresh):
			m.state = loading
			m.subjects = nil
			return m.listSubjects()
		case keymap.Matches(msg, actionCreate):
			if m.state != loading && m.state != deleting {
				return m.navigator.ToCreateSubjectPage()
			}
		case keymap.Matches(msg, actionView):
			if cmd := m.viewSelected(); cmd != nil {
				return cmd
			}
		}
	case ktable.RowActivatedMsg:
		return m.viewSelected()
	case sradmin.SubjectListingStartedMsg:
		m.state = loading
		cmds = append(cmds, msg.AwaitCompletion)
	case sradmin.SubjectsListedMsg:
		if len(msg.Subjects) > 0 {
			m.state = subjectsLoaded
			m.subjects = msg.Subjects
			m.goToTop = true
			m.tcb.ResetSearch()
		} else {
			m.state = noSubjectsFound
		}
	case sradmin.SubjectListingErrorMsg:
		// the error is shown by the notifier; stop loading so the
		// spinner isn't restarted when the page regains focus
		m.state = subjectsLoaded
	case sradmin.SubjectDeletionErrorMsg:
		// the subject has not been deleted, it is still listed
		m.state = subjectsLoaded
	case sradmin.GlobalCompatibilityListingStartedMsg:
		cmds = append(cmds, msg.AwaitCompletion)
	case sradmin.GlobalCompatibilityListedMsg:
		m.globalCompLevel = msg.Compatibility
	case sradmin.SubjectDeletionStartedMsg:
		m.state = deleting
		cmds = append(cmds, msg.AwaitCompletion)
	case sradmin.SubjectDeletedMsg:
		// set state back to loaded after removing the deleted subject
		m.state = subjectsLoaded
		m.removeDeletedSubjectFromModel(msg.SubjectName)
		if len(m.subjects) == 0 {
			m.state = noSubjectsFound
		}
	}

	_, cmd := m.tcb.Update(msg)
	m.tableFocussed = !m.tcb.IsFocussed()
	cmds = append(cmds, cmd)

	var visSubjects []sradmin.Subject
	for _, subject := range m.subjects {
		if m.border.ActiveTab() == deletedTabLbl && subject.Deleted {
			visSubjects = append(visSubjects, subject)
		} else if m.border.ActiveTab() == activeTabLbl && !subject.Deleted {
			visSubjects = append(visSubjects, subject)
		}
	}
	visSubjects = m.filterSubjectsBySearchTerm(visSubjects)
	m.visibleSubjects = visSubjects
	m.rows = m.createRows(visSubjects)

	// make sure table navigation is off when the cmdbar is focussed
	if !m.tcb.IsFocussed() {
		cmd := ktable.Update(&m.table, msg)
		cmds = append(cmds, cmd)
	}

	if m.tcb.HasSearchedAtLeastOneChar() {
		m.table.GotoTop()
	}

	return tea.Batch(cmds...)
}

// listSubjects starts a new listing, replacing the one the page waits for.
// The listing is tagged here, a Cmd runs on its own goroutine.
func (m *Model) listSubjects() tea.Cmd {
	id := m.req.Start()
	lister := m.lister
	return func() tea.Msg {
		msg := lister.ListSubjects()
		if started, ok := msg.(sradmin.SubjectListingStartedMsg); ok {
			started.ReqID = id
			return started
		}
		return msg
	}
}

func (m *Model) removeDeletedSubjectFromModel(subjectName string) {
	for i, subject := range m.subjects {
		if subject.Name == subjectName {
			if i == len(m.subjects)-1 {
				m.deletedLast = true
			}
			m.subjects = append(m.subjects[:i], m.subjects[i+1:]...)
		}
	}
}

func (m *Model) createRows(subjects []sradmin.Subject) []table.Row {
	var rows []table.Row
	for _, subject := range subjects {
		rows = append(rows, table.Row{
			subject.Name,
			strconv.Itoa(len(subject.Versions)),
			subject.Compatibility,
		})
		rows = rows
	}

	sort.SliceStable(rows, func(i, j int) bool {
		switch m.sort.Label {
		case "Subject Name":
			if m.sort.Direction == cmdbar.Asc {
				return rows[i][0] < rows[j][0]
			}
			return rows[i][0] > rows[j][0]
		case "Versions":
			countI, _ := strconv.Atoi(rows[i][1])
			countJ, _ := strconv.Atoi(rows[j][1])
			if m.sort.Direction == cmdbar.Asc {
				return countI < countJ
			}
			return countI > countJ
		case "Compatibility":
			if m.sort.Direction == cmdbar.Asc {
				return rows[i][2] < rows[j][2]
			}
			return rows[i][2] > rows[j][2]
		default:
			return rows[i][0] < rows[j][0]
		}
	})

	return rows
}
func (m *Model) filterSubjectsBySearchTerm(subjects []sradmin.Subject) []sradmin.Subject {
	var resSubjects []sradmin.Subject
	searchTerm := m.tcb.GetSearchTerm()
	for _, subject := range subjects {
		if searchTerm != "" {
			if strings.Contains(strings.ToUpper(subject.Name), strings.ToUpper(searchTerm)) {
				resSubjects = append(resSubjects, subject)
			}
		} else {
			resSubjects = append(resSubjects, subject)
		}
	}
	return resSubjects
}

// confirmDelete asks to confirm deleting the subject: soft from the active subjects,
// hard (permanently) from the soft deleted ones.
func (m *Model) confirmDelete(subject string) {
	hard := m.border.ActiveTab() == deletedTabLbl
	deleteType := "soft"
	if hard {
		deleteType = "hard"
	}
	m.confirm.Open(
		"Delete Subject",
		subject+lipgloss.NewStyle().
			Foreground(styles.Current.Accent).
			Bold(true).
			Render(fmt.Sprintf(" will be deleted (%s)", deleteType)),
		func() tea.Msg {
			if hard {
				return m.deleter.HardDeleteSubject(subject)
			}
			return m.deleter.SoftDeleteSubject(subject)
		},
	)
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	if m.confirm.IsOpen() {
		return m.confirm.Shortcuts()
	}
	shortcuts := m.tcb.Shortcuts()
	if shortcuts == nil {
		var extraShortcuts []statusbar.Shortcut
		if len(m.visibleSubjects) > 0 {
			var deleteType string
			var tabShortcut statusbar.Shortcut
			if m.border.ActiveTab() == activeTabLbl {
				deleteType = "soft"
				tabShortcut = statusbar.Shortcut{
					Name:       "Deleted Subjects",
					Keybinding: keymap.Hint(actionSwitchTab),
				}
			} else {
				deleteType = "hard"
				tabShortcut = statusbar.Shortcut{
					Name:       "Active Subjects",
					Keybinding: keymap.Hint(actionSwitchTab),
				}
			}
			extraShortcuts = []statusbar.Shortcut{
				tabShortcut,
				{
					Name:       "Search",
					Keybinding: cmdbar.SearchHint(),
				},
				{
					Name:       fmt.Sprintf("Delete (%s)", deleteType),
					Keybinding: cmdbar.DeleteHint(),
				},
			}
		}

		return append([]statusbar.Shortcut{
			{
				Name:       "Register New Schema",
				Keybinding: keymap.Hint(actionCreate),
			},
			//{
			//	Name:       "Evolve Selected Schema",
			//	Keybinding: "C-e",
			//},
			{
				Name:       "Refresh",
				Keybinding: keymap.Hint(actionRefresh),
			},
		}, extraShortcuts...)
	} else {
		return shortcuts
	}
}

func (m *Model) SelectedSubject() *sradmin.Subject {
	if len(m.visibleSubjects) > 0 {
		selectedRow := m.table.SelectedRow()
		if selectedRow != nil {
			for _, subject := range m.visibleSubjects {
				if subject.Name == selectedRow[0] {
					return &subject
				}
			}
		}
		return nil
	}
	return nil
}

func (m *Model) Title() string {
	return "Subjects"
}

func New(srClient sradmin.Client, navigator tabs.SrTabNavigator) (*Model, tea.Cmd) {
	model := Model{
		table:         ktable.NewDefaultTable(),
		tableFocussed: true,
		lister:        srClient,
		state:         initialized,
		navigator:     navigator,
	}

	notifierCmdBar := cmdbar.NewNotifierCmdBar("subjects-page")

	subjectListingStartedNotifier := func(msg sradmin.SubjectListingStartedMsg, m *notifier.Model) (bool, tea.Cmd) {
		cmd := m.SpinWithLoadingMsg("Loading subjects")
		return true, cmd
	}
	subjectsListedNotifier := func(msg sradmin.SubjectsListedMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.Idle()
		return false, nil
	}
	subjectDeletionStartedNotifier := func(msg sradmin.SubjectDeletionStartedMsg, m *notifier.Model) (bool, tea.Cmd) {
		cmd := m.SpinWithLoadingMsg("Deleting Subject " + msg.Subject)
		return true, cmd
	}
	subjectListingErrorMsg := func(msg sradmin.SubjectListingErrorMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowErrorMsg("Error listing subjects", msg.Err)
		return true, nil
	}
	subjectDeletedNotifier := func(msg sradmin.SubjectDeletedMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowSuccessMsg("Subject deleted")
		return true, m.AutoHideCmd("subjects-page")
	}
	subjectDeletionErrorNotifier := func(msg sradmin.SubjectDeletionErrorMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowErrorMsg("Failed to delete subject", msg.Err)
		return true, m.AutoHideCmd("subjects-page")
	}

	cmdbar.BindNotificationHandler(notifierCmdBar, subjectListingStartedNotifier)
	cmdbar.BindNotificationHandler(notifierCmdBar, subjectsListedNotifier)
	cmdbar.BindNotificationHandler(notifierCmdBar, subjectDeletionStartedNotifier)
	cmdbar.BindNotificationHandler(notifierCmdBar, subjectListingErrorMsg)
	cmdbar.BindNotificationHandler(notifierCmdBar, subjectDeletedNotifier)
	cmdbar.BindNotificationHandler(notifierCmdBar, subjectDeletionErrorNotifier)
	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg ui.RegainedFocusMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			if model.state == loading {
				cmd := m.SpinWithLoadingMsg("Loading subjects")
				return true, cmd
			}
			if model.state == deleting {
				cmd := m.SpinWithLoadingMsg("Deleting Subject")
				return true, cmd
			}
			// keep showing the error
			if m.State == notifier.Err {
				return true, nil
			}
			return false, nil
		},
	)

	sortByBar := cmdbar.NewSortByCmdBar(
		[]cmdbar.SortLabel{
			{
				Label:     "Subject Name",
				Direction: cmdbar.Asc,
			},
			{
				Label:     "Versions",
				Direction: cmdbar.Desc,
			},
			{
				Label:     "Compatibility",
				Direction: cmdbar.Asc,
			},
		},
		cmdbar.WithSortSelectedCallback(func(label cmdbar.SortLabel) {
			model.sort = label
		}),
	)

	model.sort = sortByBar.SortedBy()

	model.border = border.New(
		border.WithInnerPaddingTop(),
		border.WithTabs(
			border.Tab{Title: "Active Subjects", TabLabel: activeTabLbl},
			border.Tab{Title: "Deleted Subjects (soft)", TabLabel: deletedTabLbl},
		),
		border.WithTitleFn(func() string {
			var compLevel string
			if model.globalCompLevel == "" {
				compLevel = ""
			} else {
				compLevel = border.KeyValueTitle("Global Compatibility", model.globalCompLevel, model.tableFocussed)
			}
			return border.KeyValueTitle("Total Subjects", fmt.Sprintf(" %d/%d", len(model.rows), len(model.subjects)), model.tableFocussed) + compLevel
		}))

	model.confirm = confirm.New()
	model.deleter = srClient
	model.tcb = cmdbar.NewTableCmdsBar(
		cmdbar.NewSearchCmdBar("Search subjects by name"),
		notifierCmdBar,
		sortByBar,
	)
	return &model, tea.Batch(
		model.listSubjects(),
		srClient.ListGlobalCompatibility,
	)
}
