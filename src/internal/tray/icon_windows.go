//go:build windows

package tray

import _ "embed"

// fyne.io/systray loads the bytes with LoadImage(IMAGE_ICON) on Windows: a PNG leaves the tray blank.
// Made from icon.png with `magick icon.png -background none -gravity center -extent 445x445
// -define icon:auto-resize=64,48,32,24,16 icon.ico`.
//
//go:embed icon.ico
var iconData []byte
