# Deployment Instructions (Omni-Workspace)

## Current Release
- **Version**: see the `VERSION` file (single source of truth — never hardcode the number elsewhere; keep `CHANGELOG.md` in sync). The running version is reported by `GET /status` and shown in the dashboard footer.

## 1. Build All Go Artifacts
Windows: `build.bat` — Unix: `./build.sh`. Both build by package path with
`CGO_ENABLED=0` (pure-Go stack; single-file `go build .../main.go` does NOT
work for multi-file packages) and inject the version via
`-ldflags "-X main.Version=$(cat VERSION)"` (supernode only).

Manual equivalents:

```bash
export CGO_ENABLED=0
go build -buildvcs=false -o build/dht-proxy ./cmd/dht-proxy/
go build -ldflags="-X main.Version=$(cat VERSION)" -buildvcs=false -o build/supernode-go ./cmd/supernode-go/
go build -buildvcs=false -o build/lattice-go ./cmd/lattice-go/
GOOS=js GOARCH=wasm go build -buildvcs=false -o build/storage.wasm ./cmd/wasm/
```

Also ensure the Go runtime bridge is present beside the WASM binary:
- `build/wasm_exec.js`

## 2. Run the Go Lattice Node
```bash
./build/lattice-go [-port 4000] [-peers http://127.0.0.1:4000,...]
```
Default port: `4000` (`-port` flag; each node in a multi-node setup needs its
own port AND its own `BOBTORRENT_LATTICE_DB`). `-peers` registers lattice
peers for the autonomous 30s background sync loop. On-demand catch-up:
`POST /bootstrap {"peer":"http://127.0.0.1:4000"}`. Divergence is refused
(`/reconcile/apply` returns 409) — never auto-merged.

> **Port-conflict gotcha (hit 2026-12-08):** the supernode and `lattice-go` both
> default to `:4000`. If another service already holds `:4000` (on this box an
> unrelated `python.exe` does), `lattice-go` cannot bind it and the supernode's
> reverse proxy would forward to that foreign service, which 404s every lattice
> route — so the dashboard's Lattice State panels silently render empty. Run
> `lattice-go` on a free port (`-port 4002`) and point the supernode at it via
> `BOBTORRENT_LATTICE_URL` (see §3). Confirm the backend is the real lattice with
> `python verification/route_health_canary.py` (it now fails if the lattice port
> answers but serves no lattice routes).

Persistence:
- default SQLite path: `data/lattice/lattice.db`
- override with env: `BOBTORRENT_LATTICE_DB=/custom/path/lattice.db`
- snapshot cadence env: `BOBTORRENT_LATTICE_SNAPSHOT_INTERVAL=25` (set `0` to disable automatic snapshot creation)
- snapshot retention env: `BOBTORRENT_LATTICE_SNAPSHOT_RETENTION=3`
- materialized snapshots are created automatically according to the configured cadence to accelerate cold boot

Provides:
- HTTP consensus endpoints
- websocket live block feed
- market / NFT / proposal / swap / manifest-anchor query endpoints
- ordered block catch-up endpoint: `GET /blocks`
- bootstrap summary endpoint: `GET /bootstrap`
- bootstrap sync endpoint: `POST /bootstrap`
- reconciliation analysis endpoint: `POST /reconcile`
- reconciliation execution endpoint: `POST /reconcile/apply`
- peer list / health endpoints: `GET /peers`, `POST /peers`
- peer health telemetry is surfaced through `/status`, `/bootstrap`, and `/peers`
- peer sync now supports cooldown-skipped responses and explicit divergence suspicion when a remote peer lacks the local ordered-history cursor
- persistence verification endpoint: `GET /persistence/verify`
- persistence repair endpoint: `POST /persistence/repair`
- persistence export endpoint: `GET /persistence/export`
- persistence backup endpoint: `POST /persistence/backup`
- persistence secure backup bundle endpoint: `POST /persistence/backup-bundle`
- persistence import endpoint: `POST /persistence/import`
- persistence restore endpoint: `POST /persistence/restore`
- persistence secure restore bundle endpoint: `POST /persistence/restore-bundle`

