package server

import (
	"github.com/go-sphere/sphere-layout/internal/server/api"
	"github.com/go-sphere/sphere-layout/internal/server/dash"
	"github.com/go-sphere/sphere-layout/internal/server/file"
	"github.com/go-sphere/sphere-layout/internal/server/ops"
	wire "github.com/wireinject/silk"
)

var ProviderSet = wire.NewSet(
	api.NewWebServer,
	dash.NewWebServer,
	file.NewWebServer,
	ops.NewWebServer,
)
