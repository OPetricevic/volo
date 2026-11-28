package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeAPI mimics the two endpoints the load tester uses.
func fakeAPI(commandStatus int) (*httptest.Server, *atomic.Int64, *atomic.Int64) {
	var registered, commands atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/device", func(w http.ResponseWriter, r *http.Request) {
		registered.Add(1)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"token": "tok"}})
	})
	mux.HandleFunc("/api/v1/command", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		commands.Add(1)
		w.WriteHeader(commandStatus)
	})
	return httptest.NewServer(mux), &registered, &commands
}

func TestRunHappyPath(t *testing.T) {
	srv, registered, commands := fakeAPI(http.StatusOK)
	defer srv.Close()

	rep := run(config{BaseURL: srv.URL, Users: 10, Duration: 300 * time.Millisecond, Think: 20 * time.Millisecond, Timeout: time.Second, Seed: 1})

	if registered.Load() != 10 {
		t.Fatalf("registered %d users, want 10", registered.Load())
	}
	if rep.Requests == 0 || int64(rep.Requests) != commands.Load() {
		t.Fatalf("requests=%d server saw %d", rep.Requests, commands.Load())
	}
	if rep.StatusCounts[200] != rep.Requests || rep.NetErrors != 0 || rep.SetupFailed != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.errorRate() != 0 {
		t.Fatalf("error rate = %v", rep.errorRate())
	}
	if rep.P95 < rep.P50 || rep.Max < rep.P99 {
		t.Fatalf("percentiles not ordered: %+v", rep)
	}
}

func TestErrorRateCounts5xxButNot429(t *testing.T) {
	r := report{Requests: 10, StatusCounts: map[int]int{200: 5, 429: 3, 503: 2}}
	if got := r.errorRate(); got != 0.2 {
		t.Fatalf("errorRate = %v, want 0.2 (only 5xx)", got)
	}
	r = report{Requests: 10, NetErrors: 1, StatusCounts: map[int]int{200: 9}}
	if got := r.errorRate(); got != 0.1 {
		t.Fatalf("errorRate with net errors = %v, want 0.1", got)
	}
	if got := (report{}).errorRate(); got != 1 {
		t.Fatalf("no requests must count as failure, got %v", got)
	}
}

func TestRunSetupFailureWhenServerDown(t *testing.T) {
	srv, _, _ := fakeAPI(http.StatusOK)
	url := srv.URL
	srv.Close() // nothing listening

	rep := run(config{BaseURL: url, Users: 3, Duration: 100 * time.Millisecond, Think: 10 * time.Millisecond, Timeout: 200 * time.Millisecond, Seed: 1})
	if rep.SetupFailed != 3 || rep.Requests != 0 {
		t.Fatalf("want 3 setup failures / 0 requests, got %+v", rep)
	}
	if rep.errorRate() != 1 {
		t.Fatalf("down server must fail the gate")
	}
}

func TestPercentile(t *testing.T) {
	var d []time.Duration
	for i := 1; i <= 100; i++ {
		d = append(d, time.Duration(i)*time.Millisecond)
	}
	for p, want := range map[float64]time.Duration{0.50: 50 * time.Millisecond, 0.95: 95 * time.Millisecond, 0.99: 99 * time.Millisecond, 1.0: 100 * time.Millisecond} {
		if got := percentile(d, p); got != want {
			t.Errorf("p%v = %v, want %v", p, got, want)
		}
	}
	if percentile(nil, 0.5) != 0 {
		t.Error("empty slice must return 0")
	}
}

func TestReportPrint(t *testing.T) {
	var sb strings.Builder
	report{Users: 2, Requests: 4, StatusCounts: map[int]int{200: 3, 429: 1}, RPS: 4}.print(&sb)
	out := sb.String()
	for _, want := range []string{"HTTP 200:  3", "HTTP 429:  1", "Latency:", "Error rate:"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}
