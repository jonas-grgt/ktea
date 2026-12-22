package main

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/ui/pages/clusters_page"
)

// listingKadmin starts listings whose outcome the test delivers.
type listingKadmin struct {
	kadmin.MockKadmin
}

func (*listingKadmin) ListTopics() tea.Msg {
	return kadmin.TopicListingStartedMsg{Err: make(chan error, 1), Topics: make(chan []kadmin.ListedTopic, 1)}
}

func (*listingKadmin) ListCGroups() tea.Msg {
	return kadmin.ConsumerGroupListingStartedMsg{Err: make(chan error, 1), ConsumerGroups: make(chan []*kadmin.ConsumerGroup, 1)}
}

// listings runs cmd like bubbletea does and returns the listings it started.
// Commands that do not return in time are left running.
func listings(t *testing.T, cmd tea.Cmd) (topics kadmin.TopicListingStartedMsg, groups kadmin.ConsumerGroupListingStartedMsg) {
	t.Helper()
	msgs := make(chan tea.Msg, 100)
	var run func(tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		go func() {
			msg := cmd()
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, c := range batch {
					run(c)
				}
				return
			}
			msgs <- msg
		}()
	}
	run(cmd)

	var gotTopics, gotGroups bool
	timeout := time.After(5 * time.Second)
	for !gotTopics || !gotGroups {
		select {
		case msg := <-msgs:
			switch msg := msg.(type) {
			case kadmin.TopicListingStartedMsg:
				topics, gotTopics = msg, true
			case kadmin.ConsumerGroupListingStartedMsg:
				groups, gotGroups = msg, true
			}
		case <-timeout:
			t.Fatal("the listings did not start")
		}
	}
	return topics, groups
}

// Switching clusters recreates the pages; listings of the previous cluster completing late
// must not show in the pages of the new cluster, where deleting would hit the new cluster.
func TestListingsOfThePreviousClusterAreIgnoredAfterSwitching(t *testing.T) {
	disableNerdFonts := true
	io := config.NewInMemoryConfigIO(&config.Config{Clusters: []config.Cluster{
		{Name: "cluster-a", Color: "#808080", Active: true, BootstrapServers: []string{":19092"}},
		{Name: "cluster-b", Color: "#808080", BootstrapServers: []string{":29092"}},
	}})
	instantiator := func(*config.Cluster) (kadmin.Kadmin, error) { return &listingKadmin{}, nil }
	model := NewModel(&disableNerdFonts, instantiator, io)

	_, cmd := model.Update(config.LoadedMsg{Config: config.New(io)})
	model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	topicsOfA, groupsOfA := listings(t, cmd)
	require.NotZero(t, topicsOfA.ReqID)
	require.NotZero(t, groupsOfA.ReqID)
	model.Update(topicsOfA)
	model.Update(groupsOfA)

	clusterB := model.ktx.Config().SwitchCluster("cluster-b")
	_, cmd = model.Update(clusters_page.ClusterSwitchedMsg{Cluster: clusterB})
	topicsOfB, groupsOfB := listings(t, cmd)
	model.Update(topicsOfB)
	model.Update(groupsOfB)

	topicsOfB.Topics <- []kadmin.ListedTopic{{Name: "topic-of-b", PartitionCount: 1}}
	model.Update(topicsOfB.AwaitTopicListCompletion())
	groupsOfB.ConsumerGroups <- []*kadmin.ConsumerGroup{{Name: "group-of-b"}}
	model.Update(groupsOfB.AwaitCompletion())

	// the listings of cluster A complete last
	topicsOfA.Topics <- []kadmin.ListedTopic{{Name: "topic-of-a", PartitionCount: 1}}
	model.Update(topicsOfA.AwaitTopicListCompletion())
	groupsOfA.ConsumerGroups <- []*kadmin.ConsumerGroup{{Name: "group-of-a"}}
	model.Update(groupsOfA.AwaitCompletion())

	model.tabCtrl = model.topicsTabCtrl
	topics := ansi.Strip(model.View().Content)
	assert.Contains(t, topics, "topic-of-b")
	assert.NotContains(t, topics, "topic-of-a")

	model.tabCtrl = model.cgroupsTabCtrl
	groups := ansi.Strip(model.View().Content)
	assert.Contains(t, groups, "group-of-b")
	assert.NotContains(t, groups, "group-of-a")
}
