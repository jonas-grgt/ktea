package consume_page

import (
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/mouse"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestSearchModalReadDetails(t *testing.T) {
	topic := &kadmin.ListedTopic{Name: "topic1", PartitionCount: 3}

	t.Run("prefills from and returns the current read details", func(t *testing.T) {
		details := kadmin.ReadDetails{
			TopicName:       "topic1",
			PartitionToRead: []int{1},
			StartPoint:      kadmin.Yesterday,
			Limit:           50,
			Filter: &kadmin.Filter{
				Term:            "abc",
				KeyFilter:       kadmin.StartsWithFilterType,
				KeySearchTerm:   "order",
				ValueFilter:     kadmin.ContainsFilterType,
				ValueSearchTerm: "paid",
			},
		}
		got, err := newSearchModal(topic, details, true).readDetails()

		assert.NoError(t, err)
		assert.Equal(t, details, got)
	})

	t.Run("no selected partitions reads all partitions", func(t *testing.T) {
		got, err := newSearchModal(topic, kadmin.NewDefaultReadDetails(topic), false).readDetails()

		assert.NoError(t, err)
		assert.Equal(t, []int{0, 1, 2}, got.PartitionToRead)
		assert.Equal(t, &kadmin.Filter{}, got.Filter)
	})

	t.Run("absolute start point", func(t *testing.T) {
		start := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
		details := kadmin.NewDefaultReadDetails(topic)
		details.StartPoint = kadmin.StartPoint(start.UnixMilli())

		got, err := newSearchModal(topic, details, true).readDetails()

		assert.NoError(t, err)
		assert.Equal(t, details.StartPoint, got.StartPoint)
	})

	t.Run("invalid absolute start point blocks the search", func(t *testing.T) {
		m := newSearchModal(topic, kadmin.NewDefaultReadDetails(topic), true)
		m.values.startFrom = absoluteDate
		m.values.absoluteStartPoint = "yesterday-ish"

		_, err := m.readDetails()

		assert.Error(t, err)
	})

	t.Run("live start point is kept", func(t *testing.T) {
		details := kadmin.NewDefaultReadDetails(topic)
		details.StartPoint = kadmin.Live

		got, err := newSearchModal(topic, details, false).readDetails()

		assert.NoError(t, err)
		assert.Equal(t, kadmin.Live, got.StartPoint)
	})

	t.Run("glob filters are kept while live consuming", func(t *testing.T) {
		details := kadmin.NewDefaultReadDetails(topic)
		details.StartPoint = kadmin.Live
		details.Filter = &kadmin.Filter{
			KeyFilter:       kadmin.GlobFilterType,
			KeySearchTerm:   "*my-key-1*",
			ValueFilter:     kadmin.GlobFilterType,
			ValueSearchTerm: "order-?",
		}

		got, err := newSearchModal(topic, details, false).readDetails()

		assert.NoError(t, err)
		assert.Equal(t, details, got)
	})
}

