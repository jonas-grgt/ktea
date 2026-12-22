package consume_page

import (
	"context"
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
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"
	"github.com/jonas-grgt/ktea/ui/pages"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"sort"
	"strconv"
	"sync/atomic"
	"time"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/dustin/go-humanize"
)

// Actions of the records list for transformed values.
var (
	recordsToggleOriginal    = keymap.Define("records.toggle_original", "records", "t")
	recordsTransformedColumn = keymap.Define("records.transformed_column", "records", "T")
)

type Model struct {
	table   *table.Model
	preview *recordPreview
	// config holds how the preview is shown, p and P change it
	config             *config.Config
	clipWriter         clipper.Writer
	previewVisible     bool // whether the last render showed the preview
	border             *border.Model
	cmdBar             *ConsumptionCmdBar
	cancelConsumption  context.CancelFunc
	reader             kadmin.RecordReader
	rows               []table.Row
	records            []kadmin.ConsumerRecord
	readDetails        kadmin.ReadDetails
	consuming          bool
	noRecordsAvailable bool
	noRecordsFound     bool
	topic              *kadmin.ListedTopic
	navigator          tabs.TopicsTabNavigator
	search             *searchModal
	// readStarted is false while the page waits for a search to be submitted
	readStarted bool
	// source identifies the current consumption, see isStale
	source chan kadmin.ConsumerRecord
	// scanned counts the records read by the current consumption
	scanned *atomic.Int64
	goToTop bool
	// selected is the record selected by the user, nil until the cursor is moved
	selected *rowKey
	// recordIdx is the index in records of the record of each row
	recordIdx map[rowKey]int
	// cells caches the rows with their matches marked, for the width of the match column
	cells      map[rowKey]matchCells
	cellsWidth int
	// protoDecoders decode protobuf records, decodedVersion is the version of their
	// configuration the records were decoded with
	protoDecoders  *serdes.ProtobufDecoders
	decodedVersion uint64
	// transformed caches the cells of the transformed column, for one version of the transformations
	transformed        map[rowKey]string
	transformedVersion uint64
}

// SetTransformer applies the transformations saved for the topic to the records.
func (m *Model) SetTransformer(transformer *transformation.Transformer, topic string) {
	m.preview.transformer, m.preview.topic = transformer, topic
}

