# AutoAnimeDownloader

**Automatically downloads your anime from your Anilist or MyAnimeList watching list.**

Syncs with [Anilist](https://anilist.co) and [MyAnimeList](https://myanimelist.net) (one or more accounts — or none at all), scrapes [Nyaa](https://nyaa.si) for matching torrents, and downloads them with a built-in BitTorrent client — all unattended, from a single self-contained binary (no external torrent client to install or configure). Includes an embedded Svelte web UI for monitoring, torrent management and configuration.

[![CI](https://github.com/icarosuper/AutoAnimeDownloader/actions/workflows/build.yml/badge.svg)](https://github.com/icarosuper/AutoAnimeDownloader/actions/workflows/build.yml)

<p align="center">
  <img src="docs/images/readme/main-flow.gif" alt="Dashboard synced with an AniList list, opening an anime and the live downloads">
</p>

---

## Table of Contents

- [Features](#features)
- [Screenshots](#screenshots)
- [Requirements](#requirements)
- [Installation](#installation)
- [Usage](#usage)
- [Building from Source](#building-from-source)
- [Configuration](#configuration)
- [Troubleshooting](#troubleshooting)
- [Contributing](#contributing)
- [License](#license)

---

## Features

- **Automatic Downloads** — monitors your Anilist watching list and downloads new episodes as they air
- **Multi-account Anilist** — sync several usernames at once; an episode is only deleted once every account has watched it
- **MyAnimeList lists** — sync public MyAnimeList lists alongside (or instead of) Anilist; titles and episodes are still resolved through Anilist, so both count as accounts for the download and delete rules
- **Standalone animes** — track anime that is in no Anilist list (search + add from the UI), with manual watch progress. An Anilist account is optional; the app runs fine with none
- **Batch / season packs** — when the Nyaa search returns a pack that covers what's missing, it downloads the pack instead of episode by episode (capped by a configurable torrent size ceiling)
- **Embedded BitTorrent client** — downloads and seeds internally (via [rain](https://github.com/cenkalti/rain)); no qBittorrent or other external client required
- **Download queue** — concurrent-download limit with a queue, manual prioritization, pause/resume/announce/delete per torrent or in bulk
- **Disk-space guard** — stops adding torrents when they would leave less than a configurable amount of free space (GiB); free/total space shown on the dashboard
- **Smart torrent picking** — configurable ranking (fansub, resolution, source, codec, audio, health), ignore list, minimum seeders, size ceilings and adaptive Nyaa pagination
- **Jellyfin-ready library** — completed episodes are hardlinked into your library folder (optionally with Jellyfin naming) while the original keeps seeding
- **Webhook notifications** — fire templated webhooks on new episode / download completed / download failed, optionally batched into one message per time window
- **Manual magnet paste** — bypass the search and hand a magnet link straight to the client, per episode or per anime
- **Web UI** — monitoring, live torrent management, configuration and logs in the browser
- **CLI** — command-line interface for scripting and advanced users
- **Real-time Updates** — WebSocket support for live status in the UI
- **Self-contained** — frontend and torrent client embedded in the binary, no separate server needed
- **Cross-platform** — Linux (amd64/arm64), macOS (Apple Silicon and Intel) and Windows

## Screenshots

The UI has a light and a dark theme (or follows the system); the screenshots below show both.

<table>
  <tr>
    <td width="72%"><img src="docs/images/readme/dashboard-dark.png" alt="Dashboard"><br><b>Dashboard</b> — your AniList/MAL list, what is watched, downloaded and still airing</td>
    <td width="28%"><img src="docs/images/readme/mobile-light.png" alt="Dashboard on a phone"><br><b>Mobile</b> — the UI adapts to a phone</td>
  </tr>
</table>

<table>
  <tr>
    <td width="50%"><img src="docs/images/readme/detail-light.png" alt="Anime detail"><br><b>Anime detail</b> — every episode's state, with download, redownload and replace-torrent actions</td>
    <td width="50%"><img src="docs/images/readme/downloads-dark.png" alt="Downloads"><br><b>Downloads</b> — the built-in torrent client: progress, queue, pause, prioritize</td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/images/readme/picker-dark.png" alt="Torrent picker"><br><b>Torrent picker</b> — the ranked Nyaa results; the first is what the daemon picks</td>
    <td width="50%"><img src="docs/images/readme/priorities-light.png" alt="Torrent priorities"><br><b>Priorities</b> — the ranking criteria, fansubs, resolutions and ignore list</td>
  </tr>
  <tr>
    <td colspan="2"><img src="docs/images/readme/add-light.png" alt="Add anime"><br><b>Add anime</b> — track an anime that is in none of your lists</td>
  </tr>
</table>

**Live downloads** — the page refreshes itself every couple of seconds:

<img src="docs/images/readme/downloads-live.gif" alt="Downloads page updating live">

## Requirements

- A **completed anime path** — the library folder. It's the only required setting; the download/seeding directory (`<completed_anime_path>/.torrents`) is derived from it, so the two always share a filesystem
- **Anilist and/or MyAnimeList account(s)** (usernames only, no password needed; a MyAnimeList list must be public) — *optional*: without one you can still add animes manually as standalone

That's it — the BitTorrent client is built in, so there is no qBittorrent (or any other torrent client) to install or configure.

> **Upgrading from a very old (qBittorrent-based) version?** `completed_anime_path` is now
> required, and the download directory lives nested inside it (`<completed_anime_path>/.torrents`).
> The automatic migration off the old `save_path` has been **removed** — if you are coming from a
> version that still had `save_path`, move that folder's contents into `<completed_anime_path>/.torrents`
> yourself before starting, or the torrents will re-download from scratch.

> **Ports:** the embedded client listens on a default port range (20000–30000) and finds peers via DHT/PEX. There is no automatic port forwarding (UPnP/NAT-PMP); forwarding a port is optional and only improves inbound connectivity.

## Installation

### Arch Linux (AUR)

```bash
# using yay
yay -S autoanimedownloader-bin

# using paru
paru -S autoanimedownloader-bin
```

After install, the systemd user service starts automatically. Access the web UI at **http://localhost:8091**.

### Linux (other distros)

One-liner — downloads the latest release for your architecture, verifies its checksum and runs
`make install-user` (`~/.local/bin`, no sudo). Run it again to update:

```bash
curl -fsSL https://raw.githubusercontent.com/icarosuper/AutoAnimeDownloader/master/install.sh | bash
```

Or by hand: grab the zip for your architecture from the [latest release](https://github.com/icarosuper/AutoAnimeDownloader/releases/latest) — `AutoAnimeDownloader_Linux_x86_v*.zip` (x86_64) or `AutoAnimeDownloader_Linux_Arm64_v*.zip` (ARM64).

```bash
unzip AutoAnimeDownloader_Linux_x86_v*.zip
cd AutoAnimeDownloader_Linux_x86_v*
make install-user          # ~/.local/bin, no sudo
# or:
sudo make install-global   # /usr/local/bin, system-wide
```

This installs:
- `autoanimedownloader-daemon` — main daemon with embedded web UI
- `autoanimedownloader` — command-line interface
- systemd user service (starts at login; uncheck "Start at login" in the tray icon to change that, updates respect it)

Access the web UI at **http://localhost:8091**.

**Uninstall:** use the counterpart of how you installed.
```bash
make uninstall-user
# or:
sudo make uninstall-global
```

### macOS

Works on Apple Silicon and Intel, macOS 13 or later. The same one-liner installs to `~/.local/bin`
(no sudo); run it again to update. It needs Apple's command line tools (`xcode-select --install`):

```bash
curl -fsSL https://raw.githubusercontent.com/icarosuper/AutoAnimeDownloader/master/install.sh | bash
```

Or by hand: grab `AutoAnimeDownloader_macOS_v*.zip` from the [latest release](https://github.com/icarosuper/AutoAnimeDownloader/releases/latest).

```bash
unzip AutoAnimeDownloader_macOS_v*.zip
cd AutoAnimeDownloader_macOS_v*/
xattr -dr com.apple.quarantine .   # the app is not signed with an Apple account, so macOS blocks a browser download
make install-user
```

This installs the daemon, the CLI and a launchd user agent, which starts the daemon now and at every
login (uncheck "Start at login" in the menu bar icon to change that, updates respect it). Open the web
UI at **http://localhost:8091** or from the icon in the menu bar. macOS may ask
for permission when the library is on an external drive or in Desktop, Documents or Downloads.

**Uninstall:** `make uninstall-user` in the extracted directory.

### Windows

Download `AutoAnimeDownloader_Windows_v*.exe` from the [latest release](https://github.com/icarosuper/AutoAnimeDownloader/releases/latest) and run it — no installation needed.

Access the web UI at **http://localhost:8091**. The app runs in the background, with no window:
its icon in the system tray opens the web UI and quits the app, and opening the `.exe` again also
opens the web UI. To start it when you log in, check "Start at login" in the tray menu. Keep the
`.exe` in a folder where it can stay. To update, quit the old version from the tray before opening the new one. Logs are in `%APPDATA%\.autoAnimeDownloader\daemon.log`.

See [all releases](https://github.com/icarosuper/AutoAnimeDownloader/releases) for older versions.

## Usage

### Web UI

Open **http://localhost:8091** in your browser.

- **Status** (`#/`) — daemon status, start/stop, force check, download speed, disk space, and the anime list; click an anime for its episodes and per-episode actions
- **Add anime** (`#/add`) — search Anilist and track an anime that is in no list
- **Downloads** (`#/downloads`) — live torrents grouped by anime: pause, resume, re-announce, prioritize, delete (single or bulk)
- **Config** (`#/config`) — library path, Anilist and MyAnimeList usernames, download rules, torrent search tuning
- **Priorities** (`#/priorities`) — fansub/resolution/source/codec/audio ranking and ignore list
- **Notifications** (`#/notifications`) — webhook presets and test firing
- **Logs** (`#/logs`) — tail the daemon log with level filter and search

### CLI

```bash
autoanimedownloader status          # check daemon status
autoanimedownloader loop start      # start the download loop
autoanimedownloader loop stop       # stop the download loop
autoanimedownloader check           # force a check for new episodes
autoanimedownloader config get      # view current configuration
autoanimedownloader animes          # list monitored anime
autoanimedownloader logs --lines 50 # view recent logs
```

See the [CLI Guide](docs/guides/cli.md) for the full reference.

## Building from Source

**Prerequisites:** Go 1.27+, Bun (not npm), make (Linux/macOS/WSL), Docker (only for the cross-platform `make build`)

The frontend must be built before the Go binaries, as it's embedded into the daemon.

```bash
git clone https://github.com/icarosuper/AutoAnimeDownloader.git
cd AutoAnimeDownloader

# Linux/macOS/WSL (cross-builds via Docker; the macOS build only runs on a Mac)
make build

# Any platform, no Docker — builds for the host only
cd src/internal/frontend && bun install && bun run build && cd ../../..
go build -o build/autoanimedownloader-daemon ./src/cmd/daemon
go build -o build/autoanimedownloader ./src/cmd/cli
```

See the [Build Guide](docs/guides/build.md) for full details including cross-compilation and Docker builds.

## Configuration

Configure through the web UI or CLI. Settings are stored in:
- Linux and macOS: `~/.autoAnimeDownloader/config.json`
- Windows: `%APPDATA%\.autoAnimeDownloader\config.json`

Key settings:

| Setting | Description |
|---|---|
| Completed Anime Path | Jellyfin library — **the only required setting**. Episodes are hardlinked into it; torrents download and seed in `<path>/.torrents` |
| Anilist Usernames | One or more Anilist usernames to sync (optional) |
| MyAnimeList Usernames | One or more MyAnimeList usernames to sync (optional; the list must be public) |
| Check Interval | How often to check for new episodes (minutes) |
| Download / Delete Statuses | Which list statuses (`CURRENT`, `COMPLETED`, …) and media statuses (`RELEASING`, `FINISHED`, …) are eligible for download or auto-deletion |
| Max Episodes per Anime | Ceiling of kept episodes per anime, and the width of the pack-selection window |
| Max Concurrent Downloads | How many torrents download at once; the rest wait in the queue |
| Min Free Disk (GiB) | Free space the library volume keeps; a torrent that would go below it is not added |
| Max Batch / Episode Torrent Size | Size ceilings (GiB) dropping oversized results from the search |
| Min Seeders / Max Search Pages | Nyaa result floor and how deep the paginated search may go |
| Rename files to a standard format | Name the library hardlink `Anime Name - E05.mkv`, batch packs included (useful for Plex/Jellyfin) |
| Notifications | Webhook presets and the batching window |

Full field-by-field reference: [Config Reference](docs/agents/config.md).

## Troubleshooting

**Daemon won't start**
- Check if port 8091 is in use: `ss -tlnp | grep 8091` (Linux) or `lsof -nP -iTCP:8091 -sTCP:LISTEN` (macOS)
- Make sure the completed anime path is set
- Check the service: `systemctl --user status autoanimedownloader` (Linux) or `launchctl print gui/$(id -u)/io.github.icarosuper.autoanimedownloader` (macOS)
- Read the log: `~/.autoAnimeDownloader/daemon.log` (Linux and macOS) or `%APPDATA%\.autoAnimeDownloader\daemon.log` (Windows)

**Downloaded but nothing shows up in the library**
- The library filesystem must support hardlinks (exFAT/FAT32 and some SMB shares don't) — the daemon rejects such a path on save
- Check the logs for `Organize:` messages: `autoanimedownloader logs --search Organize`

**Anime not found on Nyaa**
- The anime title from Anilist may not match Nyaa's naming — paste a magnet directly on the anime's detail page (per anime or per episode)
- Relax or adjust the subtitle group / resolution filters

**No torrents matching filters**
- Check your priority lists (resolution, fansub) and the ignore list on `#/priorities`
- Lower `min_seeders` or raise the size ceilings — results below/above them are dropped before ranking

**Downloads stuck as "queued"**
- That's the concurrency limit (`max_concurrent_downloads`); raise it, or prioritize a torrent from the Downloads screen

**Nothing is being added anymore**
- Free space minus the queue's remaining write may be below `min_free_disk_gb` — the dashboard shows a low-disk warning while that's the case

**Frontend not loading**
- The frontend is embedded — if the daemon is running, the UI should work
- Verify API is reachable: http://localhost:8091/api/v1/status
- Check browser console for errors

## Contributing

Contributions are welcome! See [CONTRIBUTING.md](CONTRIBUTING.md) for details.

## License

Licensed under the [GNU General Public License v3.0](https://www.gnu.org/licenses/gpl-3.0.html) — see [LICENSE](LICENSE) for details.

## Credits

- Backend: [Go](https://golang.org/)
- Frontend: [Svelte](https://svelte.dev/)
- BitTorrent client: [rain](https://github.com/cenkalti/rain)
- Watch list: [Anilist](https://anilist.co/), [MyAnimeList](https://myanimelist.net/)
- Torrents: [Nyaa](https://nyaa.si/)
