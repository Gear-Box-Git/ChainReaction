//go:build !windows

package main

import (
	"fmt"
	"os"
)

func reportFailure(text string) { fmt.Fprintln(os.Stderr, text) }
