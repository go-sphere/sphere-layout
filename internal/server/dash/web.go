package dash

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-sphere/httpx"
	dashv1 "github.com/go-sphere/sphere-layout/api/dash/v1"
	sharedv1 "github.com/go-sphere/sphere-layout/api/shared/v1"
	"github.com/go-sphere/sphere-layout/internal/pkg/httpsrv"
	"github.com/go-sphere/sphere-layout/internal/server/ops"
	"github.com/go-sphere/sphere-layout/internal/service/dash"
	"github.com/go-sphere/sphere-layout/internal/service/shared"
	"github.com/go-sphere/sphere/log"
	"github.com/go-sphere/sphere/server/auth/acl"
	"github.com/go-sphere/sphere/server/auth/authorizer"
	"github.com/go-sphere/sphere/server/auth/jwtauth"
	"github.com/go-sphere/sphere/server/httpz"
	"github.com/go-sphere/sphere/server/middleware/auth"
	"github.com/go-sphere/sphere/server/middleware/ratelimiter"
	"github.com/go-sphere/sphere/server/middleware/selector"
	"github.com/go-sphere/sphere/storage"
)

type Web struct {
	config    Config
	acl       *acl.ACL
	engine    httpx.Engine
	service   *dash.Service
	sharedSvc *shared.Service
	// endStreams ends the open SSE streams (the log tail), which Stop would
	// otherwise wait for until its deadline.
	endStreams context.CancelFunc
}

func NewWebServer(conf Config, storage storage.CDNStorage, service *dash.Service, logger log.Backend, probe *ops.Probe) *Web {
	engine := httpsrv.NewServer("dash", conf.HTTP.Address, logger, conf.HTTP.Options)
	probe.Track(engine.IsRunning)
	streams, endStreams := context.WithCancel(context.Background())
	engine.Use(httpz.WithStreamShutdown(streams))
	return &Web{
		config:     conf,
		acl:        acl.NewACL(),
		engine:     engine,
		service:    service,
		sharedSvc:  shared.NewService(storage, "dash"),
		endStreams: endStreams,
	}
}

func (w *Web) Identifier() string {
	return "dash"
}

func (w *Web) Start(ctx context.Context) error {
	jwtAuthorizer := jwtauth.NewJwtAuth[jwtauth.RBACClaims[int64]](w.config.AuthJWT)
	jwtRefresher := jwtauth.NewJwtAuth[jwtauth.RBACClaims[int64]](w.config.RefreshJWT)

	authMiddleware := auth.NewAuthMiddleware(
		authorizer.ParserFunc[int64, jwtauth.RBACClaims[int64]](w.service.Authenticate),
		auth.WithLoader(func(ctx httpx.Context) (string, error) {
			// API clients send the Authorization header; browser requests that
			// cannot set headers (page navigations, <img>, EventSource) fall
			// back to the auth cookie written at login/refresh.
			if header := strings.TrimSpace(ctx.Header(auth.AuthorizationHeader)); header != "" {
				return header, nil
			}
			// All of those are GET. On other methods the cookie would let a page
			// on another subdomain act as the admin: SameSite=Lax sends it there.
			if ctx.Method() != http.MethodGet {
				return "", nil
			}
			if cookie, err := ctx.Cookie(dash.AuthTokenCookieName); err == nil && cookie != "" {
				return strings.TrimSpace(cookie), nil
			}
			return "", nil
		}),
		auth.WithPrefixTransform(auth.AuthorizationPrefixBearer),
		auth.WithAbortOnError(true),
	)

	if err := httpsrv.UseCORS(w.engine, w.config.HTTP.Cors); err != nil {
		return err
	}

	// /dash serves dash.http.static when that directory exists, otherwise the
	// embedded assets/dash page. Reverse proxies can still front a separate UI
	// and use dash.http.cors for cross-origin API access.
	w.RegisterDashStatic(w.engine.Group("/dash", cacheStatic))

	api := w.engine.Group("/")
	// Middleware on a group reaches the routes registered under it; the
	// engine-wide layers (access log, recovery, CORS) live in httpsrv, where
	// engine scope is what makes them cover unmatched paths as well.
	needAuthRoute := api.Group("/", authMiddleware)
	initDefaultRolesACL(w.acl)
	w.service.Init(jwtAuthorizer, jwtRefresher, w.acl)

	sharedv1.RegisterTestServiceHTTPServer(needAuthRoute, w.sharedSvc)

	authRoute := api.Group("/", NewSessionMetaData())
	// 根据元数据限定中间件作用范围
	rateLimiter := ratelimiter.NewRateLimiterByClientIP(time.Second, 5, time.Hour)
	authRoute.Use(
		selector.NewSelectorMiddleware(
			selector.MatchFunc(
				httpz.MatchOperation(
					authRoute.BasePath(),
					dashv1.EndpointsAuthService[:],
					dashv1.OperationAuthServiceLoginWithPassword,
					dashv1.OperationAuthServiceRefreshToken,
				),
			),
			rateLimiter,
		)...,
	)
	dashv1.RegisterAuthServiceHTTPServer(authRoute, w.service)

	// What every admin may do, also one without roles: their own account and
	// sessions, and uploads, which an avatar needs.
	accountRoute := needAuthRoute.Group("/", NewSessionMetaData())
	accountRoute.Use(
		selector.NewSelectorMiddleware(
			selector.MatchFunc(
				httpz.MatchOperation(
					accountRoute.BasePath(),
					dashv1.EndpointsAccountService[:],
					dashv1.OperationAccountServiceChangePassword,
				),
			),
			ratelimiter.NewRateLimiterByClientIP(time.Second, 5, time.Hour),
		)...,
	)
	dashv1.RegisterAccountServiceHTTPServer(accountRoute, w.service)
	dashv1.RegisterAdminSessionServiceHTTPServer(needAuthRoute, w.service)
	sharedv1.RegisterStorageServiceHTTPServer(needAuthRoute, w.sharedSvc)

	// Every management service requires its permission; a signed token alone is
	// not enough.
	dashv1.RegisterAdminServiceHTTPServer(needAuthRoute.Group("/", w.withPermission(dash.PermissionAdmins)), w.service)
	dashv1.RegisterLogServiceHTTPServer(needAuthRoute.Group("/", w.withPermission(dash.PermissionLogs)), w.service)
	dashv1.RegisterSystemServiceHTTPServer(needAuthRoute.Group("/", w.withPermission(dash.PermissionSystem)), w.service)
	dashv1.RegisterKeyValueStoreServiceHTTPServer(needAuthRoute.Group("/", w.withPermission(dash.PermissionKeyValues)), w.service)

	return w.engine.Start()
}

func (w *Web) Stop(ctx context.Context) error {
	w.endStreams()
	return w.engine.Stop(ctx)
}

func (w *Web) withPermission(resource string) httpx.Middleware {
	return auth.NewPermissionMiddleware[int64](resource, w.acl)
}

func initDefaultRolesACL(acl *acl.ACL) {
	for _, role := range dash.Roles() {
		for _, permission := range role.Permissions {
			acl.Allow(role.Name, permission)
		}
	}
}
