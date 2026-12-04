# Changelog

2.0.0 replaces the Electron + Express/TypeScript app (1.2.0) with Wails v3 + Go ([#1](https://github.com/lmoroz/local-video-viewer/issues/1)); the entries dated 2026-12-04/05 below are its steps.

## [2.1.0] — 2026-12-05 01:01

### Added

- Portable mode ([#17](https://github.com/lmoroz/local-video-viewer/issues/17)): with `portable.txt` next to `LocalVideoViewer.exe`, settings, playback progress (the WebView2 profile) and the metadata cache are kept in `data\` beside the exe instead of `%APPDATA%`. If that folder is not writable, the app falls back to `%APPDATA%` and shows a warning.
- `wails3 package` also produces `bin/LocalVideoViewer-amd64-portable.zip` (exe + `portable.txt`); `wails3 task package:portable` builds only the zip.

## [2.1.0] — 2026-12-05 00:46

### Changed

- The repository is renamed to `lmoroz/local-video-viewer`; the Go module path, imports, generated bindings and documentation links follow. Wails derives binding IDs from the module path, so the bindings are regenerated (`WindowService.OpenWindow` changes ID).

## [2.0.0] — 2026-12-05 00:25

### Added

- Windows NSIS installer via `wails3 package` ([#8](https://github.com/lmoroz/local-video-viewer/issues/8)): per-user install into `%LOCALAPPDATA%\Programs\LocalVideoViewer` without a UAC prompt, as the electron-builder installer did; ~11 MB instead of the Electron bundle.

### Changed

- Version 2.0.0 in `frontend/package.json` and `build/config.yml` (exe metadata and installer).
- `scripts/process-courses.js` runs from the repository root (`node scripts/process-courses.js`); it uses only built-in Node modules.
- `readme.md` and `current-stage.md` describe the Wails/Go app, its architecture and the platform quirks found during the migration.

### Removed

- `backend/`: Electron main/preload, Express server, electron-builder config, the TypeScript services and their Vitest suites (ported to Go in #3–#6).

## [2.0.0] — 2026-12-05 00:16

### Changed

- The frontend runs on the Wails runtime ([#7](https://github.com/lmoroz/local-video-viewer/issues/7)): window controls via `@wailsio/runtime`, title bar dragging via `--wails-draggable`, relative `/api` URLs instead of the Electron port handshake, `is-electron` body class renamed to `is-desktop`.
- Windows are frameless with an acrylic backdrop (`internal/desktop.WindowOptions`), as in the Electron build.
- Production CSP drops `lmorozlvp:` and `localhost:*`; images and media allow only `self` and the loopback media server (`http://127.0.0.1:*`) instead of any `http:`.
- Vite's dev server binds `127.0.0.1:9245`, which `wails3 dev` proxies to (the default `localhost` resolved to IPv6 only).

### Added

- `WindowService.OpenWindow(route)`: middle click on an in-app link opens its route in a new window; only in-app paths are accepted.
- External links (uploader, links in descriptions) open in the system browser via `Browser.OpenURL`; Wails does not handle `target="_blank"` itself.

### Removed

- Electron bridge usage in the frontend (`window.electronAPI`, `window.__BACKEND_URL__`). The Electron build and the Express dev setup no longer work; they are removed in #8.

## [2.0.0] — 2026-12-04 23:59

### Added

- Go HTTP API in `internal/api` ([#6](https://github.com/lmoroz/local-video-viewer/issues/6)): `/api/playlists`, `/api/playlist/{id}`, `DELETE /api/playlist/{id}/cache`, `/api/videos`, `/api/search`, `/api/file` with the Express status codes and error texts, mounted into the Wails asset server.
- Loopback media server: `/api/file` checks access and redirects to `http://127.0.0.1:<random port>/<per-run token>/file`, which streams files with full HTTP range support (Host check, GET/HEAD only). Without it, files are served through the asset server in 2 MB ranges.
- `main.go` wires the metadata cache (`%APPDATA%\LocalVideoViewer\cache\metadata-cache.v1.json`), indexer, API and media server, and saves the cache on exit.

### Changed

- `/api/file` serves only absolute paths inside libraries scanned in the current session; the Express backend served any file on disk.
- `.gitattributes` keeps the generated `frontend/bindings` in LF.

### Fixed

- The cache is saved and the media server closed when the window is closed: Wails v3.1.0 runs `OnShutdown` only from `App.Quit()`, not when the last window closes.
- A cancelled scan stops deterministically: the indexer's semaphore `select` used to pick a free slot over a cancelled context about half of the time.

## [2.0.0] — 2026-12-04 23:35

### Added

- Go title search in `internal/search` ([#5](https://github.com/lmoroz/local-video-viewer/issues/5)): `"exact phrase"`, `+required` terms and plain words, scored by phrase / exact word / stem / substring, ranked by score, upload date, then en-US title collation. Results match the Node backend on the sample libraries. Not wired into the app yet.
- Russian stemmer ported line by line from `natural`'s `PorterStemmerRu` (identical output on 27k Russian words); English uses the classic Porter stemmer (`reiver/go-porterstemmer`), as `natural` did.

### Fixed

- A Russian word whose stem took the derivational branch without a derivational suffix no longer crashes the search (`natural` threw a `TypeError` there).

## [2.0.0] — 2026-12-04 23:27

### Added

- Go library indexer in `internal/library` ([#4](https://github.com/lmoroz/local-video-viewer/issues/4)): `ScanPlaylists`, `ScanPlaylistVideos`, `ScanAllVideos` (newest first), `FindPlaylistPath`, `ClearPlaylistCache`. Playlist IDs, fields and video order match the Node backend on the sample libraries. Not wired into the app yet.

### Changed

- One playlist ID rule (the `id` of `000 - *.info.json`, else the first `[ID]` in the name) for listing, lookup and the all-videos list; the Node backend looked folders up by the bracket only.
- `ctime` of a video is the file creation time; videos with the same upload date are ordered by path instead of task completion order.
- Sidecar files (`.info.json`, `.description`, thumbnails) are matched case-insensitively.

### Removed

- The chokidar watcher (the metadata cache revalidates by mtime) and the unused `vInfos` / `durations` playlist fields.

### Fixed

- Scanning 50+ playlist folders no longer deadlocks: the Node backend shared one `p-limit(50)` between playlist tasks and the video tasks they waited for.
- The all-videos list names a video's playlist after `000 - *.info.json`; the Node backend parsed the first `000 - ` file, often the `.description`, and fell back to the folder name.

## [2.0.0] — 2026-12-04 23:18

### Added

- Go metadata cache for yt-dlp `*.info.json` files in `internal/library` ([#3](https://github.com/lmoroz/local-video-viewer/issues/3)): keeps only the fields the UI needs, revalidates entries by file mtime and size, bounded LRU (15000 entries), persisted to `metadata-cache.v1.json` with a debounced atomic write and a `Close` that waits for an in-flight save. Not wired into the app yet.
- `.gitattributes` keeps Go sources, `go.mod` and `go.sum` in LF, so `core.autocrlf` no longer makes `gofmt -l` flag every file.

### Changed

- Metadata parsing tolerates `null` and wrongly typed fields: only that field is lost, where the Node backend dropped all metadata of the file.

### Fixed

- Clearing a playlist's cache no longer also clears sibling folders whose names start with the same string (`…/Course` vs `…/Course 2`); the Node backend compared raw string prefixes.

## [2.0.0] — 2026-12-04 23:09

### Added

- Wails v3 project scaffold at the repository root: `main.go` (single window serving the embedded `frontend/dist`), `go.mod` (Go 1.26, Wails v3.1.0), `Taskfile.yml` and Windows-only `build/` assets with product info and NSIS installer config ([#2](https://github.com/lmoroz/local-video-viewer/issues/2)).
- `build:dev` script in `frontend/package.json`, required by `wails3 dev`.
- Generated Wails bindings in `frontend/bindings/`.

### Changed

- `.gitignore`: Wails build output (`/bin`, `/*.exe`, `.task`) and the non-Windows `build/` folders that `wails3 update build-assets` recreates.
- Icon generation task writes only the Windows `.ico` (`-macfilename ""`), since the default macOS output path fails on a Windows-only layout.
