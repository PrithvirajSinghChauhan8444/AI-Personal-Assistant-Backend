package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"assistant/src/app"
)

func main() {
	opts, sysCfg := app.ParseOptions()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.Run(ctx, opts, sysCfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
