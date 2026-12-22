package record_details_page

import (
	"fmt"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/transformation"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"sort"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dustin/go-humanize"
)

// Actions of the record view.
var (
	detailsCopy         = keymap.Define("details.copy", "details", "c")
	detailsNextRecord   = keymap.Define("details.next_record", "details", "n")
	detailsPrevRecord   = keymap.Define("details.prev_record", "details", "p")
	detailsProduce      = keymap.Define("details.produce", "details", "ctrl+p")
	detailsProtobuf     = keymap.Define("details.protobuf_decoder", "details", "d")
	detailsBack         = keymap.Define("details.back", "details", "esc")
	detailsToggleFocus  = keymap.Define("details.toggle_focus", "details", "h", "left", "right")
	detailsToggleSchema = keymap.Define("details.toggle_schema", "details", "tab")
	detailsNextMatch    = keymap.Define("details.next_match", "details", "m")
	detailsPrevMatch    = keymap.Define("details.prev_match", "details", "M")

	detailsTransform      = keymap.Define("details.transform", "details", "e")
	detailsToggleOriginal = keymap.Define("details.toggle_original", "details", "t")
)

type focus bool
type state bool

const (
	mainViewFocus    focus = true
	headersViewFocus focus = false
	recordView       state = true
	schemaView       state = false
)

type Model struct {
	notifierCmdbar *cmdbar.NotifierCmdBar
	record         *kadmin.ConsumerRecord
	records        []kadmin.ConsumerRecord
	recordIndex    int
	recordVp       *viewport.Model
	headerValueVp  *viewport.Model
	// topic is the topic of the records, nil when it is not known: then no record can be produced
	topic          *kadmin.ListedTopic
	headerKeyTable *table.Model
	headerRows     []table.Row
	focus          focus
	state          state
	payload        string
	err            error
	metaInfo       string
	clipWriter     clipper.Writer
	config         *config.Config
	schemaVp       *viewport.Model
	border         *border.Model
	navigator      tabs.TopicsTabNavigator
	// filter is the search the records were found with, see MarkMatches
	filter *kadmin.Filter
	// matchLines are the lines of the payload with a match, matchIdx the one last jumped to, -1 for none
	matchLines    []int
	matchIdx      int
	protoDecoders *serdes.ProtobufDecoders
	// transformed is the value with the transformation applied, empty if there is none
	transformed string
	// showOriginal shows the value without the transformation
	showOriginal bool
	// transformEditor is open while the transformation is edited
	transformEditor *transformEditor
	transformer     *transformation.Transformer
	// compile compiles .proto files, replaceable for tests
	compile    serdes.ProtoCompiler
	protoModal *protoDecoderModal
}

type PayloadCopiedMsg struct {
}

type SchemaCopiedMsg struct {
}

type HeaderValueCopiedMsg struct {
}

type CopyErrorMsg struct {
	Err error
}

type NavigateToNextRecordMsg struct {
}

