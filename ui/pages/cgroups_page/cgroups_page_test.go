package cgroups_page

import (
	"errors"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"github.com/stretchr/testify/assert"
	"strings"
	"testing"
)

type MockCGroupLister struct {
}

func (m MockCGroupLister) ListCGroups() tea.Msg {
	return nil
}

type MockCGroupDeleter struct {
}

type MockCGroupDeletionStartedMsg struct{}

func (m MockCGroupDeleter) DeleteCGroup(name string) tea.Msg {
	return MockCGroupDeletionStartedMsg{}
}

func TestCgroupsPage(t *testing.T) {
	t.Run("Default sort by Consumer Group Asc", func(t *testing.T) {
		page, _ := New(&MockCGroupLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())

		_ = page.Update(kadmin.ConsumerGroupsListedMsg{
			ConsumerGroups: []*kadmin.ConsumerGroup{
				{
					Name:    "group3",
					Members: []kadmin.GroupMember{},
				},
				{
					Name:    "group1",
					Members: []kadmin.GroupMember{},
				},
				{
					Name:    "group2",
					Members: []kadmin.GroupMember{},
				},
			},
		})

		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▲ Consumer Group")

		g1Idx := strings.Index(render, "group1")
		g2Idx := strings.Index(render, "group2")
		g3Idx := strings.Index(render, "group3")

		assert.Less(t, g1Idx, g2Idx)
		assert.Less(t, g1Idx, g3Idx)
		assert.Less(t, g2Idx, g3Idx)
	})

	t.Run("Toggle sort by Consumer Group Desc", func(t *testing.T) {
		page, _ := New(&MockCGroupLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())

		_ = page.Update(kadmin.ConsumerGroupsListedMsg{
			ConsumerGroups: []*kadmin.ConsumerGroup{
				{
					Name:    "group3",
					Members: []kadmin.GroupMember{},
				},
				{
					Name:    "group1",
					Members: []kadmin.GroupMember{},
				},
				{
					Name:    "group2",
					Members: []kadmin.GroupMember{},
				},
			},
		})

		page.Update(tests.Key(tea.KeyF3))
		page.Update(tests.Key(tea.KeyEnter))
		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▼ Consumer Group")

		g1Idx := strings.Index(render, "group1")
		g2Idx := strings.Index(render, "group2")
		g3Idx := strings.Index(render, "group3")

		assert.Less(t, g3Idx, g1Idx)
		assert.Less(t, g3Idx, g2Idx)
		assert.Less(t, g2Idx, g1Idx)
	})

	t.Run("Toggle sort by Members", func(t *testing.T) {
		page, _ := New(&MockCGroupLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())

		_ = page.Update(kadmin.ConsumerGroupsListedMsg{
			ConsumerGroups: []*kadmin.ConsumerGroup{
				{
					Name: "group3",
					Members: []kadmin.GroupMember{
						{
							MemberId:   "g3Id1",
							ClientId:   "",
							ClientHost: "",
						},
						{
							MemberId:   "g3Id2",
							ClientId:   "",
							ClientHost: "",
						},
						{
							MemberId:   "g3Id3",
							ClientId:   "",
							ClientHost: "",
						},
					},
				},
				{
					Name: "group1",
					Members: []kadmin.GroupMember{
						{
							MemberId:   "g1Id1",
							ClientId:   "",
							ClientHost: "",
						},
					},
				},
				{
					Name: "group2",
					Members: []kadmin.GroupMember{
						{
							MemberId:   "g2Id1",
							ClientId:   "",
							ClientHost: "",
						},
						{
							MemberId:   "g2Id2",
							ClientId:   "",
							ClientHost: "",
						},
					},
				},
			},
		})

		page.Update(tests.Key(tea.KeyF3))
		page.Update(tests.Key(tea.KeyRight))
		page.Update(tests.Key(tea.KeyEnter))
		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▼ Members")

		g1Idx := strings.Index(render, "group1")
		g2Idx := strings.Index(render, "group2")
		g3Idx := strings.Index(render, "group3")

		assert.Less(t, g3Idx, g1Idx)
		assert.Less(t, g3Idx, g2Idx)
		assert.Less(t, g2Idx, g1Idx)

		page.Update(tests.Key(tea.KeyEnter))
		render = ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▲ Members")

		g1Idx = strings.Index(render, "group1")
		g2Idx = strings.Index(render, "group2")
		g3Idx = strings.Index(render, "group3")

		assert.Less(t, g1Idx, g2Idx)
		assert.Less(t, g1Idx, g3Idx)
		assert.Less(t, g2Idx, g3Idx)
	})

	t.Run("Delete consumer group", func(t *testing.T) {
		page, _ := New(&MockCGroupLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())

		_ = page.Update(kadmin.ConsumerGroupsListedMsg{
			ConsumerGroups: []*kadmin.ConsumerGroup{
				{
					Name:    "group3",
					Members: []kadmin.GroupMember{},
				},
				{
					Name:    "group1",
					Members: []kadmin.GroupMember{},
				},
				{
					Name:    "group2",
					Members: []kadmin.GroupMember{},
				},
			},
		})
		page.View(tests.NewKontext(), tests.Renderer)

		t.Run("F2 triggers version delete", func(t *testing.T) {
			page.Update(tests.Key(tea.KeyDown))
			page.Update(tests.Key(tea.KeyF2))

			render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

			assert.Regexp(t, "Delete Consumer Group\\W+group2 will be deleted permanently\\W+Delete!\\W+Cancel.", render)
		})

		t.Run("esc cancels deletion", func(t *testing.T) {
			page.Update(tests.Key(tea.KeyEsc))

			render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

			assert.NotRegexp(t, "group2 will be deleted permanently\\W+Delete!\\W+Cancel.", render)
		})

		t.Run("selecting cancel cancels deletion", func(t *testing.T) {
			page.Update(tests.Key(tea.KeyF2))
			page.Update(tests.Key(tea.KeyEnter))

			render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

			assert.NotRegexp(t, "group2 will be deleted permanently\\W+Delete!\\W+Cancel.", render)
		})

		t.Run("effectively delete schema", func(t *testing.T) {
			render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
			assert.Contains(t, render, "│ group2")

			page.Update(tests.Key(tea.KeyF2))
			page.Update(tests.Key('d'))
			cmd := page.Update(tests.Key(tea.KeyEnter))

			assert.IsType(t, MockCGroupDeletionStartedMsg{}, cmd())

			page.Update(kadmin.CGroupDeletedMsg{GroupName: "group2"})

			render = ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

			assert.NotContains(t, render, "│ group2")
		})
	})

	t.Run("When groups are loaded or refresh then the search form is reset", func(t *testing.T) {
		page, _ := New(&MockCGroupLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())

		_ = page.Update(kadmin.ConsumerGroupsListedMsg{
			ConsumerGroups: []*kadmin.ConsumerGroup{
				{
					Name:    "group3",
					Members: []kadmin.GroupMember{},
				},
				{
					Name:    "group1",
					Members: []kadmin.GroupMember{},
				},
				{
					Name:    "group2",
					Members: []kadmin.GroupMember{},
				},
			},
		})

		page.Update(tests.Key('/'))
		tests.UpdateKeys(page, "group2")

		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
		assert.Contains(t, render, "> group2")

		_ = page.Update(kadmin.ConsumerGroupsListedMsg{
			ConsumerGroups: []*kadmin.ConsumerGroup{
				{
					Name:    "group3",
					Members: []kadmin.GroupMember{},
				},
				{
					Name:    "group1",
					Members: []kadmin.GroupMember{},
				},
				{
					Name:    "group2",
					Members: []kadmin.GroupMember{},
				},
			},
		})

		render = ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
		assert.NotContains(t, render, "> group2")
	})

	t.Run("Searching resets selected row to top row", func(t *testing.T) {
		page, _ := New(&MockCGroupLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())

		_ = page.Update(kadmin.ConsumerGroupsListedMsg{
			ConsumerGroups: []*kadmin.ConsumerGroup{
				{
					Name:    "group1",
					Members: []kadmin.GroupMember{},
				},
				{
					Name:    "group2",
					Members: []kadmin.GroupMember{},
				},
				{
					Name:    "group3",
					Members: []kadmin.GroupMember{},
				},
			},
		})

		page.View(tests.NewKontext(), tests.Renderer)

		page.Update(tests.Key(tea.KeyDown))
		page.Update(tests.Key(tea.KeyDown))

		page.View(tests.NewKontext(), tests.Renderer)
		assert.Equal(t, "group3", page.table.SelectedRow()[0])

		page.Update(tests.Key('/'))
		tests.UpdateKeys(page, "group")

		page.View(tests.NewKontext(), tests.Renderer)
		assert.Equal(t, "group1", page.table.SelectedRow()[0])
	})
}