// isStale reports whether msg belongs to a consumption that has been replaced
// by a newer search.
func (m *Model) isStale(msg tea.Msg) bool {
	var source chan kadmin.ConsumerRecord
	switch msg := msg.(type) {
	case kadmin.ConsumerRecordReceived:
		source = msg.Source()
	case kadmin.ConsumptionEndedMsg:
		source = msg.Source()
	case kadmin.EmptyTopicMsg:
		source = msg.Source()
	case kadmin.NoRecordsFound:
		source = msg.Source()
	case kadmin.ReadingErrorMsg:
		source = msg.Source()
	}
	return source != nil && source != m.source
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	var views []string
	views = append(views, m.cmdBar.View(ktx, renderer))

	if m.noRecordsAvailable {
		m.previewVisible = false
		views = append(views, styles.CenterText(ktx.WindowWidth, ktx.AvailableHeight).
			Render("👀 Empty topic"))
	} else if m.noRecordsFound {
		m.previewVisible = false
		views = append(views, styles.CenterText(ktx.WindowWidth, ktx.AvailableHeight).
			Render("👀 No records found for the given criteria\n\n"+searchedRange(m.readDetails, m.scannedCount())))
	} else {
		m.preview.filter = m.readDetails.Filter
		// preview the selected record on the right or at the bottom when there is enough space
		previewW, previewH := previewSize(m.config.RecordsPreview, ktx.WindowWidth, ktx.AvailableHeight)
		tableW := ktx.WindowWidth
		if previewH == 0 {
			tableW -= previewW
		}

		// the match column shows where a value matched, it is left out when too narrow
		keyCol, tsCol, PCol, oCol, matchCol := 0, 0, 0, 0, 0
		if m.showMatchColumn() {
			keyCol = int(float64(tableW) * 0.22)
			tsCol = max(int(float64(tableW)*0.17), 19)
			PCol = max(int(float64(tableW)*0.08), 11)
			oCol = max(int(float64(tableW)*0.08), 10)
			matchCol = tableW - keyCol - tsCol - PCol - oCol - sizeColumnWidth - 14
		}
		if matchCol < minMatchColumnWidth {
			matchCol = 0
			// fits "2006-01-02 15:04:05"
			tsCol = max(int(float64(tableW)*0.2), 19)
			PCol = max(int(float64(tableW)*0.12), 11)
			oCol = max(int(float64(tableW)*0.12), 10)
			keyCol = max(tableW-tsCol-PCol-oCol-sizeColumnWidth-12, 10)
		}
		trCol := 0
		if m.config.TransformedColumn {
			keyCol, tsCol, PCol, oCol = max(int(float64(tableW)*0.2), 10), 19, 11, 10
			rest := tableW - keyCol - tsCol - PCol - oCol - sizeColumnWidth - 14
			matchCol = 0
			if m.showMatchColumn() && rest/2 >= minMatchColumnWidth {
				matchCol = rest / 2
				rest -= matchCol + 2
			}
			trCol = max(rest, minMatchColumnWidth)
		}
		columns := []table.Column{
			{Title: m.cmdBar.sortByCBar.PrefixSortIcon("Key"), Width: keyCol},
			{Title: m.cmdBar.sortByCBar.PrefixSortIcon("Timestamp"), Width: tsCol},
			{Title: m.cmdBar.sortByCBar.PrefixSortIcon("Partition"), Width: PCol},
			{Title: m.cmdBar.sortByCBar.PrefixSortIcon("Offset"), Width: oCol},
			{Title: m.cmdBar.sortByCBar.PrefixSortIcon(sizeColumnTitle), Width: sizeColumnWidth},
		}
		if trCol > 0 {
			columns = append(columns, table.Column{Title: transformedColumnTitle, Width: trCol})
		}
		if matchCol > 0 {
			columns = append(columns, table.Column{Title: matchColumnTitle, Width: matchCol})
		}
		// the table renders its rows when the columns change, rows of a removed column don't fit
		if len(columns) < len(m.table.Columns()) {
			m.table.SetRows(m.rows)
		}
		m.table.SetColumns(columns)
		m.table.SetRows(m.rows)
		// a new search starts at the top; the cursor needs rows to move
		if m.goToTop && len(m.rows) > 0 {
			m.table.GotoTop()
			m.goToTop = false
		}
		// records arriving while reading are sorted in, keep the record selected by the user
		if m.selected != nil {
			for i, row := range m.rows {
				if row[2] == m.selected.partition && row[3] == m.selected.offset {
					m.table.SetCursor(i)
					break
				}
			}
		}
		// what matched the search is marked, the selected row after the cursor is known
		m.table.SetRows(m.displayRows(m.table.Cursor(), matchCol, trCol))
		m.table.SetWidth(tableW - 2)
		m.table.SetHeight(ktx.AvailableTableHeight() - previewH)

		// before the border is rendered, its title shows the copy status without preview
		m.previewVisible = previewW > 0
		tableView := m.border.View(ktable.View(m.table))
		switch {
		case !m.previewVisible:
		case previewH > 0:
			tableView = lipgloss.JoinVertical(lipgloss.Left,
				tableView,
				m.preview.View(m.selectedRecord(), previewW, previewH))
		default:
			tableView = lipgloss.JoinHorizontal(lipgloss.Top,
				tableView,
				m.preview.View(m.selectedRecord(), previewW, lipgloss.Height(tableView)))
		}
		views = append(views, tableView)
	}

	content := ui.JoinVertical(lipgloss.Top, views...)
	if m.search != nil {
		content = ui.Overlay(content, m.search.View(ktx.WindowWidth), ktx.WindowWidth, ktx.AvailableHeight)
	}
	return content
}