type NavigateToPrevRecordMsg struct {
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {

	notifierCmdbarView := m.notifierCmdbar.View(ktx, renderer)

	width := int(float64(ktx.WindowWidth) * 0.70)
	height := ktx.AvailableHeight - 2

	mainView := m.mainView(width, height)
	sidebarView := m.sidebarView(ktx, width, height)

	content := ui.JoinVertical(
		lipgloss.Top,
		notifierCmdbarView,
		lipgloss.NewStyle().Render(lipgloss.JoinHorizontal(
			lipgloss.Top,
			m.border.View(mainView),
			sidebarView)))
	if m.protoModal != nil {
		content = ui.Overlay(content, m.protoModal.View(ktx.WindowWidth), ktx.WindowWidth, ktx.AvailableHeight)
	}
	if m.transformEditor != nil {
		content = ui.Overlay(content, m.transformEditor.View(ktx.WindowWidth, ktx.AvailableHeight), ktx.WindowWidth, ktx.AvailableHeight)
	}
	return content
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if m.recordVp == nil && m.err == nil {
		return nil
	}

	var cmds []tea.Cmd

	_, _, cmd := m.notifierCmdbar.Update(msg)
	cmds = append(cmds, cmd)

	switch msg := msg.(type) {
	case previewDueMsg:
		if m.transformEditor != nil {
			m.transformEditor.handlePreviewDue(msg)
		}
		return nil
	case protoDecoderClosedMsg:
		m.protoModal = nil
		return tea.Batch(cmds...)
	case protoDecoderSavedMsg:
		m.protoModal = nil
		if cluster := m.config.ActiveCluster(); cluster != nil {
			m.config.SetProtobufTopic(cluster.Name, msg.topic)
		}
		m.protoDecoders.SetTopic(msg.topic, msg.schema)
		m.redecode()
		m.notifierCmdbar.Notifier.ShowSuccessMsg("Protobuf decoder saved")
		return tea.Batch(append(cmds, m.notifierCmdbar.Notifier.AutoHideCmd("record-details-page"))...)
	case protoDecoderRemovedMsg:
		m.protoModal = nil
		if cluster := m.config.ActiveCluster(); cluster != nil {
			m.config.DeleteProtobufTopic(cluster.Name, msg.topic)
		}
		m.protoDecoders.DeleteTopic(msg.topic)
		m.redecode()
		m.notifierCmdbar.Notifier.ShowSuccessMsg("Protobuf decoder removed")
		return tea.Batch(append(cmds, m.notifierCmdbar.Notifier.AutoHideCmd("record-details-page"))...)
	}

	// the transformation editor captures all key presses and pastes while open
	if m.transformEditor != nil {
		switch msg := msg.(type) {
		case tea.KeyPressMsg:
			return m.updateTransformEditor(msg)
		case tea.PasteMsg:
			return m.transformEditor.update(msg)
		default:
			cmds = append(cmds, m.transformEditor.update(msg))
		}
	}

	// the protobuf decoder modal captures all key presses while open
	if m.protoModal != nil {
		if _, ok := msg.(tea.KeyPressMsg); ok {
			return m.protoModal.Update(msg)
		}
		cmds = append(cmds, m.protoModal.Update(msg))
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, detailsBack):
			return m.navigator.ToCachedConsumptionPage()
		case keymap.Matches(msg, detailsProtobuf):
			m.openProtoModal()
		case keymap.Matches(msg, detailsNextRecord):
			cmds = m.handleNavigateToNext(cmds)
		case keymap.Matches(msg, detailsPrevRecord):
			cmds = m.handleNavigateToPrev(cmds)
		case keymap.Matches(msg, detailsProduce):
			if m.topic != nil {
				return m.navigator.ToPublishPage(m.topic)
			}
		case keymap.Matches(msg, detailsToggleFocus):
			if len(m.record.Headers) >= 1 {
				m.focus = !m.focus
				m.border.Focused = m.focus == mainViewFocus
			}
		case keymap.Matches(msg, detailsNextMatch):
			m.jumpToMatch(1)
		case keymap.Matches(msg, detailsPrevMatch):
			m.jumpToMatch(-1)
		case keymap.Matches(msg, detailsTransform):
			m.openTransformEditor()
		case keymap.Matches(msg, detailsToggleOriginal):
			m.toggleOriginal()
		case keymap.Matches(msg, detailsCopy):
			cmds = m.handleCopy(cmds)
		case keymap.Matches(msg, detailsToggleSchema):
			if m.record.Payload.Schema != "" && m.focus == mainViewFocus {
				m.state = !m.state
				m.border.NextTab()
			}
		default:
			cmds = m.updatedFocussedArea(msg, cmds)
		}
	case NavigateToNextRecordMsg:
		cmds = m.loadRecordAtIndex(m.recordIndex+1, cmds)
	case NavigateToPrevRecordMsg:
		cmds = m.loadRecordAtIndex(m.recordIndex-1, cmds)
	}

	return tea.Batch(cmds...)
}

