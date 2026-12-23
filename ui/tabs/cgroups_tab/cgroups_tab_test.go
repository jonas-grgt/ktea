package cgroups_tab

import (
	"errors"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/lagmon"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func newRegistry() *lagmon.Registry {
	return lagmon.NewRegistry("cluster", kadmin.NewMockKadmin(), lagmon.Options{})
}

type MockConsumerGroupOffsetLister struct{}

func (m *MockConsumerGroupOffsetLister) ListOffsets(_ string) tea.Msg {
	return nil
}

type MockConsumerGroupLister struct{}

func (m *MockConsumerGroupLister) ListCGroups() tea.Msg {
	return nil
}

type MockConsumerGroupDeleter struct{}

func (m *MockConsumerGroupDeleter) DeleteCGroup(name string) tea.Msg {
	return nil
}

func TestGroupsTab(t *testing.T) {
	t.Run("List consumer groups", func(t *testing.T) {
		groupsTab, _ := New(&MockConsumerGroupLister{}, &MockConsumerGroupDeleter{}, &MockConsumerGroupOffsetLister{}, kadmin.NewMockKadmin(), newRegistry(), statusbar.New())

		groupsTab.Update(kadmin.ConsumerGroupsListedMsg{
			ConsumerGroups: []*kadmin.ConsumerGroup{
				{
					Name: "Group1",
					Members: []kadmin.GroupMember{
						{
							MemberId:   "Group1Id1",
							ClientId:   "Group1ClientId1",
							ClientHost: "127.0.0.1",
						},
					},
				},
				{
					Name:    "Group2",
					Members: nil,
				},
			},
		})

		ktx := tests.NewKontext(tests.WithConfig(&config.Config{
			Clusters: []config.Cluster{
				{
					Name:             "PRD",
					BootstrapServers: []string{"localhost:9092"},
					SASLConfig: config.SASLConfig{
						AuthMethod: config.AuthMethodNone,
					},
				},
			},
		}))
		render := ansi.Strip(groupsTab.View(ktx, tests.Renderer))

		assert.Contains(t, render, "Group1")
		assert.Contains(t, render, "Group2")

		t.Run("Refresh resets table", func(t *testing.T) {
			groupsTab.Update(kadmin.ConsumerGroupsListedMsg{
				ConsumerGroups: []*kadmin.ConsumerGroup{
					{
						Name: "Group1",
						Members: []kadmin.GroupMember{
							{
								MemberId:   "Group1Id1",
								ClientId:   "Group1ClientId1",
								ClientHost: "127.0.0.1",
							},
						},
					},
					{
						Name:    "Group2",
						Members: nil,
					},
				},
			})

			ktx := tests.NewKontext(tests.WithConfig(&config.Config{
				Clusters: []config.Cluster{
					{
						Name:             "PRD",
						BootstrapServers: []string{"localhost:9092"},
						SASLConfig: config.SASLConfig{
							AuthMethod: config.AuthMethodNone,
						},
					},
				},
			}))
			render = ansi.Strip(groupsTab.View(ktx, tests.Renderer))

			g1Count := strings.Count(render, "Group1")
			g2Count := strings.Count(render, "Group2")

			assert.Equal(t, 1, g1Count)
			assert.Equal(t, 1, g2Count)
		})
	})

}

func TestGroupListingReachesGroupsPageWhileOffsetsPageIsActive(t *testing.T) {
	ktx := tests.NewKontext()

	t.Run("listed groups", func(t *testing.T) {
		groupsTab, _ := New(&MockConsumerGroupLister{}, &MockConsumerGroupDeleter{}, &MockConsumerGroupOffsetLister{}, kadmin.NewMockKadmin(), newRegistry(), statusbar.New())
		groupsTab.ToCGroupTopicsPage("some-group")

		groupsTab.Update(kadmin.ConsumerGroupsListedMsg{ConsumerGroups: []*kadmin.ConsumerGroup{{Name: "Group1"}}})

		groupsTab.ToCGroupsPage()
		render := ansi.Strip(groupsTab.View(ktx, tests.Renderer))
		assert.Contains(t, render, "Group1")
		assert.NotContains(t, render, "Loading")
	})

	t.Run("listing error", func(t *testing.T) {
		groupsTab, _ := New(&MockConsumerGroupLister{}, &MockConsumerGroupDeleter{}, &MockConsumerGroupOffsetLister{}, kadmin.NewMockKadmin(), newRegistry(), statusbar.New())
		groupsTab.ToCGroupTopicsPage("some-group")

		groupsTab.Update(kadmin.ConsumerGroupListingErrorMsg{Err: errors.New("cluster unreachable")})

		groupsTab.ToCGroupsPage()
		assert.Contains(t, ansi.Strip(groupsTab.View(ktx, tests.Renderer)), "cluster unreachable")
	})
}

