// smoke is a post-deploy check for a running Volo API (staging or production).
//
// It walks the real request path - health, CORS, device registration, an authenticated
// voice command, history, settings, suggestions - so it fails if the database,
// migrations, Redis, JWT or CORS configuration is broken, not just if the process is up.
//
// Usage:
//
//	go run ./cmd/smoke -url https://api-staging.example.com \
//	    -origin chrome-extension://pabajllokeehmijokaoflbbfibfmhiga -wait 90s
//
// Exit code 0 = all checks passed, 1 = at least one failed, 2 = bad usage.
// It creates one throw-away anonymous device user per run (test data, clearly named).
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type smoke struct {
	base   string
	origin string
	client *http.Client
	token  string
	// deviceID is the anonymous device to register. Empty = a fresh one per run (post-deploy checks);
	// scheduled monitoring passes a fixed id so it does not create a new device every run.
	deviceID string
	failed   int
	poll     time.Duration // health poll interval
}

func main() {
	url := flag.String("url", "", "API base URL (required), e.g. https://api-staging.example.com")
	origin := flag.String("origin", "", "browser Origin to test CORS with (e.g. chrome-extension://<id>); empty skips CORS checks")
	wait := flag.Duration("wait", 0, "wait up to this long for /api/health to become healthy (use right after a deploy)")
	timeout := flag.Duration("timeout", 10*time.Second, "per-request timeout")
	deviceID := flag.String("device-id", "", "register this fixed anonymous device id instead of a new one each run (use for scheduled monitoring)")
	allowWildcard := flag.Bool("allow-wildcard-cors", false, "do not fail when the API answers Access-Control-Allow-Origin: *")
	flag.Parse()

	if *url == "" {
		fmt.Fprintln(os.Stderr, "-url is required")
		os.Exit(2)
	}
	s := &smoke{
		base:     strings.TrimRight(*url, "/"),
		origin:   *origin,
		client:   &http.Client{Timeout: *timeout},
		poll:     3 * time.Second,
		deviceID: *deviceID,
	}

	fmt.Printf("Smoke test: %s\n\n", s.base)
	if !s.waitHealthy(*wait) {
		os.Exit(1)
	}
	s.run(*allowWildcard)

	if s.failed > 0 {
		fmt.Printf("\nFAIL: %d check(s) failed\n", s.failed)
		os.Exit(1)
	}
	fmt.Println("\nPASS: all checks passed")
}

func (s *smoke) pass(name string) { fmt.Printf("  PASS  %s\n", name) }
func (s *smoke) fail(name, why string) {
	s.failed++
	fmt.Printf("  FAIL  %s: %s\n", name, why)
}

// waitHealthy polls /api/health until it returns 200 or the wait expires.
func (s *smoke) waitHealthy(wait time.Duration) bool {
	deadline := time.Now().Add(wait)
	var lastErr string
	for {
		status, _, err := s.do("GET", "/api/health", "", nil, nil)
		switch {
		case err != nil:
			lastErr = err.Error()
		case status == http.StatusOK:
			s.pass("GET /api/health -> 200")
			return true
		default:
			lastErr = fmt.Sprintf("HTTP %d", status)
		}
		if time.Now().After(deadline) {
			s.fail("GET /api/health", lastErr)
			return false
		}
		time.Sleep(s.poll)
	}
}

