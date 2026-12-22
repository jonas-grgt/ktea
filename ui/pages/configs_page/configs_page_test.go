package configs_page

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"github.com/stretchr/testify/assert"
	"strings"
	"testing"
)

type MockKAdmin struct {
	UpdateConfigFunc      func(t kadmin.TopicConfigToUpdate) tea.Msg
	TopicConfigListerFunc func(topic string) tea.Msg
}

func (m *MockKAdmin) UpdateConfig(t kadmin.TopicConfigToUpdate) tea.Msg {
	if m.UpdateConfigFunc != nil {
		return m.UpdateConfigFunc(t)
	}
	return nil
}

func (m *MockKAdmin) ListConfigs(topic string) tea.Msg {
	if m.TopicConfigListerFunc != nil {
		return m.TopicConfigListerFunc(topic)
	}
	return nil
}

func TestConfigsPage(t *testing.T) {
	t.Run("On Config Listing Started show loading message", func(t *testing.T) {
		// given
		section, _ := New(&MockKAdmin{}, &MockKAdmin{}, "topic1", tabs.NewMockTopicsTabNavigator())

		// when
		section.Update(kadmin.TopicConfigListingStartedMsg{})

		// then
		render := ansi.Strip(section.View(&kontext.ProgramKtx{
			WindowWidth:  100,
			WindowHeight: 100,
		}, tests.Renderer))
		assert.Contains(t, render, "Loading topic1 Topic Configs")
	})

	t.Run("Keep success message after update when refresh is triggered", func(t *testing.T) {
		// given
		section, _ := New(&MockKAdmin{}, &MockKAdmin{}, "topic1", tabs.NewMockTopicsTabNavigator())

		// when
		section.Update(kadmin.TopicConfigUpdatedMsg{})
		section.Update(kadmin.TopicConfigListingStartedMsg{})
		section.Update(kadmin.TopicConfigsListedMsg{
			Configs: map[string]string{"k": "v"},
		})

		// then
		render := ansi.Strip(section.View(&kontext.ProgramKtx{
			WindowWidth:  100,
			WindowHeight: 100,
		}, tests.Renderer))
		assert.Contains(t, render, "Update succeeded")
	})

	t.Run("When loading ignore going back (esc)", func(t *testing.T) {
		// given
		section, _ := New(&MockKAdmin{}, &MockKAdmin{}, "topic1", tabs.NewMockTopicsTabNavigator())
		section.Update(kadmin.TopicConfigListingStartedMsg{})

		// when
		msg := section.Update(tests.Key(tea.KeyEsc))

		// then
		assert.Nil(t, msg)
		render := ansi.Strip(section.View(&kontext.ProgramKtx{
			WindowWidth:  100,
			WindowHeight: 100,
		}, tests.Renderer))
		assert.Contains(t, render, "Loading topic1 Topic Configs")
	})

	// TODO wait until update is async
	//t.Run("When updating ignore going back (esc)", func(t *testing.T) {
	//	// given
	//	section, _ := New(&MockKAdmin{}, &MockKAdmin{}, "topic1")
	//	section.Update(kadmin.TopicConfigListingStartedMsg{})
	//
	//	// when
	//	msg := section.Update(keys.Key(tea.KeyEsc))
	//
	//	// then
	//	assert.Nil(t, msg)
	//	render := ansi.Strip(section.View(&pctx.ProgramContext{
	//		WindowWidth:  100,
	//		WindowHeight: 100,
	//	}))
	//	assert.Contains(t, render, "Loading topic1 Topic Configs")
	//})
}

