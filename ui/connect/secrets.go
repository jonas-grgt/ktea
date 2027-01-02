package connect

import (
	"regexp"
	"strings"

	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
)

// hidden replaces a secret, its length says nothing about it.
const hidden = "••••••"

// setting is a line of a config formatted by kcadmin: indent and name, name, value and comma.
var setting = regexp.MustCompile(`^(\s*"((?:[^"\\]|\\.)*)": ")(.*)(",?)$`)

// Types are the types of settings by name, as Connect reports them. Only they decide what is hidden: passwords, and
// settings without a type, as Connect does not tell that those are no secret.
type Types map[string]string

// Add adds types that Connect reported. What is a password for one config stays one, its value can still be in view.
func (t *Types) Add(reported map[string]string) {
	if *t == nil {
		*t = Types{}
	}
	for name, kind := range reported {
		if (*t)[name] != kcadmin.TypePassword {
			(*t)[name] = kind
		}
	}
}

// Hide replaces the values in config, as formatted by kcadmin, that are or can be secret.
func (t Types) Hide(config string) string { return t.HideSince(config, config) }

// HideSince does the same for a config that was base before, and marks the hidden values that changed: they would look
// the same otherwise.
func (t Types) HideSince(base, config string) string {
	before := map[string]string{}
	for _, line := range strings.Split(base, "\n") {
		if s := setting.FindStringSubmatch(line); s != nil {
			before[s[2]] = s[3]
		}
	}
	lines := strings.Split(config, "\n")
	for i, line := range lines {
		s := setting.FindStringSubmatch(line)
		if s == nil || s[3] == "" || !t.hides(s[2]) {
			continue
		}
		shown := hidden
		if old := before[s[2]]; old != "" && old != s[3] {
			shown += " (changed)"
		}
		lines[i] = s[1] + shown + s[4]
	}
	return strings.Join(lines, "\n")
}

func (t Types) hides(name string) bool {
	switch name {
	case "name", "connector.class":
		// every connector has them, they tell which one it is while the types are not known yet
		return false
	}
	return t[name] == "" || t[name] == kcadmin.TypePassword
}

// SecretsShortcut is the shortcut that shows the secrets, or hides them again when shown.
func SecretsShortcut(shown bool, key string) statusbar.Shortcut {
	if shown {
		return statusbar.Shortcut{Name: "Hide Secrets", Keybinding: key}
	}
	return statusbar.Shortcut{Name: "Show Secrets", Keybinding: key}
}