// openSelected shows the details of the selected record, when the table is focussed.
func (m *Model) openSelected() tea.Cmd {
	if m.cmdBar.IsFocussed() || len(m.records) == 0 {
		return nil
	}
	selectedRow := m.rows[m.table.Cursor()]
	selectedRecord := m.recordForRow(selectedRow)
	recordIndex := m.recordIndexForRow(selectedRow)
	return m.navigator.ToRecordDetailsPage(
		tabs.RecordDetailsPageDetails{
			Record:  &selectedRecord,
			Topic:   m.topic,
			Records: m.records,
			Index:   recordIndex,
			Filter:  m.readDetails.Filter,
		})
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case searchClosedMsg:
		m.search = nil
		if !m.readStarted {
			return m.navigator.ToTopicsPage(false)
		}
		return nil
	case searchSubmittedMsg:
		m.search = nil
		return m.startReading(msg.details)
	}

	// the preview renders large payloads in the background
	if cmd, handled := m.preview.Update(msg); handled {
		return cmd
	}

	if m.isStale(msg) {
		return nil
	}

	// the search modal captures all key presses while open, other messages
	// still reach the page so a running consumption keeps going
	if m.search != nil {
		switch msg.(type) {
		case tea.KeyPressMsg, tea.MouseMsg:
			// the modal is drawn over the records, which do not get the mouse
			return m.search.Update(msg)
		}
		cmds = append(cmds, m.search.Update(msg))
	}

	switch msg := msg.(type) {
	case ui.RegainedFocusMsg:
		m.redecodeIfDecodersChanged()
	case tea.KeyPressMsg:
		if keymap.Matches(msg, keymap.RecordsBack) {
			m.cancelConsumption()
			return m.navigator.ToTopicsPage(false)
		} else if (keymap.Matches(msg, keymap.RecordsSearch) || keymap.Matches(msg, keymap.RecordsSearchExtended)) && !m.cmdBar.IsFocussed() {
			m.search = newSearchModal(m.topic, m.readDetails, keymap.Matches(msg, keymap.RecordsSearchExtended))
			return nil
		} else if keymap.Matches(msg, keymap.RecordsTogglePreview) && m.canChangePreview() {
			settings := m.config.RecordsPreview
			settings.Hidden = !settings.Hidden
			m.config.SetRecordsPreview(settings)
			return nil
		} else if keymap.Matches(msg, keymap.RecordsMovePreview) && m.canChangePreview() {
			settings := m.config.RecordsPreview
			if settings.AtBottom() {
				settings.Position = config.PreviewRight
			} else {
				settings.Position = config.PreviewBottom
			}
			// a hidden preview is shown again when its position changes
			settings.Hidden = false
			m.config.SetRecordsPreview(settings)
			return nil
		} else if keymap.Matches(msg, recordsToggleOriginal) && m.canChangePreview() {
			record := m.selectedRecord()
			m.preview.toggleOriginal(record)
			return m.preview.request(record)
		} else if keymap.Matches(msg, recordsTransformedColumn) && m.canChangePreview() {
			m.config.SetTransformedColumn(!m.config.TransformedColumn)
			return nil
		} else if keymap.Matches(msg, keymap.RecordsCopy) && m.canCopy() {
			record := m.selectedRecord()
			m.preview.copied(record, m.clipWriter.Write(m.preview.copyable(record)))
			return nil
		} else if keymap.Matches(msg, keymap.RecordsEndConsume) {
			m.cancelConsumption()
			m.consuming = false
			cmds = append(cmds, ui.PublishMsg(kadmin.ConsumptionEndedMsg{}))
		} else if keymap.Matches(msg, keymap.RecordsOpen) {
			if cmd := m.openSelected(); cmd != nil {
				return cmd
			}
		} else if keymap.Matches(msg, keymap.RecordsProduce) && m.canProduce() {
			return m.navigator.ToPublishPage(m.topic)
		}
	case ktable.RowActivatedMsg:
		return m.openSelected()
	case kadmin.EmptyTopicMsg:
		m.noRecordsAvailable = true
		m.consuming = false
	case kadmin.NoRecordsFound:
		m.noRecordsFound = true
		m.consuming = false
	case kadmin.ReadingErrorMsg:
		// the remaining partitions are not awaited anymore, stop reading them
		m.cancelConsumption()
		m.consuming = false
	case *kadmin.ReadingStartedMsg:
		m.source = msg.Source()
		m.scanned = msg.Scanned
		m.consuming = true
		cmds = append(cmds, msg.AwaitRecord)
	case kadmin.ConsumptionEndedMsg:
		m.consuming = false
		// the filter matched none of the records read
		m.noRecordsFound = len(m.records) == 0
	case kadmin.ConsumerRecordReceived:
		m.records = append(m.records, msg.Records...)
		cmds = append(cmds, msg.AwaitNextRecord)
	}

	cmd := m.cmdBar.Update(msg)
	cmds = append(cmds, cmd)

	m.rows = m.createRows()

	// make sure table navigation is off when the cmdbar is focussed
	if !m.cmdBar.IsFocussed() {
		cmd := ktable.Update(m.table, msg)
		cmds = append(cmds, cmd)

		// the user moved the cursor, keep that record selected while records arrive
		switch msg.(type) {
		case tea.KeyPressMsg, tea.MouseMsg:
			if row := m.table.SelectedRow(); row != nil {
				m.selected = &rowKey{partition: row[2], offset: row[3]}
			}
		}
	}

	if m.previewVisible {
		cmds = append(cmds, m.preview.request(m.previewedRecord()))
	}

	return tea.Batch(cmds...)
}