func TestCgroupsPageShowsListingError(t *testing.T) {
	page, _ := New(&MockCGroupLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())

	_ = page.Update(kadmin.ConsumerGroupListingErrorMsg{Err: errors.New("failed to list groups boom")})

	render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
	assert.Contains(t, render, "failed to list groups boom")
}

func TestCgroupsPageListingErrorStopsLoading(t *testing.T) {
	page, _ := New(&MockCGroupLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())
	assert.Equal(t, stateLoading, page.state)

	_ = page.Update(kadmin.ConsumerGroupListingErrorMsg{Err: errors.New("failed to list groups boom")})

	assert.Equal(t, stateLoaded, page.state)
}

func TestCgroupsPageKeepsListingErrorAfterRegainingFocus(t *testing.T) {
	page, _ := New(&MockCGroupLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())

	_ = page.Update(kadmin.ConsumerGroupListingStartedMsg{})
	_ = page.Update(kadmin.ConsumerGroupListingErrorMsg{Err: errors.New("failed to list groups boom")})
	_ = page.Update(ui.RegainedFocusMsg{})

	render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
	assert.Contains(t, render, "failed to list groups boom")
	assert.NotContains(t, render, "Loading Consumer Groups")
}

func TestCgroupsPageIgnoresEnterWithoutGroups(t *testing.T) {
	page, _ := New(&MockCGroupLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())
	page.Update(kadmin.ConsumerGroupsListedMsg{})
	page.View(tests.NewKontext(), tests.Renderer)

	assert.Nil(t, page.Update(tests.Key(tea.KeyEnter)))
}
