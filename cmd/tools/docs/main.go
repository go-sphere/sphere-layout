//go:build spheretools
// +build spheretools

package main

import (
	"fmt"
	"os"
	"time"

	"github.com/go-sphere/sphere-layout/internal/config"
	"github.com/go-sphere/sphere-layout/internal/server/docs"
	"github.com/go-sphere/sphere/core/boot"
)

func main() {
	// sphere no longer sets the process timezone implicitly; keep the docs
	// server on the same zone as cmd/app (see cmd/app/main.go).
	if err := boot.InitTimezone(boot.DefaultTimezone); err != nil {
		fmt.Fprintf(os.Stderr, "Boot error: init timezone: %v\n", err)
		os.Exit(1)
	}
	conf := boot.DefaultConfigParser(config.BuildVersion, config.NewConfig)
	err := boot.Run(conf, func(c *config.Config) (*boot.Application, error) {
		return boot.NewApplication(docs.NewWebServer(c.Docs)), nil
	}, boot.WithShutdownTimeout(5*time.Second))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Boot error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Boot done")
}
