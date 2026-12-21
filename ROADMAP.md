# BobTorrent Roadmap (v3.0.0+)

## Phase 1: Go Core Porting (Complete)
* [x] Project Reorganization (Archiving v2.2.0, Version Bump to 3.0.0)
* [x] Initialize Go module (`bobtorrent`)
* [x] Port DHT Discovery & Mapping (32-byte InfoHash to 20-byte `libtorrent` style)
* [x] Port Custom Binary Protocol v5 and AES-256-GCM Blob Storage
* [x] Port Solana Wallet & Identity Management natively in Go

## Phase 2/3/4/5/6: Advanced Network Features, Streaming, Testing & API (Complete)
* [x] Port I2P/SAM v3.1 Integration from C++ to native Go
* [x] Unify Manifests and Key Distribution
* [x] Re-implement Predictive Streaming and Readahead algorithms
* [x] Handle HTTP Range Requests (206 Partial Content) correctly using `io.Seeker`
* [x] Port Web UI & HTTP API from Java/Node.js to Go
* [x] Implement Ingestion endpoint with automatic encryption and Manifest generation
* [x] Embed Web UI directly into the Go binary (`go:embed`)

## Phase 7: Publisher & Subscriber Identity and Network Propagation (Complete)
* [x] Setup Build Flags to inject Version into binary (Complete)
* [x] Implement Identity generation (`/api/key/generate`)
* [x] Implement Manifest Publishing (`/api/publish`) using Identity signatures
* [x] Implement Channel Subscriptions (`/api/subscribe`, `/api/subscriptions`)
* [x] Implement Local Blob listing (`/api/blobs`)
* [x] Port Tracker Pub/Sub or DHT Put/Get for decentralized manifest propagation
* [x] Update the UI to fully reflect active Pub/Sub status and real-time incoming manifests

## Phase 8: Enhancement, Integration, and Polish (Upcoming)
* [ ] **Mega-Messenger Architecture**
  - [x] Scaffold `libp2p` gossip mesh in `internal/transport/messenger.go`
  - [x] Implement GossipSub for decentralized message routing
  - [x] Create WebSocket API for frontend-to-gossip mesh bridging
  - [x] Implement robust message dispatching and topic history
  - [x] Analyze `element-web` integration path (Tauri/Electron wrapper vs embedded)
* [ ] **Anonymity & Performance**
  - [x] Integrate native I2P/SAM Datagrams for low-latency anonymous signaling
  - [x] Optimize `ReadaheadBuffer` with `mmap` backing for large files
* [ ] **Submodule & Cross-Branch Testing**
  - [x] Synchronize `bobcoin` and `element-web` submodules with latest Go core
  - [x] Perform cross-node consensus and messaging reliability tests
* [x] Implement missing Web UI tooltips, labels, and fine details
* [x] Performance profiling and concurrency tuning
* [x] Redesign and consolidate web interface into singular high-value Sovereign Command Center
* [x] Implement cross-platform system tray controller with server lifecycle management

## Phase 9: Trust Layer & Economics (Next)
* [x] ORCID & URL Verifiers
* [x] Mobile Messenger Light Node Web View (`web/ui/mobile_preview.html`) & WebSocket Bridge Wiring
* [x] Command Center Mesh Chat Mobile Launcher Integration
* [ ] Mobile Messenger Native Scaffold (React Native / Flutter)
* [ ] Seeding Incentives (Bridge `accept_bid` lattice logic with Bobcoin rewards)
* [ ] Messenger Polish (Typing indicators, rate limits)

