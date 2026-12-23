// Package cgroups_lag_page charts the lag of a consumer group, or of one of its topics, over time.
// The samples are taken by a lagmon.Monitor, which keeps sampling while the page is not on screen.
package cgroups_lag_page

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dustin/go-humanize"
	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/lagmon"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

var (
	actionBack        = keymap.Define("cgroup_lag.back", "cgroup_lag", "esc")
	actionStop        = keymap.Define("cgroup_lag.stop", "cgroup_lag", "x")
	actionToggleTotal = keymap.Define("cgroup_lag.toggle_total", "cgroup_lag", "t")
	actionRefresh     = keymap.Define("cgroup_lag.refresh", "cgroup_lag", "f5")
)

const (
	// maxTopicLines is the number of topics charted next to the total of a group, those with the most lag
	maxTopicLines = 6
	// renderEvery is how often the page looks for new samples
	renderEvery = time.Second
	totalName   = "total"
)

// topicColors color the lines of the topics, the total takes the primary color of the theme.
var topicColors = []color.Color{
	lipgloss.Color("#e5c07b"),
	lipgloss.Color("#61afef"),
	lipgloss.Color("#98c379"),
	lipgloss.Color("#c678dd"),
	lipgloss.Color("#56b6c2"),
	lipgloss.Color("#e06c75"),
}

// TickMsg asks the page to look for new samples, a tick of a page that is no longer shown is dropped.
type TickMsg struct {
	ReqID async.ReqID
}

type Model struct {
	registry  *lagmon.Registry
	key       lagmon.SeriesKey
	monitor   *lagmon.Monitor
	navigator tabs.CGroupsTabNavigator
	// ticks is the render loop the page waits for, ticks of earlier loops are dropped
	ticks     async.Tracker
	hideTotal bool
	samples   []lagmon.Sample
	status    lagmon.Status
}

// New opens the chart of key, starting its monitor unless it runs already.
// It fails when the monitor cannot be started.
func New(registry *lagmon.Registry, key lagmon.SeriesKey, navigator tabs.CGroupsTabNavigator) (*Model, tea.Cmd, error) {
	monitor, err := registry.Start(key)
	if err != nil {
		return nil, nil, err
	}
	m := &Model{
		registry:  registry,
		key:       key,
		monitor:   monitor,
		navigator: navigator,
	}
	m.refresh()
	return m, m.tick(), nil
}

// tick starts a new render loop, replacing the running one.
func (m *Model) tick() tea.Cmd {
	id := m.ticks.Start()
	return tea.Tick(renderEvery, func(time.Time) tea.Msg {
		return TickMsg{ReqID: id}
	})
}

// refresh takes the samples of the monitor.
func (m *Model) refresh() {
	m.samples = m.monitor.Snapshot()
	m.status = m.monitor.Status()
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case TickMsg:
		if m.ticks.Stale(msg.ReqID) {
			return nil
		}
		m.refresh()
		return m.tick()
	case ui.RegainedFocusMsg:
		// the loop ended while another tab was on screen
		m.refresh()
		return m.tick()
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, actionBack):
			return m.navigator.BackFromLagPage()
		case keymap.Matches(msg, actionStop):
			m.registry.Stop(m.key)
			return m.navigator.BackFromLagPage()
		case keymap.Matches(msg, actionToggleTotal):
			if m.key.GroupLevel() {
				m.hideTotal = !m.hideTotal
			}
		case keymap.Matches(msg, actionRefresh):
			m.monitor.PollNow()
		}
	}
	return nil
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	width := max(ktx.WindowWidth-2, 0)
	line := func(s string) string {
		return renderer.Render(" " + ansi.Truncate(s, width, "…"))
	}

	views := []string{line(styles.FG(styles.Current.Primary).Bold(true).Render(m.Title()))}
	views = append(views, line(m.infoView()))
	for _, warning := range m.warnings() {
		views = append(views, line(warning))
	}

	series := m.series()
	if m.dataPoints() < 2 {
		body := styles.CenterText(ktx.WindowWidth, max(ktx.AvailableHeight, 1)).Render("Collecting samples…")
		views = append(views, renderer.Render(body))
		return ui.JoinVertical(lipgloss.Left, views...)
	}

	var legend string
	if len(series) > 1 {
		legend = line(legendView(series))
	}
	chartHeight := ktx.AvailableHeight - lipgloss.Height(legend)
	chart := buildChart(width, chartHeight, series)
	if width < minChartWidth || chartHeight < minChartHeight {
		chart = ansi.Truncate(chart, width, "")
	}
	views = append(views, renderer.Render(lipgloss.NewStyle().PaddingLeft(1).Render(chart)))
	if legend != "" {
		views = append(views, legend)
	}
	return ui.JoinVertical(lipgloss.Left, views...)
}

// dataPoints is the number of samples with a lag, failed polls left out.
func (m *Model) dataPoints() int {
	n := 0
	for _, s := range m.samples {
		if s.Err == nil {
			n++
		}
	}
	return n
}

// latest returns the last two samples with a lag, ok is false when there are not two.
func (m *Model) latest() (prev, last lagmon.Sample, ok bool) {
	found := 0
	for i := len(m.samples) - 1; i >= 0 && found < 2; i-- {
		if m.samples[i].Err != nil {
			continue
		}
		if found == 0 {
			last = m.samples[i]
		} else {
			prev = m.samples[i]
		}
		found++
	}
	return prev, last, found == 2
}

