package kcon_page

import (
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"github.com/stretchr/testify/assert"
	"strings"
	"testing"
	"time"
)

func TestKconsPage(t *testing.T) {

	t.Run("esc goes back to Kafka Connect Clusters page", func(t *testing.T) {
		page, _ := New(
			tabs.NewMockKConTabNavigator(),
			kcadmin.NewMock(),
			"connector-name",
		)

		cmd := page.Update(tests.Key(tea.KeyEsc))

		assert.IsType(t, tabs.ToKConsPageCalledMsg{}, cmd())
	})

	t.Run("F5 refreshes connectors list", func(t *testing.T) {
		page, _ := New(
			tabs.NewMockKConTabNavigator(),
			kcadmin.NewMock(),
			"connector-name",
		)

		_ = page.Update(kcadmin.ConnectorsListedMsg{
			Connectors: kcadmin.Connectors{
				"z-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "z-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
			},
		})

		cmd := page.Update(tests.Key(tea.KeyF5))

		assert.Contains(t, tests.ExecuteBatchCmd(cmd), kcadmin.ListActiveConnectorsCalledMsg{})

		t.Run("F5 blocks until connectors are loaded", func(t *testing.T) {
			cmd := page.Update(tests.Key(tea.KeyF5))

			assert.Nil(t, cmd)
		})

	})

	t.Run("Default sort by Name Asc", func(t *testing.T) {
		page, _ := New(
			tabs.NewMockKConTabNavigator(),
			kcadmin.NewMock(),
			"connector-name",
		)

		_ = page.Update(kcadmin.ConnectorsListedMsg{
			Connectors: kcadmin.Connectors{
				"z-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "z-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
				"b-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "b-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
				"a-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "a-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
			},
		})

		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▲ Name")

		t1Idx := strings.Index(render, "a-my-connector")
		t2Idx := strings.Index(render, "b-my-connector")
		t3Idx := strings.Index(render, "z-my-connector")

		assert.Less(t, t1Idx, t3Idx)
		assert.Less(t, t1Idx, t3Idx)
		assert.Less(t, t2Idx, t3Idx)
	})

	t.Run("Toggle sort by Name", func(t *testing.T) {
		page, _ := New(
			tabs.NewMockKConTabNavigator(),
			kcadmin.NewMock(),
			"connector-name",
		)

		_ = page.Update(kcadmin.ConnectorsListedMsg{
			Connectors: kcadmin.Connectors{
				"z-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "z-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
				"b-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "b-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
				"a-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "a-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
			},
		})

		page.Update(tests.Key(tea.KeyF3))
		page.Update(tests.Key(tea.KeyEnter))
		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		render = ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▼ Name")

		t1Idx := strings.Index(render, "c-my-connector")
		t2Idx := strings.Index(render, "b-my-connector")
		t3Idx := strings.Index(render, "a-my-connector")

		assert.Less(t, t1Idx, t2Idx)
		assert.Less(t, t1Idx, t3Idx)
		assert.Less(t, t2Idx, t3Idx)
	})

	t.Run("Esc hides toggled sort by", func(t *testing.T) {
		page, _ := New(
			tabs.NewMockKConTabNavigator(),
			kcadmin.NewMock(),
			"connector-name",
		)

		_ = page.Update(kcadmin.ConnectorsListedMsg{
			Connectors: kcadmin.Connectors{
				"z-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "z-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
				"b-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "b-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
				"a-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "a-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
			},
		})

		page.Update(tests.Key(tea.KeyF3))

		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
		assert.Contains(t, render, "Name ▲")

		cmd := page.Update(tests.Key(tea.KeyEsc))

		assert.Nil(t, cmd)
		render = ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
		assert.NotContains(t, render, "Name ▲")
	})

	t.Run("Search for connector", func(t *testing.T) {
		page, _ := New(
			tabs.NewMockKConTabNavigator(),
			kcadmin.NewMock(),
			"connector-name",
		)

		_ = page.Update(kcadmin.ConnectorsListedMsg{
			Connectors: kcadmin.Connectors{
				"z-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "z-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
				"b-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "b-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
				"a-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "a-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
			},
		})

		page.Update(tests.Key('/'))
		page.Update(tests.Key('a'))

		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "1/3")
		assert.Greater(t, strings.Index(render, "a-my-connector"), -1)
		assert.Equal(t, strings.Index(render, "b-my-connector"), -1)
		assert.Equal(t, strings.Index(render, "z-my-connector"), -1)
	})

	t.Run("Manage connector", func(t *testing.T) {
		page, _ := New(
			tabs.NewMockKConTabNavigator(),
			kcadmin.NewMock(),
			"connector-name",
		)

		_ = page.Update(kcadmin.ConnectorsListedMsg{
			Connectors: kcadmin.Connectors{
				"z-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "z-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
				"b-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "b-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "RUNNING",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
				"a-my-connector": {
					Status: kcadmin.ConnectorStatus{
						Name: "a-my-connector",
						Connector: kcadmin.ConnectorState{
							State:    "PAUSED",
							WorkerID: "10.0.0.6:8083",
						},
						Tasks: nil,
						Type:  "sink",
					},
				},
			},
		})

		t.Run("cannot pause an already paused connector", func(t *testing.T) {
			page.Update(tests.Key('P'))

		})

		t.Run("pause running connector", func(t *testing.T) {
			page.View(tests.Kontext, tests.Renderer)
			cmds := page.Update(tests.Key('P'))

			msgs := tests.ExecuteBatchCmd(cmds)
			assert.Len(t, msgs, 1)
			assert.IsType(t, kcadmin.ConnectorPauseCalledMsg{}, msgs[0])
			assert.Equal(t, "a-my-connector", msgs[0].(kcadmin.ConnectorPauseCalledMsg).Name)
		})

		t.Run("resume running connector", func(t *testing.T) {
			page.View(tests.Kontext, tests.Renderer)
			cmds := page.Update(tests.Key('R'))

			msgs := tests.ExecuteBatchCmd(cmds)
			assert.Len(t, msgs, 1)
			assert.IsType(t, kcadmin.ConnectorResumeCalledMsg{}, msgs[0])
			assert.Equal(t, "a-my-connector", msgs[0].(kcadmin.ConnectorResumeCalledMsg).Name)

			page.Update(kcadmin.ResumingStartedMsg{})

			render := ansi.Strip(page.View(tests.Kontext, tests.Renderer))
			assert.Contains(t, render, "RESUMING")

			page.Update(ConnectorStateChanged{
				Connectors: &kcadmin.Connectors{
					"z-my-connector": {
						Status: kcadmin.ConnectorStatus{
							Name: "z-my-connector",
							Connector: kcadmin.ConnectorState{
								State:    "RUNNING",
								WorkerID: "10.0.0.6:8083",
							},
							Tasks: nil,
							Type:  "sink",
						},
					},
					"b-my-connector": {
						Status: kcadmin.ConnectorStatus{
							Name: "b-my-connector",
							Connector: kcadmin.ConnectorState{
								State:    "RUNNING",
								WorkerID: "10.0.0.6:8083",
							},
							Tasks: nil,
							Type:  "sink",
						},
					},
					"a-my-connector": {
						Status: kcadmin.ConnectorStatus{
							Name: "a-my-connector",
							Connector: kcadmin.ConnectorState{
								State:    "RUNNING",
								WorkerID: "10.0.0.6:8083",
							},
							Tasks: nil,
							Type:  "sink",
						},
					},
				},
			})

			render = ansi.Strip(page.View(tests.Kontext, tests.Renderer))
			assert.NotContains(t, render, "RESUMING")
		})
	})
}