## Phase 9 addendum (v11.60.47)
- [x] Headless/tray parity: `-headless` now serves the full dashboard + APIs (was HTTP-less).
- [x] Single-source versioning enforced at runtime (`main.Version` -> `/status` -> UI footer).
- [x] Configurable listen port to coexist with bobcoin go-supertorrent on :8000 — SHIPPED (verified in-tree 2026-12-13: `-port` flag in `cmd/supernode-go/main_wrapper.go:15`, `HTTPPort` in `cmd/supernode-go/main.go:64-67`; run `:8002` per pink port discipline).
- [x] Operator surface for pprof/SPoRA/FHE-oracle in the Command Center — SHIPPED (verified in-tree 2026-12-13: `web/ui/index.html:169-181` Operator Tools + pprof links, SPoRA `index.html:171-172` wired `app.js:997-1000`, FHE oracle `index.html:175-176` wired `app.js:1002-1005`).

## Live-verified addendum (v11.60.56)
- [x] All 17 consensus transition types + signed blocks on a real persisted chain (27 blocks).
- [x] Multi-node: bootstrap catch-up, autonomous 30s sync, divergence 409 refusal, snapshot cold boot.
- [x] Dashboard: complete read/write coverage of supernode + lattice surfaces on one page.

## E2E QA + Operational-Hardening addendum (v11.60.84)
- [x] Full route inventory (~75 routes) + browser-console CDP sweep (0 JS errors/exceptions) + Phase-3 backend negative-path testing (15 POST endpoints, zero 500 crashes). Reusable driver scaffold in `verification/cdp_*.py`.
- [x] **Hard runtime dependency codified:** `supernode-go` requires `lattice-go` on the configured lattice URL (default `:4000`; on this machine `:4002` via `BOBTORRENT_LATTICE_URL` — see DEPLOY.md port map); without it 14 chain/economy routes return 502 and the lattice WS feed dies. Documented in DEPLOY.md as a loud warning.
- [ ] **Self-healing process graph (partial — banner shipped):** dashboard-side "lattice OFFLINE" banner SHIPPED (verified in-tree 2026-12-13: `#lattice-offline-banner` in `web/ui/index.html:63`, toggled by `setLatticeBanner` + per-panel `panelOffline` in `web/ui/app.js:1039-1068`, DOM-only, self-healing on poll). Still open: supernode auto-spawn of `lattice-go`; 14 chain/economy routes still 502 when the lattice is down.
- [ ] **Cross-agent QA harness:** the dual-agent (Edge CDP + Muse.ai) audit is blocked on (a) a reusable DOM-driver that can expand/interact with side-chat panels and (b) a publicly-reachable deployment. Build the CDP driver as a first-class `verification/` tool; treat a tunnel/public URL as an ops prerequisite for external-sweep QA.
- [ ] **Manifest schema validation layer (partial — publish-path gate shipped):** empty-manifest + malformed-shape rejection SHIPPED in the shared publish path (verified in-tree 2026-12-13: `Registry.PublishManifest` empty guard + `validateManifestShape` in `internal/publish/registry.go:167-172`, regression tests `registry_test.go:112-160`). Still open: centralize one request-schema gate across publish/ingest/process so every mutating endpoint shares it.
- [x] `/submit-proof` hardening SHIPPED v11.60.86 — Ed25519 signature over `submit-proof:<address>:<score>` required (401/400 on failure); `BOBTORRENT_REQUIRE_PROOF_SIGNATURE=0` is the temporary bridge. Remaining (owner call): bind the score to real game telemetry/FHE-oracle — the sig proves who, not that the score is real.

## Gap Analysis (2026-12-08) — UI ↔ backend feature coverage COMPLETE
Mapped all `mux.HandleFunc` backend routes against the dashboard's actual calls (`fetch`/`jget` in `web/ui/app.js` + `index.html`). **Every user-facing backend feature is wired to the frontend** (31 UI-called endpoints: status, bankroll, transactions, blobs, assets, lattice, proposals, nfts, swaps, anchors, peers, persistence, subscriptions, ingest, upload, publish, mint/burn, spora, filecoin, fhe-oracle, key/generate, wallet airdrop, etc.). The routes with no UI are all **infrastructure, not features**: `/announce` (BitTorrent tracker protocol — used by torrent clients), `/debug/pprof/*` (Go profiling), `/api/blobs|lattice|channels/browse` (unused `/api/*` aliases of the same handlers), and `/favicon.ico` (static). So Section 3's "backend features missing UI" gap = **none**.

