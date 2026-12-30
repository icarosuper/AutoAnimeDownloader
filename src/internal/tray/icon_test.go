package tray

import (
	"bytes"
	"runtime"
	"testing"
)

func TestIconFormatMatchesWhatSystrayLoadsOnThisOS(t *testing.T) {
	icoMagic, pngMagic := []byte{0, 0, 1, 0}, []byte("\x89PNG")
	want := pngMagic
	if runtime.GOOS == "windows" {
		want = icoMagic
	}
	if !bytes.HasPrefix(iconData, want) {
		t.Errorf("embedded icon starts with %x, want %x on %s", iconData[:4], want, runtime.GOOS)
	}
}
