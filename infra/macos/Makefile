# Makefile for AutoAnimeDownloader installation on macOS
# Run 'make install-user'. There is no system-wide install: the menu bar icon needs a user session.

DAEMON_BINARY := autoanimedownloader-daemon
CLI_BINARY := autoanimedownloader
LABEL := io.github.icarosuper.autoanimedownloader
PLIST := $(LABEL).plist
INSTALL_DIR := $(HOME)/.local/bin
AGENTS_DIR := $(HOME)/Library/LaunchAgents
DOMAIN := gui/$(shell id -u)

.PHONY: default install-user uninstall-user stop-agent

default:
	@echo "Run 'make install-user' to install for the current user (~/.local/bin)"
	@echo "Run 'make uninstall-user' to uninstall"

# bootout may return before the daemon finishes shutting down, and bootstrap fails until it does.
# 65s: launchd kills the daemon after the plist's ExitTimeOut, 60s.
stop-agent:
	@launchctl bootout $(DOMAIN)/$(LABEL) 2>/dev/null || true
	@for i in $$(seq 1 130); do \
		launchctl print $(DOMAIN)/$(LABEL) >/dev/null 2>&1 || exit 0; \
		sleep 0.5; \
	done; \
	echo "error: the running daemon did not stop" >&2; exit 1

install-user: stop-agent
	@if [ "$$(id -u)" = "0" ]; then echo "Error: run without sudo" >&2; exit 1; fi
	@echo "Installing binaries..."
	@mkdir -p "$(INSTALL_DIR)" "$(AGENTS_DIR)"
	install -m 0755 $(DAEMON_BINARY) "$(INSTALL_DIR)/$(DAEMON_BINARY)"
	install -m 0755 $(CLI_BINARY) "$(INSTALL_DIR)/$(CLI_BINARY)"
	@echo "Installing launchd user agent..."
	@sed 's|@BIN_DIR@|$(INSTALL_DIR)|g' $(PLIST) > "$(AGENTS_DIR)/$(PLIST)"
	@# launchd refuses to load a disabled agent, so one the user turned off (menu bar icon) is enabled
	@# only while it starts: an update keeps start at login off, even when interrupted.
	@OFF=$$(launchctl print-disabled $(DOMAIN) | grep -E '"$(LABEL)" => (disabled|true)' || true); \
	if [ -n "$$OFF" ]; then trap 'launchctl disable $(DOMAIN)/$(LABEL)' EXIT; trap 'exit 130' INT TERM; fi; \
	launchctl enable $(DOMAIN)/$(LABEL); \
	launchctl bootstrap $(DOMAIN) "$(AGENTS_DIR)/$(PLIST)"
	@echo ""
	@echo "Installation complete!"
	@echo "Daemon installed in $(INSTALL_DIR)/$(DAEMON_BINARY)"
	@echo "CLI installed in $(INSTALL_DIR)/$(CLI_BINARY)"
	@echo "It is running and has an icon in the menu bar, where start at login can be turned on or off."

uninstall-user: stop-agent
	-rm -f "$(AGENTS_DIR)/$(PLIST)"
	@# Forgets that start at login was turned off, so a later install starts from the default.
	-@launchctl enable $(DOMAIN)/$(LABEL)
	-rm -f "$(INSTALL_DIR)/$(DAEMON_BINARY)" "$(INSTALL_DIR)/$(CLI_BINARY)"
	@echo "Uninstallation complete! Settings and state stay in ~/.autoAnimeDownloader."
