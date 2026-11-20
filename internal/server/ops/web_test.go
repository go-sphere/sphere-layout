package ops

import (
	"context"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func TestProbeReady(t *testing.T) {
	var nilProbe *Probe
	nilProbe.Track(func() bool { return true })
	if nilProbe.Ready() {
		t.Error("nil probe reports ready")
	}
	if err := nilProbe.BeginShutdown(t.Context()); err != nil {
		t.Errorf("nil probe BeginShutdown = %v", err)
	}

	probe := NewProbe()
	if probe.Ready() {
		t.Error("probe with nothing tracked reports ready")
	}
	var a, b atomic.Bool
	probe.Track(a.Load)
	probe.Track(b.Load)
	a.Store(true)
	if probe.Ready() {
		t.Error("ready while one tracked server is not running")
	}
	b.Store(true)
	if !probe.Ready() {
		t.Error("not ready although every tracked server is running")
	}
	if err := probe.BeginShutdown(t.Context()); err != nil {
		t.Fatalf("BeginShutdown = %v", err)
	}
	if probe.Ready() {
		t.Error("ready after shutdown began")
	}
}

// TestBeginShutdownDrain pins that the hook withdraws readiness before it
// waits, waits the configured time, and gives up the wait when its context
// ends.
func TestBeginShutdownDrain(t *testing.T) {
	probe := NewProbe()
	probe.Track(func() bool { return true })
	NewWebServer(Config{DrainSeconds: 1}, probe)

	done := make(chan struct{})
	start := time.Now()
	go func() {
		_ = probe.BeginShutdown(context.Background())
		close(done)
	}()
	deadline := time.Now().Add(500 * time.Millisecond)
	for probe.Ready() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if probe.Ready() {
		t.Fatal("still ready while the drain wait is running")
	}
	select {
	case <-done:
		t.Fatalf("BeginShutdown returned after %v, want it to wait about 1s", time.Since(start))
	case <-time.After(300 * time.Millisecond):
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("BeginShutdown did not return after the drain time")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start = time.Now()
	if err := probe.BeginShutdown(ctx); err != nil {
		t.Fatalf("BeginShutdown = %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("BeginShutdown took %v with a cancelled context, want it to return at once", elapsed)
	}
}

func TestWebServesProbes(t *testing.T) {
	probe := NewProbe()
	var running atomic.Bool
	probe.Track(running.Load)
	web := NewWebServer(Config{Address: "127.0.0.1:0"}, probe)
	if !web.Enabled() {
		t.Fatal("Enabled = false with an address")
	}
	if NewWebServer(Config{}, probe).Enabled() {
		t.Fatal("Enabled = true without an address")
	}

	startErr := make(chan error, 1)
	go func() { startErr <- web.Start(t.Context()) }()
	deadline := time.Now().Add(2 * time.Second)
	for web.Addr() == "" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if web.Addr() == "" {
		t.Fatal("listener did not bind")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := web.Stop(ctx); err != nil {
			t.Errorf("Stop = %v", err)
		}
		if err := <-startErr; err != nil {
			t.Errorf("Start = %v, want nil after Stop", err)
		}
	})

	get := func(path string) (int, string) {
		t.Helper()
		resp, err := http.Get("http://" + web.Addr() + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		return resp.StatusCode, string(body)
	}

	if status, _ := get("/healthz"); status != http.StatusOK {
		t.Errorf("/healthz = %d, want 200", status)
	}
	if status, body := get(ReadyzPath); status != http.StatusServiceUnavailable || body != "not ready" {
		t.Errorf("/readyz before the server runs = %d %q, want 503 not ready", status, body)
	}
	running.Store(true)
	if status, body := get(ReadyzPath); status != http.StatusOK || body != "ok" {
		t.Errorf("/readyz while running = %d %q, want 200 ok", status, body)
	}
	if err := probe.BeginShutdown(t.Context()); err != nil {
		t.Fatalf("BeginShutdown = %v", err)
	}
	if status, _ := get(ReadyzPath); status != http.StatusServiceUnavailable {
		t.Errorf("/readyz after shutdown began = %d, want 503", status)
	}
	if status, _ := get("/healthz"); status != http.StatusOK {
		t.Errorf("/healthz after shutdown began = %d, want 200", status)
	}

	resp, err := http.Post("http://"+web.Addr()+ReadyzPath, "text/plain", nil)
	if err != nil {
		t.Fatalf("POST /readyz: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST /readyz = %d, want 405", resp.StatusCode)
	}
}

func TestConfigValidate(t *testing.T) {
	for _, seconds := range []int{0, MaxDrainSeconds} {
		if err := (Config{DrainSeconds: seconds}).Validate(); err != nil {
			t.Errorf("DrainSeconds %d: %v", seconds, err)
		}
	}
	for _, seconds := range []int{-1, MaxDrainSeconds + 1} {
		if err := (Config{DrainSeconds: seconds}).Validate(); err == nil {
			t.Errorf("DrainSeconds %d: want an error", seconds)
		}
	}
}
