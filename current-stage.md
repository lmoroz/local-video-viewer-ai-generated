# Current Project State

## Project essence

A YouTube clone for viewing local video files downloaded with yt-dlp.
It is a Windows desktop app on [Wails v3](https://v3.wails.io/): a Go backend reads the library from disk and serves it over HTTP to a Vue 3 frontend running in WebView2.

## History

Up to 1.2.0 the app was Electron + an Express/TypeScript backend.
In 2.0.0 it was rewritten on Wails v3 + Go, tracked in the epic [#1](https://github.com/lmoroz/local-video-viewer/issues/1) and delivered in sub-issues #2–#8; the issues and their comments hold the measurements behind the decisions below.

## Technology stack

### Desktop shell

- **Framework**: Wails v3.1.0 (WebView2), Windows only
- **Distribution**: NSIS installer (per user, no admin rights) and a portable zip, both from `wails3 package`

### Backend

- **Language**: Go 1.26, module at the repository root
- **HTTP**: `net/http` (`ServeMux` routing), mounted into the Wails asset server
- **Key libraries**:
  - `hashicorp/golang-lru/v2` (metadata cache)
  - `golang.org/x/sync/errgroup` (concurrent scanning)
  - `golang.org/x/text` (normalisation, collation)
  - `reiver/go-porterstemmer` (English stemming; Russian is a port of `natural`'s `PorterStemmerRu`)
- **Tests**: `go test -race ./...`

### Frontend

- **Build Tool**: Vite
- **Framework**: Vue 3 (Script Setup)
- **Routing**: Vue Router 4 (hash history, lazy loading)
- **UI/Styling**: TailwindCSS v4, Bootstrap Icons
- **Video Player**: Video.js + @videojs/http-streaming
- **Desktop runtime**: `@wailsio/runtime` (window controls, system browser, Go bindings)
- **Utilities**: axios, @vueuse/core
- **Linting**: Eslint, Prettier

## Current functionality

- View the list of playlists in the selected folder.
- Tabs on the main page: Playlists, Videos, Search.
- **Advanced grouping and sorting**:
  - Sort playlists and videos (by date, author).
  - Grouping videos (by date, author, **playlist**).
  - Sorting/grouping control on the Search tab.
  - Saving view settings between sessions.
  - **Synchronized sorting**: Playlist sorting preference is preserved when navigating to the video player.
- View a general list of all videos in a folder sorted by date (using metadata titles).
- Search by title: `"exact phrase"`, `+required` terms, Russian and English stemming.
- View a list of videos in a playlist (with auto-scrolling to the current video and a counter).
- Viewing videos (Video.js), resuming from the saved position.
- **Full chapters support**:
  - Chapters are extracted from `*.info.json` files and cached.
  - Interactive chapters sidebar with seek functionality.
  - Current chapter name displayed in video player controls.
  - Chapter markers on video timeline.
- **Smart playlist naming**: playlist titles come from `000 - *.info.json`.
- ID-based routing.
- Global "Home" button.
- Dark theme with **Glassmorphism effects** in the header.
- Video viewing progress (Local Storage) displayed on video cards.
- **Improved 'Back' button behavior**: Mimics browser history navigation (window.history) with fallback logic.
- **Smart Scroll Restoration**: Remembers scroll position on the Home page when navigating away and restores it upon return.
- **Portable mode**: with `portable.txt` next to the exe, settings, progress and the metadata cache live in `data\` beside it; an unwritable folder falls back to `%APPDATA%` with a warning.
- **Desktop window**: frameless with an acrylic backdrop and a custom title bar; middle click on an in-app link opens it in a new window; external links open in the system browser.
- **Playlist Cache Management**:
  - "Clear Cache" button on playlist pages (floating button, bottom-right).
  - Clears cached metadata for a specific playlist and all its videos.
  - Automatically reloads playlist data after cache clearing.
  - Cache-busting parameter on the reload.
  - Visual feedback with loading indicator during cache operations.

## Project Structure

### File Tree

```text
.
├── main.go                   # Wails app: data paths, cache, indexer, API, media server, windows, shutdown
├── go.mod / go.sum           # Go module (Go 1.26, Wails v3.1.0)
├── Taskfile.yml              # wails3 build / dev / package tasks
├── internal/
│   ├── appdata/              # Data folders: user profile, or next to the exe in portable mode
│   ├── library/              # *.info.json cache (LRU, persisted) and the library indexer
│   ├── search/               # Title search, RU/EN stemming
│   ├── api/                  # REST API on the asset server, loopback media server
│   └── desktop/              # Window options, WindowService (bound to the frontend)
├── build/
│   ├── config.yml            # Product info and version (source of exe/installer metadata)
│   ├── appicon.png           # App icon source
│   ├── Taskfile.yml          # Common build tasks
│   └── windows/              # Windows icon, manifest, exe metadata, NSIS installer script, portable.txt
├── frontend/                 # Vue 3 + Vite (FSD)
│   ├── bindings/             # Generated Go bindings (wails3 generate bindings)
│   ├── public/               # Static resources
│   ├── src/
│   │   ├── app/              # App.vue, main.js, router, global styles
│   │   ├── entities/         # settings (useSettings), video (VideoInfo)
│   │   ├── features/         # filesystem (PathInput), search (SearchInput)
│   │   ├── pages/            # home, playlist, search, video
│   │   ├── shared/           # api client, lib (utils, animations, link handlers), ui
│   │   └── widgets/          # video-player, playlist-sidebar, chapters-sidebar, sticky-header,
│   │                         # home-button, list-card, video-list, window-title-bar, just-button
│   ├── index.html
│   ├── vite.config.js        # Vite, CSP, Wails plugin, @bindings alias
│   └── package.json
├── scripts/                  # process-courses.js (standalone Node CLI) and its README
├── docs/Changelog.md
├── current-stage.md          # This file
├── readme.md                 # Specification and launch instructions
└── todo.md
```

## Architecture

### Request flow

1. The window loads the embedded `frontend/dist` from the Wails asset server (`http://wails.localhost`).
2. The frontend calls `/api/*` on the same origin; `api.Server.Middleware` takes those requests before the asset handler.
3. JSON endpoints scan the library through `library.Indexer`, which reads metadata through `library.MetadataCache`.
4. `<img>`/`<video>` sources are `/api/file?path=...`; the server checks access and answers `302` to the loopback media server, which streams the file with full HTTP range support.

### Backend modules

- **`internal/appdata`**: picks the data folders. Without `portable.txt` next to the exe: the cache in `%APPDATA%\LocalVideoViewer\cache`, the WebView2 profile at the Wails default. With it: `data\cache` and `data\webview` next to the exe (`Windows.WebviewUserDataPath`), after proving the folder is writable; otherwise it falls back to the profile and `main.go` shows a warning dialog.
- **`internal/library`**
  - `MetadataCache`: parsed `*.info.json` by path, valid while file mtime and size match; LRU of 15000 entries; persisted to `metadata-cache.v1.json` in the cache folder chosen by `appdata` with a debounced atomic write; `Close` flushes and waits for an in-flight save.
  - `Indexer`: playlists (folders with a `000 - ` file), playlist videos, a recursive list of all videos (newest first), playlist lookup and per-playlist cache clearing. One playlist ID rule everywhere: the `id` of `000 - *.info.json`, else the first `[ID]` in the first `000 - ` file name. Concurrency is a semaphore taken only around single filesystem/cache operations, so nested scans cannot deadlock.
- **`internal/search`**: query parsing, scoring (phrase 100, word 50, stem 30, substring 10), ranking (score, upload date, en-US collation). Stemming keeps exact parity with the former Node backend.
- **`internal/api`**: `/api/playlists`, `/api/playlist/{id}`, `DELETE /api/playlist/{id}/cache`, `/api/videos`, `/api/search`, `/api/file`. Files are served only for absolute paths inside libraries scanned in the current session.
  - Media server: `127.0.0.1`, random port, random per-run path token, `Host` check, GET/HEAD only. If it cannot start, `/api/file` serves files itself in 2 MB ranges.
- **`internal/desktop`**: `WindowOptions` (frameless, translucent, acrylic, 1280×800) and `WindowService.OpenWindow(route)`, which accepts in-app paths only.
- **`main.go`**: resolves the data folders and wires everything; shutdown (media server, cache flush) runs both in `OnShutdown` and after `app.Run()` returns.

### Frontend (FSD Architecture)

- **`app`**: Initialization layer. Contains global styles, router, and entry point; registers the middle-click and external-link handlers.
- **`pages`**: Flat page slices. Collect widgets and features to display specific routes (`HomePage`, `VideoPage`, etc).
- **`widgets`**: Large independent blocks.
  - **`VideoPlayer`**: Wrapper over Video.js with custom UI; restores the saved position.
  - **`PlaylistSidebar`**: Sidebar with a list of videos.
  - **`WindowTitleBar`**: Custom title bar (Wails runtime window controls, `--wails-draggable`).
  - **`HomeButton`**: Navigation button to return to the home page.
  - **`JustButton`**: Generic button component.
  - **`StickyHeader`**: Unified sticky header for pages.
- **`features`**: Specific user scenarios.
  - **`PathInput`**: Entering the path to the library folder.
  - **`SearchInput`**: Global search.
- **`entities`**: Business logic and data models.
  - **`useSettings`**: `useStorage`-based settings (volume, path history, sorting, progress).
- **`shared`**: Reusable infrastructure code.
  - **`api`**: Axios client on relative `/api` URLs.
  - **`lib`**: Formatting utilities, animations, `useMuddleClickHandler` (new window), `useExternalLinks` (system browser).

## Platform quirks

Facts about Wails v3.1.0 / WebView2 on Windows that shaped the code; each was found by measurement or a live check.

- **The asset server buffers whole responses** before handing them to WebView2 (`internal/assetserver/webview/responsewriter_windows.go` in Wails). Serving a 1.4 GB video through it crashed the process (out of memory). Hence capped ranges as a fallback and the loopback media server as the main path.
- **Seeking right after load reads an MKV linearly.** The player restores the saved position immediately; Chromium then scans the file until the demuxer has its index. In 2 MB asset-server ranges that took 3–13 s per seek on a 1.4 GB file; over the loopback server 0.3–0.9 s (numbers in #6).
- **`304` becomes `500`.** The asset server rewrites `304 Not Modified` to `500` (WebView2 hangs on 304), so asset-server file responses carry no `Last-Modified`/`ETag` and conditional request headers are dropped.
- **`fetch()` across the media redirect needs CORS.** `<video>` and `<img>` follow the cross-origin redirect fine; the frontend never fetches files with `Range`.
- **`OnShutdown` does not run when the last window closes**; only `App.Quit()` triggers it. `main.go` also runs shutdown after `app.Run()` returns.
- **`target="_blank"` is not handled** by Wails: WebView2 would open a bare popup. External links go to `Browser.OpenURL`.
- **Every exported method of a bound service becomes a frontend binding**, with models for its parameter types. Services stay minimal and use `application.Get()`.
- **`wails3 dev` proxies to tcp4 `127.0.0.1`**, while Vite's default `localhost` may bind `::1` only; `vite.config.js` pins `127.0.0.1:9245`.
- **`wails3 update build-assets`** recreates `build/darwin|ios|linux` on every run (they are gitignored), and `wails3 generate icons` needs `-macfilename ""` on a Windows-only layout.
- **The console shows a `404` for `/wails/custom.js`**: an optional hook the Wails runtime always requests; the path is handled by Wails itself.
- **Node's `fs.readdir` on Windows returned names sorted by bytes** (not the raw NTFS order); `os.ReadDir` matches it, and the playlist "default" sort relies on it.

## Utilities

### Course Processing Script

**Location**: `scripts/process-courses.js`

Automated tool for processing manually downloaded courses into a format compatible with video-viewer (yt-dlp emulation):

**Key Features:**

- Scanning course structure (flat or nested)
- Merging videos from nested folders into MKV with chapters
- Generating .info.json for playlists and videos
- Extracting thumbnails via ffmpeg
- Automatic removal of numbering from titles
- Idempotency (safe to run multiple times)
- Deterministic IDs (SHA-256)

**Usage** (from the repository root):

```bash
node scripts/process-courses.js /path/to/courses
node scripts/process-courses.js sample --dry-run --verbose
```

**Technical Details:**

- Uses MKV container for support of all codecs (WebM/VP8/VP9/H.264/H.265)
- Copies streams without re-encoding (`ffmpeg -c copy`)
- Chapters with correct absolute timestamps
- Skips already processed courses and files
- Completes partially processed courses

**Requirements:**

- ffmpeg and ffprobe in PATH
- Node.js v14+ (built-in modules only, no `npm install` needed)