// previewedRecord is the record the next render previews: the one the user selected, or the first one.
func (m *Model) previewedRecord() *kadmin.ConsumerRecord {
	if m.selected != nil {
		for _, row := range m.rows {
			if row[2] == m.selected.partition && row[3] == m.selected.offset {
				record := m.recordForRow(row)
				return &record
			}
		}
	}
	return m.selectedRecord()
}

const (
	sizeColumnTitle = "Size (B)"
	// sizeColumnWidth fits the title with sort icon and sizes up to "99,999,999"
	sizeColumnWidth = 10
)

// minMatchColumnWidth is the width from which the match column is shown.
const minMatchColumnWidth = 12

// rowKey identifies the record of a table row.
type rowKey struct {
	partition, offset string
}

// canCopy reports whether the payload of the selected record can be copied.
func (m *Model) canCopy() bool {
	if !m.hasRecords() || m.cmdBar.IsFocussed() || m.cmdBar.IsSorting() {
		return false
	}
	record := m.selectedRecord()
	return record != nil && record.Err == nil
}

// canProduce reports whether a record can be produced to the topic, not while the sort bar takes the keys.
func (m *Model) canProduce() bool {
	return m.topic != nil && !m.cmdBar.IsFocussed() && !m.cmdBar.IsSorting()
}

// canChangePreview reports whether p and P change the preview, it is not shown without records.
func (m *Model) canChangePreview() bool {
	return m.hasRecords() && !m.cmdBar.IsFocussed() && !m.cmdBar.IsSorting()
}

func (m *Model) hasRecords() bool {
	return !m.noRecordsAvailable && !m.noRecordsFound && len(m.rows) > 0
}

// selectedRecord returns the record of the table row under the cursor, nil if there is none.
func (m *Model) selectedRecord() *kadmin.ConsumerRecord {
	cursor := m.table.Cursor()
	if cursor < 0 || cursor >= len(m.rows) {
		return nil
	}
	record := m.recordForRow(m.rows[cursor])
	return &record
}

// redecodeIfDecodersChanged decodes the records again when the protobuf decoder
// configuration changed, e.g. in the record details page.
func (m *Model) redecodeIfDecodersChanged() {
	version := m.protoDecoders.Version()
	if version == m.decodedVersion {
		return
	}
	m.decodedVersion = version
	// a new slice, as the records are shared with the record details page
	records := make([]kadmin.ConsumerRecord, len(m.records))
	for i, r := range m.records {
		records[i] = r.RedecodeProtobuf(m.protoDecoders, m.readDetails.TopicName)
	}
	m.records = records
	m.transformed = nil
}

func (m *Model) recordForRow(row table.Row) kadmin.ConsumerRecord {
	offset, _ := strconv.ParseInt(row[3], 10, 64)
	partition, _ := strconv.ParseInt(row[2], 10, 32)
	for _, rec := range m.records {
		if rec.Partition == partition &&
			rec.Offset == offset {
			return rec
		}
	}
	panic(fmt.Sprintf("Record not found for row: %v", row))
}

func (m *Model) recordIndexForRow(row table.Row) int {
	offset, _ := strconv.ParseInt(row[3], 10, 64)
	partition, _ := strconv.ParseInt(row[2], 10, 32)
	for i, rec := range m.records {
		if rec.Partition == partition &&
			rec.Offset == offset {
			return i
		}
	}
	panic(fmt.Sprintf("Record not found for row: %v", row))
}

