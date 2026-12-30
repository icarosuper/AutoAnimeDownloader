# Distribution / installation

How the app is installed today and what is worth adding. Ordered by return on effort.

## Today

- **AUR** — `autoanimedownloader-bin` repackages the release zips and gets its `pkgver` and
  checksums bumped by hand on every release (helper outside the repo);
  `autoanimedownloader-git` builds from `master` and needs no bump. The stamp steps, including
  this bump, are in the [release skill](../.claude/skills/release/SKILL.md)
- **GitHub Releases zip** + `make install-user` / `sudo make install-global` (`infra/linux/Makefile`),
  or `install.sh` (curl | bash) wrapping the same `install-user` — see section 2
- **macOS** — one universal zip with `make install-user` (`infra/macos/Makefile`): binaries in
  `~/.local/bin` and a launchd user agent. `install.sh` covers it too. Signed ad hoc, not notarized,
  so a zip downloaded by the browser needs its quarantine attribute removed; `curl` does not set it
- **Windows** — a standalone exe, runs in the tray with no window, no service and no installer

None of these gives **automatic updates**. That's the main gap, not the lack of a one-liner.

## 1. Docker image on ghcr — biggest win

`docker/Dockerfile` already exists and is already built in CI (the integration job in `build.yml`),
but it's never published. For a headless daemon with a web UI (same shape as Sonarr/Radarr), the
homelab/NAS audience expects `docker compose up -d`.

Cost: ~15 lines in `.github/workflows/release.yml`, no new file, no new script to maintain.

```yaml
  release-docker:
    needs: build-frontend
    runs-on: ubuntu-latest
    permissions: { contents: read, packages: write }
    steps:
      - uses: actions/checkout@v4
      - uses: docker/setup-buildx-action@v3
      - uses: docker/login-action@v3
        with: { registry: ghcr.io, username: ${{ github.actor }}, password: ${{ secrets.GITHUB_TOKEN }} }
      - uses: docker/build-push-action@v6
        with:
          context: .
          file: docker/Dockerfile
          platforms: linux/amd64,linux/arm64
          push: true
          tags: |
            ghcr.io/icarosuper/autoanimedownloader:${{ needs.build-frontend.outputs.version }}
            ghcr.io/icarosuper/autoanimedownloader:latest
```

Win: installing, updating (`docker compose pull`) and uninstalling become one command, on any
distro, Synology, unRAID, TrueNAS. All that's missing is a README section with a ~10-line compose
file (a volume for `completed_anime_path` and one for the data, port 8091).

## 2. `install.sh` (curl | bash) — shipped

Serves whoever runs bare-metal outside Arch. `install.sh` at the repo root wraps the existing
`make install-user`:

```bash
curl -fsSL https://raw.githubusercontent.com/icarosuper/AutoAnimeDownloader/master/install.sh | bash
```

It shipped before the ghcr image: it depends on neither. It reads the latest release from the
GitHub API, picks the zip by its `_Linux_x86_v` / `_Linux_Arm64_v` / `_macOS_v` suffix (so the project prefix in
the asset name can change in the rename without breaking it), checks the `.sha256` that `release.yml`
already publishes, and runs the `Makefile` inside the zip.

Checking the `.sha256` is **not optional** — it's curl straight into bash. Still no automatic
updates: whoever installed this way runs the script again (`install-user` stops the service,
replaces the binaries and starts it).

## Evaluated and discarded

- **`go install`** — doesn't work. `dist/` is gitignored and the `//go:embed dist/*`
  (`src/internal/frontend/embed.go`) breaks without the bun build first. It would only work by
  committing `dist/`, which isn't worth it.
- **Homebrew** — discarded when there was no macOS build. There is one now, so a tap is worth
  reevaluating; it would bring updates through `brew upgrade`.
- **Scoop / Winget** — Scoop is a JSON file in a bucket, cheap. Windows today is a single exe that
  runs in the tray and can start at login (off by default), with no installer; wait for the "proper
  Windows release" section in the TODO before picking a package manager.
- **.deb / .rpm (nfpm)** — covers Debian/Ubuntu/Fedora with `apt install ./x.deb`, but without a
  hosted repo there are no automatic updates either. Docker covers that audience with less work.
- **Flatpak / Snap / Nix** — disproportionate weight for a daemon.
