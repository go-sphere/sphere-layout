package pkg

import (
	"github.com/go-sphere/sphere-layout/internal/pkg/dao"
	"github.com/go-sphere/sphere-layout/internal/pkg/database/client"
	"github.com/go-sphere/sphere-layout/internal/pkg/logging"
	wire "github.com/wireinject/silk"
)

var ProviderSet = wire.NewSet(
	logging.Buffer,
	dao.NewDao,
	client.NewDataBaseClient,
)