func TestTickMsgHandled(t *testing.T) {
	initialSpinner := spinner.New(spinner.WithSpinner(spinner.Dot))
	model, _ := New(
		tabs.NewMockKConTabNavigator(),
		kcadmin.NewMock(),
		"connector-name",
	)
	model.stsSpinner = &initialSpinner

	cmd := model.Update(spinner.TickMsg{
		ID:   initialSpinner.ID(),
		Time: time.Now(),
	})

	assert.NotNil(t, model.stsSpinner, "expected stsSpinner to still be set after update")
	assert.Equal(t, model.stsSpinner.ID(), initialSpinner.ID(),
		fmt.Sprintf("spinner ID should not change; got %d want %d", model.stsSpinner.ID(), initialSpinner.ID()))
	assert.NotNil(t, cmd, "expected a tea.Cmd to be returned after TickMsg")
	assert.IsType(t, spinner.TickMsg{}, cmd())
}

func TestTickMsgIgnored(t *testing.T) {
	initialSpinner := spinner.New(spinner.WithSpinner(spinner.Dot))
	model, _ := New(
		tabs.NewMockKConTabNavigator(),
		kcadmin.NewMock(),
		"connector-name",
	)
	model.stsSpinner = nil

	cmd := model.Update(spinner.TickMsg{
		ID:   initialSpinner.ID(),
		Time: time.Now(),
	})

	assert.Nil(t, model.stsSpinner, "expected stsSpinner to still be nil")
	assert.Nil(t, cmd, "expected no tea.Cmd to be returned after TickMsg")
}
