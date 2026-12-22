package topics_page

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

// fakeKadmin returns topic listings whose outcome the test delivers.
type fakeKadmin struct {
	kadmin.MockKadmin
}

func (*fakeKadmin) ListTopics() tea.Msg {
	return kadmin.TopicListingStartedMsg{
		Err:    make(chan error, 1),
		Topics: make(chan []kadmin.ListedTopic, 1),
	}
}

func started(t *testing.T, cmd tea.Cmd) kadmin.TopicListingStartedMsg {
	t.Helper()
	for _, msg := range tests.ExecuteBatchCmd(cmd) {
		if s, ok := msg.(kadmin.TopicListingStartedMsg); ok {
			return s
		}
	}
	t.Fatal("no listing started")
	return kadmin.TopicListingStartedMsg{}
}

func listed(s kadmin.TopicListingStartedMsg, names ...string) tea.Msg {
	var topics []kadmin.ListedTopic
	for _, n := range names {
		topics = append(topics, kadmin.ListedTopic{Name: n, PartitionCount: 1})
	}
	s.Topics <- topics
	return s.AwaitTopicListCompletion()
}

func failed(s kadmin.TopicListingStartedMsg, err error) tea.Msg {
	s.Err <- err
	return s.AwaitTopicListCompletion()
}

func TestListingIsTagged(t *testing.T) {
	page, cmd := New(&fakeKadmin{}, tabs.NewMockTopicsTabNavigator())
	assert.NotZero(t, started(t, cmd).ReqID)
	assert.NotZero(t, started(t, page.Update(tests.Key(tea.KeyF5))).ReqID)
	assert.NotZero(t, started(t, page.Refresh()).ReqID)
}

// Pressing F5 twice starts two listings; the first one may complete last.
func TestDropsResultsOfAReplacedListing(t *testing.T) {
	setup := func(refresh func(page *Model) tea.Cmd) (*Model, kadmin.TopicListingStartedMsg) {
		page, cmd := New(&fakeKadmin{}, tabs.NewMockTopicsTabNavigator())
		page.Update(started(t, cmd))
		first := started(t, refresh(page))
		page.Update(first)
		second := started(t, refresh(page))
		page.Update(second)

		page.Update(listed(second, "orders-new", "payments-new"))
		page.Update(tests.Key('/'))
		tests.UpdateKeys(page, "payments")
		return page, first
	}
	f5 := func(page *Model) tea.Cmd { return page.Update(tests.Key(tea.KeyF5)) }
	refresh := func(page *Model) tea.Cmd { return page.Refresh() }

	assertNewTopicsSearched := func(t *testing.T, page *Model) {
		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
		assert.Contains(t, render, "payments-new")
		assert.NotContains(t, render, "orders-new", "the search was reset")
		assert.NotContains(t, render, "old-topic")
		assert.NotContains(t, render, "boom")
		assert.NotContains(t, render, "Loading")
	}

	for name, start := range map[string]func(*Model) tea.Cmd{"F5": f5, "Refresh": refresh} {
		t.Run(name+" listed", func(t *testing.T) {
			page, first := setup(start)
			assert.Nil(t, page.Update(listed(first, "old-topic")))
			assertNewTopicsSearched(t, page)
		})

		t.Run(name+" failed", func(t *testing.T) {
			page, first := setup(start)
			assert.Nil(t, page.Update(failed(first, errors.New("boom"))))
			assertNewTopicsSearched(t, page)
		})
	}

	t.Run("started after the newer one completed", func(t *testing.T) {
		page, cmd := New(&fakeKadmin{}, tabs.NewMockTopicsTabNavigator())
		first := started(t, cmd)
		second := started(t, page.Update(tests.Key(tea.KeyF5)))
		page.Update(second)
		page.Update(listed(second, "new-topic"))

		first.Topics <- []kadmin.ListedTopic{{Name: "old-topic"}}
		await := page.Update(first)

		assert.NotContains(t, ansi.Strip(page.View(tests.NewKontext(), tests.Renderer)), "Loading")
		require.NotNil(t, await, "the stale listing is still awaited")
		result := await()
		assert.Equal(t, first.ReqID, result.(kadmin.TopicsListedMsg).ReqID)
		page.Update(result)
		assert.NotContains(t, ansi.Strip(page.View(tests.NewKontext(), tests.Renderer)), "old-topic")
	})
}
