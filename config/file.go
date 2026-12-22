package config

import (
	"charm.land/log/v2"
	"fmt"
	"gopkg.in/yaml.v3"
	"os"
	"path/filepath"
)

type IO interface {
	write(config *Config) error
	read() (*Config, error)
}

type defaultConfigIO struct {
	configPath string
}

func NewDefaultIO() IO {
	return &defaultConfigIO{configPath()}
}

func (c *defaultConfigIO) read() (*Config, error) {
	// Check if the file exists
	if _, err := os.Stat(c.configPath); os.IsNotExist(err) {
		// Ensure the directory structure exists
		if err := os.MkdirAll(filepath.Dir(c.configPath), 0755); err != nil {
			return nil, err
		}

		// Create the file
		if _, err := os.Create(c.configPath); err != nil {
			return nil, err
		}
	}

	data, err := os.ReadFile(c.configPath)
	if err != nil {
		return nil, err
	}
	config := &Config{}
	if err = yaml.Unmarshal(data, config); err != nil {
		return nil, err
	}
	// rules stored before they had IDs get one, their transformation is kept by it
	if config.ensureRuleIDs() {
		if err := c.write(config); err != nil {
			return nil, err
		}
	}
	return config, nil
}

func (c *defaultConfigIO) write(config *Config) error {
	out, err := yaml.Marshal(config)
	if err != nil {
		log.Fatalf("Error marshalling config: %v", err)
		return err
	}

	err = os.WriteFile(c.configPath, out, 0644)
	if err != nil {
		log.Fatalf("Error writing config file: %v", err)
		return err
	}

	return nil
}

func configPath() string {
	return filepath.Join(configDir(), "config.yaml")
}

// KeymapPath is the file with the key bindings, see the keymap package.
func KeymapPath() string {
	return filepath.Join(configDir(), "key-map.yaml")
}

// ThemesDir is where user themes live, one <name>.yaml per theme.
func ThemesDir() string {
	return filepath.Join(configDir(), "themes")
}

// TransformationsDir is where the transformations are kept, one file per cluster and topic.
// It is data rather than configuration, hence in $XDG_DATA_HOME.
func TransformationsDir() string {
	return resolveDataDir(os.Getenv("XDG_DATA_HOME"), os.UserHomeDir)
}

func resolveDataDir(xdgDataHome string, homeDir func() (string, error)) string {
	// relative paths are invalid according to the XDG Base Directory Specification
	if filepath.IsAbs(xdgDataHome) {
		return filepath.Join(xdgDataHome, "ktea", "transformations")
	}
	home, err := homeDir()
	if err != nil {
		fmt.Println("Error getting home directory:", err)
		os.Exit(-1)
	}
	return filepath.Join(home, ".local", "share", "ktea", "transformations")
}

// configDir is $XDG_CONFIG_HOME/ktea when XDG_CONFIG_HOME is set to an absolute path,
// ~/.config/ktea otherwise, also on macOS as common for command line tools.
func configDir() string {
	return resolveConfigDir(os.Getenv("XDG_CONFIG_HOME"), os.UserHomeDir)
}

func resolveConfigDir(xdgConfigHome string, homeDir func() (string, error)) string {
	// relative paths are invalid according to the XDG Base Directory Specification
	if filepath.IsAbs(xdgConfigHome) {
		return filepath.Join(xdgConfigHome, "ktea")
	}
	home, err := homeDir()
	if err != nil {
		fmt.Println("Error getting home directory:", err)
		os.Exit(-1)
	}
	return filepath.Join(home, ".config", "ktea")
}