func (s *smoke) run(allowWildcard bool) {
	if s.origin != "" {
		s.checkCORS(allowWildcard)
	}

	// Auth: anonymous device registration (exercises Postgres writes + JWT signing).
	deviceID := s.deviceID
	if deviceID == "" {
		deviceID = fmt.Sprintf("smoke-%d", time.Now().UnixNano())
	}
	status, body, err := s.do("POST", "/api/v1/auth/device", "",
		map[string]string{"device_id": deviceID, "device_name": "smoke-test", "platform": "smoke"}, nil)
	var reg struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	switch {
	case err != nil:
		s.fail("POST /auth/device", err.Error())
	case status != http.StatusCreated && status != http.StatusOK:
		s.fail("POST /auth/device", fmt.Sprintf("HTTP %d: %s", status, trunc(body)))
	case json.Unmarshal(body, &reg) != nil || reg.Data.Token == "":
		s.fail("POST /auth/device", "no token in response")
	default:
		s.token = reg.Data.Token
		s.pass("POST /auth/device -> token issued")
	}
	if s.token == "" {
		fmt.Println("  (skipping authenticated checks: no token)")
		return
	}

	// Authenticated routes must reject missing/invalid tokens.
	if st, _, err := s.do("POST", "/api/v1/command", "", map[string]string{"transcript": "x"}, nil); err != nil {
		s.fail("POST /command without token", err.Error())
	} else if st != http.StatusUnauthorized {
		s.fail("POST /command without token", fmt.Sprintf("want 401, got %d", st))
	} else {
		s.pass("POST /command without token -> 401")
	}
	if st, _, err := s.do("GET", "/api/v1/history", "not-a-real-token", nil, nil); err != nil {
		s.fail("GET /history with bad token", err.Error())
	} else if st != http.StatusUnauthorized {
		s.fail("GET /history with bad token", fmt.Sprintf("want 401, got %d", st))
	} else {
		s.pass("GET /history with bad token -> 401")
	}

	// A real voice command: intent parser + DB insert.
	const transcript = "open youtube play lofi"
	status, body, err = s.do("POST", "/api/v1/command", s.token, map[string]any{
		"transcript": transcript,
		"context":    map[string]string{"current_url": "https://example.com", "timestamp": time.Now().UTC().Format(time.RFC3339)},
	}, nil)
	var cmd struct {
		Data struct {
			Action     string  `json:"action"`
			Confidence float64 `json:"confidence"`
		} `json:"data"`
	}
	switch {
	case err != nil:
		s.fail("POST /command", err.Error())
	// The API answers 201 Created (it records the command); accept 200 too.
	case status != http.StatusOK && status != http.StatusCreated:
		s.fail("POST /command", fmt.Sprintf("HTTP %d: %s", status, trunc(body)))
	case json.Unmarshal(body, &cmd) != nil || cmd.Data.Action != "open-and-play":
		s.fail("POST /command", fmt.Sprintf("want action open-and-play, got %q (%s)", cmd.Data.Action, trunc(body)))
	default:
		s.pass(fmt.Sprintf("POST /command -> %s (confidence %.2f)", cmd.Data.Action, cmd.Data.Confidence))
	}

	// The command must be readable back (proves the write really hit Postgres).
	status, body, err = s.do("GET", "/api/v1/history?page=1&page_size=10", s.token, nil, nil)
	var hist struct {
		Data struct {
			Commands []struct {
				Transcript string `json:"transcript"`
			} `json:"commands"`
		} `json:"data"`
	}
	switch {
	case err != nil:
		s.fail("GET /history", err.Error())
	case status != http.StatusOK:
		s.fail("GET /history", fmt.Sprintf("HTTP %d: %s", status, trunc(body)))
	case json.Unmarshal(body, &hist) != nil:
		s.fail("GET /history", "invalid JSON")
	default:
		found := false
		for _, c := range hist.Data.Commands {
			if c.Transcript == transcript {
				found = true
			}
		}
		if found {
			s.pass("GET /history -> contains the command just sent")
		} else {
			s.fail("GET /history", "command not found in history (write lost?)")
		}
	}

	s.checkSettingsRoundTrip()
	s.checkClearHistory()

	for _, path := range []string{"/api/v1/settings", "/api/v1/suggestions", "/api/v1/macros"} {
		st, b, err := s.do("GET", path, s.token, nil, nil)
		switch {
		case err != nil:
			s.fail("GET "+path, err.Error())
		case st != http.StatusOK:
			s.fail("GET "+path, fmt.Sprintf("HTTP %d: %s", st, trunc(b)))
		default:
			s.pass("GET " + path + " -> 200")
		}
	}
}

// checkClearHistory deletes the smoke device's history, so scheduled runs do not pile up rows,
// and proves the clear endpoint works.
func (s *smoke) checkClearHistory() {
	status, body, err := s.do("DELETE", "/api/v1/history", s.token, nil, nil)
	switch {
	case err != nil:
		s.fail("DELETE /history", err.Error())
	case status != http.StatusOK:
		s.fail("DELETE /history", fmt.Sprintf("HTTP %d: %s", status, trunc(body)))
	default:
		s.pass("DELETE /history -> cleared")
	}
}