## 3. Run the Go Supernode
```bash
./build/supernode-go [-headless] [-port 8002]
```
- `-headless`: full service set + dashboard, no TUI (this is what the tray launches).
- `-port`: HTTP dashboard/tracker port. The flag default remains `8000` for upstream compatibility, but **on this machine :8000 is owned by bobcoin's go-supertorrent (and :8001 by go-casino), so run bobtorrent with `-port 8002`** or the HTTP service will fail to bind (the TUI itself still works). Verified live: `supernode-go -port 8002` in TUI mode serves `/status` and the dashboard on :8002, and `supernode-go -headless -port 8002` behaves identically for HTTP.
- `BOBTORRENT_LATTICE_URL`: lattice backend base URL (default `http://localhost:4000`). Set this when the lattice runs on a non-default port, e.g. `BOBTORRENT_LATTICE_URL=http://localhost:4002`. The supernode's chain/economy routes and its reverse proxy (`/proposals /nfts /swaps /anchors /blocks /peers /persistence/* /frontier/ /balance/ /market/bids`) all forward here, so pointing it at the wrong service makes the dashboard's Lattice State panels render empty (they fail silently client-side).
Default services:
- HTTP tracker / dashboard / stats on `:<port>` (default `:8000`)
- UDP tracker on `:6881`
- DHT node on `:6882`
- libp2p GossipSub messenger on `:6883`
- TUI in the foreground terminal session (unless `-headless`)

**Dashboard**: `http://localhost:<port>` — single-page Sovereign Command
Center; every backend feature is surfaced there (see DASHBOARD.md).

**System tray**: `python scripts/system_tray_controller.py` (needs
`pystray` + `Pillow`). Right-click the tray icon for Start/Restart/Stop/
Open Dashboard/Quit (Quit stops the servers). Set `BOBTORRENT_PORT` to
run the supernode on a non-default port through the tray.

**Local port map (this machine)**: bobcoin already owns `:8000`
(go-supertorrent), `:8001` (go-casino), and `:4001` (go-lattice), and an
unrelated `python.exe` squats `:4000`. Run bobtorrent alongside on
supernode `:8002` (`-port 8002`) and lattice `:4002` (`-port 4002`).

The supernode defaults to the lattice at `http://localhost:4000`; on this
machine point it at `:4002` via `BOBTORRENT_LATTICE_URL=http://localhost:4002` (see §2–§3).

> **Hard dependency (verified 2026-12-07, v11.60.83):** if `lattice-go` is not running on the configured lattice URL (default `:4000`; on this machine `:4002` via `BOBTORRENT_LATTICE_URL`), the supernode returns `502 Bad Gateway` on **14 chain/economy routes** (`/blocks`, `/nfts`, `/peers`, `/process`, `/persistence/*`, `/swaps`, `/proposals`, `/anchors`, `/market/bids`, `/governance/proposals`, ...) and its live lattice websocket feed dies with `dial tcp [::1]:4000 ... refused`. Always start `lattice-go` before (or alongside) `supernode-go`; with both up, those routes return real chain data and the WS feed stays healthy.

Optional FHE helper configuration:
- `BOBTORRENT_NODE_BIN=node` to override the Node binary used for the specialized SEAL helper
- `BOBTORRENT_FHE_ORACLE_HELPER=cmd/supernode-go/fhe_oracle_helper.mjs` to override the helper script path

Optional Filecoin/Lotus bridge configuration:
- `BOBTORRENT_FILECOIN_RPC_URL=http://127.0.0.1:1234/rpc/v0`
- `BOBTORRENT_FILECOIN_AUTH_TOKEN=...`
- `BOBTORRENT_FILECOIN_WALLET=f1...`
- `BOBTORRENT_FILECOIN_MINER=f0...`
- `BOBTORRENT_FILECOIN_RECORDS=data/filecoin/deals.json`

