// Package build embeds the release assets the program itself needs.
package build

import _ "embed"

// Icon is the application icon as a 256x256 PNG.
//
//go:embed icon.png
var Icon []byte