type startingOffsetLister struct{}

func (startingOffsetLister) ListOffsets(string) tea.Msg {
	return kadmin.OffsetListingStartedMsg{
		Err:     make(chan error, 1),
		Offsets: make(chan []kadmin.TopicPartitionOffset, 1),
	}
}

// Open the offsets of group A, go back while they load and open group B: A's result must not show under B.
func TestOffsetsOfAnotherGroupAreIgnored(t *testing.T) {
	ktx := tests.NewKontext()
	groupsTab, _ := New(&MockConsumerGroupLister{}, &MockConsumerGroupDeleter{}, startingOffsetLister{}, kadmin.NewMockKadmin(), newRegistry(), statusbar.New())

	startedA := groupsTab.ToCGroupTopicsPage("group-a")().(kadmin.OffsetListingStartedMsg)
	groupsTab.Update(startedA)
	groupsTab.ToCGroupsPage()
	startedB := groupsTab.ToCGroupTopicsPage("group-b")().(kadmin.OffsetListingStartedMsg)
	groupsTab.Update(startedB)

	startedA.Offsets <- []kadmin.TopicPartitionOffset{{Topic: "topic-of-a"}}
	groupsTab.Update(startedA.AwaitCompletion())
	startedA.Err <- errors.New("late error of a")
	groupsTab.Update(startedA.AwaitCompletion())

	render := ansi.Strip(groupsTab.View(ktx, tests.Renderer))
	assert.NotContains(t, render, "topic-of-a")
	assert.NotContains(t, render, "late error of a")

	startedB.Offsets <- []kadmin.TopicPartitionOffset{{Topic: "topic-of-b"}}
	groupsTab.Update(startedB.AwaitCompletion())
	assert.Contains(t, ansi.Strip(groupsTab.View(ktx, tests.Renderer)), "topic-of-b")
}

type inspectingResetter struct {
	kadmin.Kadmin
	result chan kadmin.GroupInspectedMsg
}

func (r inspectingResetter) InspectGroup(string) tea.Msg {
	return kadmin.GroupInspectionStartedMsg{Result: r.result}
}

// The result of the reset page arrives while another tab is on screen, main routes it to this tab.
func TestResetResultsReachTheResetPage(t *testing.T) {
	ktx := tests.NewKontext()
	ktx.AvailableHeight = 30
	resetter := inspectingResetter{kadmin.NewMockKadmin(), make(chan kadmin.GroupInspectedMsg, 1)}
	bar := statusbar.New()
	groupsTab, _ := New(&MockConsumerGroupLister{}, &MockConsumerGroupDeleter{}, &MockConsumerGroupOffsetLister{}, resetter, newRegistry(), bar)
	var started tea.Msg
	for _, msg := range tests.ExecuteBatchCmd(groupsTab.ToCGroupResetPage("grp", "")) {
		if _, ok := msg.(kadmin.GroupInspectionStartedMsg); ok {
			started = msg
		}
	}
	// sets the status bar, as the key that opens the page does
	groupsTab.Update(ui.RegainedFocusMsg{})
	await := groupsTab.Update(started)

	resetter.result <- kadmin.GroupInspectedMsg{Group: kadmin.GroupDescription{State: kadmin.GroupStateStable}}
	groupsTab.Update(await())

	assert.Contains(t, ansi.Strip(groupsTab.View(ktx, tests.Renderer)), "Reset blocked")
}