func (m *Model) createRows() []table.Row {
	var rows []table.Row
	m.recordIdx = make(map[rowKey]int, len(m.records))
	for i, rec := range m.records {

		var key string
		if rec.Key == "" {
			key = "<null>"
		} else {
			key = rec.Key
		}

		row := table.Row{
			key,
			rec.Timestamp.Format("2006-01-02 15:04:05"),
			strconv.FormatInt(rec.Partition, 10),
			strconv.FormatInt(rec.Offset, 10),
			humanize.Comma(int64(rec.Size())),
		}
		rows = append(rows, row)
		m.recordIdx[rowKey{partition: row[2], offset: row[3]}] = i
	}

	sort.SliceStable(rows, func(i, j int) bool {
		asc := m.cmdBar.sortByCBar.SortedBy().Direction == cmdbar.Asc
		var col int
		switch m.cmdBar.sortByCBar.SortedBy().Label {
		case "Key":
			col = 0
		case "Timestamp":
			col = 1
		case "Partition":
			col = 2
		case "Offset":
			col = 3
		case sizeColumnTitle:
			// compared as numbers, the formatted sizes don't sort as text
			a := m.records[m.recordIdx[rowKey{partition: rows[i][2], offset: rows[i][3]}]].Size()
			b := m.records[m.recordIdx[rowKey{partition: rows[j][2], offset: rows[j][3]}]].Size()
			if asc {
				return a < b
			}
			return a > b
		default:
			panic(fmt.Sprintf("unexpected sort label: %s", m.cmdBar.sortByCBar.SortedBy().Label))
		}

		if asc {
			return rows[i][col] < rows[j][col]
		}
		return rows[i][col] > rows[j][col]
	})

	return rows
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	if m.search != nil {
		return m.search.Shortcuts()
	}
	if m.consuming {
		return m.withCopyShortcut([]statusbar.Shortcut{
			{"View Record", keymap.Hint(keymap.RecordsOpen)},
			{"Stop consuming", keymap.Hint(keymap.RecordsEndConsume)},
			{"New Search", keymap.Hint(keymap.RecordsSearch)},
			{"Produce", keymap.Hint(keymap.RecordsProduce)},
			{"Go Back", keymap.Hint(keymap.RecordsBack)},
		})
	} else if m.noRecordsAvailable || m.noRecordsFound {
		return []statusbar.Shortcut{
			{"Search", keymap.Hint(keymap.RecordsSearch)},
			{"Advanced Search", keymap.Hint(keymap.RecordsSearchExtended)},
			{"Produce", keymap.Hint(keymap.RecordsProduce)},
			{"Go Back", keymap.Hint(keymap.RecordsBack)},
		}
	} else if m.cmdBar.IsSorting() {
		return []statusbar.Shortcut{
			{"Cancel Sorting", keymap.Hint(recordsSort)},
			{"Select Sorting Column", cmdbar.SortMoveHint()},
			{"Apply Sorting Column", cmdbar.ConfirmHint()},
		}
	}

	return m.withCopyShortcut([]statusbar.Shortcut{
		{"View Record", keymap.Hint(keymap.RecordsOpen)},
		{"Search", keymap.Hint(keymap.RecordsSearch)},
		{"Advanced Search", keymap.Hint(keymap.RecordsSearchExtended)},
		{"Sort", keymap.Hint(recordsSort)},
		{"Produce", keymap.Hint(keymap.RecordsProduce)},
		{"Go Back", keymap.Hint(keymap.RecordsBack)},
	})
}

// withCopyShortcut adds the copy and preview shortcuts after the first one when they apply.
func (m *Model) withCopyShortcut(shortcuts []statusbar.Shortcut) []statusbar.Shortcut {
	var extra []statusbar.Shortcut
	if m.canCopy() {
		extra = append(extra, statusbar.Shortcut{Name: "Copy Record", Keybinding: keymap.Hint(keymap.RecordsCopy)})
	}
	if m.canChangePreview() {
		toggle, position := "Hide Preview", "Preview at Bottom"
		if m.config.RecordsPreview.Hidden {
			toggle = "Show Preview"
		}
		if m.config.RecordsPreview.AtBottom() {
			position = "Preview on Right"
		}
		extra = append(extra,
			statusbar.Shortcut{Name: toggle, Keybinding: keymap.Hint(keymap.RecordsTogglePreview)},
			statusbar.Shortcut{Name: position, Keybinding: keymap.Hint(keymap.RecordsMovePreview)})
	}
	if m.canChangePreview() {
		if m.preview.hasTransformation(m.selectedRecord()) {
			name := "Show Original"
			if m.preview.showOriginal {
				name = "Show Transformed"
			}
			extra = append(extra, statusbar.Shortcut{Name: name, Keybinding: keymap.Hint(recordsToggleOriginal)})
		}
		column := "Show Transformed Column"
		if m.config.TransformedColumn {
			column = "Hide Transformed Column"
		}
		if m.config.TransformedColumn || m.preview.hasTransformation(m.selectedRecord()) {
			extra = append(extra, statusbar.Shortcut{Name: column, Keybinding: keymap.Hint(recordsTransformedColumn)})
		}
	}
	if len(extra) == 0 {
		return shortcuts
	}
	return append(shortcuts[:1:1], append(extra, shortcuts[1:]...)...)
}

