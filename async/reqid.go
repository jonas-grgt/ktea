// Package async ties the result of asynchronous work to the request that started it.
//
// A page starting a request takes a new ReqID from its Tracker and tags the
// request's messages with it. When a result arrives, the page asks the Tracker
// whether it is still the request it wants, and drops it when it is not.
package async

import "sync/atomic"

// ReqID identifies a request. The zero value means untagged: a message
// without a ReqID is never considered stale.
type ReqID uint64

var lastReqID atomic.Uint64

// NextReqID returns a ReqID never returned before. The counter is global so
// that a page created later, for another cluster or target, can never mistake
// the result of an older page's request for one of its own.
func NextReqID() ReqID {
	return ReqID(lastReqID.Add(1))
}

// Tracker keeps the request a page currently waits for. It is used from the
// event loop only, so it needs no locking.
type Tracker struct {
	current ReqID
}

// Start makes a new request the current one and returns its ReqID. Results of
// earlier requests are stale from now on.
func (t *Tracker) Start() ReqID {
	t.current = NextReqID()
	return t.current
}

// Current returns the ReqID of the current request, 0 when none has been started.
func (t *Tracker) Current() ReqID {
	return t.current
}

// Stale reports whether id belongs to a request that is not the current one.
// An untagged id (0) is never stale.
func (t *Tracker) Stale(id ReqID) bool {
	return id != 0 && id != t.current
}