func (m *Model) mainView(width int, height int) string {
	var mainView string
	if m.state == recordView {
		mainView = m.recordView(width, height)
	} else {
		mainView = m.schemaView(width, height)
	}

	return mainView
}

func (m *Model) schemaView(width int, height int) string {
	if m.schemaVp == nil {
		schemaVp := viewport.New(viewport.WithWidth(width), viewport.WithHeight(height))
		m.schemaVp = &schemaVp
		if m.err == nil {
			m.schemaVp.SetContent(lipgloss.NewStyle().
				Padding(0, 1).
				Render(ui.PrettyPrintJson(m.record.Payload.Schema)))
		}
	} else {
		m.schemaVp.SetHeight(height)
		m.schemaVp.SetWidth(width)
	}
	return m.schemaVp.View()
}

func (m *Model) sidebarView(ktx *kontext.ProgramKtx, payloadWidth int, height int) string {
	headersTableStyle := m.headerStyle()
	sideBarWidth := ktx.WindowWidth - (payloadWidth + 7)

	metaBlock := lipgloss.NewStyle().Padding(1).Render(m.metaInfo)

	var headerSideBar string
	if len(m.record.Headers) == 0 {
		headerSideBar = ui.JoinVertical(
			lipgloss.Top,
			metaBlock,
			lipgloss.JoinVertical(lipgloss.Center, lipgloss.NewStyle().Padding(1).Render("No headers present")),
		)
	} else {
		headerValueTableHeight := len(m.record.Headers) + 4

		headerValueVp := viewport.New(viewport.WithWidth(sideBarWidth), viewport.WithHeight(height-headerValueTableHeight-lipgloss.Height(metaBlock)))
		m.headerValueVp = &headerValueVp
		m.headerKeyTable.SetColumns([]table.Column{
			{"Header Key", sideBarWidth},
		})
		m.headerKeyTable.SetHeight(headerValueTableHeight)
		m.headerKeyTable.SetWidth(ktable.RowWidth(m.headerKeyTable.Columns()))
		m.headerKeyTable.SetRows(m.markedHeaderRows())

		headerValueLine := strings.Builder{}
		for i := 0; i < sideBarWidth; i++ {
			headerValueLine.WriteString("─")
		}

		headerValue := m.selectedHeaderValue()
		if h := m.selectedHeader(); h != nil {
			_, valueSpans := m.filter.HeaderSpans(*h)
			headerValue = ui.HighlightSpans(headerValue, valueSpans, false)
		}
		// wrap long values, breaking words longer than the sidebar like ids or tokens
		m.headerValueVp.SetContent("Header Value\n" + headerValueLine.String() + "\n" + ansi.Wrap(headerValue, max(sideBarWidth, 1), ""))

		headerSideBar = ui.JoinVertical(
			lipgloss.Top,
			metaBlock,
			headersTableStyle.Render(lipgloss.JoinVertical(lipgloss.Top, ktable.View(m.headerKeyTable), m.headerValueVp.View())),
		)
	}
	return headerSideBar
}

// markedHeaderRows are the header rows with what matched the search marked,
// underlined in the selected row.
func (m *Model) markedHeaderRows() []table.Row {
	rows := make([]table.Row, len(m.headerRows))
	for i, row := range m.headerRows {
		keySpans, _ := m.filter.HeaderSpans(m.record.Headers[i])
		rows[i] = table.Row{ui.HighlightSpans(row[0], keySpans, i == m.headerKeyTable.Cursor())}
	}
	return rows
}

// selectedHeader is the header selected in the headers table, nil without headers.
func (m *Model) selectedHeader() *kadmin.Header {
	cursor := m.headerKeyTable.Cursor()
	if cursor < 0 || cursor >= len(m.record.Headers) {
		return nil
	}
	return &m.record.Headers[cursor]
}

