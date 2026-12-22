package settings_page

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/tests"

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
		assert.Regexp(t, `Records\s+Back\s+esc\s+esc`, r)
		assert.Regexp(t, `│\s+Copy\s+c\s+c`, r)
		assert.Less(t, strings.Index(r, "Everywhere"), strings.Index(r, "Tables"), "sections in a fixed order")
		assert.Less(t, strings.Index(r, "Tables"), strings.Index(r, "Records"))
		assert.Contains(t, r, "Key Bindings (")
	})

	t.Run("marks changed and unbound actions", func(t *testing.T) {
		require.NoError(t, keymap.Apply(map[string][]string{"records.copy": {"ctrl+s"}, "records.search": {}}))
		_, render := newKeysPage(t)

		r := render()

		assert.Regexp(t, `●\s+Copy\s+C-s\s+c`, r)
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

// selectAction filters the page down to the action and moves the cursor onto it.
func selectAction(t *testing.T, page *Keys, render func() string, filter string) {
	t.Helper()
	page.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	typeText(page, filter)
	page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	render()
}

func TestKeyEdit(t *testing.T) {
	t.Run("records a pressed key, saves it and applies it right away", func(t *testing.T) {
		page, render := newKeysPage(t)
		selectAction(t, page, render, "records.copy")

		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		assert.Contains(t, render(), "Records › Copy")
		assert.True(t, page.CapturesEsc(), "esc cancels the popup")

		page.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
		assert.Contains(t, render(), "press the key to add")
		page.Update(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
		assert.Contains(t, render(), "C-s  ctrl+s")
		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.Nil(t, page.edit, "saved and closed")
		assert.Equal(t, []string{"c", "ctrl+s"}, keymap.Keys(keymap.RecordsCopy))
		content, err := os.ReadFile(page.path)
		require.NoError(t, err)
		assert.Contains(t, string(content), "records.copy: [c, ctrl+s]")
		assert.Regexp(t, `●\s+Records\s+Copy\s+c, C-s\s+c`, render())
	})

	t.Run("records esc and enter as keys", func(t *testing.T) {
		page, render := newKeysPage(t)
		selectAction(t, page, render, "records.copy")
		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		page.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		page.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
		page.Update(tea.KeyPressMsg{Code: tea.KeyEsc})

		assert.NotNil(t, page.edit, "esc was recorded, not cancelling")
		assert.Equal(t, []string{"esc"}, page.edit.keys)
	})

	t.Run("removes keys and resets to the defaults", func(t *testing.T) {
		page, render := newKeysPage(t)
		selectAction(t, page, render, "table.up")
		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		page.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		page.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		assert.Contains(t, render(), "unbound, the action has no key")

		page.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
		assert.Equal(t, []string{"up", "k"}, page.edit.keys)
	})

	t.Run("shows a clash and stays open to correct it", func(t *testing.T) {
		page, render := newKeysPage(t)
		selectAction(t, page, render, "records.copy")
		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		page.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
		page.Update(tea.KeyPressMsg{Code: tea.KeyUp})
		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.NotNil(t, page.edit)
		assert.Contains(t, render(), `key "up" is bound to both records.copy and table.up`)
		assert.Equal(t, []string{"c"}, keymap.Keys(keymap.RecordsCopy), "nothing changed")

		page.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		assert.Nil(t, page.edit, "saved once the clash is removed")
	})

	t.Run("esc cancels without saving", func(t *testing.T) {
		page, render := newKeysPage(t)
		selectAction(t, page, render, "records.copy")
		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		page.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		page.Update(tea.KeyPressMsg{Code: tea.KeyEsc})

		assert.Nil(t, page.edit)
		assert.Equal(t, []string{"c"}, keymap.Keys(keymap.RecordsCopy))
		assert.NoFileExists(t, page.path)
	})

	t.Run("refuses to save while the file was not applied", func(t *testing.T) {
		page, render := newKeysPage(t)
		require.NoError(t, os.WriteFile(page.path, []byte("records.nope: [x]\n"), 0o600))
		require.Error(t, keymap.LoadFile(page.path))
		selectAction(t, page, render, "records.copy")
		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		page.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.Contains(t, render(), "fix key-map.yaml first")
		content, _ := os.ReadFile(page.path)
		assert.Equal(t, "records.nope: [x]\n", string(content))
	})
}
