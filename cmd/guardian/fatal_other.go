//go:build !windows

package main

import (
	"fmt"
	"os"
)

func reportFatal(msg string) {
	fmt.Fprintf(os.Stderr, "guardian: %s\n", msg)
}
