package editor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommandEditsTheFileWithTheEditorOfTheUser(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my tools")
	require.NoError(t, os.Mkdir(dir, 0o700))
	script := filepath.Join(dir, "edit")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\necho \"$1\" > \"$2\"\n"), 0o700))
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", `"`+script+`" --wait`)
	file, cleanup, err := write("connector.json", "{}")
	require.NoError(t, err)

	require.NoError(t, command(file).Run())

	edited, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, "--wait\n", string(edited), "arguments of the editor and spaces in its path are kept")
	cleanup()
	assert.NoDirExists(t, filepath.Dir(file))
}

func TestVisualComesBeforeEditorAndViIsTheDefault(t *testing.T) {
	t.Setenv("VISUAL", "one")
	t.Setenv("EDITOR", "two")
	assert.Contains(t, command("f").Args, "one")
	t.Setenv("VISUAL", "")
	assert.Contains(t, command("f").Args, "two")
	t.Setenv("EDITOR", "")
	assert.Contains(t, command("f").Args, "vi")
}

func TestTheFileIsPrivate(t *testing.T) {
	file, cleanup, err := write("connector.json", "secret")
	require.NoError(t, err)
	defer cleanup()

	info, err := os.Stat(file)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	info, err = os.Stat(filepath.Dir(file))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
}

func TestResult(t *testing.T) {
	run := func(t *testing.T, editor string) (string, error) {
		t.Helper()
		t.Setenv("VISUAL", "")
		t.Setenv("EDITOR", editor)
		file, cleanup, err := write("connector.json", "original")
		require.NoError(t, err)
		defer cleanup()
		return result(file, "original", command(file).Run())
	}
	script := func(t *testing.T, body string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "edit")
		require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700))
		return path
	}

	t.Run("saved, but the editor reports a failure as vi of macOS does", func(t *testing.T) {
		edited, err := run(t, script(t, `printf changed > "$1"; exit 1`))
		require.NoError(t, err)
		assert.Equal(t, "changed", edited)
	})

	t.Run("failed without saving", func(t *testing.T) {
		_, err := run(t, script(t, "exit 1"))
		assert.ErrorContains(t, err, "ended with exit status 1 and saved no changes")
	})

	t.Run("not installed", func(t *testing.T) {
		_, err := run(t, "no-such-editor")
		assert.EqualError(t, err, `"no-such-editor" was not found, set $EDITOR to your editor`)
	})
}
