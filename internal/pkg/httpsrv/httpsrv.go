package httpsrv

import (
	"github.com/go-sphere/httpx"
	"github.com/go-sphere/sphere/log"
	"github.com/go-sphere/sphere/server/middleware/cors"
	"github.com/go-sphere/sphere/server/middleware/logger"
	"github.com/go-sphere/sphere/server/middleware/requestid"
	"github.com/go-sphere/sphere/server/middleware/stack"
)

// NewServer initializes and returns a new HTTP server engine configured with the specified address and middlewares.
// backend should be the process log backend so access logs and panic recovery
// share the same sinks (console/file and the dash log API).
//
// opts sets the timeouts, request body cap and trusted proxies; see Options.
// NewServer panics on an invalid trusted proxy, which Options.Validate reports.
//
// The engine-level middleware is sphere's standard stack (request ID, access
// log, panic recovery, in that order; see server/middleware/stack), so every
// response carries X-Request-ID and the log entries carry request_id. The ID
// is generated per request unless Options.TrustRequestID keeps a well-formed
// one sent by the caller. The access log leaves out the query string, which can
// carry tokens and personal data.
//
// The engine is the stdx adapter over plain net/http: it owns the
// *http.Server and implements httpx.TestRequester directly, so no wrapper is
// needed for in-process tests or for Stop. Engine.Stop drains with Shutdown
// and force-closes when the caller's context expires (httpx.Close, the same
// sequence httpz.StopServer performs).
func NewServer(name, addr string, backend log.Backend, opts Options) httpx.Engine {
	engine, _ := newEngine(addr, opts)
	// Without a log backend the stack writes no access log and reports panics
	// to stdio without a stack trace; a panicking handler still answers 500
	// instead of dropping the connection.
	stackOpts := []stack.Option{stack.WithoutRecoveryStack()}
	if backend != nil {
		lg := log.NewLogger(backend.With(log.WithAttrs(map[string]any{"module": name}), log.DisableCaller()))
		stackOpts = []stack.Option{
			stack.WithLogger(lg),
			stack.WithAccessLog(logger.WithoutQuery()),
		}
	}
	if !opts.TrustRequestID {
		stackOpts = append(stackOpts, stack.WithRequestID(requestid.WithAlwaysGenerate()))
	}
	// Engine scope rather than a group's: engine middleware also covers the
	// paths no route matched, and the access log and panic recovery must
	// cover 404s too.
	if err := stack.Apply(engine, stackOpts...); err != nil {
		// Only creating metric instruments can fail, and none are enabled here.
		panic(err)
	}
	return engine
}

// UseCORS attaches CORS middleware when origins is non-empty. Like the access
// log it is registered on the engine: a preflight for an unmatched path still
// needs the headers.
func UseCORS(engine httpx.Engine, origins []string) error {
	if len(origins) == 0 {
		return nil
	}
	mw, err := cors.NewCORS(cors.WithAllowOrigins(origins...))
	if err != nil {
		return err
	}
	engine.Use(mw)
	return nil
}
