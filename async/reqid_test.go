package async

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNextReqID(t *testing.T) {
	t.Run("never returns the untagged id", func(t *testing.T) {
		assert.NotZero(t, NextReqID())
	})

	t.Run("is unique across goroutines", func(t *testing.T) {
		const n = 1000
		ids := make(chan ReqID, n)
		var wg sync.WaitGroup
		for range n {
			wg.Go(func() { ids <- NextReqID() })
		}
		wg.Wait()
		close(ids)

		seen := map[ReqID]bool{}
		for id := range ids {
			assert.False(t, seen[id], "duplicate id %d", id)
			seen[id] = true
		}
	})
}

func TestTracker(t *testing.T) {
	t.Run("untagged is never stale", func(t *testing.T) {
		var tr Tracker
		assert.False(t, tr.Stale(0))
		tr.Start()
		assert.False(t, tr.Stale(0))
	})

	t.Run("the current request is not stale", func(t *testing.T) {
		var tr Tracker
		id := tr.Start()
		assert.False(t, tr.Stale(id))
		assert.Equal(t, id, tr.Current())
	})

	t.Run("an earlier request is stale once a new one started", func(t *testing.T) {
		var tr Tracker
		first := tr.Start()
		second := tr.Start()
		assert.True(t, tr.Stale(first))
		assert.False(t, tr.Stale(second))
	})

	t.Run("requests of another tracker are stale", func(t *testing.T) {
		var a, b Tracker
		idA := a.Start()
		b.Start()
		assert.True(t, b.Stale(idA))
	})

	t.Run("anything tagged is stale before a request started", func(t *testing.T) {
		var tr Tracker
		assert.True(t, tr.Stale(NextReqID()))
	})
}
