package httpd

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"webtyp.com/pwa"
	"webtyp.com/router"
	"webtyp.com/securityevent"
)

func (s *Server) wrapWithBatteries(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Create a proxy ResponseWriter to catch 404
		rec := newStatusRecorder(w)

		handler.ServeHTTP(rec, r)

		if rec.notFound && !rec.wroteHeader {
			// The 404 we swallowed left its headers behind: drop them before anyone
			// else writes a response.
			rec.discardSuppressed()

			// Try dynamic fallbacks from PublicDir routes
			s.router.mu.RLock()
			routes := make([]*httpRoute, len(s.router.routes))
			copy(routes, s.router.routes)
			s.router.mu.RUnlock()

			for _, route := range routes {
				if route.info.Dir == "" {
					continue
				}

				prefix := route.info.Path
				if !strings.HasPrefix(r.URL.Path, prefix) {
					continue
				}

				relPath := strings.TrimPrefix(r.URL.Path, prefix)
				fullPath := filepath.Join(route.info.Dir, filepath.Clean(relPath))

				// Path traversal protection
				absDir, err := filepath.Abs(route.info.Dir)
				if err != nil {
					continue
				}
				absPath, err := filepath.Abs(fullPath)
				if err != nil {
					continue
				}
				rel, err := filepath.Rel(absDir, absPath)
				if err != nil || strings.HasPrefix(rel, "..") {
					continue
				}

				info, err := os.Stat(fullPath)
				shouldServe := false
				if err == nil && !info.IsDir() {
					shouldServe = true
				} else if err == nil && info.IsDir() {
					indexPath := filepath.Join(fullPath, "index.html")
					if _, err := os.Stat(indexPath); err == nil {
						fullPath = indexPath
						shouldServe = true
					}
				}

				// /app/ is where every sign-in sends a new session (auth.PathAfterLogin); an app without public
				// pages has its shell at "/" and no app/ folder, so /app/ is sent there — see shell.go.
				if !shouldServe && isShellAtRoot(absDir, r.URL.Path) {
					http.Redirect(w, r, shellFallbackPath, http.StatusFound)
					return
				}

				if shouldServe {
					// The application shell is the one file under PublicDir that is
					// not public, and the root landing page is the one file a session
					// should not stay on — see shell.go.
					if s.routeBySession(w, r, absDir, fullPath) {
						return
					}
					// Cache policy from the one contract the compiler also follows
					// (webtyp.com/pwa): content-hashed names are immutable, large
					// artifacts are never HTTP-cached, everything else revalidates.
					// In development NoCache already forbids caching altogether.
					if !s.config.NoCache {
						w.Header().Set(headerCacheControl, pwa.CacheControl(r.URL.Path))
					}
					// Serve the file directly using the original response writer.
					// wrapWithGlobalBatteries (applied in Handler()) will handle compression.
					http.ServeFile(w, r, fullPath)
					return
				}
			}

			// If still not found, send the original 404
			w.WriteHeader(http.StatusNotFound)
			if rec.buf.Len() > 0 {
				w.Write(rec.buf.Bytes())
			} else {
				w.Write([]byte("404 page not found\n"))
			}
		}
	})
}

func (s *Server) wrapWithGlobalBatteries(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := func(ctx router.Context) {
			hctx := ctx.(*httpContext)
			if len(hctx.body) > 0 {
				r.Body = io.NopCloser(bytes.NewReader(hctx.body))
			}
			handler.ServeHTTP(hctx.w, r)
		}
		if s.config.NoCache {
			h = NoCache(h)
		}
		if s.config.Gzip {
			h = Gzip(h)
		}
		policy := s.effectiveSecurityPolicy()
		h = policy.Middleware()(h)
		hctx := &httpContext{w: w, r: r}
		if !s.readBody(hctx, policy.RequestByteLimit()) {
			return
		}
		h(hctx)
	})
}

// readBody reads the request body once, never past limit: a body over it answers 413 (and is reported) before any
// middleware or handler runs, a body that cannot be read answers 400 — a handler never sees a truncated body. The
// bytes stay in hctx, so every later Body() reads them from memory. false = the answer was written.
func (s *Server) readBody(hctx *httpContext, limit int64) bool {
	if hctx.r.Body == nil || hctx.r.Body == http.NoBody {
		return true
	}
	body, err := io.ReadAll(http.MaxBytesReader(hctx.w, hctx.r.Body, limit))
	var tooBig *http.MaxBytesError
	switch {
	case err == nil:
		hctx.once.Do(func() { hctx.body = body })
		return true
	case errors.As(err, &tooBig):
		if s.hasReporter() {
			_ = s.config.Report.Report(securityevent.Event{Kind: securityevent.RequestTooLarge, IP: hctx.r.RemoteAddr})
		}
		hctx.w.WriteHeader(http.StatusRequestEntityTooLarge)
	default:
		hctx.w.WriteHeader(http.StatusBadRequest)
	}
	return false
}

// statusRecorder swallows a 404 so a PublicDir fallback can answer instead.
//
// Swallowing the STATUS is not enough: http.NotFound already wrote its own headers
// into the shared header map ("Content-Type: text/plain", "X-Content-Type-Options:
// nosniff") before calling WriteHeader(404). http.ServeFile then honours the
// Content-Type it finds and never corrects it, so every file in web/public shipped
// as text/plain — the browser printed index.html as text inside a <pre> and ignored
// the stylesheet. A suppressed response must leave nothing behind, so the recorder
// snapshots the headers and restores them when it discards the 404. Deleting the two
// headers we happen to know about would just move the trap one header along.
type statusRecorder struct {
	http.ResponseWriter
	notFound    bool
	wroteHeader bool
	snapshot    http.Header // headers as they were before the wrapped handler ran
	buf         bytes.Buffer
}

func newStatusRecorder(w http.ResponseWriter) *statusRecorder {
	return &statusRecorder{ResponseWriter: w, snapshot: w.Header().Clone()}
}

// discardSuppressed undoes every header written by the response we swallowed.
func (r *statusRecorder) discardSuppressed() {
	h := r.Header()
	for k := range h {
		delete(h, k)
	}
	for k, v := range r.snapshot {
		h[k] = v
	}
}

func (r *statusRecorder) WriteHeader(status int) {
	if status == http.StatusNotFound && !r.wroteHeader {
		r.notFound = true
		return
	}
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.notFound && !r.wroteHeader {
		return r.buf.Write(b)
	}
	r.wroteHeader = true
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Flush() {
	if r.notFound && !r.wroteHeader {
		r.wroteHeader = true
		r.ResponseWriter.WriteHeader(http.StatusNotFound)
		if r.buf.Len() > 0 {
			r.ResponseWriter.Write(r.buf.Bytes())
			r.buf.Reset()
		}
	}
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
