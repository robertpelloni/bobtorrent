# Module & Submodule Dashboard (Omni-Workspace)

## Version Snapshot
- **Root Version**: see `VERSION` file (`11.60.94`)
- **Workspace Root**: `bobtorrent/`
- **Primary Branch**: `master`
- **Build Status**: Go workspace compile validated with `go build -buildvcs=false ./...`

## Repository Structure
```text
bobtorrent/
├── bobcoin/                  # Submodule: Bobcoin economy, frontend, game-server
├── element-web/              # Submodule: Matrix client R&D target for Mega-Messenger
├── cmd/
│   ├── dht-proxy/            # Go DHT privacy proxy binary
│   ├── lattice-go/           # Go block lattice node entrypoint
│   ├── supernode-go/         # Go supernode entrypoint
│   └── wasm/                 # Go WASM entrypoint for browser storage kernel
├── docs/
│   ├── UNIVERSAL_LLM_INSTRUCTIONS.md
│   └── WASM_STORAGE_BRIDGE.md
├── internal/
│   ├── bridges/              # Cross-chain / external-network bridge layer
│   ├── consensus/            # Go lattice engine + websocket server
│   ├── dhtproxy/             # DHT proxy crawler/db/API
│   ├── publish/              # Published shard + manifest persistence registry
│   ├── tracker/              # HTTP + UDP tracker implementation
│   ├── transport/            # DHT, libp2p messenger, and I2P datagram transports
│   └── tui/                  # Bubble Tea operator dashboard
├── pkg/
│   ├── storage/              # Encryption + erasure coding
│   └── torrent/              # Block, crypto, GeoIP utilities
├── supernode-java/           # Legacy / reference Java supernode
└── web/
    └── storage-wasm-loader.js # Browser loader for Go storage.wasm
```

## Submodule / External Status
| Component | Location | Status | Notes |
|---|---|---:|---|
| Bobcoin | `bobcoin/` | Active | Frontend + game stack remains the primary UI reference; now includes Go storage WASM workbench, publication flow, browser-side retrieval/reconstruction, signed Go-lattice manifest anchoring, a searchable trust-aware Vault archive browser, archive reuse inside Market/Gallery flows, signed publisher provenance metadata, degraded recovery diagnostics, saved/grouped archive workflows, publisher profile/proof overlays, exportable recovery reports, failure/source attribution, portable preset/batch archive actions, long-horizon source reliability trends, structured publisher attestations with real-time verification UI, exportable + signed comparative source diagnostics with package comparison review, route-level lazy loading, manual vendor chunking, aggressive 3D deferral (50kB main bundle), and Go-first HTTP + signaling routing (`v8.89.0`). |
| qBittorrent fork | _(removed v11.60.83)_ | Removed | Submodule removed; no longer part of this repo (see `SUBMODULE_INVENTORY.md`). |
| Forest research | `bobcoin/research/forest` | Blocked | Nested submodule metadata issue remains unresolved upstream/local. |
| Solana research | `bobcoin/research/solana` | Blocked | Nested submodule metadata issue remains unresolved upstream/local. |

## Go Service Matrix
| Service | Artifact | Status | Purpose |
|---|---|---:|---|
| DHT Proxy | `build/dht-proxy` | Buildable | Privacy-preserving peer discovery with GeoIP sorting |
| Lattice Node | `build/lattice-go` | Buildable | Go asynchronous block lattice + websocket event feed with SQLite-backed replay persistence, autonomous background peer sync loop, ordered confirmed-block catch-up, `GET /blocks` + `GET/POST /bootstrap` sync support, `POST /reconcile` analysis + `POST /reconcile/apply` execution, per-peer sync/broadcast telemetry, bounded retry handling, and 100% unit test coverage for consensus transitions |
| Supernode | `build/supernode-go` | Buildable | Tracker, DHT, seeding, market automation, TUI, Bobcoin UI-compatible status/economy/proof/FHE-oracle/control endpoints, real multipart `/upload` torrent registration, stricter `/spora/:challenge` storage attestation, identity `VerifierService` with real `GitHubVerifier`, durable `torrents.json` seeding registry, and durable publication registry. Includes `/ws-messenger` for decentralized gossip. |
| Storage WASM | `build/storage.wasm` | Buildable | Browser-side Go storage kernel |
| Go WASM Runtime | `build/wasm_exec.js` | Packaged | Required runtime bridge for browser execution |

