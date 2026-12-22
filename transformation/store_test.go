package transformation

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStoreAppendKeepsLastEntries(t *testing.T) {
	store := Store{Dir: t.TempDir()}
	var history []Entry
	for i := range HistoryLimit + 2 {
		var err error
		history, err = store.Append("prd", "orders", "r1", Entry{Filter: strconv.Itoa(i)})
		require.NoError(t, err)
	}

	require.Len(t, history, HistoryLimit)
	assert.Equal(t, "2", history[0].Filter)
	loaded, err := store.Load("prd", "orders", "r1")
	require.NoError(t, err)
	assert.Equal(t, history, loaded)
}

func TestStoreKeepsRulesApart(t *testing.T) {
	store := Store{Dir: t.TempDir()}
	_, err := store.Append("prd", "orders", "r1", Entry{Filter: ".a"})
	require.NoError(t, err)

	other, err := store.Load("prd", "orders", "r2")
	require.NoError(t, err)
	assert.Empty(t, other)
	otherTopic, err := store.Load("prd", "payments", "r1")
	require.NoError(t, err)
	assert.Empty(t, otherTopic)
	otherCluster, err := store.Load("dev", "orders", "r1")
	require.NoError(t, err)
	assert.Empty(t, otherCluster)
}

func TestStoreFileLayout(t *testing.T) {
	dir := t.TempDir()
	store := Store{Dir: dir}
	_, err := store.Append("prd", "orders", "r1", Entry{Filter: "."})
	require.NoError(t, err)

	assert.FileExists(t, filepath.Join(dir, "prd", "orders.json"))
}

func TestStoreEscapesNames(t *testing.T) {
	dir := t.TempDir()
	store := Store{Dir: dir}
	_, err := store.Append("a/b", "..", "r1", Entry{Filter: "."})
	require.NoError(t, err)

	// nothing is written outside of dir
	entries, err := os.ReadDir(filepath.Dir(dir))
	require.NoError(t, err)
	for _, e := range entries {
		assert.NotEqual(t, "..", e.Name())
	}
	loaded, err := store.Load("a/b", "..", "r1")
	require.NoError(t, err)
	assert.Len(t, loaded, 1)
	assert.Equal(t, "a%2Fb", filepath.Base(filepath.Dir(store.file("a/b", ".."))))
	assert.Equal(t, "%2E%2E.json", filepath.Base(store.file("a/b", "..")))
}

func TestStoreMissingFileIsEmpty(t *testing.T) {
	store := Store{Dir: filepath.Join(t.TempDir(), "missing")}

	loaded, err := store.Load("prd", "orders", "r1")

	require.NoError(t, err)
	assert.Empty(t, loaded)
}