// checkSettingsRoundTrip writes settings and reads them back. It exists because a missing
// users.settings column (no migration created it) made /settings return 500 on a fresh
// database while every other check passed.
func (s *smoke) checkSettingsRoundTrip() {
	status, body, err := s.do("PUT", "/api/v1/settings", s.token,
		map[string]string{"mic_mode": "once", "language": "de-AT"}, nil)
	switch {
	case err != nil:
		s.fail("PUT /settings", err.Error())
		return
	case status != http.StatusOK:
		s.fail("PUT /settings", fmt.Sprintf("HTTP %d: %s", status, trunc(body)))
		return
	}

	status, body, err = s.do("GET", "/api/v1/settings", s.token, nil, nil)
	var got struct {
		Data struct {
			MicMode  string `json:"mic_mode"`
			Language string `json:"language"`
		} `json:"data"`
	}
	switch {
	case err != nil:
		s.fail("GET /settings after PUT", err.Error())
	case status != http.StatusOK:
		s.fail("GET /settings after PUT", fmt.Sprintf("HTTP %d: %s", status, trunc(body)))
	case json.Unmarshal(body, &got) != nil:
		s.fail("GET /settings after PUT", "invalid JSON")
	case got.Data.MicMode != "once" || got.Data.Language != "de-AT":
		s.fail("GET /settings after PUT", fmt.Sprintf("saved settings not returned: %s", trunc(body)))
	default:
		s.pass("PUT then GET /settings -> round trip")
	}
}

// checkCORS verifies the allow-listed origin is accepted and an unknown one is not.
func (s *smoke) checkCORS(allowWildcard bool) {
	preflight := func(origin string) (string, int, error) {
		st, _, hdr, err := s.doRaw("OPTIONS", "/api/v1/command", "", nil, map[string]string{
			"Origin":                         origin,
			"Access-Control-Request-Method":  "POST",
			"Access-Control-Request-Headers": "authorization,content-type",
		})
		return hdr.Get("Access-Control-Allow-Origin"), st, err
	}

	got, st, err := preflight(s.origin)
	switch {
	case err != nil:
		s.fail("CORS preflight (allowed origin)", err.Error())
	case st != http.StatusNoContent && st != http.StatusOK:
		s.fail("CORS preflight (allowed origin)", fmt.Sprintf("HTTP %d", st))
	case got == "*" && !allowWildcard:
		s.fail("CORS", "API answers Access-Control-Allow-Origin: * (set VOLO_CORS_ORIGINS to explicit origins, or pass -allow-wildcard-cors)")
	case got != s.origin && got != "*":
		s.fail("CORS preflight (allowed origin)", fmt.Sprintf("Access-Control-Allow-Origin = %q, want %q (is the origin in VOLO_CORS_ORIGINS?)", got, s.origin))
	default:
		s.pass("CORS preflight accepts " + s.origin)
	}

	const evil = "https://evil.example.invalid"
	got, _, err = preflight(evil)
	switch {
	case err != nil:
		s.fail("CORS preflight (unknown origin)", err.Error())
	case got == evil:
		s.fail("CORS", "API reflects an unknown origin")
	case got == "*" && !allowWildcard:
		s.fail("CORS", "wildcard CORS lets any site call the API from a browser")
	default:
		s.pass("CORS rejects unknown origin")
	}
}

func (s *smoke) do(method, path, token string, body any, extra map[string]string) (int, []byte, error) {
	st, b, _, err := s.doRaw(method, path, token, body, extra)
	return st, b, err
}

func (s *smoke) doRaw(method, path, token string, body any, extra map[string]string) (int, []byte, http.Header, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, s.base+path, rd)
	if err != nil {
		return 0, nil, http.Header{}, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if s.origin != "" && extra["Origin"] == "" && method != "OPTIONS" {
		req.Header.Set("Origin", s.origin)
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, nil, http.Header{}, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data, resp.Header, nil
}

func trunc(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 160 {
		return s[:160] + "..."
	}
	return s
}
