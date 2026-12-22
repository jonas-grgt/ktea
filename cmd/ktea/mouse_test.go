package main

import (
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
)

func newMouseModel(t *testing.T, cfg config.Config) *Model {
	t.Helper()
	disableNerdFonts := true
	cfg.Clusters = []config.Cluster{{Name: "prd", Color: "#808080", Active: true, BootstrapServers: []string{":19092"}}}
	io := config.NewInMemoryConfigIO(&cfg)
	model := NewModel(&disableNerdFonts, kadmin.NewMockKadminInstantiator(), io)
	model.Update(config.LoadedMsg{Config: config.New(io)})
	model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return model
}

// clickOn clicks text on the screen. The positions of the screen are recorded in the background,
// so it clicks until done reports the click was handled.
func clickOn(t *testing.T, model *Model, text string, done func() bool) {
	t.Helper()
	require.Eventually(t, func() bool {
		lines := strings.Split(ansi.Strip(model.View().Content), "\n")
		for y, l := range lines {
			if x := strings.Index(l, text); x >= 0 {
				model.Update(tea.MouseClickMsg{X: ansi.StringWidth(l[:x]), Y: y, Button: tea.MouseLeft})
				return done()
			}
		}
		return false
	}, time.Second, 5*time.Millisecond)
}

func TestMouse(t *testing.T) {
	t.Run("is used by default", func(t *testing.T) {
		model := newMouseModel(t, config.Config{})

		assert.Equal(t, tea.MouseModeCellMotion, model.View().MouseMode)
	})

	t.Run("is left to the terminal when disabled", func(t *testing.T) {
		model := newMouseModel(t, config.Config{DisableMouse: true})

		assert.Equal(t, tea.MouseModeNone, model.View().MouseMode)
	})

	t.Run("marks of clickable parts are not drawn", func(t *testing.T) {
		model := newMouseModel(t, config.Config{})

		assert.NotRegexp(t, regexp.MustCompile(`\x1b\[\d+z`), model.View().Content)
	})

	t.Run("click on a tab switches to it", func(t *testing.T) {
		model := newMouseModel(t, config.Config{})

		clickOn(t, model, "Consumer Groups", func() bool { return model.tabs.ActiveTab().Label == cgroupsTabLbl })

		assert.Equal(t, model.cgroupsTabCtrl, model.tabCtrl)
	})

	t.Run("click on the help tab opens the help, a next click closes it", func(t *testing.T) {
		model := newMouseModel(t, config.Config{})

		clickOn(t, model, "help", func() bool { return model.showHelp })
		assert.Contains(t, ansi.Strip(model.View().Content), "Keybindings")

		model.Update(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})
		assert.False(t, model.showHelp)
	})
}
