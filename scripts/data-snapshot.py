#!/usr/bin/env python3
"""Copies the SHAPE of a real installation, without its videos, so make sandbox can replay it.

  capture   runs on the machine with the installation. Read-only. Prints one JSON document:
            the data-dir state files, the library tree (names, sizes, mtimes, which files are
            hardlinks of each other) and the torrent list from the running daemon's API.
              ssh <host> python3 - capture < scripts/data-snapshot.py > snapshot.json

  rebuild   runs here. Recreates that tree as sparse files (right size, no disk used, same
            hardlinks) plus the data dir, rewriting every library path to the sandbox's:
              python3 scripts/data-snapshot.py rebuild snapshot.json SEED_DIR
            then: SANDBOX_SEED=SEED_DIR SANDBOX_ANILIST_SCENARIO=down bash scripts/sandbox.sh
            (the mock AniList fails, and the pass runs on the captured anilist_cache)

What is left out, on purpose:
- session.db (the torrent client's resume database): with it the sandbox would announce the real
  torrents to their trackers from this machine. Torrents seeding with no record cannot be replayed.
- webhooks: their URLs and headers hold tokens. The rebuilt config has none.
- logs, crash files.

The snapshot holds anime names and paths: keep it out of git (.sandbox/ and the scratchpad are).
"""
import json
import os
import sys
import urllib.request

STATE_FILES = [
    "downloaded_episodes",
    "blocked_episodes",
    "anime_settings",
    "standalone_animes",
    "anime_ids_are_media_ids",
    "notification_state",
    "download_root.id",
    "config.json",
    # The pass falls back to it when AniList fails: with SANDBOX_ANILIST_SCENARIO=down the sandbox
    # runs on the captured lists instead of the mock's single test anime.
    "anilist_cache",
]
# Small dot-files inside the library worth their content: the download-root marker pair
# (decisions/034) has to match download_root.id, or the sandbox boots into a root swap.
MARKERS = {".aad_root", ".ignore"}


def capture(data_dir, api):
    raw_config = open(os.path.join(data_dir, "config.json"), "rb").read()
    try:
        library = json.loads(raw_config)["completed_anime_path"].rstrip("/")
    except (ValueError, KeyError):
        sys.exit("config.json is unreadable here; pass the library path by hand (not supported yet)")

    state = {}
    for name in STATE_FILES:
        path = os.path.join(data_dir, name)
        if os.path.exists(path):
            state[name] = open(path, encoding="utf-8", errors="replace").read()
    cfg = json.loads(state["config.json"])
    cfg.get("notifications", {})["webhooks"] = []
    state["config.json"] = json.dumps(cfg, indent=2)

    files, dirs = [], []
    for root, dirnames, filenames in os.walk(library):
        rel_root = os.path.relpath(root, library)
        for d in dirnames:
            dirs.append(os.path.normpath(os.path.join(rel_root, d)))
        for f in filenames:
            path = os.path.join(root, f)
            st = os.lstat(path)
            if not os.path.isfile(path) or os.path.islink(path):
                continue
            entry = {
                "path": os.path.normpath(os.path.join(rel_root, f)),
                "size": st.st_size,
                "mtime": st.st_mtime,
                "inode": f"{st.st_dev}:{st.st_ino}",
            }
            if f in MARKERS and st.st_size < 4096:
                entry["content"] = open(path, encoding="utf-8", errors="replace").read()
            files.append(entry)

    try:
        torrents = json.load(urllib.request.urlopen(api + "/api/v1/torrents", timeout=10))["data"]
        torrents = [{k: t.get(k) for k in ("hash", "name", "bytes_total", "status")} for t in torrents]
    except OSError as err:
        print(f"warning: torrent list unavailable ({err})", file=sys.stderr)
        torrents = None

    json.dump({"library": library, "state": state, "dirs": dirs, "files": files, "torrents": torrents}, sys.stdout)


def rebuild(snapshot_path, seed_dir, library):
    snap = json.load(open(snapshot_path, encoding="utf-8"))
    old = snap["library"]
    library = os.path.abspath(library)
    data_dir = os.path.join(seed_dir, "home", ".autoAnimeDownloader")
    lib_out = os.path.join(seed_dir, "library")
    os.makedirs(data_dir, exist_ok=True)
    os.makedirs(lib_out, exist_ok=True)

    def moved(path):
        return library + path[len(old):] if path.startswith(old) else path

    for name, content in snap["state"].items():
        if name == "downloaded_episodes":
            lines = []
            for line in content.splitlines():
                if line.strip():
                    rec = json.loads(line)
                    rec["library_paths"] = [moved(p) for p in rec.get("library_paths") or []]
                    line = json.dumps(rec, ensure_ascii=False)
                lines.append(line)
            content = "\n".join(lines) + "\n"
        if name == "config.json":
            cfg = json.loads(content)
            cfg["completed_anime_path"] = library
            # The account names stay: they are the keys of the captured anilist_cache.
            cfg["min_free_disk_gb"] = 0
            content = json.dumps(cfg, indent=2)
        with open(os.path.join(data_dir, name), "w", encoding="utf-8") as f:
            f.write(content)

    for d in snap["dirs"]:
        os.makedirs(os.path.join(lib_out, d), exist_ok=True)
    first_by_inode = {}
    for entry in snap["files"]:
        dest = os.path.join(lib_out, entry["path"])
        os.makedirs(os.path.dirname(dest), exist_ok=True)
        if os.path.lexists(dest):
            os.remove(dest)
        src = first_by_inode.get(entry["inode"])
        if src:
            os.link(src, dest)
            continue
        with open(dest, "w", encoding="utf-8") as f:
            if "content" in entry:
                f.write(entry["content"])
        if "content" not in entry:
            os.truncate(dest, entry["size"])
        os.utime(dest, (entry["mtime"], entry["mtime"]))
        first_by_inode[entry["inode"]] = dest

    if snap.get("torrents") is not None:
        with open(os.path.join(seed_dir, "torrents.json"), "w", encoding="utf-8") as f:
            json.dump(snap["torrents"], f, indent=1)
    print(f"rebuilt {len(snap['files'])} files ({len(first_by_inode)} inodes) under {lib_out}")
    print(f"library paths rewritten {old} -> {library}")


def main(argv):
    if len(argv) >= 1 and argv[0] == "capture":
        data_dir = argv[1] if len(argv) > 1 else os.path.expanduser("~/.autoAnimeDownloader")
        api = argv[2] if len(argv) > 2 else "http://localhost:8091"
        capture(data_dir, api)
    elif len(argv) >= 3 and argv[0] == "rebuild":
        # The sandbox serves the library from .sandbox/library; records must point there.
        default_lib = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", ".sandbox", "library")
        rebuild(argv[1], argv[2], argv[3] if len(argv) > 3 else default_lib)
    else:
        sys.exit(__doc__)


if __name__ == "__main__":
    main(sys.argv[1:])