func TestConfigsPage_Table(t *testing.T) {
	t.Run("Order properties by name desc", func(t *testing.T) {
		section, _ := New(&MockKAdmin{}, &MockKAdmin{}, "topic", tabs.NewMockTopicsTabNavigator())

		section.Update(kadmin.TopicConfigsListedMsg{
			Configs: map[string]string{
				"delete.retention.ms": "86400000",
				"cleanup.policy":      "delete",
				"max.message":         "1048588",
				"segment.index":       "10485760",
			},
		})

		render := ansi.Strip(section.View(&kontext.ProgramKtx{
			WindowHeight:    50,
			WindowWidth:     100,
			AvailableHeight: 100,
		}, tests.Renderer))

		cleanupIdx := strings.Index(render, "cleanup.policy")
		deleteRetIdx := strings.Index(render, "delete.retention.ms")
		maxMsgIdx := strings.Index(render, "max.message")
		sgmtIdx := strings.Index(render, " segment.index")
		assert.Less(t, cleanupIdx, deleteRetIdx)
		assert.Less(t, deleteRetIdx, maxMsgIdx)
		assert.Less(t, maxMsgIdx, sgmtIdx)
	})
}

func TestConfigsPage_Searching(t *testing.T) {

	ktx := &kontext.ProgramKtx{
		WindowHeight:    19,
		WindowWidth:     100,
		AvailableHeight: 100,
	}

	t.Run("/ triggers search", func(t *testing.T) {
		section := newSection()
		render := ansi.Strip(section.View(ktx, tests.Renderer))
		assert.NotContains(t, render, "┃ >\n")

		section.Update(tests.Key('/'))
		render = ansi.Strip(section.View(ktx, tests.Renderer))

		assert.Contains(t, render, "┃ >")
	})

	t.Run("esc cancels search", func(t *testing.T) {
		section := newSection()
		render := ansi.Strip(section.View(ktx, tests.Renderer))
		assert.NotContains(t, render, "┃ >")

		section.Update(tests.Key('/'))
		render = ansi.Strip(section.View(ktx, tests.Renderer))
		assert.Contains(t, render, "┃ > ")

		section.Update(tests.Key(tea.KeyEsc))
		render = ansi.Strip(section.View(ktx, tests.Renderer))
		assert.NotContains(t, render, "┃ > \n")
	})

	t.Run("esc resets form", func(t *testing.T) {
		section := newSection()

		section.Update(tests.Key('/'))
		render := ansi.Strip(section.View(ktx, tests.Renderer))
		section.Update(tests.Key('a'))
		render = ansi.Strip(section.View(ktx, tests.Renderer))
		assert.Contains(t, render, "┃ > a ")

		section.Update(tests.Key(tea.KeyEsc))
		render = ansi.Strip(section.View(ktx, tests.Renderer))
		assert.NotContains(t, render, "┃ > \n")

		section.Update(tests.Key('/'))
		render = ansi.Strip(section.View(ktx, tests.Renderer))
		assert.Contains(t, render, "┃ > ")

	})

	t.Run("enter empty form cancels search", func(t *testing.T) {
		section := newSection()

		section.Update(tests.Key('/'))

		section.Update(tests.Key(tea.KeyEnter))

		assert.False(t, section.cmdBar.IsFocused())
	})
}

