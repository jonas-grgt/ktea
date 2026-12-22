package topics_page

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/tests"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

func TestDoubleClickConsumesTheTopic(t *testing.T) {
	page, _ := New(kadmin.NewMockKadmin(), tabs.NewMockTopicsTabNavigator())
	page.Update(kadmin.TopicsListedMsg{Topics: []kadmin.ListedTopic{
		{Name: "orders", PartitionCount: 1, Replicas: 1},
		{Name: "payments", PartitionCount: 1, Replicas: 1},
	}})
	ktx := tests.NewKontext()
	screen := tests.Screen(t, page.View(ktx, tests.Renderer))

	assert.Nil(t, page.Update(tests.Click(t, screen, "payments")), "the first click selects")
	screen = tests.Screen(t, page.View(ktx, tests.Renderer))
	msgs := tests.ExecuteBatchCmd(page.Update(tests.Click(t, screen, "payments")))
	require.Contains(t, msgs, ktable.RowActivatedMsg{})

	msgs = tests.ExecuteBatchCmd(page.Update(ktable.RowActivatedMsg{}))

	require.Len(t, msgs, 1)
	require.IsType(t, tabs.ToConsumePageCalledMsg{}, msgs[0])
	assert.Equal(t, "payments", msgs[0].(tabs.ToConsumePageCalledMsg).Details.ReadDetails.TopicName)
}
