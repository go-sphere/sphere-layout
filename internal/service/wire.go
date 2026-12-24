package service

import (
	"github.com/go-sphere/sphere-layout/internal/service/api"
	"github.com/go-sphere/sphere-layout/internal/service/dash"
	wire "github.com/wireinject/silk"
)

var ProviderSet = wire.NewSet(
	api.NewService,
	dash.NewService,
)
