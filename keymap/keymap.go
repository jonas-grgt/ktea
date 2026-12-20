// Package keymap holds the key bindings of ktea. Every binding is an action with default keys,
// the keys can be replaced per action in key-map.yaml.
package keymap

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
)

// Action names a behaviour that a key triggers, e.g. moving the cursor of a table.
type Action string

const (
	TableUp       Action = "table.up"
	TableDown     Action = "table.down"
	TablePageUp   Action = "table.page_up"
	TablePageDown Action = "table.page_down"
	TableTop      Action = "table.top"
	TableBottom   Action = "table.bottom"
	TableHalfUp   Action = "table.half_page_up"
	TableHalfDown Action = "table.half_page_down"
)

// Actions of the tabs, active on every page.
var (
	TabsPrevious = Define("tabs.previous", "global", "ctrl+left", "ctrl+h")
	TabsNext     = Define("tabs.next", "global", "ctrl+right", "ctrl+l")
)

// Actions of the records list of a topic.
var (
	RecordsSearch         = Define("records.search", "records", "/")
	RecordsSearchExtended = Define("records.search_extended", "records", "ctrl+f")
	RecordsCopy           = Define("records.copy", "records", "c")
	RecordsTogglePreview  = Define("records.toggle_preview", "records", "p")
	RecordsMovePreview    = Define("records.move_preview", "records", "P")
	RecordsEndConsume     = Define("records.end_consumption", "records", "f2")
	RecordsOpen           = Define("records.open", "records", "enter")
	RecordsBack           = Define("records.back", "records", "esc")
	RecordsProduce        = Define("records.produce", "records", "ctrl+p")
)

// definition is an action with its default keys and the scope in which its keys must not clash.
type definition struct {
	defaults []string
	scope    string
}

var definitions = map[Action]definition{
	TableUp:       {[]string{"up", "k"}, "table"},
	TableDown:     {[]string{"down", "j"}, "table"},
	TablePageUp:   {[]string{"b", "pgup"}, "table"},
	TablePageDown: {[]string{"f", "pgdown", "space"}, "table"},
	TableTop:      {[]string{"home", "g"}, "table"},
	TableBottom:   {[]string{"end", "G"}, "table"},
	TableHalfUp:   {[]string{"u", "ctrl+u"}, "table"},
	TableHalfDown: {[]string{"d", "ctrl+d"}, "table"},
}

// Define registers an action with its default keys. Keys of actions in the same scope must not clash.
// The pages of ktea call it when their package is initialised, e.g.
//
//	var actionCopy = keymap.Define("records.copy", "records", "c")
//
// It panics on a duplicate name, which is a programming error.
func Define(a Action, scope string, defaults ...string) Action {
	if _, ok := definitions[a]; ok {
		panic(fmt.Sprintf("keymap: action %q is defined twice", a))
	}
	definitions[a] = definition{defaults: defaults, scope: scope}
	return a
}

// reserved keys cannot be bound to an action, they stay with the framework.
var reserved = map[string]bool{
	"ctrl+c": true,
}

var (
	mu sync.RWMutex
	// active holds the keys in use, nil until the first use so that all actions are defined by then.
	active map[Action][]string
	// overrides are the applied keys that differ from the defaults, by action name.
	overrides map[string][]string
)

func defaultKeys() map[Action][]string {
	keys := make(map[Action][]string, len(definitions))
	for a, d := range definitions {
		keys[a] = append([]string(nil), d.defaults...)
	}
	return keys
}

// current returns the active keys, the caller must hold mu.
func current() map[Action][]string {
	if active == nil {
		active = defaultKeys()
	}
	return active
}

// Reset restores the default keys of all actions and forgets an error of the key bindings file.
func Reset() {
	mu.Lock()
	active = nil
	overrides = nil
	mu.Unlock()

	fileMu.Lock()
	fileErr = nil
	fileMu.Unlock()
}

// Apply installs the keys from key-map.yaml. Actions that are not in overrides keep their defaults.
// An empty list unbinds the action. Nothing is changed when an override is invalid.
func Apply(given map[string][]string) error {
	next := defaultKeys()
	changed := map[Action]bool{}
	kept := map[string][]string{}
	for name, keys := range given {
		a := Action(name)
		if _, ok := definitions[a]; !ok {
			return fmt.Errorf("keymap: unknown action %q", name)
		}
		for _, k := range keys {
			if strings.TrimSpace(k) == "" || strings.ContainsAny(k, " \t") {
				return fmt.Errorf("keymap: invalid key %q for %s", k, name)
			}
			if reserved[k] {
				return fmt.Errorf("keymap: key %q cannot be bound (%s)", k, name)
			}
		}
		next[a] = append([]string(nil), keys...)
		// an override that repeats the defaults is not a change, so a copy of the defaults loads
		if !slices.Equal(keys, definitions[a].defaults) {
			changed[a] = true
			kept[name] = append([]string{}, keys...)
		}
	}
	if err := checkClashes(next, changed); err != nil {
		return err
	}

	mu.Lock()
	defer mu.Unlock()
	active = next
	overrides = kept
	return nil
}