func (m *Model) selectedHeaderValue() string {
	selectedRow := m.headerKeyTable.SelectedRow()
	if selectedRow == nil {
		if len(m.record.Headers) > 0 {
			return m.record.Headers[0].Value.String()
		}
	} else {
		return m.record.Headers[m.headerKeyTable.Cursor()].Value.String()
	}
	return ""
}

func (m *Model) recordView(payloadWidth int, height int) string {
	if m.recordVp == nil {
		recordVp := viewport.New(viewport.WithWidth(payloadWidth), viewport.WithHeight(height))
		m.recordVp = &recordVp
		if m.err == nil {
			m.recordVp.SetContent(lipgloss.NewStyle().
				Padding(0, 1).
				Render(m.payload))
		} else {
			m.recordVp.SetContent(lipgloss.NewStyle().
				AlignHorizontal(lipgloss.Center).
				AlignVertical(lipgloss.Center).
				Width(payloadWidth).
				Height(height).
				Render(lipgloss.NewStyle().
					Bold(true).
					Padding(1).
					Foreground(styles.Current.TextMuted).
					Render("Unable to render payload")))
		}
	} else {
		m.recordVp.SetHeight(height)
		m.recordVp.SetWidth(payloadWidth)
	}
	return m.recordVp.View()
}

func (m *Model) headerStyle() lipgloss.Style {
	var headersTableStyle lipgloss.Style
	if m.focus == mainViewFocus {
		headersTableStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			Padding(0).
			Margin(0).
			BorderForeground(styles.Current.BorderBlur)
	} else {
		headersTableStyle = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			Padding(0).
			Margin(0).
			BorderForeground(styles.Current.BorderFocus)
	}
	return headersTableStyle
}

func (m *Model) handleCopy(cmds []tea.Cmd) []tea.Cmd {
	if m.focus == mainViewFocus {
		var copiedValue string
		if m.state == schemaView {
			copiedValue = ansi.Strip(m.record.Payload.Schema)
		} else {
			copiedValue = ansi.Strip(m.payload)
		}

		err := m.clipWriter.Write(copiedValue)

		if err != nil {
			cmds = append(cmds, ui.PublishMsg(CopyErrorMsg{Err: err}))
		} else if m.state == recordView {
			cmds = append(cmds, ui.PublishMsg(PayloadCopiedMsg{}))
		} else {
			cmds = append(cmds, ui.PublishMsg(SchemaCopiedMsg{}))
		}
	} else {
		err := m.clipWriter.Write(m.selectedHeaderValue())
		if err != nil {
			cmds = append(cmds, ui.PublishMsg(CopyErrorMsg{Err: err}))
		} else {
			cmds = append(cmds, ui.PublishMsg(HeaderValueCopiedMsg{}))
		}
	}
	return cmds
}

func (m *Model) handleNavigateToNext(cmds []tea.Cmd) []tea.Cmd {
	if m.recordIndex >= len(m.records)-1 {
		m.notifierCmdbar.Notifier.ShowError(fmt.Errorf("no more records"))
		return cmds
	}
	cmds = append(cmds, ui.PublishMsg(NavigateToNextRecordMsg{}))
	return cmds
}

func (m *Model) handleNavigateToPrev(cmds []tea.Cmd) []tea.Cmd {
	if m.recordIndex <= 0 {
		m.notifierCmdbar.Notifier.ShowError(fmt.Errorf("no previous records"))
		return cmds
	}
	cmds = append(cmds, ui.PublishMsg(NavigateToPrevRecordMsg{}))
	return cmds
}

func (m *Model) loadRecordAtIndex(index int, cmds []tea.Cmd) []tea.Cmd {
	if index < 0 || index >= len(m.records) {
		return cmds
	}
	m.record = &m.records[index]
	m.recordIndex = index
	m.resetViews()
	m.rebuildHeaderRows()
	m.updateMetaInfo()
	return cmds
}