## Current Go Port Capabilities
- HTTP and UDP tracker support
- Kademlia DHT wrapper via `anacrolix/dht`
- GeoIP-enriched DHT proxy responses
- Block lattice consensus in Go
- Governance / NFT / staking / swap block types in Go lattice engine
- WebSocket live block feed
- Terminal operations dashboard
- Browser-consumable storage WASM runtime
- libp2p GossipSub decentralized messaging
- I2P/SAM Datagram anonymous signaling

## Current Known Gaps
- Lattice peer sync now has bootstrap/catch-up, health/retry telemetry, cooldown suppression, divergence suspicion, and analysis/apply workflows, but richer reconciliation execution for divergence and heavier policy tuning still remain open
- Lattice persistence is significantly hardened, but snapshot mutability policy, larger replay webs, and richer operator diagnostics workflows remain open
- Filecoin now has real Lotus RPC publication/verification support, but deeper CAR/import ingestion and richer lifecycle metadata are still pending
- qBittorrent submodule removed (v11.60.83); torrent pause/resume backend is implemented (`POST /pause-torrent`, `POST /resume-torrent`, paused flag in `torrents.json`) + dashboard-wired — test gate blocked by sandbox UDP-bind denial (see TODO.md); categories remain browser-local, server sync is future work
## 📁 Directory Structure

*   **`reference-client/`**: The Node.js Reference Implementation.
    *   `web-server.js`: Web UI Backend.
    *   `web-ui/`: Single Page Application (HTML/JS).
    *   `lib/`: Core protocol logic (Storage, Manifests, Crypto).
*   **`supernode-java/`**: The High-Performance Java Supernode (Gradle project).
    *   Implements the MuxEngine (AES-GCM storage layer) and high-concurrency network stack.
*   **`element-web/`**: Matrix web client submodule (R&D target for Mega-Messenger UI).
*   **`cpp-reference/`**: Canonical C++ Integration Stubs & Patches.
    *   `megatorrent/`: C++ implementation of Megatorrent protocol.
    *   `qbittorrent-patches/`: Patches to integrate Megatorrent into qBittorrent.
*   **`docs/`**: Project Documentation.
    *   `UNIVERSAL_LLM_INSTRUCTIONS.md`: Directives for all AI agents.
*   **`verification/`**: Test scripts and verification artifacts.

## 📊 Status

*   **Version**: 11.60.94 (see `VERSION` file — single source of truth)
*   **Core Protocol**: v1.0 (Stable)
*   **Reference Client**: Feature Complete (Web UI + Streaming)
*   **Supernode (Java)**: Reference / legacy (Go supernode is the active control plane)
*   **qBittorrent Integration**: Removed (submodule removed v11.60.83)

## 🔗 Submodules

*   `bobcoin` (pinned `eb8e46a5` — see `SUBMODULE_INVENTORY.md`)
*   `element-web` (pinned `9e7918b6` — see `SUBMODULE_INVENTORY.md`)

## 🛠 Build Status

*   **Node.js**: Passing (CI)
*   **Java**: Gradle Build (Manual)
*   **C++**: CMake Configuration (Manual)

### Mega-Messenger Integration Submodules
- **`element-web`**: (Added 2026-05-19) The flagship Matrix web client. This is included as a reference and porting target to build the UI layer for the decentralized Bobtorrent messaging app. Mobile clients will run a lightweight version of this frontend and proxy to the Heavy Go Node control plane for P2P network routing.
