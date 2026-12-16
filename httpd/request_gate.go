package httpd

import (
	"context"
	"net/http"
	"time"

	"webtyp.com/device"
	"webtyp.com/router"
)

const (
	waitingPerWorking  = 4                // up to four requests wait for each one working
	longestWaitInQueue = 10 * time.Second // a request that waited this long gets the busy answer
	retryAfterSeconds  = "2"
	msgServerBusy      = "The server is busy. Try again in a few seconds."
)

// requestGate lets at most cap(working) requests run at once; up to cap(waiting) more wait their turn, each at
// most longestWait. Streams never pass through it: an open SSE connection is an idle goroutine, not work.
type requestGate struct {
	working     chan struct{}
	waiting     chan struct{}
	longestWait time.Duration
}

func newRequestGate(working, waiting int, longestWait time.Duration) *requestGate {
	return &requestGate{working: make(chan struct{}, working), waiting: make(chan struct{}, waiting), longestWait: longestWait}
}

// gateForThisMachine is the gate every httpd router uses; its size comes from the machine (D26), never from config.
func gateForThisMachine() *requestGate {
	n := device.ServerRequestsAtOnce()
	return newRequestGate(n, n*waitingPerWorking, longestWaitInQueue)
}

// enter answers true when the request may run (the caller then calls leave) and false when there is no room.
func (g *requestGate) enter(ctx context.Context) bool {
	select {
	case g.working <- struct{}{}:
		return true
	default:
	}
	select {
	case g.waiting <- struct{}{}:
	default:
		return false
	}
	defer func() { <-g.waiting }()
	timer := time.NewTimer(g.longestWait)
	defer timer.Stop()
	select {
	case g.working <- struct{}{}:
		return true
	case <-timer.C:
		return false
	case <-ctx.Done():
		return false
	}
}

func (g *requestGate) leave() { <-g.working }

// answerBusy is the answer when the gate has no room: 503 and when to come back.
func answerBusy(w http.ResponseWriter) {
	w.Header().Set(router.HeaderRetryAfter, retryAfterSeconds)
	http.Error(w, msgServerBusy, http.StatusServiceUnavailable)
}