// Overrides returns the applied keys that differ from the defaults, by action name.
func Overrides() map[string][]string {
	mu.RLock()
	defer mu.RUnlock()
	copied := make(map[string][]string, len(overrides))
	for name, keys := range overrides {
		copied[name] = slices.Clone(keys)
	}
	return copied
}

// Set replaces the keys of one action, the other actions keep theirs. The defaults of the action
// reset it. Nothing is changed when the keys are invalid or clash with another action.
func Set(a Action, keys []string) error {
	next := Overrides()
	if d, ok := definitions[a]; ok && slices.Equal(keys, d.defaults) {
		delete(next, string(a))
	} else {
		next[string(a)] = slices.Clone(keys)
	}
	return Apply(next)
}

// Binding is an action with its scope, default keys and the keys in use.
type Binding struct {
	Action   Action
	Scope    string
	Defaults []string
	Keys     []string
}

// Changed reports whether the keys in use differ from the defaults.
func (b Binding) Changed() bool {
	return !slices.Equal(b.Defaults, b.Keys)
}

// Bindings returns all actions sorted by scope and name.
func Bindings() []Binding {
	mu.Lock()
	defer mu.Unlock()
	keys := current()
	bindings := make([]Binding, 0, len(definitions))
	for a, d := range definitions {
		bindings = append(bindings, Binding{
			Action:   a,
			Scope:    d.scope,
			Defaults: slices.Clone(d.defaults),
			Keys:     slices.Clone(keys[a]),
		})
	}
	slices.SortFunc(bindings, func(x, y Binding) int {
		if c := strings.Compare(x.Scope, y.Scope); c != 0 {
			return c
		}
		return strings.Compare(string(x.Action), string(y.Action))
	})
	return bindings
}

// Display formats a single key like the hints do, e.g. "C-s", "F2" or "↑".
func Display(k string) string {
	return display(k)
}

// checkClashes rejects a key of an overridden action that another action it can be active with also binds.
// Default keys may overlap, pages use the same key for different actions in different modes.
func checkClashes(keys map[Action][]string, changed map[Action]bool) error {
	for a := range changed {
		scope := definitions[a].scope
		for _, k := range keys[a] {
			for b, bks := range keys {
				if b != a && overlaps(scope, definitions[b].scope) && slices.Contains(bks, k) {
					return fmt.Errorf("keymap: key %q is bound to both %s and %s", k, a, b)
				}
			}
		}
	}
	return nil
}

// overlaps reports whether actions of the two scopes can be active at the same time. Table and global
// actions are active on every page, so they overlap with any scope.
func overlaps(a, b string) bool {
	return a == b || a == "table" || b == "table" || a == "global" || b == "global"
}

// Matches reports whether the key press triggers the action.
func Matches(msg tea.KeyPressMsg, a Action) bool {
	mu.Lock()
	defer mu.Unlock()
	for _, k := range current()[a] {
		if msg.String() == k {
			return true
		}
	}
	return false
}

// Keys returns the keys currently bound to the action.
func Keys(a Action) []string {
	mu.Lock()
	defer mu.Unlock()
	return append([]string(nil), current()[a]...)
}

var displayNames = map[string]string{
	"left":  "←",
	"right": "→",
	"up":    "↑",
	"down":  "↓",
}

// Hint formats the keys of the action for the status bar and the help, e.g. "C-s", "F2" or "↑/↓".
// It is empty when the action is unbound.
// Keys that all hold ctrl share one prefix, e.g. "C-←/h" for ctrl+left and ctrl+h.
func Hint(a Action) string {
	keys := Keys(a)
	prefix := ""
	if len(keys) > 1 && !slices.ContainsFunc(keys, func(k string) bool { return !strings.HasPrefix(k, "ctrl+") }) {
		prefix = "C-"
		for i, k := range keys {
			keys[i] = strings.TrimPrefix(k, "ctrl+")
		}
	}
	shown := make([]string, 0, len(keys))
	for _, k := range keys {
		shown = append(shown, display(k))
	}
	return prefix + strings.Join(shown, "/")
}

// Hints joins the hints of the actions with "/", e.g. "h/←/l/→". Unbound actions are left out,
// it is empty when none of the actions is bound.
func Hints(actions ...Action) string {
	shown := make([]string, 0, len(actions))
	for _, a := range actions {
		if h := Hint(a); h != "" {
			shown = append(shown, h)
		}
	}
	return strings.Join(shown, "/")
}

func display(k string) string {
	if name, ok := displayNames[k]; ok {
		return name
	}
	if rest, ok := strings.CutPrefix(k, "ctrl+"); ok {
		return "C-" + display(rest)
	}
	if strings.HasPrefix(k, "f") && len(k) > 1 && k[1] >= '0' && k[1] <= '9' {
		return "F" + k[1:]
	}
	return k
}
