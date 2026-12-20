//go:build !desktop

package main

import "context"

const desktopBuild = false

type desktopOptions struct {
	URL             string
	Autostart       any
	AutostartLaunch bool
	Smoke           bool
}

func presentDesktop(_ context.Context, _ desktopOptions) error {
	return nil
}
