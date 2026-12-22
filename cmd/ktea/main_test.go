package main

import (
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMain keeps the tests away from the key bindings and themes of the user.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ktea-config-")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func TestKtea(t *testing.T) {

	disableNerdFonts := true

	t.Run("No clusters configured", func(t *testing.T) {
		t.Run("Shows create cluster page", func(t *testing.T) {
			// without the Confluent CLI, otherwise it asks how to add the cluster
			t.Setenv("PATH", t.TempDir())
			model := NewModel(&disableNerdFonts, kadmin.NewMockKadminInstantiator(), config.NewInMemoryConfigIO(&config.Config{}))
			model.ktx = &kontext.ProgramKtx{
				WindowWidth:     200,
				WindowHeight:    200,
				AvailableHeight: 200,
			}
			model.Update(config.LoadedMsg{
				Config: &config.Config{},
			})
			view := ansi.Strip(model.View().Content)

			assert.Contains(t, view, "┃ Name")
			// do not show cluster upsert tabs
			assert.NotContains(t, view, "f1")
			assert.NotContains(t, view, "f2")
			assert.NotContains(t, view, "f3")
		})

		t.Run("Asks how to add the cluster with the Confluent CLI", func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "confluent"), []byte("#!/bin/sh\n"), 0o755))
			t.Setenv("PATH", dir)
			model := NewModel(&disableNerdFonts, kadmin.NewMockKadminInstantiator(), config.NewInMemoryConfigIO(&config.Config{}))
			model.ktx = &kontext.ProgramKtx{
				WindowWidth:     200,
				WindowHeight:    200,
				AvailableHeight: 200,
			}
			model.Update(config.LoadedMsg{
				Config: &config.Config{},
			})
			view := ansi.Strip(model.View().Content)

			assert.Contains(t, view, "How do you want to add the cluster?")
		})
	})

	t.Run("Help modal", func(t *testing.T) {
		model := NewModel(&disableNerdFonts, kadmin.NewMockKadminInstantiator(), config.NewInMemoryConfigIO(&config.Config{}))
		model.Update(config.LoadedMsg{Config: &config.Config{}})
		model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

		assert.NotContains(t, ansi.Strip(model.View().Content), "Keybindings")

		model.Update(tea.KeyPressMsg{Code: tea.KeyF1})
		view := ansi.Strip(model.View().Content)
		assert.Contains(t, view, "Keybindings")
		assert.Contains(t, view, "Switch Tabs")

		t.Run("captures keys while open", func(t *testing.T) {
			model.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
			assert.NotContains(t, ansi.Strip(model.View().Content), "> x")
		})

		t.Run("esc closes", func(t *testing.T) {
			model.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
			assert.NotContains(t, ansi.Strip(model.View().Content), "Keybindings")
		})

		t.Run("F1 toggles", func(t *testing.T) {
			model.Update(tea.KeyPressMsg{Code: tea.KeyF1})
			model.Update(tea.KeyPressMsg{Code: tea.KeyF1})
			assert.NotContains(t, ansi.Strip(model.View().Content), "Keybindings")
		})
	})

	t.Run("Tabs", func(t *testing.T) {
		t.Run("Cycle through tabs", func(t *testing.T) {
			io := config.NewInMemoryConfigIO(
				&config.Config{
					Clusters: []config.Cluster{
						{
							Name:             "prd",
							Color:            "#808080",
							Active:           true,
							BootstrapServers: []string{":19092"},
							SchemaRegistry: &config.SchemaRegistryConfig{
								Url:      "",
								Username: "",
								Password: "",
							},
							SASLConfig: config.SASLConfig{
								AuthMethod: config.AuthMethodNone,
							},
						},
						{
							Name:             "tst",
							Color:            "#808080",
							Active:           true,
							BootstrapServers: []string{":19092"},
							SchemaRegistry:   nil,
							SASLConfig: config.SASLConfig{
								AuthMethod: config.AuthMethodNone,
							},
						},
					},
				},
			)
			model := NewModel(&disableNerdFonts, kadmin.NewMockKadminInstantiator(), io)
			model.Update(config.LoadedMsg{Config: config.New(io)})

			model.Update(tea.WindowSizeMsg{
				Width:  100,
				Height: 100,
			})

			model.Update(tea.KeyPressMsg{Code: '2', Mod: tea.ModAlt})

			view := ansi.Strip(model.View().Content)

			var expectedLayout = "" +
				"╭────────╮╭─────────────────╮╭─────────────────╮╭──────────╮╭──────────╮                            \n" +
				"│ Topics ││ Consumer Groups ││ Schema Registry ││ Clusters ││ Settings │  ≪ F1 » help               \n" +
				"┘        └┴─────────────────┴┴─────────────────┴┴──────────┴┴──────────┴────────────────────────────"
			assert.Contains(t, view, expectedLayout)

			model.Update(tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModCtrl})

			model.Update(tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl})

			view = ansi.Strip(model.View().Content)

			expectedLayout = "" +
				"╭────────╮╭─────────────────╮╭─────────────────╮╭──────────╮╭──────────╮                            \n" +
				"│ Topics ││ Consumer Groups ││ Schema Registry ││ Clusters ││ Settings │  ≪ F1 » help               \n" +
				"┴────────┴┴─────────────────┴┘                 └┴──────────┴┴──────────┴────────────────────────────\n"
			assert.Contains(t, view, expectedLayout)

			model.Update(tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl})

			view = ansi.Strip(model.View().Content)

			expectedLayout = "" +
				"╭────────╮╭─────────────────╮╭─────────────────╮╭──────────╮╭──────────╮                            \n" +
				"│ Topics ││ Consumer Groups ││ Schema Registry ││ Clusters ││ Settings │  ≪ F1 » help               \n" +
				"┴────────┴┴─────────────────┴┴─────────────────┴┘          └┴──────────┴────────────────────────────\n"
			assert.Contains(t, view, expectedLayout)

			model.Update(tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModCtrl})

			model.Update(tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModCtrl})

			model.Update(tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl})

			view = ansi.Strip(model.View().Content)

			expectedLayout = "" +
				"╭────────╮╭─────────────────╮╭─────────────────╮╭──────────╮╭──────────╮                            \n" +
				"│ Topics ││ Consumer Groups ││ Schema Registry ││ Clusters ││ Settings │  ≪ F1 » help               \n" +
				"┘        └┴─────────────────┴┴─────────────────┴┴──────────┴┴──────────┴────────────────────────────\n"

			assert.Contains(t, view, expectedLayout)
		})
	})
}