func TestConfigsPage_Editing(t *testing.T) {
	ktx := &kontext.ProgramKtx{
		WindowHeight:    30,
		WindowWidth:     100,
		AvailableHeight: 30,
	}

	t.Run("e opens the edit popup for the selected config", func(t *testing.T) {
		section := newSection()
		section.View(ktx, tests.Renderer)

		section.Update(tests.Key('e'))

		render := ansi.Strip(section.View(ktx, tests.Renderer))
		assert.Contains(t, render, "Edit cleanup.policy")
		assert.Contains(t, render, "Current value delete")
		assert.Contains(t, render, "> delete")
		assert.Contains(t, section.Shortcuts(), statusbar.Shortcut{Name: "Update", Keybinding: "enter"})
	})

	t.Run("esc closes the popup without updating", func(t *testing.T) {
		updated := false
		section := newSectionWithUpdater(func(kadmin.TopicConfigToUpdate) tea.Msg {
			updated = true
			return nil
		})
		section.View(ktx, tests.Renderer)

		section.Update(tests.Key('e'))
		cmd := section.Update(tests.Key(tea.KeyEsc))
		section.Update(cmd())

		render := ansi.Strip(section.View(ktx, tests.Renderer))
		assert.NotContains(t, render, "Edit cleanup.policy")
		assert.False(t, updated)
	})

	t.Run("enter updates the config with the new value", func(t *testing.T) {
		var got kadmin.TopicConfigToUpdate
		section := newSectionWithUpdater(func(c kadmin.TopicConfigToUpdate) tea.Msg {
			got = c
			return kadmin.TopicConfigUpdatedMsg{}
		})
		section.View(ktx, tests.Renderer)

		section.Update(tests.Key('e'))
		section.Update(tests.Ctrl('u'))
		tests.UpdateKeys(section, "compact")
		cmd := section.Update(tests.Key(tea.KeyEnter))

		render := ansi.Strip(section.View(ktx, tests.Renderer))
		assert.Contains(t, render, "updating…")

		section.Update(cmd())

		assert.Equal(t, kadmin.TopicConfigToUpdate{Topic: "topic", Key: "cleanup.policy", Value: "compact"}, got)
		render = ansi.Strip(section.View(ktx, tests.Renderer))
		assert.NotContains(t, render, "Edit cleanup.policy")
		assert.Contains(t, render, "Update succeeded")
	})

	t.Run("a rejected value keeps the popup open to correct it", func(t *testing.T) {
		reason := "value -1 for configuration cleanup.policy: String must be one of: compact, delete"
		section := newSectionWithUpdater(func(c kadmin.TopicConfigToUpdate) tea.Msg {
			return kadmin.UpdateTopicConfigErrorMsg{Reason: reason}
		})
		section.View(ktx, tests.Renderer)

		section.Update(tests.Key('e'))
		section.Update(tests.Ctrl('u'))
		tests.UpdateKeys(section, "-1")
		cmd := section.Update(tests.Key(tea.KeyEnter))
		section.Update(cmd())

		render := ansi.Strip(section.View(ktx, tests.Renderer))
		assert.Contains(t, render, "Edit cleanup.policy")
		assert.Contains(t, render, "> -1")
		assert.Contains(t, render, "String must be one of:")

		t.Run("and to retry", func(t *testing.T) {
			section.Update(tests.Key(tea.KeyBackspace))
			section.Update(tests.Key(tea.KeyBackspace))
			tests.UpdateKeys(section, "compact")

			cmd := section.Update(tests.Key(tea.KeyEnter))

			assert.NotNil(t, cmd)
		})
	})

	t.Run("keys are ignored while updating", func(t *testing.T) {
		section := newSection()
		section.View(ktx, tests.Renderer)

		section.Update(tests.Key('e'))
		section.Update(tests.Key(tea.KeyEnter))

		assert.Nil(t, section.Update(tests.Key(tea.KeyEsc)))
		assert.Nil(t, section.Update(tests.Key(tea.KeyEnter)))
		render := ansi.Strip(section.View(ktx, tests.Renderer))
		assert.Contains(t, render, "updating…")
	})
}

func newSection() *Model {
	return newSectionWithUpdater(nil)
}

func newSectionWithUpdater(update func(kadmin.TopicConfigToUpdate) tea.Msg) *Model {
	section, _ := New(&MockKAdmin{UpdateConfigFunc: update}, &MockKAdmin{}, "topic", tabs.NewMockTopicsTabNavigator())

	section.Update(kadmin.TopicConfigsListedMsg{
		Configs: map[string]string{
			"delete.retention.ms": "86400000",
			"cleanup.policy":      "delete",
			"max.message":         "1048588",
			"segment.index":       "10485760",
		},
	})
	return section
}

func TestConfigsPageShowsListingError(t *testing.T) {
	page, _ := New(&MockKAdmin{}, &MockKAdmin{}, "topic1", tabs.NewMockTopicsTabNavigator())
	page.Update(kadmin.TopicConfigListingStartedMsg{})

	page.Update(kadmin.TopicConfigListingErrorMsg{Err: fmt.Errorf("topic authorization failed")})

	render := ansi.Strip(page.View(&kontext.ProgramKtx{WindowWidth: 100, WindowHeight: 100}, tests.Renderer))
	assert.Contains(t, render, "topic authorization failed")
	assert.NotContains(t, render, "Loading topic1 Topic Configs")
	assert.False(t, page.cmdBar.IsLoading(), "keys are ignored while loading")
}
