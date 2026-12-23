package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveConfigDir(t *testing.T) {
	home := func() (string, error) { return filepath.FromSlash("/home/user"), nil }

	tests := []struct {
		name          string
		xdgConfigHome string
		expected      string
	}{
		{"uses XDG_CONFIG_HOME", "/xdg/config", "/xdg/config/ktea"},
		{"defaults to ~/.config", "", "/home/user/.config/ktea"},
		{"ignores relative XDG_CONFIG_HOME", "relative/config", "/home/user/.config/ktea"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, filepath.FromSlash(tt.expected), resolveConfigDir(filepath.FromSlash(tt.xdgConfigHome), home))
		})
	}
}

func TestRecordsPreviewIsSaved(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	t.Run("defaults to showing it on the right", func(t *testing.T) {
		cfg := New(NewDefaultIO())

		assert.False(t, cfg.RecordsPreview.Hidden)
		assert.False(t, cfg.RecordsPreview.AtBottom())
	})

	t.Run("is read back", func(t *testing.T) {
		New(NewDefaultIO()).SetRecordsPreview(RecordsPreview{Hidden: true, Position: PreviewBottom})

		cfg := New(NewDefaultIO())

		assert.Equal(t, RecordsPreview{Hidden: true, Position: PreviewBottom}, cfg.RecordsPreview)
	})
}

func TestHideShortcutsIsSaved(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	t.Run("defaults to showing the shortcuts", func(t *testing.T) {
		assert.False(t, New(NewDefaultIO()).HideShortcuts)
	})

	t.Run("is read back", func(t *testing.T) {
		New(NewDefaultIO()).SetHideShortcuts(true)

		assert.True(t, New(NewDefaultIO()).HideShortcuts)
		content, err := os.ReadFile(configPath())
		require.NoError(t, err)
		assert.Contains(t, string(content), "hideShortcuts: true")
	})
}

func TestDisableMouseIsSaved(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	t.Run("defaults to using the mouse", func(t *testing.T) {
		assert.False(t, New(NewDefaultIO()).DisableMouse)
	})

	t.Run("is read back", func(t *testing.T) {
		New(NewDefaultIO()).SetDisableMouse(true)

		assert.True(t, New(NewDefaultIO()).DisableMouse)
		content, err := os.ReadFile(configPath())
		require.NoError(t, err)
		assert.Contains(t, string(content), "disableMouse: true")
	})
}

func TestHideLogoIsSaved(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	t.Run("defaults to showing the logo", func(t *testing.T) {
		assert.False(t, New(NewDefaultIO()).HideLogo)
	})

	t.Run("is read back", func(t *testing.T) {
		New(NewDefaultIO()).SetHideLogo(true)

		assert.True(t, New(NewDefaultIO()).HideLogo)
		content, err := os.ReadFile(configPath())
		require.NoError(t, err)
		assert.Contains(t, string(content), "hideLogo: true")
	})
}

func TestConfigDirHonorsXDGConfigHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	assert.Equal(t, filepath.Join(dir, "ktea", "config.yaml"), configPath())
	assert.Equal(t, filepath.Join(dir, "ktea", "themes"), ThemesDir())
}

func TestLagMonitorIsSaved(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	t.Run("is left out of the file by default", func(t *testing.T) {
		New(NewDefaultIO()).SetHideLogo(false)

		content, err := os.ReadFile(configPath())
		require.NoError(t, err)
		assert.NotContains(t, string(content), "lagMonitor")
	})

	t.Run("is read back", func(t *testing.T) {
		require.NoError(t, os.WriteFile(configPath(), []byte("lagMonitor:\n  interval: 10s\n  maxPoints: 360\n"), 0o600))

		cfg := New(NewDefaultIO())
		assert.Equal(t, LagMonitor{Interval: 10 * time.Second, MaxPoints: 360}, cfg.LagMonitor)

		cfg.SetHideLogo(true)
		content, err := os.ReadFile(configPath())
		require.NoError(t, err)
		assert.Contains(t, string(content), "lagMonitor:\n    interval: 10s\n    maxPoints: 360\n")
		assert.Equal(t, cfg.LagMonitor, New(NewDefaultIO()).LagMonitor)
	})
}

func TestLagMonitorDefaultsAndLimits(t *testing.T) {
	tests := []struct {
		name     string
		given    LagMonitor
		interval time.Duration
		points   int
	}{
		{"unset takes the defaults", LagMonitor{}, 5 * time.Second, 720},
		{"negative takes the defaults", LagMonitor{Interval: -time.Second, MaxPoints: -1}, 5 * time.Second, 720},
		{"kept within limits", LagMonitor{Interval: 30 * time.Second, MaxPoints: 100}, 30 * time.Second, 100},
		{"below the minimum", LagMonitor{Interval: 10 * time.Millisecond, MaxPoints: 1}, time.Second, 2},
		{"above the maximum", LagMonitor{MaxPoints: 1_000_000}, 5 * time.Second, 100_000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.interval, tt.given.PollInterval())
			assert.Equal(t, tt.points, tt.given.Points())
		})
	}
}
