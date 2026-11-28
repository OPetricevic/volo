// loadtest simulates concurrent Volo users against a running API.
//
// Each virtual user registers an anonymous device (POST /api/v1/auth/device), then
// repeatedly sends voice commands (POST /api/v1/command) until the duration ends.
// The API rate-limits each user to 60 requests/minute, so the default think time
// (1.1s) keeps a user just under the limit; lower it with -think to test the limiter.
//
// Usage:
//
//	go run ./cmd/loadtest -url http://localhost:8080 -users 100 -duration 30s
//
// Exit code is 1 if the error rate (network errors + 5xx) exceeds -max-error-rate
// or p95 latency exceeds -max-p95, so it can gate a deploy.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

var transcripts = []string{
	"search react hooks",
	"open youtube play lofi",
	"go to github",
	"open spotify play jazz",
	"search golang concurrency",
	"close tab",
	"open reddit",
	"search weather vienna",
}

type config struct {
	BaseURL  string
	Users    int
	Duration time.Duration
	Think    time.Duration
	Timeout  time.Duration
	Seed     int64
}

type sample struct {
	status  int // 0 = network error
	latency time.Duration
}

type report struct {
	Users        int
	Duration     time.Duration
	Requests     int
	StatusCounts map[int]int
	NetErrors    int
	P50, P95     time.Duration
	P99, Max     time.Duration
	RPS          float64
	SetupFailed  int
}

// errorRate counts network errors and 5xx responses; 4xx (including 429) are the
// API behaving as designed and are reported separately.
func (r report) errorRate() float64 {
	if r.Requests == 0 {
		return 1
	}
	bad := r.NetErrors
	for code, n := range r.StatusCounts {
		if code >= 500 {
			bad += n
		}
	}
	return float64(bad) / float64(r.Requests)
}

func main() {
	var cfg config
	var maxErr float64
	var maxP95 time.Duration
	flag.StringVar(&cfg.BaseURL, "url", "http://localhost:8080", "API base URL")
	flag.IntVar(&cfg.Users, "users", 100, "concurrent virtual users")
	flag.DurationVar(&cfg.Duration, "duration", 30*time.Second, "test duration")
	flag.DurationVar(&cfg.Think, "think", 1100*time.Millisecond, "pause between a user's requests")
	flag.DurationVar(&cfg.Timeout, "timeout", 10*time.Second, "per-request timeout")
	flag.Int64Var(&cfg.Seed, "seed", time.Now().UnixNano(), "random seed (device ids, transcript choice)")
	flag.Float64Var(&maxErr, "max-error-rate", 0.01, "fail if (network errors + 5xx) / requests exceeds this")
	flag.DurationVar(&maxP95, "max-p95", 500*time.Millisecond, "fail if p95 latency exceeds this")
	flag.Parse()

	if cfg.Users < 1 || cfg.Duration <= 0 {
		fmt.Fprintln(os.Stderr, "users must be >= 1 and duration > 0")
		os.Exit(2)
	}

	fmt.Printf("Load test: %d users, %s, think %s -> %s\n", cfg.Users, cfg.Duration, cfg.Think, cfg.BaseURL)
	rep := run(cfg)
	rep.print(os.Stdout)

	failed := false
	if rep.errorRate() > maxErr {
		fmt.Printf("FAIL: error rate %.2f%% > %.2f%%\n", rep.errorRate()*100, maxErr*100)
		failed = true
	}
	if rep.P95 > maxP95 {
		fmt.Printf("FAIL: p95 %s > %s\n", rep.P95, maxP95)
		failed = true
	}
	if failed {
		os.Exit(1)
	}
	fmt.Println("PASS")
}

