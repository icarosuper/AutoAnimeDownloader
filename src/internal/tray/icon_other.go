//go:build !windows

package tray

import _ "embed"

// fyne.io/systray decodes the icon with image.Decode on Linux, which knows PNG and not ICO.
//
//go:embed icon.png
var iconData []byte