func (m *Model) rebuildHeaderRows() {
	sort.SliceStable(m.record.Headers, func(i, j int) bool {
		return m.record.Headers[i].Key < m.record.Headers[j].Key
	})
	m.headerRows = nil
	for _, header := range m.record.Headers {
		m.headerRows = append(m.headerRows, table.Row{header.Key})
	}
}

func (m *Model) resetViews() {
	m.recordVp = nil
	m.schemaVp = nil
}

func (m *Model) updateMetaInfo() {
	key := "<null>"
	if m.record.Key != "" {
		key = ui.HighlightSpans(m.record.Key, m.filter.KeySpans(m.record.Key), false)
	}
	m.metaInfo = metaInfo(m.record, key)
	if m.record.Err != nil {
		m.err = m.record.Err
		m.notifierCmdbar.Notifier.ShowError(m.record.Err)
	} else {
		m.err = nil
		m.refreshTransformation()
	}
}

// matchLines returns the lines of the rendered payload that have a match.
func matchLines(rendered string, filter *kadmin.Filter) []int {
	plain := ansi.Strip(rendered)
	var lines []int
	for _, sp := range filter.ValueSpansIn(plain) {
		line := strings.Count(plain[:sp.Start], "\n")
		if len(lines) == 0 || lines[len(lines)-1] != line {
			lines = append(lines, line)
		}
	}
	return lines
}

// canJumpToMatch reports whether m and M have a match to scroll to.
func (m *Model) canJumpToMatch() bool {
	return len(m.matchLines) > 0 && m.focus == mainViewFocus && m.state == recordView
}

// jumpToMatch scrolls to the next (1) or previous (-1) match, wrapping around.
func (m *Model) jumpToMatch(step int) {
	// the viewport exists once the page was drawn
	if !m.canJumpToMatch() || m.recordVp == nil {
		return
	}
	n := len(m.matchLines)
	switch {
	case m.matchIdx < 0 && step < 0:
		m.matchIdx = n - 1
	case m.matchIdx < 0:
		m.matchIdx = 0
	default:
		m.matchIdx = (m.matchIdx + step + n) % n
	}
	// leaves some context above the match
	m.recordVp.SetYOffset(max(0, m.matchLines[m.matchIdx]-m.recordVp.Height()/3))
}

// MarkMatches marks what the search the records were found with matched, in the
// key and payload of the shown record and the ones navigated to.
func (m *Model) MarkMatches(filter *kadmin.Filter) {
	m.filter = filter
	if m.record.Err == nil {
		m.updateMetaInfo()
	}
}

// metaInfo describes the record, key is its key as it is shown.
func metaInfo(record *kadmin.ConsumerRecord, key string) string {
	info := fmt.Sprintf("key: %s\ntimestamp: %s\nsize: %s bytes",
		key, record.Timestamp.Format(time.UnixDate), humanize.Comma(int64(record.Size())))
	switch record.Payload.MessageType {
	case "":
	case serdes.RawMessageType:
		info += "\ntype: protobuf without schema\n(keys are field numbers)"
	default:
		info += "\ntype: " + record.Payload.MessageType
	}
	return info
}

func keyOrNull(key string) string {
	if key == "" {
		return "<null>"
	}
	return key
}

func (m *Model) protoShortcut() statusbar.Shortcut {
	return statusbar.Shortcut{Name: "Protobuf Decoder", Keybinding: keymap.Hint(detailsProtobuf)}
}

// topicName is the name of the topic of the records, empty when it is not known.
func (m *Model) topicName() string {
	if m.topic == nil {
		return ""
	}
	return m.topic.Name
}

