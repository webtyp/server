package httpd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"webtyp.com/router"
)

func gatedServer(t *testing.T, gate *requestGate, release <-chan struct{}) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	r := NewRouter(mux).(*httpRouter)
	r.gate = gate
	r.PublicAsset("/work", func(ctx router.Context) { <-release; ctx.WriteStatus(http.StatusOK) })
	r.Stream("/events", func(s router.Streamer) {
		s.Flush()
		select {
		case <-release:
		case <-s.Done():
		}
	}).Public()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestRequestGate_FullQueueAnswers503WithRetryAfter(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	srv := gatedServer(t, newRequestGate(1, 0, time.Second), release)
	go http.Get(srv.URL + "/work") // takes the only slot and waits on release
	time.Sleep(50 * time.Millisecond)
	resp, err := http.Get(srv.URL + "/work")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get(router.HeaderRetryAfter) != "2" {
		t.Fatalf("got %d Retry-After %q, want 503 and 2", resp.StatusCode, resp.Header.Get(router.HeaderRetryAfter))
	}
}

func TestRequestGate_ExtraRequestWaitsForAFreeSlot(t *testing.T) {
	gate := newRequestGate(1, 1, time.Second)
	if !gate.enter(context.Background()) {
		t.Fatal("first enter should succeed")
	}
	done := make(chan bool, 1)
	go func() {
		done <- gate.enter(context.Background())
	}()
	time.Sleep(20 * time.Millisecond)
	select {
	case <-done:
		t.Fatal("second enter should be waiting")
	default:
	}
	start := time.Now()
	gate.leave()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("second enter should succeed after leave")
		}
		if time.Since(start) >= 100*time.Millisecond {
			t.Fatalf("took too long after leave: %v", time.Since(start))
		}
		gate.leave()
	case <-time.After(200 * time.Millisecond):
		t.Fatal("second enter timed out")
	}
}

func TestRequestGate_GivesUpAfterLongestWait(t *testing.T) {
	gate := newRequestGate(1, 1, 20*time.Millisecond)
	if !gate.enter(context.Background()) {
		t.Fatal("first enter should succeed")
	}
	defer gate.leave()
	start := time.Now()
	if gate.enter(context.Background()) {
		gate.leave()
		t.Fatal("second enter should give up after longestWait")
	}
	if elapsed := time.Since(start); elapsed < 15*time.Millisecond || elapsed > 100*time.Millisecond {
		t.Fatalf("elapsed = %v, want ~20ms", elapsed)
	}
}

func TestRequestGate_StreamsDoNotUseASlot(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	srv := gatedServer(t, newRequestGate(1, 0, time.Second), release)
	respStream, err := http.Get(srv.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer respStream.Body.Close()

	done := make(chan int, 1)
	go func() {
		r, err := http.Get(srv.URL + "/work")
		if err != nil {
			done <- 0
			return
		}
		r.Body.Close()
		done <- r.StatusCode
	}()
	time.Sleep(50 * time.Millisecond)
	closeRelease := func() {
		// already deferred, but let /work finish first
	}
	_ = closeRelease
	// /work should not have returned 503; it is waiting on release, not rejected by the gate.
	select {
	case code := <-done:
		if code == http.StatusServiceUnavailable {
			t.Fatalf("/work got 503 while only stream was open")
		}
	default:
	}
}

func TestRequestGate_BurstStaysUp(t *testing.T) {
	baseGoroutines := runtime.NumGoroutine()
	mux := http.NewServeMux()
	r := NewRouter(mux).(*httpRouter)
	r.gate = newRequestGate(4, 16, time.Second)
	r.PublicAsset("/work", func(ctx router.Context) {
		time.Sleep(5 * time.Millisecond)
		ctx.WriteStatus(http.StatusOK)
	})
	streamCtx, cancelStreams := context.WithCancel(context.Background())
	defer cancelStreams()
	r.Stream("/events", func(s router.Streamer) {
		s.Flush()
		select {
		case <-streamCtx.Done():
		case <-s.Done():
		}
	}).Public()

	srv := httptest.NewServer(mux)
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 64}}

	var okCount atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 300; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, _ := http.NewRequestWithContext(streamCtx, http.MethodGet, srv.URL+"/events", nil)
			resp, err := client.Do(req)
			if err == nil {
				resp.Body.Close()
			}
		}()
	}
	for i := 0; i < 300; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := client.Get(srv.URL + "/work")
			if err != nil {
				t.Errorf("/work err: %v", err)
				return
			}
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				okCount.Add(1)
			} else if resp.StatusCode != http.StatusServiceUnavailable {
				t.Errorf("/work status = %d, want 200 or 503", resp.StatusCode)
			}
		}()
	}

	cancelStreams()
	wg.Wait()
	client.CloseIdleConnections()
	srv.Close()

	if okCount.Load() < 4 {
		t.Fatalf("okCount = %d, want >= 4", okCount.Load())
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if diff := runtime.NumGoroutine() - baseGoroutines; diff <= 20 && diff >= -20 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("goroutines = %d, base = %d (diff > 20)", runtime.NumGoroutine(), baseGoroutines)
}
