package kcadmin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// configTimeout is above the 90 seconds after which Connect itself gives up on a request.
const configTimeout = 100 * time.Second

// ConfigEditor changes the configuration of a connector. Its methods wait for the answer of Connect,
// they are called from a tea.Cmd. A config is JSON as returned by ParseConfig.
type ConfigEditor interface {
	// CheckConfig asks Connect what is wrong with config and what its settings are, without changing anything.
	// It can take a while, plugins may connect to the system they read or write.
	CheckConfig(config string) (ConfigCheck, error)
	// ApplyConfig replaces the config of the connector if it still is base, otherwise it returns a
	// ConfigChangedError. An error that is ErrMaybeApplied leaves open whether the config was applied.
	ApplyConfig(name, base, config string) error
}

// ConfigCheck is what Connect makes of a config.
type ConfigCheck struct {
	Problems []ConfigProblem
	// Types are the types of the settings by name, such as TypePassword. Connect does not report settings it does not
	// know, those of an Avro converter for example.
	Types map[string]string
}

// TypePassword is the type of a setting that is secret.
const TypePassword = "PASSWORD"

// ConfigProblem is why Connect does not accept the value of a setting.
type ConfigProblem struct {
	Setting string
	Message string
}

// ConfigChangedError tells that the config is not the one that was edited anymore.
type ConfigChangedError struct {
	Current string
}

func (e *ConfigChangedError) Error() string { return "the config was changed in the meantime" }

var ErrMaybeApplied = errors.New("no clear answer from Connect")

// maskedValue is what Connect can return in place of a password.
var maskedValue = regexp.MustCompile(`^(\*{4,}|\[hidden])$`)

// ParseConfig returns the config of connector name that was typed as text, formatted like ConfigReadMsg.
func ParseConfig(name, text string) (string, error) {
	config, err := parseSettings(text)
	if err != nil {
		return "", err
	}
	if config["name"] != name {
		return "", fmt.Errorf("name has to stay %q, a connector cannot be renamed", name)
	}
	return formatConfig(config)
}

// parseSettings returns the settings typed as text, each a string or nil.
func parseSettings(text string) (map[string]any, error) {
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("the config is empty")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return nil, describeJSONError(text, err)
	}
	if raw == nil {
		return nil, errors.New("the config has to be a JSON object")
	}
	config := make(map[string]any, len(raw))
	for setting, value := range raw {
		switch value[0] {
		case '{', '[':
			return nil, fmt.Errorf("%s has to be a single value, not a list or an object", setting)
		case '"':
			var s string
			if err := json.Unmarshal(value, &s); err != nil {
				return nil, fmt.Errorf("%s: %w", setting, err)
			}
			config[setting] = s
		case 'n':
			config[setting] = nil
		default:
			// Connect has text only, also for numbers and booleans
			config[setting] = string(value)
		}
	}
	return config, nil
}

func describeJSONError(text string, err error) error {
	var offset int64
	var syntax *json.SyntaxError
	var kind *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax):
		offset = syntax.Offset
	case errors.As(err, &kind):
		return errors.New("the config has to be a JSON object")
	default:
		return err
	}
	line := 1 + strings.Count(text[:min(max(int(offset)-1, 0), len(text))], "\n")
	return fmt.Errorf("invalid JSON on line %d: %w", line, err)
}

// MaskedSettings returns the settings whose value was masked by Connect. Applying them would replace the real value.
func MaskedSettings(config string) []string {
	var settings []string
	for setting, value := range settingsOf(config) {
		if s, ok := value.(string); ok && maskedValue.MatchString(s) {
			settings = append(settings, setting)
		}
	}
	slices.Sort(settings)
	return settings
}

func settingsOf(config string) map[string]any {
	var settings map[string]any
	_ = json.Unmarshal([]byte(config), &settings)
	return settings
}

func (k *DefaultKcAdmin) CheckConfig(config string) (ConfigCheck, error) {
	class, _ := settingsOf(config)["connector.class"].(string)
	if class == "" {
		return ConfigCheck{Problems: []ConfigProblem{{"connector.class", "is required"}}}, nil
	}
	type validation struct {
		Configs []struct {
			Definition struct {
				Name string `json:"name"`
				Type string `json:"type"`
			} `json:"definition"`
			Value struct {
				Name   string   `json:"name"`
				Errors []string `json:"errors"`
			} `json:"value"`
		} `json:"configs"`
	}
	result, err := call[validation](k, http.MethodPut,
		fmt.Sprintf("/connector-plugins/%s/config/validate", url.PathEscape(class)), config)
	if err != nil {
		return ConfigCheck{}, err
	}
	check := ConfigCheck{Types: make(map[string]string, len(result.Configs))}
	_, versioned := settingsOf(config)[pluginVersion]
	for _, c := range result.Configs {
		if c.Value.Name == pluginVersion {
			versioned = false
		}
		check.Types[c.Definition.Name] = c.Definition.Type
		for _, message := range c.Value.Errors {
			check.Problems = append(check.Problems, ConfigProblem{c.Value.Name, message})
		}
	}
	if versioned {
		// it would be ignored without a word
		check.Problems = append(check.Problems, ConfigProblem{pluginVersion,
			"is not supported by this Connect, it always uses the latest version: remove the setting to use that one"})
	}
	return check, nil
}

func (k *DefaultKcAdmin) ApplyConfig(name, base, config string) error {
	path := fmt.Sprintf("/connectors/%s/config", url.PathEscape(name))
	// Connect has no conditional update, reading it right before narrows the window
	settings, err := call[map[string]any](k, http.MethodGet, path, "")
	if err != nil {
		return err
	}
	current, err := formatConfig(settings)
	if err != nil {
		return err
	}
	if current != base {
		return &ConfigChangedError{current}
	}

	_, err = call[any](k, http.MethodPut, path, config)
	return maybeApplied(err)
}

// maybeApplied adds ErrMaybeApplied to the error of a change that Connect did not clearly refuse.
func maybeApplied(err error) error {
	var refused *ResponseError
	if err != nil && (!errors.As(err, &refused) || refused.Status >= 500) {
		return fmt.Errorf("%w: %w", ErrMaybeApplied, err)
	}
	return err
}

// call sends a request and waits for its answer.
func call[T any](k *DefaultKcAdmin, method, path, body string) (T, error) {
	return callWithin[T](k, configTimeout, method, path, body)
}

func callWithin[T any](k *DefaultKcAdmin, timeout time.Duration, method, path, body string) (T, error) {
	var (
		result T
		failed error
	)
	req, err := k.NewRequest(method, path, strings.NewReader(body))
	if err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req.Header.Set("Content-Type", "application/json")
	execReq(
		req.WithContext(ctx),
		k.client,
		func(r T) { result = r },
		func(e error) { failed = e },
	)
	return result, failed
}
