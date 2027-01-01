//go:build !desktop

package main

import (
	"context"
	"errors"
)

const desktopBuild = false

type desktopOptions struct {
	URL         string
	Autostart   any
	Smoke       bool
	StartHidden bool
	FocusCh     <-chan struct{}
	AutostartCh <-chan bool
}

func presentDesktop(_ context.Context, opts desktopOptions) error {
	if opts.Smoke {
		return errors.New("--smoke needs a native desktop build (compile with -tags desktop)")
	}
	return nil
}
