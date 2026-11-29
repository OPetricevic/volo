package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/volo/volo-api/internal/middleware"
)

const extOrigin = "chrome-extension://pabajllokeehmijokaoflbbfibfmhiga"

// fakeAPI is a minimal stand-in for the Volo API: the REAL CORS middleware wrapped
// around handlers that follow the documented contract. Knobs inject failures.
type fakeAPI struct {
	cors           []string // VOLO_CORS_ORIGINS
	wrongAction    bool
	dropHistory    bool
	healthyAfter   int32 // health returns 503 until this many calls were made
	healthCalls    atomic.Int32
	noAuthEnforce  bool
	brokenSettings bool // /settings answers 500 (like the missing-column bug)
	settings       map[string]string
	history        []string
}

func (f *fakeAPI) handler() http.Handler {
	mux := http.NewServeMux()
	write := func(w http.ResponseWriter, code int, v any) {
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(v)
	}
	authed := func(r *http.Request) bool {
		return f.noAuthEnforce || r.Header.Get("Authorization") == "Bearer good-token"
	}

	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		if f.healthCalls.Add(1) <= f.healthyAfter {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		write(w, 200, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("/api/v1/auth/device", func(w http.ResponseWriter, r *http.Request) {
		write(w, 201, map[string]any{"data": map[string]any{"token": "good-token"}})
	})
	mux.HandleFunc("/api/v1/command", func(w http.ResponseWriter, r *http.Request) {
		if !authed(r) {
			write(w, 401, map[string]any{"error": "unauthorized"})
			return
		}
		var req struct {
			Transcript string `json:"transcript"`
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &req)
		f.history = append(f.history, req.Transcript)
		action := "open-and-play"
		if f.wrongAction {
			action = "search"
		}
		write(w, 201, map[string]any{"data": map[string]any{"action": action, "confidence": 0.9}})
	})
	mux.HandleFunc("/api/v1/history", func(w http.ResponseWriter, r *http.Request) {
		if !authed(r) {
			write(w, 401, map[string]any{"error": "unauthorized"})
			return
		}
		if r.Method == http.MethodDelete {
			f.history = nil
			write(w, 200, map[string]any{"data": map[string]string{"status": "cleared"}})
			return
		}
		cmds := []map[string]string{}
		if !f.dropHistory {
			for _, t := range f.history {
				cmds = append(cmds, map[string]string{"transcript": t})
			}
		}
		write(w, 200, map[string]any{"data": map[string]any{"commands": cmds}})
	})
	mux.HandleFunc("/api/v1/settings", func(w http.ResponseWriter, r *http.Request) {
		if !authed(r) {
			write(w, 401, nil)
			return
		}
		if f.brokenSettings {
			write(w, 500, map[string]any{"error": map[string]any{"code": "SETTINGS_FETCH_FAILED"}})
			return
		}
		if f.settings == nil {
			f.settings = map[string]string{"mic_mode": "always", "language": "en-US"}
		}
		if r.Method == http.MethodPut {
			var in map[string]string
			b, _ := io.ReadAll(r.Body)
			json.Unmarshal(b, &in)
			for k, v := range in {
				f.settings[k] = v
			}
		}
		write(w, 200, map[string]any{"data": f.settings})
	})
	for _, p := range []string{"/api/v1/suggestions", "/api/v1/macros"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			if !authed(r) {
				write(w, 401, nil)
				return
			}
			write(w, 200, map[string]any{"data": map[string]any{}})
		})
	}
	return middleware.CORS(f.cors)(mux)
}

func newSmoke(t *testing.T, f *fakeAPI, origin string) *smoke {
	t.Helper()
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	return &smoke{base: srv.URL, origin: origin, client: &http.Client{Timeout: 2 * time.Second}, poll: 10 * time.Millisecond}
}

func TestHappyPathPasses(t *testing.T) {
	s := newSmoke(t, &fakeAPI{cors: []string{extOrigin}}, extOrigin)
	if !s.waitHealthy(time.Second) {
		t.Fatal("health failed")
	}
	s.run(false)
	if s.failed != 0 {
		t.Fatalf("%d checks failed on a healthy API", s.failed)
	}
	if s.token == "" {
		t.Fatal("no token captured")
	}
}

func TestWaitsForHealthThenPasses(t *testing.T) {
	f := &fakeAPI{cors: []string{extOrigin}, healthyAfter: 3}
	s := newSmoke(t, f, extOrigin)
	if !s.waitHealthy(2 * time.Second) {
		t.Fatalf("should have become healthy after retries; calls=%d", f.healthCalls.Load())
	}
	if f.healthCalls.Load() < 4 {
		t.Fatalf("expected retries, got %d health calls", f.healthCalls.Load())
	}
}

func TestNeverHealthyFails(t *testing.T) {
	s := newSmoke(t, &fakeAPI{healthyAfter: 1 << 20}, "")
	if s.waitHealthy(100 * time.Millisecond) {
		t.Fatal("should not report healthy")
	}
	if s.failed != 1 {
		t.Fatalf("failed=%d, want 1", s.failed)
	}
}

func TestDetectsWrongIntent(t *testing.T) {
	s := newSmoke(t, &fakeAPI{cors: []string{"*"}, wrongAction: true}, "")
	s.run(true)
	if s.failed == 0 {
		t.Fatal("wrong action must fail the smoke test")
	}
}

func TestDetectsBrokenSettings(t *testing.T) {
	s := newSmoke(t, &fakeAPI{cors: []string{"*"}, brokenSettings: true}, "")
	s.run(true)
	if s.failed < 2 { // PUT /settings and the plain GET /settings both fail
		t.Fatalf("a 500 from /settings must fail the smoke test, failed=%d", s.failed)
	}
}

func TestDetectsLostWrite(t *testing.T) {
	s := newSmoke(t, &fakeAPI{cors: []string{"*"}, dropHistory: true}, "")
	s.run(true)
	if s.failed == 0 {
		t.Fatal("command missing from history must fail")
	}
}

func TestDetectsMissingAuthEnforcement(t *testing.T) {
	s := newSmoke(t, &fakeAPI{cors: []string{"*"}, noAuthEnforce: true}, "")
	s.run(true)
	if s.failed == 0 {
		t.Fatal("API accepting unauthenticated calls must fail")
	}
}

func TestWildcardCORSFailsUnlessAllowed(t *testing.T) {
	s := newSmoke(t, &fakeAPI{cors: []string{"*"}}, extOrigin)
	s.checkCORS(false)
	if s.failed == 0 {
		t.Fatal("wildcard CORS must fail by default")
	}
	s = newSmoke(t, &fakeAPI{cors: []string{"*"}}, extOrigin)
	s.checkCORS(true)
	if s.failed != 0 {
		t.Fatalf("wildcard CORS should pass with -allow-wildcard-cors, failed=%d", s.failed)
	}
}

func TestOriginNotInAllowListFails(t *testing.T) {
	// API only allows a different origin -> our extension would be blocked in the browser.
	s := newSmoke(t, &fakeAPI{cors: []string{"https://app.example.com"}}, extOrigin)
	s.checkCORS(false)
	if s.failed == 0 {
		t.Fatal("extension origin missing from the allow-list must fail")
	}
	if !strings.Contains(strings.ToLower(extOrigin), "chrome-extension") {
		t.Fatal("test setup")
	}
}

func TestTrunc(t *testing.T) {
	if got := trunc([]byte(strings.Repeat("a", 500))); len(got) != 163 {
		t.Fatalf("len=%d", len(got))
	}
	if trunc([]byte("  hi \n")) != "hi" {
		t.Fatal("trim")
	}
}