Additional frontend-facing endpoints now provided by `supernode-go`:
- `GET /status` (now includes signaling + Filecoin bridge telemetry)
- `GET /stats` (now includes signaling + Filecoin bridge telemetry)
- `GET /filecoin/status`
- `GET /filecoin/deals`
- `GET /bankroll`
- `GET /transactions`
- `POST /mint`
- `POST /burn`
- `POST /fhe-oracle`
- `POST /submit-proof`
- `POST /add-torrent`
- `POST /remove-torrent`
- `POST /upload`
- `GET /spora/:challenge`
- `POST /upload-shard`
- `POST /publish-manifest`
- `GET /manifests/:id`
- `GET /shards/:hash`
- `GET /storage.wasm`
- `GET /wasm_exec.js`

## 4. Run the DHT Proxy
```bash
./build/dht-proxy
```
Optional MaxMind database:
- `GeoLite2-City.mmdb`

Without the database, GeoIP enrichment degrades gracefully.

## 5. Browser / Frontend WASM Integration
The build now produces:
- `build/storage.wasm`
- `build/wasm_exec.js`

Recommended loader:
- `web/storage-wasm-loader.js`

The Go supernode now serves these artifacts directly, so a browser client can target:
- `http://localhost:8000/storage.wasm`
- `http://localhost:8000/wasm_exec.js`

Minimal browser integration flow:
1. Run `build.bat`
2. Start `./build/supernode-go`
3. Load the Go runtime from the supernode origin
4. Call `createBobtorrentStorageClient()`
5. Use `encrypt`, `encodeErasure`, `decrypt`, `decodeErasure`
6. Upload prepared shards via `POST /upload-shard`
7. Publish the final manifest via `POST /publish-manifest`
8. Restore the file later by loading the manifest, downloading shard URLs, reconstructing ciphertext, and decrypting in the browser via the Bobcoin workbench

See:
- `docs/WASM_STORAGE_BRIDGE.md`

## 6. Legacy Node.js Stack (Still Available)
### Game Server
```bash
cd bobcoin/game-server
# Megatorrent Deployment Guide

## Overview

Megatorrent consists of two main components:
1.  **Reference Client (Node.js)**: User-friendly client with Web UI.
2.  **Supernode (Java)**: High-performance backend node.

Both can be controlled via the same Web UI.

## 1. Reference Client (Node.js)

### Prerequisites
*   Node.js v16+
*   NPM

### Build & Run
```bash
cd reference-client
npm install
npm start
```

### Frontend
```bash
cd bobcoin/frontend
npm install
npm run dev
```

Frontend runtime targeting notes:
- HTTP compatibility traffic defaults to `VITE_GAME_HTTP_URL || VITE_SUPERNODE_URL || http://localhost:8000`
- WebRTC signaling defaults to `VITE_GAME_SIGNALING_URL || VITE_SUPERNODE_URL || http://localhost:8000`
- Operators can still point signaling at a legacy websocket service explicitly via `VITE_GAME_SIGNALING_URL`

## Known Deployment Caveats
- `go build ./...` may fail in this repo without `-buildvcs=false` due to VCS/submodule state, so keep the flag in local build commands.
- qBittorrent remote sync is still broken upstream.
- Secure backup bundle restore still follows the project safety boundary: it creates a fresh verified database for the next boot/manual recovery rather than mutating the running node’s active persistence store.
### Access
*   **Web UI**: `http://localhost:3000`
*   **API**: `http://localhost:3000/api`

### Environment Variables
*   `PORT`: UI/API Port (Default: 3000)
*   `STORAGE_DIR`: Path to storage (Default: `./storage`)

---

## 2. Supernode (Java)

### Prerequisites
*   JDK 21+
*   Gradle (Wrapper included)

### Build
```bash
cd supernode-java
./gradlew build
./gradlew installDist
```

### Run
```bash
# Run from distribution
./build/install/supernode/bin/supernode [PORT]

# Example (Port 8080)
./build/install/supernode/bin/supernode 8080
```

### Access
*   **Web UI**: `http://localhost:8080` (Using embedded Netty server)
*   **API**: `http://localhost:8080/api`

---

## 3. Remote Management

You can use the **Reference Client's Web UI** to manage a remote **Supernode**.
1.  Open `http://localhost:3000` (Node.js UI).
2.  In the top header, select "Remote Supernode" from the dropdown.
3.  Ensure the dropdown value points to your Java node (e.g., `http://localhost:8080`).