func run(cfg config) report {
	client := &http.Client{
		Timeout: cfg.Timeout,
		Transport: &http.Transport{
			MaxIdleConns:        cfg.Users * 2,
			MaxIdleConnsPerHost: cfg.Users * 2,
		},
	}
	base := strings.TrimRight(cfg.BaseURL, "/")

	var (
		mu          sync.Mutex
		samples     []sample
		setupFailed int
		wg          sync.WaitGroup
	)
	start := time.Now()
	deadline := start.Add(cfg.Duration)

	for u := 0; u < cfg.Users; u++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			rng := rand.New(rand.NewSource(cfg.Seed + int64(id)))

			token, err := registerDevice(client, base, fmt.Sprintf("loadtest-%d-%d", cfg.Seed, id))
			if err != nil {
				mu.Lock()
				setupFailed++
				mu.Unlock()
				return
			}

			// Stagger starts so 100 users do not hit the API in the same millisecond.
			time.Sleep(time.Duration(rng.Int63n(int64(cfg.Think) + 1)))

			var local []sample
			for time.Now().Before(deadline) {
				local = append(local, sendCommand(client, base, token, transcripts[rng.Intn(len(transcripts))]))
				time.Sleep(cfg.Think)
			}
			mu.Lock()
			samples = append(samples, local...)
			mu.Unlock()
		}(u)
	}
	wg.Wait()

	return summarize(samples, cfg, time.Since(start), setupFailed)
}

func registerDevice(c *http.Client, base, deviceID string) (string, error) {
	body, _ := json.Marshal(map[string]string{
		"device_id":   deviceID,
		"device_name": "loadtest",
		"platform":    "loadtest",
	})
	resp, err := c.Post(base+"/api/v1/auth/device", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("register: HTTP %d", resp.StatusCode)
	}
	var out struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &out); err != nil || out.Data.Token == "" {
		return "", fmt.Errorf("register: no token in response")
	}
	return out.Data.Token, nil
}

func sendCommand(c *http.Client, base, token, transcript string) sample {
	body, _ := json.Marshal(map[string]any{
		"transcript": transcript,
		"context":    map[string]string{"current_url": "https://google.com", "timestamp": time.Now().UTC().Format(time.RFC3339)},
	})
	req, _ := http.NewRequest(http.MethodPost, base+"/api/v1/command", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	t0 := time.Now()
	resp, err := c.Do(req)
	lat := time.Since(t0)
	if err != nil {
		return sample{status: 0, latency: lat}
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return sample{status: resp.StatusCode, latency: lat}
}

func summarize(samples []sample, cfg config, elapsed time.Duration, setupFailed int) report {
	r := report{
		Users:        cfg.Users,
		Duration:     elapsed,
		Requests:     len(samples),
		StatusCounts: map[int]int{},
		SetupFailed:  setupFailed,
	}
	lats := make([]time.Duration, 0, len(samples))
	for _, s := range samples {
		if s.status == 0 {
			r.NetErrors++
		} else {
			r.StatusCounts[s.status]++
		}
		lats = append(lats, s.latency)
	}
	sort.Slice(lats, func(i, j int) bool { return lats[i] < lats[j] })
	r.P50 = percentile(lats, 0.50)
	r.P95 = percentile(lats, 0.95)
	r.P99 = percentile(lats, 0.99)
	if n := len(lats); n > 0 {
		r.Max = lats[n-1]
	}
	if elapsed > 0 {
		r.RPS = float64(len(samples)) / elapsed.Seconds()
	}
	return r
}

// percentile uses nearest-rank on a sorted slice.
func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(p*float64(len(sorted))+0.9999999) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func (r report) print(w io.Writer) {
	fmt.Fprintf(w, "\nRequests:   %d in %s (%.1f req/s)\n", r.Requests, r.Duration.Round(time.Millisecond), r.RPS)
	if r.SetupFailed > 0 {
		fmt.Fprintf(w, "Setup:      %d of %d users failed to register\n", r.SetupFailed, r.Users)
	}
	codes := make([]int, 0, len(r.StatusCounts))
	for c := range r.StatusCounts {
		codes = append(codes, c)
	}
	sort.Ints(codes)
	for _, c := range codes {
		fmt.Fprintf(w, "  HTTP %d:  %d\n", c, r.StatusCounts[c])
	}
	if r.NetErrors > 0 {
		fmt.Fprintf(w, "  network errors/timeouts: %d\n", r.NetErrors)
	}
	fmt.Fprintf(w, "Latency:    p50 %s  p95 %s  p99 %s  max %s\n",
		r.P50.Round(time.Millisecond), r.P95.Round(time.Millisecond), r.P99.Round(time.Millisecond), r.Max.Round(time.Millisecond))
	fmt.Fprintf(w, "Error rate: %.2f%% (network errors + 5xx)\n", r.errorRate()*100)
}
