package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// originalHome is the home directory of the user running the tests, tests must never use it.
var originalHome = os.Getenv("HOME")

// init isolates test binaries from the configuration of the user: XDG_CONFIG_HOME points to a fresh
// temporary directory, so the config, key map and themes resolve there. HOME is left alone for
// other tools. Packages importing config get this guard.
func init() {
	if !testing.Testing() {
		return
	}
	root, err := os.MkdirTemp("", "ktea-test-")
	if err != nil {
		panic(fmt.Sprintf("tests need a temporary directory: %v", err))
	}
	if err := os.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config")); err != nil {
		panic(fmt.Sprintf("tests cannot set XDG_CONFIG_HOME: %v", err))
	}
}
