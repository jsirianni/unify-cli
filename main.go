package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/jsirianni/unify-cli/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "unify-cli:", err)
		os.Exit(1)
	}
}
