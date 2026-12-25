package main

import (
	"errors"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/lagmon"
	"testing"

	"github.com/stretchr/testify/assert"
)

type closeRecordingKadmin struct {
	kadmin.MockKadmin
	closed bool
}

func (k *closeRecordingKadmin) Close() error {
	k.closed = true
	return nil
}

func TestRecreateAdminClients(t *testing.T) {
	var created []*closeRecordingKadmin
	var failNext bool
	instantiator := func(*config.Cluster) (kadmin.Kadmin, error) {
		if failNext {
			return nil, errors.New("unreachable")
		}
		ka := &closeRecordingKadmin{}
		created = append(created, ka)
		return ka, nil
	}
	m := &Model{kaInstantiator: instantiator, ktx: kontext.New(nil)}
	cluster := &config.Cluster{Name: "c"}

	assert.NoError(t, m.recreateAdminClients(cluster))
	assert.NoError(t, m.recreateAdminClients(cluster))
	assert.False(t, created[0].closed, "the previous connection is closed by releaseCluster, once its monitors stopped")
	assert.False(t, created[1].closed)

	failNext = true
	assert.Error(t, m.recreateAdminClients(cluster))
	assert.False(t, created[1].closed, "a failed switch keeps the working connection")
	assert.Same(t, created[1], m.ka)
}

func TestReleaseCluster(t *testing.T) {
	ka := &closeRecordingKadmin{}
	monitors := lagmon.NewRegistry("c", nil, lagmon.Options{})

	releaseCluster(monitors, ka)

	assert.True(t, ka.closed)
	_, err := monitors.Start(monitors.Key("g", ""))
	assert.ErrorIs(t, err, lagmon.ErrStopped, "the monitors are stopped")

	assert.NotPanics(t, func() { releaseCluster(nil, nil) })
}
