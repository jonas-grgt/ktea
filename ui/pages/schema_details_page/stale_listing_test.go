package schema_details_page

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

type startingSchemaLister struct{}

func (startingSchemaLister) ListVersions(subject string, _ []int) tea.Msg {
	return sradmin.NewSchemaListingStarted(sradmin.Schema{Id: "1", Value: `{"subject":"` + subject + `"}`, Version: 1})
}

func TestListingIsTagged(t *testing.T) {
	_, cmd := New(startingSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{Name: "orders", Versions: []int{1}}, clipper.NewMock(), tabs.NewMockSrTabNavigator())
	require.NotNil(t, cmd)
	started, ok := cmd().(sradmin.SchemaListingStarted)
	require.True(t, ok)
	assert.NotZero(t, started.ReqID)
}

func TestIgnoresSchemasOfAnotherPage(t *testing.T) {
	_, cmdA := New(startingSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{Name: "subject-a", Versions: []int{1}}, clipper.NewMock(), tabs.NewMockSrTabNavigator())
	pageB, cmdB := New(startingSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{Name: "subject-b", Versions: []int{1}}, clipper.NewMock(), tabs.NewMockSrTabNavigator())
	startedA := cmdA().(sradmin.SchemaListingStarted)
	startedB := cmdB().(sradmin.SchemaListingStarted)
	pageB.Update(startedB)

	// page A's listing is delivered to page B, as the tab forwards to the active page
	await := pageB.Update(startedA)
	require.NotNil(t, await, "the stale listing is still awaited")
	for _, msg := range tests.ExecuteBatchCmd(await) {
		pageB.Update(msg)
	}
	assert.Nil(t, pageB.schemas)

	pageB.Update(startedB.AwaitCompletion())
	render := ansi.Strip(pageB.View(tests.NewKontext(), tests.Renderer))
	assert.Contains(t, render, "subject-b")
	assert.NotContains(t, render, "subject-a")
}