func TestInvalidKeyMapStartsWithTheDefaults(t *testing.T) {
	t.Cleanup(keymap.Reset)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	require.NoError(t, os.MkdirAll(filepath.Dir(config.KeymapPath()), 0o755))
	require.NoError(t, os.WriteFile(config.KeymapPath(), []byte("records.nope: [x]\n"), 0o600))
	disableNerdFonts := true
	model := NewModel(&disableNerdFonts, kadmin.NewMockKadminInstantiator(), config.NewInMemoryConfigIO(&config.Config{}))

	model.Update(config.LoadedMsg{Config: config.New(config.NewInMemoryConfigIO(&config.Config{}))})

	assert.NoError(t, model.startErr, "ktea starts")
	assert.False(t, model.quitting)
	assert.ErrorContains(t, keymap.FileError(), `unknown action "records.nope"`)
}

func TestLogoless(t *testing.T) {
	disableNerdFonts := true
	newTestModel := func(logoless bool, cfg *config.Config) *Model {
		t.Setenv("PATH", t.TempDir())
		model := NewModel(&disableNerdFonts, kadmin.NewMockKadminInstantiator(), config.NewInMemoryConfigIO(cfg))
		model.logoless = logoless
		model.ktx = &kontext.ProgramKtx{
			WindowWidth:     200,
			WindowHeight:    50,
			AvailableHeight: 50,
		}
		model.Update(config.LoadedMsg{Config: cfg})
		return model
	}

	withLogo := newTestModel(false, &config.Config{})
	withLogoView := ansi.Strip(withLogo.View().Content)
	assert.Contains(t, withLogoView, "|/ |  _   _.")

	withFlag := newTestModel(true, &config.Config{})
	withFlagView := ansi.Strip(withFlag.View().Content)
	assert.NotContains(t, withFlagView, "|/ |  _   _.")
	assert.Equal(t, withLogo.ktx.AvailableHeight+3, withFlag.ktx.AvailableHeight)

	withConfig := newTestModel(false, &config.Config{HideLogo: true})
	withConfigView := ansi.Strip(withConfig.View().Content)
	assert.NotContains(t, withConfigView, "|/ |  _   _.")
	assert.Equal(t, withLogo.ktx.AvailableHeight+3, withConfig.ktx.AvailableHeight)
}