func (m *Model) scannedCount() int64 {
	if m.scanned == nil {
		return 0
	}
	return m.scanned.Load()
}

// searchedRange describes which records a search read, so it is clear where it started.
func searchedRange(details kadmin.ReadDetails, scanned int64) string {
	if details.Limit == kadmin.Unlimited {
		from := "starting from the oldest offset"
		switch details.StartPoint {
		case kadmin.Beginning:
		case kadmin.Today:
			from = "since today"
		case kadmin.Yesterday:
			from = "since yesterday"
		case kadmin.Last7Days:
			from = "since a week ago"
		default:
			from = "since " + time.UnixMilli(int64(details.StartPoint)).Format("2006-01-02 15:04:05")
		}
		return fmt.Sprintf("Scanned %d records, %s", scanned, from)
	}
	switch details.StartPoint {
	case kadmin.Beginning:
		return fmt.Sprintf("Scanned %d records, starting from the oldest offset", scanned)
	case kadmin.MostRecent:
		return fmt.Sprintf("Scanned the %d most recent records", scanned)
	case kadmin.Live:
		return "Searched the records published while consuming live"
	case kadmin.Today:
		return fmt.Sprintf("Scanned the %d most recent records since today", scanned)
	case kadmin.Yesterday:
		return fmt.Sprintf("Scanned the %d most recent records since yesterday", scanned)
	case kadmin.Last7Days:
		return fmt.Sprintf("Scanned the %d most recent records since a week ago", scanned)
	}
	// any other start point is a timestamp in milliseconds
	return fmt.Sprintf("Scanned the %d most recent records since %s",
		scanned, time.UnixMilli(int64(details.StartPoint)).Format("2006-01-02 15:04:05"))
}

func (m *Model) Title() string {
	return "Topics / " + m.readDetails.TopicName + " / Records"
}

// New creates the records page. With openSearch it opens the expanded search
// modal and waits for it to be submitted instead of reading right away.
func New(
	cfg *config.Config,
	reader kadmin.RecordReader,
	protoDecoders *serdes.ProtobufDecoders,
	readDetails kadmin.ReadDetails,
	topic *kadmin.ListedTopic,
	openSearch bool,
	navigator tabs.TopicsTabNavigator,
) (pages.Page, tea.Cmd) {
	m := &Model{}

	t := ktable.NewTable(
		table.WithFocused(true),
		table.WithStyles(styles.Table.Styles),
	)
	m.table = &t
	m.preview = newRecordPreview()
	m.config = cfg
	m.clipWriter = clipper.New()
	m.reader = reader
	m.protoDecoders = protoDecoders
	m.cmdBar = NewConsumptionCmdbar()
	m.readDetails = readDetails
	m.topic = topic
	m.navigator = navigator
	m.cancelConsumption = func() {}

	m.border = border.New(
		border.WithInnerPaddingTop(),
		border.WithTitleFn(func() string {
			count := fmt.Sprintf(" %d", len(m.rows))
			if m.readDetails.Limit == kadmin.Unlimited && len(m.rows) >= kadmin.MaxMatches {
				count += " (max)"
			}
			title := border.KeyValueTitle("Records", count, true)
			// shows that the limit is on the records scanned, not on the records listed
			if m.scanned != nil {
				title += border.KeyValueTitle("Scanned", fmt.Sprintf(" %d", m.scannedCount()), true)
			}
			// without the preview the copy status is shown here
			if !m.previewVisible {
				title += m.preview.copyStatusOf(m.selectedRecord())
			}
			return title
		}))

	if openSearch {
		m.search = newSearchModal(topic, readDetails, true)
		return m, nil
	}
	return m, m.startReading(readDetails)
}

// startReading cancels any running consumption and reads the topic anew.
func (m *Model) startReading(details kadmin.ReadDetails) tea.Cmd {
	m.cancelConsumption()
	ctx, cancelFn := context.WithCancel(context.Background())
	m.cancelConsumption = cancelFn

	m.readDetails = details
	m.readStarted = true
	m.decodedVersion = m.protoDecoders.Version()
	m.source = nil
	m.scanned = nil
	m.selected = nil
	m.records = nil
	m.rows = nil
	m.cells = nil
	m.transformed = nil
	m.noRecordsAvailable = false
	m.noRecordsFound = false
	m.goToTop = true

	return func() tea.Msg {
		msg := m.reader.ReadRecords(ctx, details)
		if ctx.Err() != nil {
			// replaced by a newer search while starting
			return nil
		}
		return msg
	}
}
