package cgroups_topics_page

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

type fakeLister struct{}

func (fakeLister) ListOffsets(string) tea.Msg {
	return kadmin.OffsetListingStartedMsg{
		Err:     make(chan error, 1),
		Offsets: make(chan []kadmin.TopicPartitionOffset, 1),
	}
}

func started(t *testing.T, cmd tea.Cmd) kadmin.OffsetListingStartedMsg {
	t.Helper()
	require.NotNil(t, cmd)
	msg, ok := cmd().(kadmin.OffsetListingStartedMsg)
	require.True(t, ok)
	return msg
}

func listed(s kadmin.OffsetListingStartedMsg, topic string) tea.Msg {
	s.Offsets <- []kadmin.TopicPartitionOffset{{Topic: topic, Partition: 0, Offset: 1}}
	return s.AwaitCompletion()
}

func TestListingIsTagged(t *testing.T) {
	page, cmd := New(fakeLister{}, "group", tabs.NewMockCGroupsTabNavigator())
	assert.NotZero(t, started(t, cmd).ReqID)
	assert.NotZero(t, started(t, page.Update(tests.Key(tea.KeyF5))).ReqID)
}

// Pressing F5 twice starts two listings; the first one may complete last.
func TestDropsResultsOfAReplacedListing(t *testing.T) {
	setup := func() (*Model, kadmin.OffsetListingStartedMsg) {
		page, cmd := New(fakeLister{}, "group", tabs.NewMockCGroupsTabNavigator())
		page.Update(started(t, cmd))
		first := started(t, page.Update(tests.Key(tea.KeyF5)))
		page.Update(first)
		second := started(t, page.Update(tests.Key(tea.KeyF5)))
		page.Update(second)
		page.Update(listed(second, "topic-new"))
		return page, first
	}
	assertNewOffsets := func(t *testing.T, page *Model) {
		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
		assert.Contains(t, render, "topic-new")
		assert.NotContains(t, render, "topic-old")
		assert.NotContains(t, render, "boom")
		assert.Equal(t, stateOffsetsLoaded, page.state)
	}

	t.Run("listed", func(t *testing.T) {
		page, first := setup()
		assert.Nil(t, page.Update(listed(first, "topic-old")))
		assertNewOffsets(t, page)
	})

	t.Run("failed", func(t *testing.T) {
		page, first := setup()
		first.Err <- errors.New("boom")
		assert.Nil(t, page.Update(first.AwaitCompletion()))
		assertNewOffsets(t, page)
	})

	t.Run("started after the newer one completed", func(t *testing.T) {
		page, cmd := New(fakeLister{}, "group", tabs.NewMockCGroupsTabNavigator())
		first := started(t, cmd)
		second := started(t, page.Update(tests.Key(tea.KeyF5)))
		page.Update(second)
		page.Update(listed(second, "topic-new"))

		first.Offsets <- nil
		await := page.Update(first)

		assert.NotContains(t, ansi.Strip(page.View(tests.NewKontext(), tests.Renderer)), "Loading")
		require.NotNil(t, await, "the stale listing is still awaited")
		page.Update(await())
		assertNewOffsets(t, page)
	})
}
