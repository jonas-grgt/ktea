package cgroups_topics_page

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

func listedTopicsPage(opts ...Option) *Model {
	model, _ := New(kadmin.NewMockKadmin(), "grp", tabs.NewMockCGroupsTabNavigator(), opts...)
	model.Update(kadmin.OffsetListedMsg{Offsets: []kadmin.TopicPartitionOffset{
		{Topic: "orders", Partition: 0, Offset: 1, HighWaterMark: 5, Lag: 4},
		{Topic: "payments", Partition: 0, Offset: 1, HighWaterMark: 3, Lag: 2},
	}})
	model.View(tests.NewKontext(), tests.Renderer)
	return model
}

func TestLagChartKeys(t *testing.T) {
	t.Run("are shortcuts", func(t *testing.T) {
		shortcuts := listedTopicsPage().Shortcuts()

		assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Topic Lag Chart", Keybinding: "w"})
		assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Group Lag Chart", Keybinding: "W"})
	})

	t.Run("w opens the chart of the highlighted topic", func(t *testing.T) {
		model := listedTopicsPage()
		model.Update(tests.Key('j'))
		model.View(tests.NewKontext(), tests.Renderer)

		cmd := model.Update(tests.Key('w'))

		assert.Equal(t, tabs.ToCGroupLagPageCalledMsg{Group: "grp", Topic: "payments"}, cmd())
	})

	t.Run("W opens the chart of the group", func(t *testing.T) {
		cmd := listedTopicsPage().Update(tests.Key('W'))

		assert.Equal(t, tabs.ToCGroupLagPageCalledMsg{Group: "grp"}, cmd())
	})

	t.Run("are typed while searching", func(t *testing.T) {
		model := listedTopicsPage()
		model.Update(tests.Key('/'))

		for _, key := range []rune{'w', 'W'} {
			for _, msg := range tests.ExecuteBatchCmd(model.Update(tests.Key(key))) {
				_, opened := msg.(tabs.ToCGroupLagPageCalledMsg)
				assert.False(t, opened)
			}
		}
		assert.Equal(t, "wW", model.cmdBar.GetSearchTerm())
	})

	t.Run("w does nothing without topics", func(t *testing.T) {
		model, _ := New(kadmin.NewMockKadmin(), "grp", tabs.NewMockCGroupsTabNavigator())

		assert.Nil(t, model.Update(tests.Key('w')))
	})

	t.Run("refused monitoring is shown", func(t *testing.T) {
		model := listedTopicsPage()

		model.Update(tabs.LagMonitorRefusedMsg{Err: errors.New("at most 10 lags can be monitored")})

		assert.Contains(t, ansi.Strip(model.View(tests.NewKontext(), tests.Renderer)), "Unable to monitor the lag: at most 10 lags can be monitored")
	})
}

func TestMonitoredTopicsAreMarked(t *testing.T) {
	model := listedTopicsPage(WithMonitoredTopic(func(topic string) bool { return topic == "orders" }))

	render := ansi.Strip(model.View(tests.NewKontext(), tests.Renderer))

	assert.Contains(t, render, "orders ◉")
	assert.NotContains(t, render, "payments ◉")
	assert.Contains(t, render, "Total Lag:  4", "the partitions of the marked topic are shown")
	cmd := model.Update(tests.Key('w'))
	assert.Equal(t, tabs.ToCGroupLagPageCalledMsg{Group: "grp", Topic: "orders"}, cmd())
}
