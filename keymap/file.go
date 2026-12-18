package keymap

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Load reads the key bindings from a key-map.yaml file: action names mapped to lists of keys.
// A missing or empty file returns no overrides, so the defaults stay.
func Load(path string) (map[string][]string, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var overrides map[string][]string
	dec := yaml.NewDecoder(f)
	if err := dec.Decode(&overrides); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return overrides, nil
}

var (
	fileMu sync.Mutex
	// fileErr is why the key bindings file was not applied, nil when it was.
	fileErr error
)

// LoadFile reads and applies the key bindings file. An invalid file is not applied: the default keys stay,
// and FileError reports why until the file is loaded or saved successfully.
func LoadFile(path string) error {
	overrides, err := Load(path)
	if err == nil {
		err = Apply(overrides)
	}
	if err != nil {
		Reset()
		err = fmt.Errorf("%s not applied, the default keys are used: %w", filepath.Base(path), err)
	}
	fileMu.Lock()
	defer fileMu.Unlock()
	fileErr = err
	return err
}

// FileError is why the key bindings file was not applied at startup, nil when it was.
func FileError() error {
	fileMu.Lock()
	defer fileMu.Unlock()
	return fileErr
}

// Change replaces the keys of one action and saves all keys that differ from the defaults to path.
// An action set to its defaults is removed from the file. Nothing changes when the keys are invalid,
// when the file was not applied at startup, as saving would drop what is in it, or when it cannot be written.
func Change(path string, a Action, keys []string) error {
	if err := FileError(); err != nil {
		return fmt.Errorf("fix %s first: %w", filepath.Base(path), err)
	}
	previous := Overrides()
	if err := Set(a, keys); err != nil {
		return err
	}
	if err := save(path, Overrides()); err != nil {
		// keep the keys in use in line with the file
		_ = Apply(previous)
		return err
	}
	return nil
}

// save writes the overrides atomically, so an interrupted write cannot leave a broken file behind.
func save(path string, overrides map[string][]string) error {
	var b strings.Builder
	b.WriteString("# Key bindings of ktea that differ from the defaults, run ktea key-map for all actions.\n")
	b.WriteString("# A list replaces the default keys, [] unbinds the action.\n")
	for _, name := range slices.Sorted(maps.Keys(overrides)) {
		// a flow sequence keeps one action per line, e.g. records.copy: [x, ctrl+s]
		var keys yaml.Node
		if err := keys.Encode(overrides[name]); err != nil {
			return err
		}
		keys.Style = yaml.FlowStyle
		line, err := yaml.Marshal(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: name},
			&keys,
		}})
		if err != nil {
			return err
		}
		b.Write(line)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(b.String()); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