func (m *Model) openProtoModal() {
	// decoders are configured per topic
	if m.topic == nil {
		return
	}
	var preselectedHeader string
	if m.focus == headersViewFocus && len(m.record.Headers) > 0 {
		preselectedHeader = m.record.Headers[m.headerKeyTable.Cursor()].Key
	}
	var protobufCfg *config.ProtobufConfig
	if cluster := m.config.ActiveCluster(); cluster != nil {
		protobufCfg = cluster.Protobuf
	}
	m.protoModal = newProtoDecoderModal(
		m.topicName(),
		m.record,
		protobufCfg,
		m.protoDecoders.Protoc(),
		m.compile,
		preselectedHeader,
	)
}

// redecode decodes the records again after the protobuf decoder configuration changed.
func (m *Model) redecode() {
	records := make([]kadmin.ConsumerRecord, len(m.records))
	for i, r := range m.records {
		records[i] = r.RedecodeProtobuf(m.protoDecoders, m.topicName())
	}
	m.records = records

	if m.recordIndex >= 0 && m.recordIndex < len(m.records) {
		m.loadRecordAtIndex(m.recordIndex, nil)
		return
	}
	record := m.record.RedecodeProtobuf(m.protoDecoders, m.topicName())
	m.record = &record
	m.resetViews()
	m.updateMetaInfo()
}

func (m *Model) updatedFocussedArea(msg tea.Msg, cmds []tea.Cmd) []tea.Cmd {
	// only update the component if no error is present
	if m.err != nil {
		return cmds
	}

	if m.focus == mainViewFocus {
		if m.state == recordView {
			vp, cmd := m.recordVp.Update(msg)
			cmds = append(cmds, cmd)
			m.recordVp = &vp
		} else {
			vp, cmd := m.schemaVp.Update(msg)
			cmds = append(cmds, cmd)
			m.schemaVp = &vp
		}
	} else {
		cmds = append(cmds, ktable.Update(m.headerKeyTable, msg))
	}
	return cmds
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	if m.transformEditor != nil {
		return m.transformEditor.Shortcuts()
	}
	if m.protoModal != nil {
		return m.protoModal.Shortcuts()
	}
	if m.err != nil {
		return append([]statusbar.Shortcut{{"Go Back", keymap.Hint(detailsBack)}, m.protoShortcut()}, m.recordShortcuts()...)
	}

	whatToCopy := "Header Value"
	if m.focus == mainViewFocus {
		if m.state == schemaView {
			whatToCopy = "Schema"
		} else {
			whatToCopy = "Record"
		}
	}
	shortcuts := []statusbar.Shortcut{
		{"Toggle Headers/Content", keymap.Hint(detailsToggleFocus)},
		{"Go Back", keymap.Hint(detailsBack)},
		{"Copy " + whatToCopy, keymap.Hint(detailsCopy)},
		m.protoShortcut(),
	}
	// before the record navigation, the footer drops the last shortcuts when it is too narrow
	if m.canJumpToMatch() {
		name := "Next/Prev Match"
		if m.matchIdx >= 0 {
			name += fmt.Sprintf(" (%d/%d)", m.matchIdx+1, len(m.matchLines))
		}
		shortcuts = append(shortcuts, statusbar.Shortcut{
			Name:       name,
			Keybinding: keymap.Hint(detailsNextMatch) + "/" + keymap.Hint(detailsPrevMatch),
		})
	}
	shortcuts = append(shortcuts, m.recordShortcuts()...)
	shortcuts = append(shortcuts, m.transformShortcuts()...)

	if m.config.ActiveCluster().HasSchemaRegistry() && m.focus == mainViewFocus {
		shortcuts = append(shortcuts, statusbar.Shortcut{
			Name:       "Toggle Record/Schema",
			Keybinding: keymap.Hint(detailsToggleSchema),
		})
	}

	return shortcuts
}

