//go:build cgo && !notray
// +build cgo,!notray

// Auto Anime Downloader - Tray Icon Manager
// Copyright (C) 2024 AutoAnimeDownloader Contributors
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package tray

import (
	"AutoAnimeDownloader/src/internal/autostart"
	"AutoAnimeDownloader/src/internal/daemon"
	"AutoAnimeDownloader/src/internal/logger"
	"context"
	"fmt"
	"net/http"
	"runtime"
	"time"

	"fyne.io/systray"
)

// TrayManager manages the system tray icon
type TrayManager struct {
	shutdownChan chan struct{}
	apiPort      string
}

// NewTrayManager creates a new TrayManager instance
func NewTrayManager(apiPort string) *TrayManager {
	return &TrayManager{
		shutdownChan: make(chan struct{}),
		apiPort:      apiPort,
	}
}

// Start initializes and starts the tray icon without blocking
func (tm *TrayManager) Start() {
	tm.runLoop()
}

// WaitForShutdown returns a channel that will be closed when shutdown is requested
func (tm *TrayManager) WaitForShutdown() <-chan struct{} {
	return tm.shutdownChan
}

func (tm *TrayManager) onReady() {
	systray.SetIcon(iconData)

	// On macOS the title is text in the menu bar, next to the icon.
	if runtime.GOOS != "darwin" {
		systray.SetTitle("AutoAnimeDownloader")
	}
	systray.SetTooltip("AutoAnimeDownloader - Click to open")

	mOpen := systray.AddMenuItem("Open", "Opens the app page on your browser")

	systray.AddSeparator()

	mCheckEpisodes := systray.AddMenuItem("Check for new episodes", "Starts a verification for new anime episodes")

	mReport := systray.AddMenuItem("Report a problem", "Opens the bug report page on your browser")

	systray.AddSeparator()

	// A nil channel never fires, so the select below needs no branch when the option is hidden.
	var mAutostart *systray.MenuItem
	var autostartClicked chan struct{}
	var autostartSettled <-chan time.Time
	if autostart.Available() {
		on, err := autostart.Enabled()
		if err != nil {
			logger.Logger.Warn().Err(err).Msg("Failed to read start at login, showing it as off")
		}
		mAutostart = systray.AddMenuItemCheckbox("Start at login", "Starts the app when you log in", on)
		autostartClicked = mAutostart.ClickedCh
		// On macOS the CLI enables the agent for a moment to start the daemon (decisions/146), and
		// the state read above may be from that moment.
		autostartSettled = time.After(5 * time.Second)
		systray.AddSeparator()
	}

	mQuit := systray.AddMenuItem("Quit", "Shuts the app down")

	// Handle menu events
	go func() {
		for {
			select {
			case <-mOpen.ClickedCh:
				tm.openWebUI()
			case <-mCheckEpisodes.ClickedCh:
				tm.triggerCheck()
			case <-mReport.ClickedCh:
				tm.openURL(daemon.WebUIURL(tm.apiPort, "/#/report"))
			case <-autostartClicked:
				tm.toggleAutostart(mAutostart)
			case <-autostartSettled:
				if on, err := autostart.Enabled(); err == nil {
					showChecked(mAutostart, on)
				}
			case <-mQuit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}

func (tm *TrayManager) onExit() {
	logger.Logger.Info().Msg("Tray icon exiting, shutting down daemon")
	close(tm.shutdownChan)
}

func (tm *TrayManager) toggleAutostart(item *systray.MenuItem) {
	on := !item.Checked()
	if err := autostart.SetEnabled(on); err != nil {
		logger.Logger.Error().Err(err).Bool("start_at_login", on).Msg("Failed to change start at login")
		return
	}
	showChecked(item, on)
	logger.Logger.Info().Bool("start_at_login", on).Msg("Start at login changed from the tray")
}

func showChecked(item *systray.MenuItem, on bool) {
	if on {
		item.Check()
	} else {
		item.Uncheck()
	}
}

func (tm *TrayManager) openWebUI() {
	tm.openURL(tm.getWebUiURL())
}

func (tm *TrayManager) openURL(url string) {
	// OpenBrowser logs the success itself.
	if err := daemon.OpenBrowser(url); err != nil {
		logger.Logger.Error().
			Err(err).
			Str("url", url).
			Msg("Failed to open browser")
	}
}

func (tm *TrayManager) getWebUiURL() string {
	return daemon.WebUIURL(tm.apiPort, "")
}

func (tm *TrayManager) triggerCheck() {
	logger.Logger.Info().Msg("Triggering manual episode check via tray icon")

	go func() {
		url := fmt.Sprintf("%s/api/v1/check", tm.getWebUiURL())

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		req, err := http.NewRequestWithContext(ctx, "POST", url, nil)
		if err != nil {
			logger.Logger.Error().
				Err(err).
				Msg("Failed to create check request")
			return
		}

		req.Header.Set("Content-Type", "application/json")

		client := &http.Client{}
		resp, err := client.Do(req)
		if err != nil {
			logger.Logger.Error().
				Err(err).
				Msg("Failed to trigger check")
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			logger.Logger.Info().Msg("Manual check triggered successfully")
		} else {
			logger.Logger.Error().
				Int("status", resp.StatusCode).
				Msg("Failed to trigger check")
		}
	}()
}
