# Changelog

## [Unreleased] — 2026-12-04 23:09

### Added

- Wails v3 project scaffold at the repository root: `main.go` (single window serving the embedded `frontend/dist`), `go.mod` (Go 1.26, Wails v3.1.0), `Taskfile.yml` and Windows-only `build/` assets with product info and NSIS installer config ([#2](https://github.com/lmoroz/local-video-viewer-ai-generated/issues/2)).
- `build:dev` script in `frontend/package.json`, required by `wails3 dev`.
- Generated Wails bindings in `frontend/bindings/`.

### Changed

- `.gitignore`: Wails build output (`/bin`, `/*.exe`, `.task`) and the non-Windows `build/` folders that `wails3 update build-assets` recreates.
- Icon generation task writes only the Windows `.ico` (`-macfilename ""`), since the default macOS output path fails on a Windows-only layout.
