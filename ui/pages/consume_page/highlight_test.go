package consume_page

import (
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pageWithRecords(t *testing.T, filter *kadmin.Filter, records ...kadmin.ConsumerRecord) *Model {
	t.Helper()
	topic := &kadmin.ListedTopic{Name: "orders", PartitionCount: 1}
	details := kadmin.NewDefaultReadDetails(topic)
	details.Filter = filter
	page, _ := New(testConfig(), kadmin.NewMockKadmin(), nil, details, topic, false, tabs.NewMockTopicsTabNavigator())
	m := page.(*Model)
	m.Update(&kadmin.ReadingStartedMsg{})
	m.Update(kadmin.ConsumerRecordReceived{Records: records})
	return m
}

func TestMatchesAreMarked(t *testing.T) {
	now := time.Now()
	records := []kadmin.ConsumerRecord{
		{Key: "order-1", Offset: 1, Timestamp: now, Payload: serdes.DesData{Value: `{"status":"FAILED"}`}},
		{Key: "order-2", Offset: 2, Timestamp: now.Add(-time.Second), Payload: serdes.DesData{Value: `{"status":"OK"}`}},
	}

	t.Run("the matching part of the key is marked, the selected row underlined", func(t *testing.T) {
		m := pageWithRecords(t, &kadmin.Filter{KeyFilter: kadmin.ContainsFilterType, KeySearchTerm: "der"}, records...)

		view := m.View(tests.NewKontext(), tests.Renderer)

		assert.Contains(t, view, "\x1b[4mder\x1b[24m-1", "the selected row")
		assert.Contains(t, view, "-2")
		assert.Contains(t, ansi.Strip(view), "order-2")
		assert.NotContains(t, view, "\x1b[4mder\x1b[24m-2")
	})

	t.Run("the match column shows where the value matched", func(t *testing.T) {
		m := pageWithRecords(t, &kadmin.Filter{ValueFilter: kadmin.ContainsFilterType, ValueSearchTerm: "FAIL"}, records...)

		view := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, view, "Match")
		assert.Contains(t, view, `FAILED"}`)
		assert.NotContains(t, view, `OK"}`)
	})

	t.Run("without a value search there is no match column", func(t *testing.T) {
		m := pageWithRecords(t, &kadmin.Filter{KeyFilter: kadmin.ContainsFilterType, KeySearchTerm: "order"}, records...)

		assert.NotContains(t, ansi.Strip(m.View(tests.NewKontext(), tests.Renderer)), "Match")
	})
}

func TestValueSnippet(t *testing.T) {
	filter := &kadmin.Filter{ValueFilter: kadmin.ContainsFilterType, ValueSearchTerm: "NEEDLE"}
	value := strings.Repeat("a", 100) + "\n\tNEEDLE" + strings.Repeat("é", 100)

	snippet := ansi.Strip(valueSnippet(value, filter, 40, false))

	require.Contains(t, snippet, "NEEDLE", "the match stays in view")
	assert.True(t, strings.HasPrefix(snippet, "…") && strings.HasSuffix(snippet, "…"))
	assert.NotContains(t, snippet, "\n")
	assert.Empty(t, valueSnippet("nothing", filter, 40, false))
}

func TestHeaderSnippet(t *testing.T) {
	filter := &kadmin.Filter{HeaderFilter: kadmin.ContainsFilterType, HeaderSearchTerm: "trace"}
	headers := []kadmin.Header{
		{Key: "other", Value: kadmin.NewHeaderValue("x")},
		{Key: "trace-id", Value: kadmin.NewHeaderValue("abc-trace\n1")},
	}

	snippet := headerSnippet(headers, filter, 60, false)
	markOn, _, _ := strings.Cut(styles.Match.Render("x"), "x")

	assert.Equal(t, "trace-id: abc-trace 1", ansi.Strip(snippet))
	assert.Equal(t, 2, strings.Count(snippet, markOn), "the key and the value")
	assert.Equal(t, "trace-id: abc-t…", ansi.Strip(headerSnippet(headers, filter, 15, false)))
	assert.Empty(t, headerSnippet(headers[:1], filter, 60, false))
}

func TestHeaderMatchShownInMatchColumn(t *testing.T) {
	record := kadmin.ConsumerRecord{
		Key: "k", Offset: 1, Timestamp: time.Now(),
		Payload: serdes.DesData{Value: "{}"},
		Headers: []kadmin.Header{{Key: "trace-id", Value: kadmin.NewHeaderValue("abc")}},
	}
	m := pageWithRecords(t, &kadmin.Filter{HeaderFilter: kadmin.ContainsFilterType, HeaderSearchTerm: "trace"}, record)

	view := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

	assert.Contains(t, view, "Match")
	assert.Contains(t, view, "trace-id: abc")
}

func TestOpeningARecordPassesTheSearch(t *testing.T) {
	filter := &kadmin.Filter{Term: "failed"}
	m := pageWithRecords(t, filter, kadmin.ConsumerRecord{
		Key: "k", Offset: 1, Timestamp: time.Now(), Payload: serdes.DesData{Value: `{"s":"FAILED"}`},
	})
	m.View(tests.NewKontext(), tests.Renderer)

	msgs := tests.ExecuteBatchCmd(m.Update(tests.Key(tea.KeyEnter)))

	require.Len(t, msgs, 1)
	assert.Same(t, filter, msgs[0].(tabs.ToRecordDetailsPageCalledMsg).Details.Filter)
}