// recordShortcuts are the shortcuts that also work when the record could not be read.
func (m *Model) recordShortcuts() []statusbar.Shortcut {
	var shortcuts []statusbar.Shortcut
	if len(m.records) > 1 {
		shortcuts = append(shortcuts,
			statusbar.Shortcut{Name: "Next Record", Keybinding: keymap.Hint(detailsNextRecord)},
			statusbar.Shortcut{Name: "Prev Record", Keybinding: keymap.Hint(detailsPrevRecord)})
	}
	if m.topic != nil {
		shortcuts = append(shortcuts, statusbar.Shortcut{Name: "Produce", Keybinding: keymap.Hint(detailsProduce)})
	}
	return shortcuts
}

func (m *Model) Title() string {
	return "Topics / " + m.topicTitle() + " / Partition / " + strconv.FormatInt(m.record.Partition, 10) +
		" / Offset / " + strconv.FormatInt(m.record.Offset, 10)
}

func (m *Model) topicTitle() string {
	if m.topic == nil {
		return ""
	}
	return m.topic.Name
}

func New(
	record *kadmin.ConsumerRecord,
	topic *kadmin.ListedTopic,
	records []kadmin.ConsumerRecord,
	recordIndex int,
	clipWriter clipper.Writer,
	ktx *kontext.ProgramKtx,
	navigator tabs.TopicsTabNavigator,
) *Model {
	headersTable := ktable.NewDefaultTable()

	var headerRows []table.Row
	sort.SliceStable(record.Headers, func(i, j int) bool {
		return record.Headers[i].Key < record.Headers[j].Key
	})
	for _, header := range record.Headers {
		headerRows = append(headerRows, table.Row{header.Key})
	}

	notifierCmdBar := cmdbar.NewNotifierCmdBar("record-details-page")

	var (
		payload string
		err     error
	)
	if record.Err == nil {
		payload = ui.PrettyPrintJson(record.Payload.Value)
	} else {
		err = record.Err
		notifierCmdBar.Notifier.ShowError(record.Err)
	}

	cmdbar.BindNotificationHandler(notifierCmdBar, func(msg PayloadCopiedMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowSuccessMsg("Payload copied")
		return true, m.AutoHideCmd("record-details-page")
	})
	cmdbar.BindNotificationHandler(notifierCmdBar, func(msg SchemaCopiedMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowSuccessMsg("Schema copied")
		return true, m.AutoHideCmd("record-details-page")
	})
	cmdbar.BindNotificationHandler(notifierCmdBar, func(msg HeaderValueCopiedMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowSuccessMsg("Header Value copied")
		return true, m.AutoHideCmd("record-details-page")
	})
	cmdbar.BindNotificationHandler(notifierCmdBar, func(msg CopyErrorMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowErrorMsg("Copy failed", msg.Err)
		return true, m.AutoHideCmd("record-details-page")
	})

	var tabs []border.Tab
	if record.Payload.Schema != "" {
		tabs = []border.Tab{
			{Title: "Record", TabLabel: "record"},
			{Title: "Schema", TabLabel: "record"},
		}
	}

	m := &Model{
		matchIdx:       -1,
		record:         record,
		records:        records,
		recordIndex:    recordIndex,
		topic:          topic,
		headerKeyTable: &headersTable,
		focus:          mainViewFocus,
		headerRows:     headerRows,
		payload:        payload,
		err:            err,
		metaInfo:       metaInfo(record, keyOrNull(record.Key)),
		clipWriter:     clipWriter,
		notifierCmdbar: notifierCmdBar,
		config:         ktx.Config(),
		state:          recordView,
		navigator:      navigator,
		protoDecoders:  ktx.ProtoDecoders(),
		compile:        serdes.CompileProtoDir,
		transformer:    ktx.Transformer(),
	}
	if err == nil {
		m.refreshTransformation()
	}
	// the payload type changes when navigating records or changing the protobuf decoder
	m.border = border.New(
		border.WithTabs(tabs...),
		border.WithTitleFn(func() string { return "[ " + m.record.PayloadType() + " ]" + m.transformationMarker() }))
	return m
}
