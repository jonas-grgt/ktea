package main

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
)

func newSizedModel(w, h int) *Model {
	disableNerdFonts := true
	io := config.NewInMemoryConfigIO(&config.Config{Clusters: []config.Cluster{{Name: "prd", Color: "#808080", Active: true, BootstrapServers: []string{":19092"}}}})
	model := NewModel(&disableNerdFonts, kadmin.NewMockKadminInstantiator(), io)
	model.Update(config.LoadedMsg{Config: config.New(io)})
	model.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return model
}

func viewOf(m *Model) string {
	return ansi.Strip(m.View().Content)
}

func TestTooSmallWindow(t *testing.T) {
	t.Run("width too small", func(t *testing.T) {
		view := viewOf(newSizedModel(minWindowWidth-1, 40))
		assert.Contains(t, view, "Terminal too small")
		assert.Contains(t, view, "Current:  89x40")
		assert.Contains(t, view, "Required: 90x24")
		assert.NotContains(t, view, "Topics")
	})

	t.Run("height too small", func(t *testing.T) {
		view := viewOf(newSizedModel(120, minWindowHeight-1))
		assert.Contains(t, view, "Terminal too small")
		assert.Contains(t, view, "Current:  120x23")
		assert.NotContains(t, view, "Topics")
	})

	t.Run("both too small", func(t *testing.T) {
		view := viewOf(newSizedModel(50, 10))
		assert.Contains(t, view, "Current:  50x10")
	})

	t.Run("exactly the minimum shows the UI", func(t *testing.T) {
		view := viewOf(newSizedModel(minWindowWidth, minWindowHeight))
		assert.NotContains(t, view, "Terminal too small")
		assert.Contains(t, view, "Topics")
	})

	t.Run("no size yet is not too small", func(t *testing.T) {
		disableNerdFonts := true
		model := NewModel(&disableNerdFonts, kadmin.NewMockKadminInstantiator(), config.NewInMemoryConfigIO(&config.Config{}))
		assert.False(t, model.windowTooSmall())
	})

	t.Run("recovers after a resize with its state intact", func(t *testing.T) {
		model := newSizedModel(120, 40)
		model.Update(tea.KeyPressMsg{Code: '2', Mod: tea.ModAlt})
		before := model.tabs.ActiveTab()

		model.Update(tea.WindowSizeMsg{Width: 60, Height: 15})
		assert.Contains(t, viewOf(model), "Terminal too small")

		model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		assert.NotContains(t, viewOf(model), "Terminal too small")
		assert.Equal(t, before, model.tabs.ActiveTab())
	})

	t.Run("tiny windows do not panic and stay inside the window", func(t *testing.T) {
		for _, size := range [][2]int{{1, 1}, {1, 10}, {10, 1}, {5, 3}, {33, 2}} {
			lines := strings.Split(viewOf(newSizedModel(size[0], size[1])), "\n")
			assert.LessOrEqual(t, len(lines), size[1], "%v", size)
			for _, l := range lines {
				assert.LessOrEqual(t, ansi.StringWidth(l), size[0], "%v", size)
			}
		}
	})

	t.Run("keys do not reach the hidden UI", func(t *testing.T) {
		model := newSizedModel(120, 40)
		model.Update(tea.WindowSizeMsg{Width: 60, Height: 15})
		before := model.tabs.ActiveTab()

		model.Update(tea.KeyPressMsg{Code: '3', Mod: tea.ModAlt})
		model.Update(tea.KeyPressMsg{Code: tea.KeyF1})

		assert.Equal(t, before, model.tabs.ActiveTab())
		assert.False(t, model.showHelp)
	})

	t.Run("ctrl+c still quits", func(t *testing.T) {
		model := newSizedModel(60, 15)
		_, cmd := model.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
		assert.NotNil(t, cmd)
		assert.IsType(t, tea.QuitMsg{}, cmd())
	})
}
