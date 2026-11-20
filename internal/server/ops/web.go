// Package ops serves the liveness and readiness probes on their own listener.
//
// /healthz answers 200 while the process serves HTTP. /readyz answers 200 only
// while every tracked server is listening and shutdown has not begun, and 503
// otherwise: before the servers are up, when one of them has stopped, and from
// the moment a shutdown is requested.
package ops

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-sphere/sphere/server/httpz"
	sphereops "github.com/go-sphere/sphere/server/ops"
)

// ReadyzPath is the path of the readiness endpoint.
const ReadyzPath = "/readyz"

// Probe is the readiness state shared by the servers that report to it, the
// ops listener that publishes it, and the shutdown hook that withdraws it. A
// nil *Probe is valid: Track is a no-op and Ready reports false. It is safe
// for concurrent use.
type Probe struct {
	mu       sync.Mutex
	checks   []func() bool
	drain    time.Duration
	stopping atomic.Bool
}

// NewProbe returns a Probe that is not ready until a server is tracked and
// running.
func NewProbe() *Probe {
	return &Probe{}
}

// Track adds a server to readiness: running is polled on every probe request
// and must report whether the server is listening.
func (p *Probe) Track(running func() bool) {
	if p == nil || running == nil {
		return
	}
	p.mu.Lock()
	p.checks = append(p.checks, running)
	p.mu.Unlock()
}

// Ready reports whether every tracked server is running and shutdown has not
// begun. With nothing tracked it reports false.
func (p *Probe) Ready() bool {
	if p == nil || p.stopping.Load() {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.checks) == 0 {
		return false
	}
	for _, running := range p.checks {
		if !running() {
			return false
		}
	}
	return true
}

// BeginShutdown makes Ready report false for good, then waits the configured
// drain time or until ctx ends, whichever is first. Register it with
// boot.AddBeforeStop: the servers keep serving during the wait, so requests a
// load balancer still routes here are answered while it reacts to the 503.
func (p *Probe) BeginShutdown(ctx context.Context) error {
	if p == nil {
		return nil
	}
	p.stopping.Store(true)
	p.mu.Lock()
	drain := p.drain
	p.mu.Unlock()
	if drain <= 0 {
		return nil
	}
	timer := time.NewTimer(drain)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
	return nil
}

func (p *Probe) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		status, body := http.StatusOK, "ok"
		if !p.Ready() {
			status, body = http.StatusServiceUnavailable, "not ready"
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(body))
		}
	})
}

// Web is the ops listener as a task.Task.
type Web struct {
	config Config
	srv    *http.Server
	bound  atomic.Pointer[string]
}

// NewWebServer returns the ops listener for probe and hands probe the drain
// time from conf. The application runs it only when Enabled reports true.
func NewWebServer(conf Config, probe *Probe) *Web {
	if probe != nil {
		probe.mu.Lock()
		probe.drain = time.Duration(conf.DrainSeconds) * time.Second
		probe.mu.Unlock()
	}
	mux := http.NewServeMux()
	mux.Handle(sphereops.HealthzPath, sphereops.HealthzHandler())
	mux.Handle(ReadyzPath, probe.handler())
	return &Web{
		config: conf,
		srv: &http.Server{
			Handler:           mux,
			ReadHeaderTimeout: 10 * time.Second,
		},
	}
}

// Enabled reports whether an address is configured.
func (w *Web) Enabled() bool {
	return w.config.Address != ""
}

func (w *Web) Identifier() string {
	return "ops"
}

// Addr returns the address the listener is bound to, or "" before Start has
// bound it.
func (w *Web) Addr() string {
	if a := w.bound.Load(); a != nil {
		return *a
	}
	return ""
}

// Start binds the listener and serves until Stop.
func (w *Web) Start(context.Context) error {
	ln, err := net.Listen("tcp", w.config.Address)
	if err != nil {
		return err
	}
	addr := ln.Addr().String()
	w.bound.Store(&addr)
	if err := w.srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (w *Web) Stop(ctx context.Context) error {
	return httpz.StopServer(ctx, w.srv)
}
