package settings_page

import (
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	lg "charm.land/lipgloss/v2"
)

const maxKeyEditWidth = 60

// keyEdit changes the keys of one action. New keys are recorded by pressing them, so their names
// need not be known and every key can be bound, esc and enter included. Its own keys are fixed.
type keyEdit struct {
	binding keymap.Binding
	path    string
	keys    []string
	cursor  int
	// recording is true while the next key press is added to the keys
	recording bool
	err       string
}

func newKeyEdit(binding keymap.Binding, path string) *keyEdit {
	return &keyEdit{binding: binding, path: path, keys: slices.Clone(binding.Keys)}
}

// Update handles a key press, it reports whether the popup is done, saved or cancelled.
func (m *keyEdit) Update(msg tea.KeyPressMsg) (done bool) {
	if m.recording {
		m.recording = false
		key := msg.String()
		if i := slices.Index(m.keys, key); i >= 0 {
			m.cursor = i
			return false
		}
		m.keys = append(m.keys, key)
		m.cursor = len(m.keys) - 1
		return false
	}

	m.err = ""
	switch msg.String() {
	case "esc":
		return true
	case "enter":
		if err := keymap.Change(m.path, m.binding.Action, m.keys); err != nil {
			m.err = strings.TrimPrefix(err.Error(), "keymap: ")
			return false
		}
		return true
	case "a":
		m.recording = true
	case "x", "delete", "backspace":
		if len(m.keys) > 0 {
			m.keys = slices.Delete(m.keys, m.cursor, m.cursor+1)
			m.cursor = min(m.cursor, max(len(m.keys)-1, 0))
		}
	case "r":
		m.keys = slices.Clone(m.binding.Defaults)
		m.cursor = 0
	case "up", "k":
		m.cursor = max(m.cursor-1, 0)
	case "down", "j":
		m.cursor = min(m.cursor+1, max(len(m.keys)-1, 0))
	}
	return false
}

// View renders the popup sized to fit within the given window width.
func (m *keyEdit) View(windowWidth int) string {
	width := min(maxKeyEditWidth, max(20, windowWidth-8))
	label := styles.Help.Footer.Render
	value := styles.Help.Desc.Render

	var keys []string
	for i, k := range m.keys {
		name, style, prefix := keymap.Display(k), lg.NewStyle(), "  "
		if i == m.cursor && !m.recording {
			style, prefix = styles.FG(styles.Current.Primary), "▸ "
		}
		line := style.Render(prefix + name)
		// the name in key-map.yaml, when it is shown differently, e.g. ctrl+s for C-s
		if k != name {
			line += label("  " + k)
		}
		keys = append(keys, line)
	}
	if len(keys) == 0 {
		keys = append(keys, label("  unbound, the action has no key"))
	}
	if m.recording {
		keys = append(keys, styles.FG(styles.Current.Accent).Render("  press the key to add…"))
	}

	footer := "a add · x remove · r defaults · enter save · esc cancel"
	if m.recording {
		footer = "the next key press is added, whatever key it is"
	}

	parts := []string{
		styles.Help.Title.Render(sectionName(m.binding.Scope) + " › " + actionName(m.binding.Action)),
		lg.NewStyle().Width(width).Render(label(string(m.binding.Action))),
		"",
		label("Keys"),
	}
	parts = append(parts, keys...)
	parts = append(parts, "", lg.NewStyle().Width(width).Render(label("Default ")+value(keysText(m.binding.Defaults))))
	if m.err != "" {
		parts = append(parts, "", styles.Notifier.Error.UnsetMarginLeft().Width(width).Render(m.err))
	}
	parts = append(parts, "", styles.Help.Footer.Width(width).Render(footer))
	return styles.Help.Modal.Render(lg.JoinVertical(lg.Left, parts...))
}

func (m *keyEdit) Shortcuts() []statusbar.Shortcut {
	if m.recording {
		return []statusbar.Shortcut{{Name: "Add Key", Keybinding: "any key"}}
	}
	return []statusbar.Shortcut{
		{Name: "Add Key", Keybinding: "a"},
		{Name: "Remove Key", Keybinding: "x"},
		{Name: "Defaults", Keybinding: "r"},
		{Name: "Save", Keybinding: "enter"},
		{Name: "Cancel", Keybinding: "esc"},
	}
}
