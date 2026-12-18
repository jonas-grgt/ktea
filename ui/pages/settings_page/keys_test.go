package settings_page

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ktea/keymap"
	"ktea/tests"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newKeysPage(t *testing.T) (*Keys, func() string) {
	t.Helper()
	t.Cleanup(keymap.Reset)
	page := NewKeys(filepath.Join(t.TempDir(), "key-map.yaml"))
	ktx := tests.NewKontext(tests.WithWindowWidth(160))
	render := func() string { return ansi.Strip(page.View(ktx, tests.Renderer)) }
	render() // lays out the table
	return page, render
}

func typeText(page *Keys, text string) {
	for _, r := range text {
		page.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func TestKeysPage(t *testing.T) {
	t.Run("lists the actions grouped by section with their keys and defaults", func(t *testing.T) {
		_, render := newKeysPage(t)

		r := render()

		assert.Regexp(t, `Everywhere\s+Next\s+C-→, C-l\s+C-→, C-l`, r)
		assert.Regexp(t, `Tables\s+Bottom\s+end, G\s+end, G`, r)
		assert.Regexp(t, `│\s+Up\s+↑, k\s+↑, k`, r, "the section is shown once per group")
		assert.Regexp(t, `Records\s+Copy\s+c\s+c`, r)
		assert.Less(t, strings.Index(r, "Everywhere"), strings.Index(r, "Tables"), "sections in a fixed order")
		assert.Less(t, strings.Index(r, "Tables"), strings.Index(r, "Records"))
		assert.Contains(t, r, "Key Bindings (")
	})

	t.Run("marks changed and unbound actions", func(t *testing.T) {
		require.NoError(t, keymap.Apply(map[string][]string{"records.copy": {"ctrl+s"}, "records.search": {}}))
		_, render := newKeysPage(t)

		r := render()

		assert.Regexp(t, `●\s+Records\s+Copy\s+C-s\s+c`, r)
		assert.Regexp(t, `●\s+Search\s+unbound\s+/`, r)
	})

	t.Run("filters by section, action or key", func(t *testing.T) {
		page, render := newKeysPage(t)

		page.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
		typeText(page, "preview")
		r := render()

		assert.Contains(t, r, "Toggle preview")
		assert.Contains(t, r, "Move preview")
		assert.NotContains(t, r, "Tables")
		assert.True(t, page.CapturesEsc(), "esc clears the filter")

		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		assert.False(t, page.CapturesEsc(), "enter keeps the filter")
		assert.Contains(t, render(), "Toggle preview")
		assert.NotContains(t, render(), "Tables")

		page.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
		page.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
		assert.Contains(t, render(), "Tables", "esc clears the filter")
	})

	t.Run("navigates with the default table keys whatever the table keys are", func(t *testing.T) {
		require.NoError(t, keymap.Apply(map[string][]string{"table.down": {}, "table.up": {}}))
		page, render := newKeysPage(t)

		page.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		render()

		assert.Equal(t, 1, page.table.Cursor())
	})

	t.Run("shows why the key bindings file was not applied", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "key-map.yaml")
		require.NoError(t, os.WriteFile(path, []byte("records.nope: [x]\n"), 0o600))
		require.Error(t, keymap.LoadFile(path))
		_, render := newKeysPage(t)

		assert.Contains(t, render(), "key-map.yaml not applied, the default keys are used")
	})
}
