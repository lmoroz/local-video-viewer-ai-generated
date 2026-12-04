# Current Project State

## Project essence

A YouTube clone for viewing local video files. The application consists of a
backend server (Express/Electron) for reading the file system and a frontend
client (Vue 3) for displaying the interface.

## Migration status

The desktop shell is being migrated from Electron + Express to Wails v3 + Go, tracked in [#1](https://github.com/lmoroz/local-video-viewer-ai-generated/issues/1) and delivered in sub-issues #2–#8.
The app is allowed to be non-functional between steps; the Electron build stays the working one until #7.

- Done: Wails v3 scaffold at the repository root (`main.go`, `go.mod`, `Taskfile.yml`, `build/`): one window serving the embedded `frontend/dist` (#2).
- Done: Go metadata cache for `*.info.json` in `internal/library` (#3): bounded LRU validated by file mtime and size, persisted to `metadata-cache.v1.json` with a debounced atomic write; not wired into the app yet.
- Done: Go library indexer in `internal/library` (#4): playlists, playlist videos, recursive list of all videos, playlist lookup and per-playlist cache clearing; output checked against the Node backend on `sample/`, `sample-yt-dlp/` and `folder-sample/`; not wired into the app yet.
- Done: Go title search in `internal/search` (#5): same scoring, query syntax and ranking as the Node backend; results checked identical on 29 queries over the sample libraries; not wired into the app yet.
- Done: Go HTTP API in `internal/api`, wired into `main.go` (#6): the Express REST shape on the Wails asset server; `/api/file` serves only files inside libraries scanned in the session and redirects to a loopback media server (`127.0.0.1`, random port, per-run token) for real HTTP streaming; the metadata cache lives in `%APPDATA%\LocalVideoViewer\cache` and is saved on exit.
- Done: frontend on the Wails runtime (#7): frameless acrylic window with the custom title bar, middle click opens a route in a new window (`internal/desktop`), external links open in the system browser, relative API URLs, CSP limited to `self` plus the loopback media server. The Wails build works end to end; the Electron build no longer does.
- Next: packaging and removal of `backend/` (#8).

## Technology stack

### Backend

- **Runtime**: Node.js
- **Framework**: Express.js
- **Desktop Wrapper**: Electron
- **Language**: TypeScript
- **Key Libraries**:
  - `fs-extra` (working with the file system)
  - `cors` (CORS configuration)
  - `lru-cache` (In-Memory cache)
  - `p-limit` (concurrency limiter)
  - `chokidar` (filesystem changes handler)
  - `zod` (validation)
  - `pino` (logging)
  - `natural` (text processing)
  - **Linting**: Eslint, Prettier

### Frontend

- **Build Tool**: Vite
- **Framework**: Vue 3 (Script Setup)
- **Routing**: Vue Router 4 (Lazy Loading)
- **UI/Styling**: TailwindCSS v4, Bootstrap Icons
- **Video Player**: Video.js + @videojs/http-streaming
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
  - **Synchronized sorting**: Playlist sorting preference is preserved
    when navigating to the video player.
- View a general list of all videos in a folder sorted by date
  (using metadata titles).
- View search results (integrated into the main page).
- View a list of videos in a playlist (with **fixed** auto-scrolling
  to the current video and a counter).
- Viewing videos (Video.js).
- **Full chapters support**:
  - Chapters are extracted from `*.info.json` files and cached.
  - Interactive chapters sidebar with seek functionality.
  - Current chapter name displayed in video player controls.
  - Chapter markers on video timeline.
- **Smart playlist naming**: Extracts playlist titles from
  `000 - *.info.json` metadata in `scanAllVideos`.
- ID-based routing.
- Global "Home" button.
- Dark theme with **Glassmorphism effects** in the header.
- Video viewing progress (Local Storage) displayed on video cards.
- **Improved 'Back' button behavior**: Mimics browser history navigation
  (window.history) with fallback logic.
- **Smart Scroll Restoration**: Remembers scroll position on the Home page
  when navigating away and restores it upon return.
- **UI/UX Improvements**:
  - Removed fixed `--title-bar-height` CSS variable (switched to `top: 0`).
  - Wider max-width container (90% instead of 7xl) on the home page.
  - Added 5-column layout support for 2XL screens.
  - Polished card styles (gradient badges for meta information).
  - Minor formatting and whitespace cleanup.
- **Playlist Cache Management**:
  - Added "Clear Cache" button on playlist pages (floating button, bottom-right).
  - Clears cached metadata for a specific playlist and all its videos.
  - Automatically reloads playlist data after cache clearing.
  - Cache-busting mechanism to prevent browser HTTP caching (304 Not Modified).
  - Visual feedback with loading indicator during cache operations.

## Project Structure

### File Tree

```text

.
├── backend/                  # Backend app part (Node.js + Electron)
│   ├── cache/                # File cache folder
│   ├── dist/                 # Backend compiled code
│   ├── src/                  # Separated backend logic sources
│   │   ├── config/           # config folder
│   │   ├── controllers/      # handlers for api controllers
│   │   ├── electron/         # Electron specific code
│   │   │   ├── main.ts       # Electron entry point (Main Process)
│   │   │   └── preload.ts    # Preload script
│   │   ├── routes/           # api routes
│   │   ├── schemas/          # Zod validation schemas
│   │   ├── services/         # Business logic services
│   │   ├── utils/            # Utilities
│   │   └── server.ts         # Express server entry point
│   ├── build-installer.js    # (electron-builder)
│   ├── .env                  # Backend environment settings
│   ├── tsconfig.json         # TypeScript config
│   ├── package.json          # Backend dependencies
│   └── icon.png              # App icon
│
├── scripts/                  # Utility scripts
│   ├── process-courses.js    # Course processing automation
│   └── README.md             # Scripts documentation
│
├── frontend/                 # Frontend app part (Vue 3 + Vite)
│   ├── public/               # Static resources
│   ├── src/                  # Sources (FSD Architecture)
│   │   ├── app/              # app initialization
│   │   │   ├── assets/       # global styles and assets
│   │   │   ├── providers/    # providers config (router)
│   │   │   ├── App.vue       # Root component
│   │   │   └── main.js       # Entry point
│   │   ├── entities/         # Business-entities
│   │   │   ├── settings/     # Settings model (useSettings)
│   │   │   └── video/        # Video info and description (VideoInfo)
│   │   ├── features/         # Functional modules
│   │   │   ├── filesystem/   # Path selection (PathInput)
│   │   │   ├── search/       # Search functionality (SearchInput)
│   │   ├── pages/            # App pages (Flat hierarchy)
│   │   │   ├── home/         # Home page (ui/HomePage.vue)
│   │   │   ├── playlist/     # Playlist page (ui/PlaylistPage.vue)
│   │   │   ├── search/       # Search results page (ui/SearchPage.vue)
│   │   │   └── video/        # Video view page (ui/VideoPage.vue)
│   │   ├── shared/           # Shared entities
│   │   │   ├── api/          # API-client
│   │   │   ├── lib/          # Utils (utils.js, animations.js)
│   │   │   └── ui/           # Shared UI components
│   │   ├── widgets/          # Standalone UI blocks
│   │   │   ├── chapters-sidebar/ # Chapters sidebar
│   │   │   ├── home-button/      # Global home navigation button
│   │   │   ├── just-button/      # Generic button component
│   │   │   ├── list-card/        # Card component for lists
│   │   │   ├── playlist-sidebar/ # Playlist sidebar
│   │   │   ├── sticky-header/    # Common sticky header
│   │   │   ├── video-list/       # List of videos
│   │   │   ├── video-player/     # Video player wrapper
│   │   │   └── window-title-bar/ # Custom title bar
│   │   ├── index.html        # HTML template
│   │   ├── vite.config.js    # Vite config
│   │   └── package.json      # Frontend dependencies
│
├── current-stage.md          # Project state
├── readme.md                 # Technical specifications and launch instructions
└── todo.md                   # Todo list
```

### Purpose of the main modules

#### Backend Services

- **`server.ts`**: Express application. Responsible for:
  - Scanning directories (`/api/playlists`).
  - Retrieving playlist details (`/api/playlist/:id`).
  - Streaming video files (`/api/video`).
  - Searching for videos (`/api/search`).
  - CORS configuration for development.
- **`electron/main.ts`**: Creates the application window.
  Runs `server.ts` logic. Manages the lifecycle.

#### Frontend (FSD Architecture)

- **`app`**: Initialization layer. Contains global styles, router,
  and entry point.
- **`pages`**: Flat page slices. Collect widgets and features
  to display specific routes (`HomePage`, `VideoPage`, etc).
- **`widgets`**: Large independent blocks.
  - **`VideoPlayer`**: Wrapper over Video.js with custom UI.
  - **`PlaylistSidebar`**: Sidebar with a list of videos.
  - **`WindowTitleBar`**: Custom title bar for Electron
    (Windows-style controls).
  - **`HomeButton`**: Navigation button to return to the home page.
  - **`JustButton`**: Generic button component.
  - **`StickyHeader`**: Unified sticky header for pages.
- **`features`**: Specific user scenarios.
  - **`PathInput`**: Entering the path to the history folder.
  - **`SearchInput`**: Global search.
- **`entities`**: Business logic and data models.
  - **`useSettings`**: `ref`/`reactive`-based store for storing
    settings (volume, history).
- **`shared`**: Reusable infrastructure code.
  - **`api`**: Axios client.
  - **`lib`**: Formatting utilities.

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

**Usage:**

```bash
cd backend
npm run process-courses -- /path/to/courses
npm run process-courses -- ../sample --dry-run --verbose
```

**Technical Details:**

- Uses MKV container for support of all codecs (WebM/VP8/VP9/H.264/H.265)
- Copies streams without re-encoding (`ffmpeg -c copy`)
- Chapters with correct absolute timestamps
- Skips already processed courses and files
- Completes partially processed courses

**Requirements:**

- ffmpeg and ffprobe in PATH
- Node.js v14+