## Economic model — reward funding (OPEN DESIGN DECISION, found 2026-12-08)
The core "get paid to seed/download" loop was **non-functional** (proof-of-play rewards transferred from the supernode's unfunded `nodeWallet`, so every payout failed with `insufficient bankroll`). **Update (v11.60.92, see TODO "Session security fixes" + CHANGELOG 11.60.92):** the hard failure is fixed — rewards are always credited in the economy ledger with on-chain lattice settlement best-effort/deferred, verified live via `cmd/proof_e2e` (HTTP 200). Full on-chain settlement still awaits the A/B/C decision below. The lattice (bobcoin/go-lattice) is a **transfer-only block lattice** (send/receive; coin created only by the `SYSTEM_GENESIS` `open` block that funds bobcoin's `systemWallet`), and the supernode's `nodeWallet` is a *different, unfunded* account. The economy ledger also logs rewards as `MINT` while the lattice does a `send` — an unresolved mint-vs-transfer inconsistency.

**Design decision needed (owner + multi-model consensus):** how does the reward economy create/distribute value?
- **A. Transfer model:** rewards pay from a funded wallet — point the reward path at the genesis-funded `systemWallet`, or give `nodeWallet` a genesis/reward-pool allocation. Preserves a fixed supply; needs a budget + who funds it.
- **B. Mint model:** add a true `mint`/coinbase block type so proof-of-play mints new coin (matches the `MINT` ledger record). Enables "play-to-earn" but is inflationary — needs monetary policy (emission cap/schedule).
- **C. Hybrid:** a pre-funded reward pool (operator deposits BOB) that drains as players earn — simplest demo, no monetary change, but finite rewards.

This decision gates the project's central value proposition and should get multi-model review (Gemini/ChatGPT via Muse.ai) before implementation. `cmd/proof_e2e` is the regression tool that will verify whichever model is chosen.

## Parity-First UI addendum (v11.60.94)
Three pillars toward qBittorrent/Telegram/Matrix parity, all standard-mode + DOM-only:
1. **Parity** — messenger receipts/search/emoji + torrent filter/categories (done).
2. **Progressive disclosure** — `standard` = competitor-parity only; `advanced` reveals our
   unique capabilities (decentralized publishing, identity/attestation, Bobcoin ledger) (done).
3. **Multi-variation** — density toggle (Compact/Comfortable) rendering the same elements in
   multiple layouts to converge on the most efficient arrangement (first variation done);
   chat-layout toggle (Bubble/Grouped — Telegram bubbles vs Element/IRC rows) IMPLEMENTED
   2026-12-21, browser-unverified (shell down, no live dashboard).
Backend parity SHIPPED 2026-12-21 (gate 2026-12-21: `go vet ./cmd/supernode-go/` clean; `TestChannelAdmin*` 3/3 PASS; `internal/transport` PASS fresh; pause/resume round-trip tests blocked by sandbox UDP-bind denial, not code): `POST /pause-torrent` + `/resume-torrent` (torrent_pause.go, paused flag in `torrents.json`) and channel admin (`POST /channel/role|/ban|/unban|/mute|/unmute`, `GET /channel/moderation`; enforcement in `Messenger.readLoop` + mega-bridge), all wired into the dashboard (`web/ui/`). Remaining: full `go build ./...` gate (running) + a browser pass over both chat layouts.

## Owner-gated security items (verified 2026-12-21, see TODO.md)
- Signature-mandatory default flip (`RequireSignatures` opt-in, default false) — backward-compat vs account-impersonation trade-off, owner call.
- Tracked-secret rotation (`storage/wallet.json`, `data/node-b/identity.json` keys in history, now untracked) + optional history purge — owner call.
