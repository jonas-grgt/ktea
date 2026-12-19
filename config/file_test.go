package config

import (
	"os"
	"path/filepath"
	"testing"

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
