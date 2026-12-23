package main

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/lagmon"
	"github.com/jonas-grgt/ktea/ui/pages/clusters_page"
)

func twoClusters() config.IO {
	return config.NewInMemoryConfigIO(&config.Config{
		Clusters: []config.Cluster{
			{Name: "cluster-a", Color: "#808080", Active: true, BootstrapServers: []string{":19092"}},
			{Name: "cluster-b", Color: "#808080", BootstrapServers: []string{":29092"}},
		},
		LagMonitor: config.LagMonitor{Interval: 30 * time.Second, MaxPoints: 10},
	})
}

// monitorsStoppedOnClose records whether the monitors of its cluster had stopped when it was closed.
type monitorsStoppedOnClose struct {
	kadmin.MockKadmin
	model *Model
	// monitors is the registry of the cluster of this admin, set once it is created
	monitors       *lagmon.Registry
	stoppedOnClose bool
	closed         bool
}

func (k *monitorsStoppedOnClose) Close() error {
	k.closed = true
	k.stoppedOnClose = k.model.lagMonitors != k.monitors && len(k.monitors.List()) == 0
	return nil
}

func TestClusterSwitchStopsTheLagMonitors(t *testing.T) {
	disableNerdFonts := true
	io := twoClusters()
	var admins []*monitorsStoppedOnClose
	var model *Model
	instantiator := func(*config.Cluster) (kadmin.Kadmin, error) {
		ka := &monitorsStoppedOnClose{model: model}
		admins = append(admins, ka)
		return ka, nil
	}
	model = NewModel(&disableNerdFonts, instantiator, io)

	model.Update(config.LoadedMsg{Config: config.New(io)})
	clusterA := model.lagMonitors
	require.NotNil(t, clusterA)
	admins[0].monitors = clusterA
	assert.Equal(t, 30*time.Second, clusterA.Interval(), "the interval of the config is used")
	monitorA, err := clusterA.Start(clusterA.Key("group", ""))
	require.NoError(t, err)
	assert.Equal(t, lagmon.SeriesKey{Cluster: "cluster-a", Group: "group"}, monitorA.Key())

	clusterB := model.ktx.Config().SwitchCluster("cluster-b")
	model.Update(clusters_page.ClusterSwitchedMsg{Cluster: clusterB})

	assert.True(t, admins[0].closed)
	assert.True(t, admins[0].stoppedOnClose, "the monitors stop before the connections of their cluster close")
	select {
	case <-monitorA.Done():
	default:
		t.Fatal("the monitor of the previous cluster still runs")
	}
	_, err = clusterA.Start(clusterA.Key("group", ""))
	assert.ErrorIs(t, err, lagmon.ErrStopped)

	require.NotNil(t, model.lagMonitors)
	assert.NotSame(t, clusterA, model.lagMonitors)
	assert.Empty(t, model.lagMonitors.List(), "the new cluster starts without monitors")
	assert.False(t, model.lagMonitors.Has(model.lagMonitors.Key("group", "")))
}

func TestQuitStopsTheLagMonitors(t *testing.T) {
	disableNerdFonts := true
	io := twoClusters()
	model := NewModel(&disableNerdFonts, func(*config.Cluster) (kadmin.Kadmin, error) { return &kadmin.MockKadmin{}, nil }, io)
	model.Update(config.LoadedMsg{Config: config.New(io)})
	registry := model.lagMonitors
	monitor, err := registry.Start(registry.Key("group", ""))
	require.NoError(t, err)

	_, cmd := model.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})

	assert.Equal(t, tea.QuitMsg{}, cmd())
	select {
	case <-monitor.Done():
	default:
		t.Fatal("the monitor still runs")
	}
	assert.Nil(t, model.lagMonitors)
}
