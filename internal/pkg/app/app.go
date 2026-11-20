package app

import (
	"fmt"
	"os"
	"time"

	"github.com/go-sphere/sphere-layout/internal/config"
	"github.com/go-sphere/sphere/core/boot"
)

// Execute loads the configuration and runs app until a shutdown signal, with
// options appended to the defaults. The shutdown timeout bounds the
// before-stop hooks and Task.Stop separately; ops.MaxDrainSeconds must stay
// below it.
func Execute(app func(*config.Config) (*boot.Application, error), options ...boot.Option) {
	conf := boot.DefaultConfigParser(config.BuildVersion, config.NewConfig)
	err := boot.Run(conf, app, append([]boot.Option{boot.WithShutdownTimeout(5 * time.Second)}, options...)...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Boot error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Boot done")
}
