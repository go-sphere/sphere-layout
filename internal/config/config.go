package config

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"

	"github.com/go-sphere/confstore"
	"github.com/go-sphere/confstore/codec"
	"github.com/go-sphere/confstore/provider"
	"github.com/go-sphere/confstore/provider/file"
	"github.com/go-sphere/sphere-layout/internal/pkg/database/client"
	"github.com/go-sphere/sphere-layout/internal/server/api"
	"github.com/go-sphere/sphere-layout/internal/server/dash"
	"github.com/go-sphere/sphere-layout/internal/server/docs"
	fileweb "github.com/go-sphere/sphere-layout/internal/server/file"
	"github.com/go-sphere/sphere-layout/internal/server/ops"
	"github.com/go-sphere/sphere/log/zapx"
	spherefile "github.com/go-sphere/sphere/server/service/file"
	"github.com/go-sphere/sphere/utils/secure"
)

var BuildVersion = "dev"

type Config struct {
	Log      zapx.Config                       `json:"log" yaml:"log"`
	Database client.Config                     `json:"database" yaml:"database"`
	Dash     dash.Config                       `json:"dash" yaml:"dash"`
	API      api.Config                        `json:"api" yaml:"api"`
	File     fileweb.Config                    `json:"file" yaml:"file"`
	Local    spherefile.LocalFileServiceConfig `json:"local" yaml:"local"`
	Docs     docs.Config                       `json:"docs" yaml:"docs"`
	Ops      ops.Config                        `json:"ops" yaml:"ops"`
}

func NewEmptyConfig() *Config {
	return &Config{
		Log: zapx.Config{
			File: zapx.FileConfig{
				FileName:   "./var/log/sphere.log",
				MaxSize:    10,
				MaxBackups: 10,
				MaxAge:     10,
			},
			Console: zapx.ConsoleConfig{},
			Level:   "info",
		},
		Database: client.Config{
			Type:  "sqlite3",
			Path:  "file:./var/data.db?cache=shared&mode=rwc",
			Debug: false,
		},
		Dash: dash.Config{
			AuthJWT:    secure.RandString(32),
			RefreshJWT: secure.RandString(32),
			HTTP: dash.HTTPConfig{
				Address: "0.0.0.0:8800",
				Cors:    nil,
				Static:  "",
			},
			SeedUser: dash.SeedUserConfig{
				Username: dash.DefaultSeedUsername,
				Password: secure.RandString(16),
			},
		},
		API: api.Config{
			JWT: secure.RandString(32),
			HTTP: api.HTTPConfig{
				Address: "0.0.0.0:8899",
				Cors:    nil,
			},
		},
		File: fileweb.Config{
			Address: "0.0.0.0:9900",
			Cors:    []string{"http://localhost:*"},
		},
		Local: spherefile.LocalFileServiceConfig{
			RootDir:    "./var/file",
			PublicBase: "http://localhost:9900",
		},
		Docs: docs.Config{
			Address: "0.0.0.0:9999",
			Targets: docs.Targets{
				API:  "http://localhost:8899",
				Dash: "http://localhost:8800",
			},
		},
	}
}

// NewConfig loads the JSON file at path. ${NAME} in it is replaced by the
// environment variable NAME; one that is not set is an error.
func NewConfig(path string) (*Config, error) {
	config, err := confstore.Load[Config](provider.NewExpandEnv(file.New(path)), codec.JsonCodec())
	if err != nil {
		return nil, err
	}
	if config.Log.Level == "" {
		config.Log.Level = "info"
	}
	config.Dash.SeedUser.Username = cmp.Or(config.Dash.SeedUser.Username, dash.DefaultSeedUsername)
	if config.Dash.AuthJWT == "" || config.Dash.RefreshJWT == "" {
		return nil, fmt.Errorf("dash auth_jwt and refresh_jwt must be non-empty")
	}
	if config.API.JWT == "" {
		return nil, fmt.Errorf("api jwt must be non-empty")
	}
	if config.Dash.AuthJWT == config.Dash.RefreshJWT {
		return nil, fmt.Errorf("dash auth_jwt and refresh_jwt must be different")
	}
	if config.API.JWT == config.Dash.AuthJWT || config.API.JWT == config.Dash.RefreshJWT {
		return nil, fmt.Errorf("api jwt must differ from dash auth_jwt and refresh_jwt")
	}
	if err := config.Dash.HTTP.Validate(); err != nil {
		return nil, fmt.Errorf("dash http: %w", err)
	}
	if err := config.API.HTTP.Validate(); err != nil {
		return nil, fmt.Errorf("api http: %w", err)
	}
	if err := config.File.Validate(); err != nil {
		return nil, fmt.Errorf("file: %w", err)
	}
	if err := config.Ops.Validate(); err != nil {
		return nil, fmt.Errorf("ops: %w", err)
	}
	return config, nil
}

// CheckUnknownFields returns an error that names a key in the JSON file at path
// which Config does not have, such as a misspelled one. NewConfig ignores such
// keys, so that a file with keys of an older version still loads.
func CheckUnknownFields(path string) error {
	strict := codec.NewCodec(json.Marshal, func(data []byte, val any) error {
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		return decoder.Decode(val)
	})
	_, err := confstore.Load[Config](provider.NewExpandEnv(file.New(path)), strict)
	return err
}