func TestSearchModalTabs(t *testing.T) {
	topic := &kadmin.ListedTopic{Name: "topic1", PartitionCount: 3}
	m := newSearchModal(topic, kadmin.NewDefaultReadDetails(topic), true)

	// huh moves focus through a chain of commands; feed them back until settled
	press := func(msg tea.Msg) {
		msgs := []tea.Msg{msg}
		for len(msgs) > 0 {
			var next []tea.Msg
			for _, msg := range msgs {
				next = append(next, runQuick(m.Update(msg))...)
			}
			msgs = next
		}
	}

	press(tests.Key(tea.KeyTab))
	assert.Equal(t, "Key", m.tabs[m.activeTab()].name)
	assert.Contains(t, ansi.Strip(m.View(100)), "[Key]")

	press(tests.Key(tea.KeyTab))
	press(tests.Key(tea.KeyTab))
	assert.Equal(t, "Value", m.tabs[m.activeTab()].name)

	press(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	assert.Equal(t, "Key", m.tabs[m.activeTab()].name)
}

// feed passes msg to the modal, and the messages that follow from it until settled.
func feed(m *searchModal, msg tea.Msg) {
	msgs := []tea.Msg{msg}
	for len(msgs) > 0 {
		var next []tea.Msg
		for _, msg := range msgs {
			next = append(next, runQuick(m.Update(msg))...)
		}
		msgs = next
	}
}

func TestSearchModalJumpToTab(t *testing.T) {
	topic := &kadmin.ListedTopic{Name: "topic1", PartitionCount: 3}
	newModal := func(expanded bool) *searchModal {
		return newSearchModal(topic, kadmin.NewDefaultReadDetails(topic), expanded)
	}
	click := func(t *testing.T, m *searchModal, header string) {
		screen := tests.Screen(t, ui.Overlay(strings.Repeat(strings.Repeat(".", 100)+"\n", 49), m.View(100), 100, 50))
		feed(m, tests.Click(t, screen, header))
	}
	focused := func(m *searchModal, tab int) {
		t.Helper()
		assert.Equal(t, m.tabs[tab].name, m.tabs[m.activeTab()].name)
		assert.Same(t, m.tabs[tab].fields[0], m.form.GetFocusedField())
	}

	t.Run("by key", func(t *testing.T) {
		m := newModal(true)
		for _, i := range []int{6, 0, 4, 2, 5, 1, 3} {
			feed(m, tests.Key(tea.KeyF2+rune(i)))
			focused(m, i)
		}
	})

	t.Run("each key is shown below its tab, which can be clicked too", func(t *testing.T) {
		m := newModal(true)
		lines := strings.Split(ansi.Strip(mouse.Strip(m.View(100))), "\n")
		names := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "Partitions") })
		assert.Regexp(t, "F2 .*F3 .*F4 .*F5 .*F6 .*F7 .*F8", lines[names+1])

		click(t, m, "F7")
		focused(m, 5)
	})

	t.Run("by key expands a collapsed modal", func(t *testing.T) {
		m := newModal(false)
		feed(m, tests.Key(tea.KeyF2))
		assert.False(t, m.expanded)

		feed(m, tests.Key(tea.KeyF7))
		assert.True(t, m.expanded)
		focused(m, 5)
	})

	t.Run("by click, typing goes into the clicked tab", func(t *testing.T) {
		m := newModal(true)
		click(t, m, "Limit")
		focused(m, 6)

		click(t, m, "Key   Value")
		focused(m, 1)

		click(t, m, "Header")
		feed(m, tests.Key(tea.KeyTab))
		feed(m, tea.KeyPressMsg{Code: 'x', Text: "x"})
		assert.Equal(t, "x", m.values.headerTerm)
	})

	t.Run("walking back into start arrives at its first field", func(t *testing.T) {
		m := newModal(true)
		m.values.startFrom = relativeDate
		feed(m, tests.Key(tea.KeyF8))
		feed(m, tests.Key(tea.KeyF6))
		focused(m, 4)
	})

	t.Run("an invalid date is not left", func(t *testing.T) {
		m := newModal(true)
		m.values.startFrom = absoluteDate

		feed(m, tests.Key(tea.KeyF8))

		assert.Same(t, m.tabs[4].fields[2], m.form.GetFocusedField())
		assert.Contains(t, ansi.Strip(m.View(100)), "invalid date time format")
	})
}

// runQuick executes cmd, dropping commands that wait, such as cursor blinks.
func runQuick(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case msg := <-done:
		if batch, ok := msg.(tea.BatchMsg); ok {
			var msgs []tea.Msg
			for _, c := range batch {
				msgs = append(msgs, runQuick(c)...)
			}
			return msgs
		}
		if msg == nil {
			return nil
		}
		return []tea.Msg{msg}
	case <-time.After(20 * time.Millisecond):
		return nil
	}
}

func TestSearchModalChangedTabs(t *testing.T) {
	topic := &kadmin.ListedTopic{Name: "topic1", PartitionCount: 3}

	t.Run("defaults mark nothing", func(t *testing.T) {
		render := ansi.Strip(newSearchModal(topic, kadmin.NewDefaultReadDetails(topic), true).View(100))
		assert.NotContains(t, render, "●")
	})

	t.Run("marks tabs that differ from the default", func(t *testing.T) {
		details := kadmin.NewDefaultReadDetails(topic)
		details.StartPoint = kadmin.Beginning
		details.PartitionToRead = []int{1}
		details.Filter = &kadmin.Filter{KeyFilter: kadmin.ContainsFilterType, KeySearchTerm: "abc"}

		render := ansi.Strip(newSearchModal(topic, details, true).View(100))
		for _, tab := range []string{"Key ●", "Start ●", "Partitions ●"} {
			assert.Contains(t, render, tab)
		}
		for _, tab := range []string{"Value ●", "Limit ●", "Key or Value ●"} {
			assert.NotContains(t, render, tab)
		}
	})

	t.Run("collapsed modal counts hidden changes", func(t *testing.T) {
		details := kadmin.NewDefaultReadDetails(topic)
		details.Limit = 50
		details.StartPoint = kadmin.Beginning

		render := ansi.Strip(newSearchModal(topic, details, false).View(100))
		assert.Contains(t, render, "ctrl+f more options (2 set)")
	})
}

func TestSearchModalHeaderFilter(t *testing.T) {
	topic := &kadmin.ListedTopic{Name: "orders", PartitionCount: 1}
	details := kadmin.NewDefaultReadDetails(topic)
	details.Filter = &kadmin.Filter{HeaderFilter: kadmin.GlobFilterType, HeaderSearchTerm: "trace-*"}

	m := newSearchModal(topic, details, true)

	assert.Contains(t, ansi.Strip(m.View(100)), "Header ●")
	got, err := m.readDetails()
	assert.NoError(t, err)
	assert.Equal(t, kadmin.GlobFilterType, got.Filter.HeaderFilter)
	assert.Equal(t, "trace-*", got.Filter.HeaderSearchTerm)

	m.values.headerTerm = ""
	got, _ = m.readDetails()
	assert.Empty(t, got.Filter.HeaderSearchTerm, "an empty term is no criterion")
}
