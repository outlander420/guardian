//go:build desktop

package main

import (
	"context"

	"guardian/internal/autostart"
	"guardian/internal/desktop"
)

const desktopBuild = true

type desktopOptions struct {
	URL             string
	Autostart       *autostart.Manager
	AutostartLaunch bool
	Smoke           bool
}

func presentDesktop(ctx context.Context, opts desktopOptions) error {
	return desktop.Run(ctx, desktop.Config{
		Title:     "Guardian",
		URL:       opts.URL,
		Autostart: opts.Autostart,
		Smoke:     opts.Smoke,
	})
}
