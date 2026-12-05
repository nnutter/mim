package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"charm.land/fang/v2"

	"github.com/nnutter/designet"
	"github.com/nnutter/designet/designetfang"

	"github.com/nnutter/mim/internal/cmd/mim/root"
)

const version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	theme, err := designet.Resolve()
	if err != nil {
		theme = designet.Default()
	}

	cmd := root.NewCommand()
	if err := fang.Execute(
		ctx,
		cmd,
		fang.WithVersion(version),
		fang.WithColorSchemeFunc(designetfang.ColorSchemeFunc(theme)),
	); err != nil {
		os.Exit(1)
	}
}
