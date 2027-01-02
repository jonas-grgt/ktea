package connect

import (
	"regexp"
	"strings"

	"github.com/jonas-grgt/ktea/ui/components/statusbar"
)

// hidden replaces a secret, its length says nothing about it.
const hidden = "••••••"

var (
	// setting is a line of a config formatted by kcadmin: indent and name, name, value and comma.
	setting = regexp.MustCompile(`^(\s*"((?:[^"\\]|\\.)*)": ")(.*)(",?)$`)
	// secretName matches the names of settings whose value is a secret. Connect only tells which are for those of the
	// plugin itself, not for those of its converters, transformations and clients.
	secretName = regexp.MustCompile(
		`(?i)passw|passphrase|pwd|secret|token|credential|jaas|user\.info|(api|access|account|private|keystore|encryption)[._-]?key`)
	// reference is a value that Connect looks up elsewhere, such as ${file:/secrets:password}.
	reference = regexp.MustCompile(`^\$\{[^{}]*}$`)
	// userInfo is the password in a URL such as mongodb://user:password@host.
	userInfo = regexp.MustCompile(`(://[^/\s:@]*:)[^/\s@]+(@)`)
	// parameter is a secret in a URL or connection string, such as ?password=secret.
	parameter = regexp.MustCompile(`(?i)((?:passw(?:or)?d|pwd|secret|token|api_?key|accountkey|sharedaccesskey)=)[^&;,\s"\\]+`)
)

// HideSecrets replaces the secrets in config, as formatted by kcadmin. It goes by the names of the settings, so it
// protects against people who look along and not more.
func HideSecrets(config string) string { return HideSecretsSince(config, config) }

// HideSecretsSince does the same for a config that was base before, and marks the secrets that changed: they would look
// the same otherwise.
func HideSecretsSince(base, config string) string {
	before := map[string]string{}
	for _, line := range strings.Split(base, "\n") {
		if s := setting.FindStringSubmatch(line); s != nil {
			before[s[2]] = s[3]
		}
	}
	lines := strings.Split(config, "\n")
	for i, line := range lines {
		s := setting.FindStringSubmatch(line)
		if s == nil {
			continue
		}
		name, value := s[2], s[3]
		shown := hide(name, value)
		if old, known := before[name]; known && old != value && shown == hide(name, old) {
			shown += " (changed)"
		}
		lines[i] = s[1] + shown + s[4]
	}
	return strings.Join(lines, "\n")
}

func hide(name, value string) string {
	switch {
	case value == "" || reference.MatchString(value):
		return value
	case secretName.MatchString(name):
		return hidden
	}
	value = userInfo.ReplaceAllString(value, "${1}"+hidden+"${2}")
	return parameter.ReplaceAllString(value, "${1}"+hidden)
}

// SecretsShortcut is the shortcut that shows the secrets, or hides them again when shown.
func SecretsShortcut(shown bool, key string) statusbar.Shortcut {
	if shown {
		return statusbar.Shortcut{Name: "Hide Secrets", Keybinding: key}
	}
	return statusbar.Shortcut{Name: "Show Secrets", Keybinding: key}
}