func (m *Model) infoView() string {
	parts := []string{}
	prev, last, ok := m.latest()
	switch {
	case ok:
		parts = append(parts, "Lag "+humanize.Comma(last.Total)+" "+trend(prev, last))
	case m.dataPoints() == 1:
		parts = append(parts, "Lag "+humanize.Comma(last.Total))
	default:
		parts = append(parts, "Lag -")
	}
	parts = append(parts,
		"every "+m.status.Interval.String(),
		fmt.Sprintf("%d samples", len(m.samples)),
		"since "+m.status.StartedAt.Format("15:04:05"),
	)
	return styles.FG(styles.Current.Accent).Render(strings.Join(parts, " · "))
}

// trend is the direction and speed the lag changes with between two samples, e.g. "↑ +120 msg/s".
func trend(prev, last lagmon.Sample) string {
	seconds := last.At.Sub(prev.At).Seconds()
	if seconds <= 0 {
		return "→"
	}
	rate := float64(last.Total-prev.Total) / seconds
	switch {
	case rate > 0:
		return fmt.Sprintf("↑ +%s msg/s", compact(rate))
	case rate < 0:
		return fmt.Sprintf("↓ %s msg/s", compact(rate))
	default:
		return "→ 0 msg/s"
	}
}

func (m *Model) warnings() []string {
	var warnings []string
	errStyle := styles.FG(styles.Current.Error)
	if m.status.Failures > 0 && len(m.samples) > 0 {
		last := m.samples[len(m.samples)-1]
		msg := "Last poll failed"
		if m.status.Failures > 1 {
			msg = fmt.Sprintf("Last %d polls failed", m.status.Failures)
		}
		if last.Err != nil {
			msg += ": " + strings.ReplaceAll(last.Err.Error(), "\n", " ")
		}
		warnings = append(warnings, errStyle.Render(msg))
	}
	if _, last, _ := m.latest(); last.Err == nil && !last.At.IsZero() {
		muted := styles.FG(styles.Current.TextMuted)
		if last.Uncommitted == 1 {
			warnings = append(warnings, muted.Render("1 partition has no committed offset"))
		} else if last.Uncommitted > 1 {
			warnings = append(warnings, muted.Render(fmt.Sprintf("%d partitions have no committed offset", last.Uncommitted)))
		}
		if last.Partial {
			warnings = append(warnings, muted.Render("The end offset of some partitions was not found, their lag is left out"))
		}
	}
	return warnings
}

// series are the lines of the chart: the total, and for a group the topics with the most lag.
func (m *Model) series() []chartSeries {
	var series []chartSeries
	if !m.hideTotal || !m.key.GroupLevel() {
		name := totalName
		if !m.key.GroupLevel() {
			name = m.key.Topic
		}
		total := chartSeries{Name: name, Color: styles.Current.Primary}
		for _, s := range m.samples {
			total.Points = append(total.Points, chartPoint{At: s.At, Value: float64(s.Total), Gap: s.Err != nil})
		}
		series = append(series, total)
	}
	if !m.key.GroupLevel() {
		return series
	}
	for i, topic := range m.topTopics() {
		line := chartSeries{Name: topic, Color: topicColors[i%len(topicColors)]}
		for _, s := range m.samples {
			v, ok := s.ByTopic[topic]
			line.Points = append(line.Points, chartPoint{At: s.At, Value: float64(v), Gap: s.Err != nil || !ok})
		}
		series = append(series, line)
	}
	return series
}

// topTopics are the topics with the most lag in the last sample, at most maxTopicLines.
func (m *Model) topTopics() []string {
	_, last, _ := m.latest()
	if last.At.IsZero() {
		return nil
	}
	topics := make([]string, 0, len(last.ByTopic))
	for topic := range last.ByTopic {
		topics = append(topics, topic)
	}
	slices.SortFunc(topics, func(a, b string) int {
		return cmp.Or(cmp.Compare(last.ByTopic[b], last.ByTopic[a]), strings.Compare(a, b))
	})
	return topics[:min(len(topics), maxTopicLines)]
}

func legendView(series []chartSeries) string {
	var parts []string
	for _, s := range series {
		parts = append(parts, lipgloss.NewStyle().Foreground(s.Color).Render("━ "+s.Name))
	}
	return strings.Join(parts, "  ")
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	shortcuts := []statusbar.Shortcut{
		{Name: "Go Back", Keybinding: keymap.Hint(actionBack)},
		{Name: "Stop Monitoring", Keybinding: keymap.Hint(actionStop)},
	}
	if m.key.GroupLevel() {
		shortcuts = append(shortcuts, statusbar.Shortcut{Name: "Toggle Total", Keybinding: keymap.Hint(actionToggleTotal)})
	}
	return append(shortcuts, statusbar.Shortcut{Name: "Refresh Now", Keybinding: keymap.Hint(actionRefresh)})
}

func (m *Model) Title() string {
	if m.key.GroupLevel() {
		return "Lag · " + m.key.Group
	}
	return "Lag · " + m.key.Group + " / " + m.key.Topic
}
