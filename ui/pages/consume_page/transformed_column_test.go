package consume_page

import (
	"testing"

	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/transformation"
	"github.com/jonas-grgt/ktea/ui/tabs"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransformedColumn(t *testing.T) {
	store := transformation.Store{Dir: t.TempDir()}
	_, err := store.Append("prd", "orders", "r1", transformation.Entry{Filter: `{kind: .reason}`})
	require.NoError(t, err)
	cfg := testConfig()
	page, _ := New(cfg, kadmin.NewMockKadmin(), nil, kadmin.ReadDetails{},
		&kadmin.ListedTopic{Name: "orders"}, false, tabs.NewMockTopicsTabNavigator())
	m := page.(*Model)
	m.SetTransformer(transformation.NewTransformer(store, "prd"), "orders")
	m.Update(kadmin.ConsumerRecordReceived{Records: []kadmin.ConsumerRecord{
		{Key: "first", Offset: 1, Payload: serdes.DesData{Value: `{"reason":"late"}`, RuleID: "r1"}},
	}})
	render := func() string { return ansi.Strip(m.View(tests.NewKontext(), tests.Renderer)) }

	assert.NotContains(t, render(), transformedColumnTitle, "the column is optional")

	m.Update(tests.Key('T'))

	assert.True(t, cfg.TransformedColumn, "the choice is saved")
	assert.Contains(t, render(), transformedColumnTitle)
	assert.Contains(t, render(), `{"kind":"late"}`)

	m.Update(tests.Key('T'))

	assert.NotContains(t, render(), transformedColumnTitle)
}
