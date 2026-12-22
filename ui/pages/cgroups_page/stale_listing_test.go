package cgroups_page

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

// fakeLister returns listings whose outcome the test delivers.
type fakeLister struct{}

func (fakeLister) ListCGroups() tea.Msg {
	return kadmin.ConsumerGroupListingStartedMsg{
		Err:            make(chan error, 1),
		ConsumerGroups: make(chan []*kadmin.ConsumerGroup, 1),
	}
}

func started(t *testing.T, cmd tea.Cmd) kadmin.ConsumerGroupListingStartedMsg {
	t.Helper()
	require.NotNil(t, cmd)
	msg, ok := cmd().(kadmin.ConsumerGroupListingStartedMsg)
	require.True(t, ok)
	return msg
}

func listed(s kadmin.ConsumerGroupListingStartedMsg, names ...string) tea.Msg {
	var groups []*kadmin.ConsumerGroup
	for _, n := range names {
		groups = append(groups, &kadmin.ConsumerGroup{Name: n})
	}
	s.ConsumerGroups <- groups
	return s.AwaitCompletion()
}

func failed(s kadmin.ConsumerGroupListingStartedMsg, err error) tea.Msg {
	s.Err <- err
	return s.AwaitCompletion()
}

func TestListingIsTagged(t *testing.T) {
	page, cmd := New(fakeLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())
	assert.NotZero(t, started(t, cmd).ReqID)

	refresh := started(t, page.Update(tests.Key(tea.KeyF5)))
	assert.NotZero(t, refresh.ReqID)
}

// Pressing F5 twice starts two listings; the first one may complete last.
func TestDropsResultsOfAReplacedListing(t *testing.T) {
	setup := func() (*Model, kadmin.ConsumerGroupListingStartedMsg) {
		page, cmd := New(fakeLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())
		page.Update(started(t, cmd))
		first := started(t, page.Update(tests.Key(tea.KeyF5)))
		page.Update(first)
		second := started(t, page.Update(tests.Key(tea.KeyF5)))
		page.Update(second)

		page.Update(listed(second, "group-new-1", "group-new-2"))
		page.Update(tests.Key('/'))
		tests.UpdateKeys(page, "new-2")
		return page, first
	}

	assertNewGroupsSearched := func(t *testing.T, page *Model) {
		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
		assert.Contains(t, render, "group-new-2")
		assert.NotContains(t, render, "group-new-1", "the search was reset")
		assert.NotContains(t, render, "group-old")
		assert.NotContains(t, render, "boom")
		assert.NotContains(t, render, "Loading")
		assert.Equal(t, stateLoaded, page.state)
	}

	t.Run("listed", func(t *testing.T) {
		page, first := setup()
		assert.Nil(t, page.Update(listed(first, "group-old")))
		assertNewGroupsSearched(t, page)
	})

	t.Run("failed", func(t *testing.T) {
		page, first := setup()
		assert.Nil(t, page.Update(failed(first, errors.New("boom"))))
		assertNewGroupsSearched(t, page)
	})

	t.Run("started after the newer one completed", func(t *testing.T) {
		page, cmd := New(fakeLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())
		first := started(t, cmd)
		second := started(t, page.Update(tests.Key(tea.KeyF5)))
		page.Update(second)
		page.Update(listed(second, "group-new"))

		first.ConsumerGroups <- []*kadmin.ConsumerGroup{{Name: "group-old"}}
		await := page.Update(first)

		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
		assert.NotContains(t, render, "Loading")
		require.NotNil(t, await, "the stale listing is still awaited")
		result := await()
		assert.Equal(t, first.ReqID, result.(kadmin.ConsumerGroupsListedMsg).ReqID)
		page.Update(result)
		assert.NotContains(t, ansi.Strip(page.View(tests.NewKontext(), tests.Renderer)), "group-old")
	})
}
