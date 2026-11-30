package httpd_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"webtyp.com/router"
	"webtyp.com/router/security"
	"webtyp.com/server/httpd"
)

// endless is a request body that never ends: a server that reads it whole never answers.
type endless struct{}

func (endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'a'
	}
	return len(p), nil
}

func bodyLimitServer(t *testing.T, policy security.Policy) (http.Handler, *bool) {
	t.Helper()
	ran := new(bool)
	srv := httpd.New(httpd.Config{SecurityPolicy: policy})
	srv.Router().Post("/echo", func(ctx router.Context) {
		*ran = true
		ctx.Write(ctx.Body())
	}).Public()
	h, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	return h, ran
}

// A client sending a body without end cannot fill the server's memory: the read stops at the cap and the answer is
// 413 before any handler runs (SECURITY A4).
func TestBodyLimit_EndlessBodyIs413(t *testing.T) {
	h, ran := bodyLimitServer(t, security.Policy{})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/echo", endless{}))
	if w.Code != http.StatusRequestEntityTooLarge || *ran {
		t.Fatalf("endless body = %d (handler ran: %v), want 413 without the handler", w.Code, *ran)
	}
}

// A body within the cap reaches the handler whole; an app that raises the cap for uploads gets it.
func TestBodyLimit_WithinCapReachesHandlerWhole(t *testing.T) {
	h, _ := bodyLimitServer(t, security.Policy{})
	body := strings.Repeat("x", security.DefaultMaxRequestBytes)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/echo", strings.NewReader(body)))
	if w.Code != http.StatusOK || w.Body.Len() != len(body) {
		t.Fatalf("body at the cap = %d with %d bytes back, want 200 with %d", w.Code, w.Body.Len(), len(body))
	}

	big := bytes.Repeat([]byte("y"), 3<<20)
	h, _ = bodyLimitServer(t, security.Policy{}.MaxRequestBytes(4<<20))
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "/echo", bytes.NewReader(big)))
	if w.Code != http.StatusOK || w.Body.Len() != len(big) {
		t.Fatalf("3 MiB with a 4 MiB cap = %d with %d bytes back, want 200 with all", w.Code, w.Body.Len())
	}
}

