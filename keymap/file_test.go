package keymap

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeKeymap(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "key-map.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestLoadMissingFileKeepsDefaults(t *testing.T) {
	overrides, err := Load(filepath.Join(t.TempDir(), "key-map.yaml"))
	require.NoError(t, err)
	assert.Nil(t, overrides)
}

func TestLoadEmptyFileKeepsDefaults(t *testing.T) {
	overrides, err := Load(writeKeymap(t, ""))
	require.NoError(t, err)
	assert.Nil(t, overrides)
}

func TestLoadAppliesOverrides(t *testing.T) {
	t.Cleanup(Reset)
	path := writeKeymap(t, `# my keys
records.copy: [x, ctrl+s]
table.page_down: [pgdown, ctrl+v]
`)

	overrides, err := Load(path)
	require.NoError(t, err)
	require.NoError(t, Apply(overrides))

	assert.Equal(t, []string{"x", "ctrl+s"}, Keys(RecordsCopy))
	assert.Equal(t, []string{"pgdown", "ctrl+v"}, Keys(TablePageDown))
}

func TestLoadRejectsMalformedYAML(t *testing.T) {
	_, err := Load(writeKeymap(t, "records.copy: [x\n"))
	assert.ErrorContains(t, err, "key-map.yaml")
}

func TestLoadUnknownActionIsRejectedByApply(t *testing.T) {
	t.Cleanup(Reset)
	overrides, err := Load(writeKeymap(t, "records.nope: [x]\n"))
	require.NoError(t, err)
	assert.ErrorContains(t, Apply(overrides), `unknown action "records.nope"`)
}

func TestLoadFileFallsBackToDefaults(t *testing.T) {
	t.Cleanup(Reset)

	err := LoadFile(writeKeymap(t, "records.copy: [up]\n"))

	assert.ErrorContains(t, err, "key-map.yaml not applied, the default keys are used")
	assert.Equal(t, err, FileError())
	assert.Equal(t, []string{"c"}, Keys(RecordsCopy), "the defaults are used")
	assert.Empty(t, Overrides())
}

func TestLoadFileClearsAnEarlierError(t *testing.T) {
	t.Cleanup(Reset)

	require.Error(t, LoadFile(writeKeymap(t, "records.nope: [x]\n")))
	require.NoError(t, LoadFile(writeKeymap(t, "records.copy: [x]\n")))

	assert.NoError(t, FileError())
	assert.Equal(t, []string{"x"}, Keys(RecordsCopy))
}

func TestChangeSavesOnlyTheChangedActions(t *testing.T) {
	t.Cleanup(Reset)
	path := filepath.Join(t.TempDir(), "conf", "key-map.yaml")
	require.NoError(t, LoadFile(path))

	require.NoError(t, Change(path, RecordsCopy, []string{"x", "ctrl+s"}))
	require.NoError(t, Change(path, TableHalfDown, []string{}))

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(content), "records.copy: [x, ctrl+s]\n")
	assert.Contains(t, string(content), "table.half_page_down: []\n")
	assert.Equal(t, []string{"x", "ctrl+s"}, Keys(RecordsCopy), "the keys apply right away")

	// the file loads as it was saved
	Reset()
	require.NoError(t, LoadFile(path))
	assert.Equal(t, []string{"x", "ctrl+s"}, Keys(RecordsCopy))
	assert.Empty(t, Keys(TableHalfDown))

	// back to the defaults removes the action from the file
	require.NoError(t, Change(path, RecordsCopy, []string{"c"}))
	content, err = os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(content), "records.copy")
}

func TestChangeRejectsClashesAndKeepsTheFile(t *testing.T) {
	t.Cleanup(Reset)
	path := writeKeymap(t, "records.copy: [x]\n")
	require.NoError(t, LoadFile(path))

	err := Change(path, RecordsCopy, []string{"up"})

	assert.ErrorContains(t, err, `key "up" is bound to both records.copy and table.up`)
	assert.Equal(t, []string{"x"}, Keys(RecordsCopy))
	content, _ := os.ReadFile(path)
	assert.Equal(t, "records.copy: [x]\n", string(content))
}

func TestChangeRefusesToOverwriteAFileThatWasNotApplied(t *testing.T) {
	t.Cleanup(Reset)
	path := writeKeymap(t, "records.copy: [x]\nrecords.nope: [y]\n")
	require.Error(t, LoadFile(path))

	err := Change(path, RecordsCopy, []string{"z"})

	assert.ErrorContains(t, err, "fix key-map.yaml first")
	content, _ := os.ReadFile(path)
	assert.Equal(t, "records.copy: [x]\nrecords.nope: [y]\n", string(content), "the hand written file is kept")
}
