# 7. Never-closing channel as headless tray fallback

**Location:** `cmd/daemon/main.go` — `runDaemon`, shutdown select block

**What it looks like:** When no tray manager exists, a channel is created and never closed or signaled: `c := make(chan struct{}); trayShutdownChan = c`. Looks like a leak or forgotten close.

**Why it's right:** The daemon (the main goroutine, except on macOS: [decisions/142](142-on-macos-the-daemon-runs-in-a-goroutine-and-the.md)) selects on both `sigChan` (OS signals) and `trayShutdownChan` (tray quit). A never-closed channel simply never fires, leaving OS signals as the only exit path — which is the correct behavior for headless/server deployments where there is no tray.

**Don't "fix" by:** using a nil check before the select or replacing with a boolean flag. A nil channel would also never fire in a select, but the explicit one says that is intended. The channel idiom keeps the select uniform and is idiomatic Go for "this path never triggers."
