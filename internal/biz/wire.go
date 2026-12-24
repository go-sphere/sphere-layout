package biz

import (
	"github.com/go-sphere/sphere-layout/internal/biz/task/conncleaner"
	"github.com/go-sphere/sphere-layout/internal/biz/task/dashinit"
	wire "github.com/wireinject/silk"
)

var ProviderSet = wire.NewSet(
	dashinit.NewDashInitialize,
	conncleaner.NewConnectCleaner,
)
