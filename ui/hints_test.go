package ui_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// literalHints are the status bar hints that may name a key as text instead of asking the key map,
// by file. These keys can't be changed: the settings page keeps its own keys so it can always be
// used to repair the key bindings, huh forms, the text input and the confirm popup handle theirs.
var literalHints = map[string][]string{
	"settings_page/":         {},
	"create_topic_page.go":   {"enter", "tab", "s-tab"},
	"upsert_cluster_page.go": {"enter", "tab", "s-tab"},
	"create_schema_page.go":  {"enter", "tab", "s-tab"},
	"clusters_tab.go":        {"enter", "tab", "s-tab"},
	"publish_page.go":        {"enter"},
	"search_cmdbar.go":       {"C-u"},
	"confirm.go":             {},
	// the topics and the confirmation of an offset reset are huh fields with their own keys
	"cgroups_reset_page.go": {"space", "←/→"},
	"edit_modal.go":         {},
	// the protobuf decoder dialog is a huh form with a folder browser
	"proto_decoder_modal.go": {"enter", "esc", "C-s", "→/enter", "←"},
	// the confluent cloud page asks with a huh form
	"ccloud_cluster_page.go": {"enter"},
}

// TestShortcutsAskTheKeyMap fails when a status bar hint names a key that the user can rebind, so
// the hint would no longer match the key bindings.
func TestShortcutsAskTheKeyMap(t *testing.T) {
	found := map[string][]string{}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, key := range literalKeybindings(file) {
			if !allowed(path, key) {
				found[path] = append(found[path], key)
			}
		}
		return nil
	})
	require.NoError(t, err)

	var paths []string
	for p := range found {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		assert.Failf(t, "hint names a key", "%s: %q, use keymap.Hint", p, found[p])
	}
}

func allowed(path, key string) bool {
	for suffix, keys := range literalHints {
		if strings.HasSuffix(filepath.ToSlash(path), suffix) || strings.Contains(filepath.ToSlash(path), "/"+suffix) {
			for _, k := range keys {
				if k == key {
					return true
				}
			}
			// the settings page, the confirm popup and the config edit modal keep their own keys
			return len(keys) == 0
		}
	}
	return false
}

// literalKeybindings returns the string literals used as the key of a statusbar.Shortcut.
func literalKeybindings(file *ast.File) []string {
	var keys []string
	check := func(lit *ast.CompositeLit) {
		for i, elt := range lit.Elts {
			value := elt
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if id, ok := kv.Key.(*ast.Ident); !ok || id.Name != "Keybinding" {
					continue
				}
				value = kv.Value
			} else if i != 1 {
				continue
			}
			if basic, ok := value.(*ast.BasicLit); ok && basic.Kind == token.STRING {
				s, _ := strconv.Unquote(basic.Value)
				keys = append(keys, s)
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if isShortcut(lit.Type) {
			check(lit)
		}
		// the element type is left out in []statusbar.Shortcut{{"Name", "key"}}
		if arr, ok := lit.Type.(*ast.ArrayType); ok && isShortcut(arr.Elt) {
			for _, elt := range lit.Elts {
				if inner, ok := elt.(*ast.CompositeLit); ok && inner.Type == nil {
					check(inner)
				}
			}
		}
		return true
	})
	return keys
}

func isShortcut(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		return e.Sel.Name == "Shortcut"
	case *ast.Ident:
		return e.Name == "Shortcut"
	}
	return false
}
