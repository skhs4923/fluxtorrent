# FluxTorrent

A full-featured, modern **BitTorrent engine + Web PWA + native Flutter Android app** built for downloading and managing your own `.torrent` files and magnet links.

## Architecture

- **`engine/`** — Pure-Go BitTorrent engine (`anacrolix/torrent v1.66.2`) with zero CGO dependencies:
  - Full protocol support: **`.torrent` files**, **`magnet:` URIs**, **DHT (BEP-5)**, **PEX (BEP-11)**, **uTP**, **TCP**, **HTTP/HTTPS & UDP trackers**, **WebSeeds (BEP-19)**, **WebTorrent hybrid peers (WebRTC)**, **IPv6**, and **protocol header obfuscation/encryption**.
  - **Sequential streaming** sliding piece priority + real **HTTP `Range` media streaming endpoint** (`/api/torrents/{hash}/files/{idx}/stream`).
  - **Per-file priorities** (`skip` / `normal` / `high`), **piece availability map**, **peer list**, **tracker management**, **hash recheck**, **pause/resume/force start**, **categories/tags/notes**, and **persistent state** across restarts.
  - **`.torrent` file creator** from any local file or directory (custom trackers, piece size, private flag, auto-seed).
  - **Bandwidth limiter & scheduler** (global caps + Alt-Speed limits + day/time schedule window).
  - **RSS/Atom auto-downloader** with include/exclude regex filters and dedup history.
  - **Optional security**: API token (`X-API-Key` / `Bearer` / `?token=`) and Basic auth.
  - **REST API + live WebSocket** (`/ws`) + static SPA serving for the Web PWA on a single port.
- **`web/`** — Responsive **React + TypeScript + Vite Web PWA** with dark obsidian theme, drag-and-drop `.torrent` upload, live SVG speed graph, inline `<video>`/`<audio>`/image/PDF stream preview, piece map grid, RSS view, create `.torrent` modal, and tabbed settings.
- **`android/`** — Native **Flutter Android app** (Material 3 dark theme) supporting:
  - Direct Android `magnet:` and `.torrent` file intent handling (`MainActivity.kt` MethodChannel).
  - Live dashboard with speed sparkline, status filters, search, pause/resume all, alt-speed toggle.
  - Full detail view (Overview + Piece Map, Files with priority picker & stream URL copy, Peers, Trackers).
  - RSS auto-downloader & engine settings screens.
  - Pre-cross-compiled optional standalone `engine/fluxtorrent-engine-linux-arm64` binary (runs on ARM64 Linux servers, Raspberry Pi, or Android via Termux `proot-distro`).

> **Why does the Web App pair with the Go engine?**  
> Standard web browsers cannot open raw TCP/UDP sockets required by BitTorrent swarms (DHT, UDP trackers, uTP, TCP peers). Running `fluxtorrent-engine` locally (or on a home server/NAS/VPS) gives both the Web PWA and the Android app full compatibility with **all** torrents.

---

## Quick Start

### 1. Build & Run the Engine + Web PWA
```bash
# Build Web PWA (optional if already built in web/dist)
cd web
npm install
npm run build

# Build & run Go Engine (serves API, WebSocket, and Web PWA on :8080)
cd ../engine
CGO_ENABLED=0 go build -o fluxtorrent-engine .
./fluxtorrent-engine --addr :8080 --data-dir ~/.fluxtorrent --web-dir ../web/dist
```
Open `http://localhost:8080` in your browser (and install it as a PWA if desired).

### 2. Run / Build the Android App (Flutter)
```bash
cd android
flutter pub get
flutter build apk --debug
# or run on a connected device/emulator:
flutter run
```
In the Android app's **Settings** tab, enter your engine URL (e.g. `http://192.168.1.50:8080` on LAN or `http://127.0.0.1:8080` if running on-device via `proot-distro`) and your optional API token.

### 3. Optional: Run the Engine on ARM64 (Raspberry Pi / Android Termux `proot-distro`)
`engine/fluxtorrent-engine-linux-arm64` is cross-compiled with `GOOS=linux GOARCH=arm64 CGO_ENABLED=0`:
```bash
./fluxtorrent-engine-linux-arm64 --addr 127.0.0.1:8080 --data-dir ~/fluxtorrent
```
