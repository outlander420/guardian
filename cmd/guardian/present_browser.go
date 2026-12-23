//go:build !desktop

package main

import "context"

const desktopBuild = false

type desktopOptions struct {
	URL         string
	Autostart   any
	Smoke       bool
	StartHidden bool
	FocusCh     <-chan struct{}
	AutostartCh <-chan bool
}

func presentDesktop(_ context.Context, _ desktopOptions) error {
	return nil
}
