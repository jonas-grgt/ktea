package cgroups_page

import (
	"errors"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"github.com/stretchr/testify/assert"
)

func listedPage(opts ...Option) *Model {
	page, _ := New(&MockCGroupLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator(), opts...)
	page.Update(kadmin.ConsumerGroupsListedMsg{ConsumerGroups: []*kadmin.ConsumerGroup{{Name: "group1"}, {Name: "group2"}}})
	page.View(tests.NewKontext(), tests.Renderer)
	return page
}

func TestLagChartKey(t *testing.T) {
	t.Run("is a shortcut", func(t *testing.T) {
		assert.Contains(t, listedPage().Shortcuts(), statusbar.Shortcut{Name: "Lag Chart", Keybinding: "w"})
	})

	t.Run("opens the chart of the selected group", func(t *testing.T) {
		cmd := listedPage().Update(tests.Key('w'))

		assert.Equal(t, tabs.ToCGroupLagPageCalledMsg{Group: "group1"}, cmd())
	})

	t.Run("is typed while searching", func(t *testing.T) {
		page := listedPage()
		page.Update(tests.Key('/'))

		cmd := page.Update(tests.Key('w'))

		for _, msg := range tests.ExecuteBatchCmd(cmd) {
			assert.NotEqual(t, tabs.ToCGroupLagPageCalledMsg{Group: "group1"}, msg)
		}
		assert.Equal(t, "w", page.tcb.GetSearchTerm())
	})

	t.Run("does nothing without groups", func(t *testing.T) {
		page, _ := New(&MockCGroupLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())
		page.Update(kadmin.ConsumerGroupsListedMsg{ConsumerGroups: []*kadmin.ConsumerGroup{}})
		page.View(tests.NewKontext(), tests.Renderer)

		assert.Nil(t, page.Update(tests.Key('w')))
	})

	t.Run("refused monitoring is shown", func(t *testing.T) {
		page := listedPage()

		page.Update(tabs.LagMonitorRefusedMsg{Err: errors.New("at most 10 lags can be monitored")})

		assert.Contains(t, ansi.Strip(page.View(tests.NewKontext(), tests.Renderer)), "Unable to monitor the lag: at most 10 lags can be monitored")
	})
}

func TestMonitoredGroupsAreMarked(t *testing.T) {
	page := listedPage(WithMonitored(func(group string) bool { return group == "group2" }))

	render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

	assert.Contains(t, render, "group2 ◉")
	assert.NotContains(t, render, "group1 ◉")

	page.Update(tests.Key('j'))
	page.View(tests.NewKontext(), tests.Renderer)
	assert.Equal(t, "group2", *page.SelectedCGroup(), "the marker is not part of the name")
	cmd := page.Update(tests.Key('w'))
	assert.Equal(t, tabs.ToCGroupLagPageCalledMsg{Group: "group2"}, cmd())
}
