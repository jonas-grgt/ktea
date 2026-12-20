package keymap

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func press(text string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: []rune(text)[0], Text: text}
}

func TestDefaults(t *testing.T) {
	t.Cleanup(Reset)
	Reset()

	assert.Equal(t, []string{"up", "k"}, Keys(TableUp))
	assert.True(t, Matches(tea.KeyPressMsg{Code: tea.KeyUp}, TableUp))
	assert.True(t, Matches(press("k"), TableUp), "tables keep their vi like keys")
	assert.True(t, Matches(press("c"), RecordsCopy))
}

func TestApplyReplacesOnlyTheGivenActions(t *testing.T) {
	t.Cleanup(Reset)

	require.NoError(t, Apply(map[string][]string{"records.copy": {"x"}}))

	assert.True(t, Matches(press("x"), RecordsCopy))
	assert.False(t, Matches(press("c"), RecordsCopy))
	assert.Equal(t, []string{"up", "k"}, Keys(TableUp), "unlisted actions keep their defaults")
}

func TestApplyEmptyListUnbinds(t *testing.T) {
	t.Cleanup(Reset)

	require.NoError(t, Apply(map[string][]string{"records.copy": {}}))

	assert.False(t, Matches(press("c"), RecordsCopy))
	assert.Empty(t, Hint(RecordsCopy))
}

func TestApplyRejectsInvalidOverrides(t *testing.T) {
	t.Cleanup(Reset)

	assert.ErrorContains(t, Apply(map[string][]string{"records.nope": {"x"}}), `unknown action "records.nope"`)
	assert.ErrorContains(t, Apply(map[string][]string{"records.copy": {""}}), "invalid key")
	assert.ErrorContains(t, Apply(map[string][]string{"records.copy": {"ctrl+ x"}}), "invalid key")
	assert.ErrorContains(t, Apply(map[string][]string{"records.copy": {"ctrl+c"}}), "cannot be bound")

	// a rejected override leaves the active keys untouched
	assert.Equal(t, []string{"c"}, Keys(RecordsCopy))
}

func TestApplyRejectsClashesInTheSameScope(t *testing.T) {
	t.Cleanup(Reset)

	err := Apply(map[string][]string{"table.half_page_down": {"up"}})
	assert.ErrorContains(t, err, `key "up" is bound to both`)

	assert.NoError(t, Apply(map[string][]string{"records.copy": {"x"}}),
		"keys that no other action binds are fine")
}

func TestOverridesClashWithTableKeys(t *testing.T) {
	t.Cleanup(Reset)

	// the table is active on the pages, so a page action must not take its keys
	err := Apply(map[string][]string{"records.copy": {"up"}})
	assert.ErrorContains(t, err, `key "up" is bound to both records.copy and table.up`)
}

func TestOverlappingDefaultsAreAllowed(t *testing.T) {
	t.Cleanup(Reset)
	// pages bind the same key to different actions in different modes
	enterA := Define("test.enter_a", "test-scope", "enter")
	Define("test.enter_b", "test-scope", "enter")

	require.NoError(t, Apply(nil))
	assert.Equal(t, []string{"enter"}, Keys(enterA))
}

func TestHint(t *testing.T) {
	t.Cleanup(Reset)

	assert.Equal(t, "↑/k", Hint(TableUp))
	assert.Equal(t, "C-←/h", Hint(TabsPrevious), "a shared ctrl is shown once")

	require.NoError(t, Apply(map[string][]string{
		"records.copy": {"ctrl+s", "ctrl+o"},
		"table.top":    {"left", "right"},
	}))
	assert.Equal(t, "C-s/o", Hint(RecordsCopy))
	assert.Equal(t, "F2", Hint(RecordsEndConsume))
	assert.Equal(t, "←/→", Hint(TableTop))
}

func TestHints(t *testing.T) {
	t.Cleanup(Reset)
	Reset()

	assert.Equal(t, "", Hints(), "no actions, no hint")
	assert.Equal(t, "C-←/h/C-→/l", Hints(TabsPrevious, TabsNext))

	require.NoError(t, Apply(map[string][]string{"records.copy": {}}))
	assert.Equal(t, "F2", Hints(RecordsCopy, RecordsEndConsume), "an unbound action is left out")
	assert.Equal(t, "F2", Hints(RecordsEndConsume, RecordsCopy), "no dangling separator")
	assert.Equal(t, "", Hints(RecordsCopy), "empty when none is bound")
}
