//go:build !windows && !android

package ui

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// clipboardTools returns the commands that write and read the clipboard, or
// nil if this system has none. Unlike Windows, the others offer no way in
// without cgo.
var clipboardTools = sync.OnceValues(func() (write, read []string) {
	options := [][2][]string{
		{{"wl-copy"}, {"wl-paste", "--no-newline"}},
		{{"xclip", "-selection", "clipboard"}, {"xclip", "-selection", "clipboard", "-o"}},
		{{"xsel", "-ib"}, {"xsel", "-ob"}},
	}
	if runtime.GOOS == "darwin" {
		options = [][2][]string{{{"pbcopy"}, {"pbpaste"}}}
	}
	for _, o := range options {
		if _, err := exec.LookPath(o[0][0]); err == nil {
			return o[0], o[1]
		}
	}
	return nil, nil
})

func clipboardAvailable() bool {
	write, _ := clipboardTools()
	return write != nil
}

func clipboardCommand(args []string) (*exec.Cmd, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	return exec.CommandContext(ctx, args[0], args[1:]...), cancel
}

// readClipboard returns the text on the clipboard, or "" if there is none.
func readClipboard() string {
	_, read := clipboardTools()
	if read == nil {
		return ""
	}
	cmd, cancel := clipboardCommand(read)
	defer cancel()
	out, _ := cmd.Output()
	return string(out)
}

// writeClipboard replaces the clipboard with s and reports whether it worked.
func writeClipboard(s string) bool {
	write, _ := clipboardTools()
	if write == nil {
		return false
	}
	cmd, cancel := clipboardCommand(write)
	defer cancel()
	cmd.Stdin = strings.NewReader(s)
	return cmd.Run() == nil
}
