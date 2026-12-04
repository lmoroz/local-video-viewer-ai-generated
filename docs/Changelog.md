# Changelog

## [Unreleased] — 2026-12-04 23:18

### Added

- Go metadata cache for yt-dlp `*.info.json` files in `internal/library` ([#3](https://github.com/lmoroz/local-video-viewer-ai-generated/issues/3)): keeps only the fields the UI needs, revalidates entries by file mtime and size, bounded LRU (15000 entries), persisted to `metadata-cache.v1.json` with a debounced atomic write and a `Close` that waits for an in-flight save. Not wired into the app yet.
- `.gitattributes` keeps Go sources, `go.mod` and `go.sum` in LF, so `core.autocrlf` no longer makes `gofmt -l` flag every file.

### Changed

- Metadata parsing tolerates `null` and wrongly typed fields: only that field is lost, where the Node backend dropped all metadata of the file.

### Fixed

- Clearing a playlist's cache no longer also clears sibling folders whose names start with the same string (`…/Course` vs `…/Course 2`); the Node backend compared raw string prefixes.

## [Unreleased] — 2026-12-04 23:09

### Added

- Wails v3 project scaffold at the repository root: `main.go` (single window serving the embedded `frontend/dist`), `go.mod` (Go 1.26, Wails v3.1.0), `Taskfile.yml` and Windows-only `build/` assets with product info and NSIS installer config ([#2](https://github.com/lmoroz/local-video-viewer-ai-generated/issues/2)).
- `build:dev` script in `frontend/package.json`, required by `wails3 dev`.
- Generated Wails bindings in `frontend/bindings/`.

### Changed

- `.gitignore`: Wails build output (`/bin`, `/*.exe`, `.task`) and the non-Windows `build/` folders that `wails3 update build-assets` recreates.
- Icon generation task writes only the Windows `.ico` (`-macfilename ""`), since the default macOS output path fails on a Windows-only layout.
