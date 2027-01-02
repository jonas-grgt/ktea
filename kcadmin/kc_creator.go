package kcadmin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// ConnectorCreator creates connectors. Its methods wait for the answer of Connect, they are called from a tea.Cmd.
type ConnectorCreator interface {
	// ListPlugins returns the connectors that are installed.
	ListPlugins() ([]Plugin, error)
	// ConfigTemplate returns a config to fill in for a connector of class, as JSON. What has no value yet is null.
	// The connector uses that version of the plugin, or the latest when version is empty.
	ConfigTemplate(class, version string) (string, error)
	// CloneTemplate returns the config of connector name to fill in for a new one, which needs a name of its own.
	CloneTemplate(name string) (string, error)
	// CreateConnector creates a connector with config, a result of ParseNewConfig. It never changes one that exists.
	// An error that is ErrMaybeApplied leaves open whether it was created.
	CreateConnector(config string) error
}

// pluginVersion is the setting for the version of a plugin to use, exactly that one. Connect has it since 4.1.
const pluginVersion = "connector.plugin.version"

// Plugin is a connector that is installed on Connect.
type Plugin struct {
	Class   string `json:"class"`
	Type    string `json:"type"`
	Version string `json:"version"`
}

func (k *DefaultKcAdmin) ListPlugins() ([]Plugin, error) {
	return call[[]Plugin](k, http.MethodGet, "/connector-plugins", "")
}

// definitions are the settings a plugin has, as Connect returns them when it checks a config.
type definitions struct {
	Configs []struct {
		Definition struct {
			Name       string  `json:"name"`
			Required   bool    `json:"required"`
			Default    *string `json:"default_value"`
			Importance string  `json:"importance"`
		} `json:"definition"`
	} `json:"configs"`
}

func (k *DefaultKcAdmin) ConfigTemplate(class, version string) (string, error) {
	lines := []string{`  "name": null`, fmt.Sprintf(`  "connector.class": %q`, class)}
	settings := map[string]string{"connector.class": class}
	if version != "" {
		lines = append(lines, fmt.Sprintf("  %q: %q", pluginVersion, version))
		settings[pluginVersion] = version
	}
	lines = append(lines, `  "tasks.max": "1"`)
	body, err := json.Marshal(settings)
	if err != nil {
		return "", err
	}
	known, err := call[definitions](k, http.MethodPut,
		fmt.Sprintf("/connector-plugins/%s/config/validate", url.PathEscape(class)), string(body))
	var refused *ResponseError
	if err != nil && !errors.As(err, &refused) {
		return "", err
	}
	// some plugins fail to check a config that is this empty, then there is only what every connector has

	for _, c := range known.Configs {
		d := c.Definition
		switch {
		case d.Name == "name" || d.Name == "connector.class" || d.Name == pluginVersion || d.Name == "tasks.max":
			continue
		case d.Required, d.Importance == "HIGH" && !isSecuritySetting(d.Name) && (d.Default == nil || *d.Default == ""):
			lines = append(lines, fmt.Sprintf("  %q: null", d.Name))
		}
	}
	return "{\n" + strings.Join(lines, ",\n") + "\n}", nil
}

func (k *DefaultKcAdmin) CloneTemplate(name string) (string, error) {
	settings, err := call[map[string]any](k, http.MethodGet,
		fmt.Sprintf("/connectors/%s/config", url.PathEscape(name)), "")
	if err != nil {
		return "", err
	}
	delete(settings, "name")
	config, err := formatConfig(settings)
	if err != nil {
		return "", err
	}
	// first, it is what has to be filled in
	return strings.Replace(config, "{\n", "{\n  \"name\": null,\n", 1), nil
}

// isSecuritySetting tells whether it is one of the many settings of the Kafka clients a plugin has inside.
func isSecuritySetting(name string) bool {
	return strings.Contains(name, "ssl.") || strings.Contains(name, "sasl.")
}

// ParseNewConfig returns the config of a new connector that was typed as text, and its name. Settings that are null
// are left out, they were not filled in.
func ParseNewConfig(text string) (name, config string, err error) {
	settings, err := parseSettings(text)
	if err != nil {
		return "", "", err
	}
	for setting, value := range settings {
		if value == nil {
			delete(settings, setting)
		}
	}
	name, _ = settings["name"].(string)
	if strings.TrimSpace(name) == "" {
		return "", "", errors.New("name is required, fill in the name of the connector")
	}
	config, err = formatConfig(settings)
	return name, config, err
}

func (k *DefaultKcAdmin) CreateConnector(config string) error {
	body, err := json.Marshal(struct {
		Name   any             `json:"name"`
		Config json.RawMessage `json:"config"`
	}{settingsOf(config)["name"], json.RawMessage(config)})
	if err != nil {
		return err
	}
	// unlike replacing its config, this is refused when the connector exists
	_, err = call[any](k, http.MethodPost, "/connectors", string(body))
	return maybeApplied(err)
}
