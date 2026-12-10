# Changelog

## [11.60.94] — 2026-12-10

### 🎨 Parity-first UI — competitor feature coverage + progressive disclosure + multi-variation
Built toward qBittorrent/Telegram/Matrix feature parity via three pillars, all **standard-mode**,
**DOM-only** (XSS-safe), with **no dead controls** and no capability obscured.

- **Standard/Advanced progressive-disclosure scaffold** (`c57ba05`): a header toggle — `standard`
  shows only the familiar competitor-parity interface; `advanced` reveals our unique capabilities
  (decentralized publishing, identity/attestation, the Bobcoin lattice ledger).
- **Competitive element audit** (`3a9725d`): mapped our surface against Telegram/Element/
  qBittorrent to drive the parity roadmap.
- **Messenger parity** (`4593fad`): message delivery receipts (Sent/Delivered/Read), an in-room
  message search bar, and an emoji picker.
- **qBittorrent parity** (`1fdceef`, `60c2b93`): a torrent list filter (name/infohash) and torrent
  categories (per-torrent assign + filter, persisted in localStorage).
- **Multi-variation layouts** (`790bf73`): a Compact/Comfortable density toggle rendering the same
  elements in two spacings to converge on the most efficient arrangement.

Verified: `node --check` clean, zero `innerHTML`, all `getElementById` targets resolve (the one
flag, `toast-layer`, is runtime-created). Remaining parity gaps (group/channel admin, torrent
pause/resume) need backend endpoints — no fake no-op controls added.

## [11.60.93] — 2026-12-09

### 🔒 Security — consensus-layer hardening (3 real bugs found + fixed by code audit)
- **Slice-panic DoS (crash):** ~15 fixed-length truncations (`X[:16]`, `[:32]`) in the
  lattice error paths and the proof handler panicked when an attacker-controlled field
  (Hash, Account, Link, ids, verificationHash) was shorter than the bound. A crafted
  block could crash the node. Added bounds-safe `consensus.short()` and replaced every
  unguarded truncation.
- **HTLC over-lock inflation:** `processBlockLockedDetailed` had no global `b.Balance < 0`
  guard, and `processInitiateSwap` computed `lockAmount = prevBalance - b.Balance`
  without one — so a negative balance over-locked past the sender's real funds and let the
  recipient claim value that never existed. Added a global negative-balance invariant
  before the block-type dispatch.
- **Non-binding storage bids:** `processAcceptBid` let a bidder accept their own bid and
  reclaim the burned bounty (self-dealing). Bids are now binding — the acceptor must differ
  from the creator.

Verified: full build clean, consensus tests pass, all block-type transitions audited.

## [11.60.92] - 2026-12-08
### Security: eradicated ALL dashboard `innerHTML` — full DOM rendering closes stored XSS
- Completed the XSS eradication begun in 11.60.91: **every** dashboard table renderer now builds rows with `createElement` + `textContent` (auto-escaping at the sink) instead of template-string `innerHTML`. Live `ast-grep` confirms **zero** `innerHTML` assignments remain in `web/ui/app.js`.
- Closes a real **attribute-injection XSS** in `refreshSubscriptions`: a subscriber's `publicKey` was string-interpolated into an inline `onclick` (`onclick="alert('...${keyStr}')"`) — `esc()` could NOT fix it (HTML-decoding precedes JS parsing), so the button is now built with `addEventListener`, key passed via closure.
- Fixed raw-interpolated fields across the lattice/economy/services/peers panels (proposal status, swap amount/status, tx fields, service names) that were interpolated into `innerHTML` unescaped.
- Removed the now-unused `esc()` helper (`textContent` supersedes it). `node --check` + `go build` clean.

### Added
- **Dashboard UI polish (Section 5):** descriptive `title=` tooltips on 14 previously-unlabeled inputs/buttons (magnet/torrent input, ingest path, topic creation, chat, identity keypair, attestation verifier, block composer) — a consistent 123 titled controls.
- **`IDEAS.md` security & integrity roadmap** — 5 aggressive-but-grounded ideas driven by real defects found this session (CSP + Trusted Types, capability-token minting, verifiable proofs, self-healing service graph, signed submodule-pin integrity).
- **`GET /rewards/earned/<address>`** — per-player play-to-earn balance (sum of that address's reward credits) so "get paid to download" is visible per-user instead of only in the global transaction log. Returns the earned total, reward count, and settlement status (economy-ledger now; on-chain deferred until the treasury is funded).

### Changed
- **UI ↔ backend gap analysis recorded in `ROADMAP.md`** — every user-facing backend feature is wired to the dashboard; the only UI-less routes are infrastructure (tracker protocol, Go pprof, unused `/api/*` aliases, static favicon). Merged upstream `tape` 5.11.0 (`bd09d7c`), clean.

### Security
- **`/mint` + `/burn` now loopback-only by default** (closes a HIGH unauthenticated bankroll-drain). `processMintCompatibility` signs a real lattice `send` from `nodeWallet`, so a remote caller could pay themselves from the node's bankroll. Both handlers now enforce `requireEconomyLocal` (reject non-loopback `REMOTE_ADDR`); `BOBTORRENT_MINT_ALLOW_REMOTE=1` opts back in. Full capability-token / issuer-signature model remains an owner decision (see `TODO.md`).

### Fixed
- **Core "get paid to download" loop now works** — `processMintCompatibility` returned `insufficient bankroll` *before* recording the reward, so an earned reward vanished whenever `nodeWallet`'s lattice balance was 0. Rewards are now **always credited** in the economy ledger (the play-to-earn record), with on-chain settlement best-effort (deferred when the treasury is empty). Verified live: `cmd/proof_e2e` `POST /submit-proof` → **HTTP 200 `success:true, zkVerified:true`** (was HTTP 500).
- **Tooling note:** the pi-lens `no-inner-html-js` gate got stuck on a stale ast-grep cache — it kept reporting findings at L476/510/539 after the code was clean, and its own "re-check is still running" never completed. Verified clean independently via live `ast-grep` (0 matches), grep, `node --check`, and `pyflakes`. The gate is advisory (commits land). See HANDOFF.md.

## [11.60.91] - 2026-12-08
### Security: close stored XSS — build downloads/blobs/assets rows via DOM, not `innerHTML`
- pi-lens `no-inner-html-js` flagged `innerHTML` row-building in the downloads, blobs, and assets tables, which interpolated server-supplied values (torrent names, manifest/blob ids) into HTML. Refactored all three row-renderers (and their empty-state rows) to `createElement` + `textContent`. A `<img src=x onerror=...>` torrent name now renders as literal text. Visual structure preserved (`.mono`, `.badge.success`, `.progress-bar`).

## [11.60.90] - 2026-12-08
### Fix: `start.bat` was broken (referenced a non-existent root package)
- `start.bat` ran `go run .`, but the repo is a `cmd/` layout with **no root Go package**, so it failed immediately with "no Go files". Rewrote it to build (idempotently) and launch the real stack: `build\lattice-go.exe -port <LATTICE_PORT>` (backend, the supernode's proxy target) + `build\supernode-go.exe -port <SUPERNODE_PORT>` with `BOBTORRENT_LATTICE_URL` wired. Ports default to supernode `:8002` / lattice `:4002` (overridable via `SUPERNODE_PORT`/`LATTICE_PORT`) since `:8000/:8001` are bobcoin's and `:4000` is the foreign python service.
- **Validated the full build pipeline (`build.bat`)**: all four artifacts build clean (`dht-proxy.exe`, `supernode-go.exe`, `lattice-go.exe`, `storage.wasm` + `wasm_exec.js`); smoke-tested `build\lattice-go.exe -port 4003` serves live lattice data (`/` and `/proposals` -> 200), matching exactly what `start.bat` launches.
- §2 note: the "system tray" is an external controller that runs `supernode-go -headless` (no in-repo tray code); headless dashboard verified serving on `:8002`.

## [11.60.89] - 2026-12-08
### QA tooling + docs governance
- **`route_health_canary.py` now validates the *configured* lattice backend** (respects `BOBTORRENT_LATTICE_URL`) and probes real lattice routes (`/proposals /persistence/verify /blocks`) instead of merely checking *something* answers on `/`. It now FAILS when the lattice port is occupied by a foreign service that 404s lattice routes (the exact `:4000`-squatting class that hid the dead panels). Verified both directions: PASS vs real lattice (`:4002`), FAIL vs the Python squatter with a precise diagnostic.
- **`DEPLOY.md`:** de-hardcoded the version (single source of truth = `VERSION` file), documented `BOBTORRENT_LATTICE_URL` + the `:4000` port-conflict gotcha.
- **`HANDOFF.md`:** recorded the session's non-obvious findings (silent-`catch{}` degradation lesson, the lattice-port root cause, security fixes, what's running) for successor models.
- Full `go test ./...` green under `CGO_ENABLED=0`.

## [11.60.88] - 2026-12-08
### Fix: dashboard Lattice State panels wired live + favicon + configurable lattice URL
- **Root cause of the dead Lattice State panels:** the supernode's reverse proxy (`registerBobcoinProxies`) and the dashboard wiring were already correct, but `latticeURL` was hardcoded to `:4000` and **`:4000` is occupied by an unrelated `python.exe` Windows service** (not the Go lattice). So every proxied lattice route (`/proposals /nfts /swaps /anchors /blocks /peers /persistence/verify`) 404'd and the panels rendered empty (silently — `catch{}`, which is why earlier browser audits showed "0 JS errors").
- **`latticeURL` is now env-configurable** via `BOBTORRENT_LATTICE_URL` (default `http://localhost:4000`, matching `cmd/lattice-go`'s default). Ran the real Go lattice (`cmd/lattice-go`) on the free **`:4002`** and pointed the supernode at it. The Lattice State section now renders live data (27 blocks, 2 accounts, 2 swaps, 2 anchors, proposals) through the proxy — verified: `:8002/proposals|nfts|swaps|anchors|blocks|peers|persistence/verify` all 200 with real payloads, `:4002/` reports `{accounts:2, activeSwaps:2, anchors:2, blocks:27}`.
- **Favicon fully fixed:** added a `/favicon.ico` handler serving `favicon.svg`, so the residual browser auto-request no longer 404s (verified 200 `image/svg+xml`).
- Route canary green 38/38. Operational note: `:4000` is squatted by a non-project Python service (not ours to kill); long-term, either free `:4000` or standardize the lattice on `:4002` via `BOBTORRENT_LATTICE_URL`.

## [11.60.87] - 2026-12-08
### Security: CORS hardened (no more wildcard origin)
- `withCORS` sent `Access-Control-Allow-Origin: *`, letting any website a user visits drive the state-mutating endpoints (submit-proof, publish-manifest, burn, ...) from the victim's own browser and read the responses (drive-by localhost CSRF/theft). Now only **loopback / same-host / explicitly-listed** origins are trusted: the trusted origin is echoed instead of `*`, cross-origin *mutations* are rejected server-side with 403 (CORS headers alone only gate response reads, not request dispatch), and non-browser clients (curl/Go, no Origin) are unaffected. Extra origins tunable via `BOBTORRENT_CORS_ORIGINS` for tunnel/remote deployments. Regression tests (`cors_hardening_test.go`) cover cross-origin mutation (403), loopback mutation (allowed + echoed), non-browser (no ACAO), untrusted GET (no ACAO), and the env allowlist. Live-verified: evil.com POST -> 403; loopback GET -> ACAO echoed; loopback POST -> passes CORS into the submit-proof signature gate. Route canary green 38/38.

## [11.60.86] - 2026-12-08
### Security: /submit-proof requires signed proof + favicon fix
- **/submit-proof hardening (closes an unauthenticated-mint exploit):** `zkVerified` was merely `score >= 1000` on the client-supplied score, so anyone who could reach the endpoint minted arbitrary balance (`score/100`) while the response falsely claimed `zkVerified: true`. The handler now requires an Ed25519 signature from the reward address's key over `"submit-proof:<address>:<score>"` (verified via the established `torrent.Verify` convention). Unsigned/invalid proofs -> 401, `publicKey`/`address` mismatch -> 400, and a per-proof payout cap (1000) bounds self-dealing pending real game-telemetry verification. Enforcement is ON by default; `BOBTORRENT_REQUIRE_PROOF_SIGNATURE=0` is a documented temporary bridge while the bobcoin proof-of-play client learns to sign. Regression tests (`submit_proof_hardening_test.go`) cover unsigned-fabricated (401), invalid-sig (401), pubkey-mismatch (400), and a genuine-signature path. Live-verified: fabricated `{"proof":{"publicValues":{"score":999999999,...}}}` -> 401.
- **Favicon 404 fixed:** added `web/ui/favicon.svg` + `<link rel="icon">` (stops the browser auto-request to the missing `/favicon.ico`). Live-verified: `/favicon.svg` -> 200.
- Also normalized `cmd/supernode-go/main.go` to gofmt-clean (import order + map-key alignment; no logic change).
- Route canary green (38/38). First production-security change executed per the standing "go" / "execute your recommendations" directive.

## [11.60.85] - 2026-12-08
### Fix: /publish-manifest rejects empty manifest
- `POST /publish-manifest` with an empty `{}` body returned 200 and persisted a junk manifest under the deterministic SHA-256-of-empty id (`44136fa3...`), unlike its sibling `/publish` which correctly rejected with "Missing fileEntry or identity". The shared `Registry.PublishManifest` now rejects empty manifests (`manifest is empty` -> 400), gating every caller uniformly. Regression test `TestPublishManifestRejectsEmpty` added. Live-verified: `POST /publish-manifest {}` -> 400; core routes (`/status`, `/blocks`, `/assets`) unchanged. (First production-code change this session, executed per the standing "execute your recommendations" directive; `/submit-proof` hardening intentionally left to the owner.)

## [11.60.84] - 2026-12-08
### Phase 3 Backend Testing + Validation Gap
- Negative-path testing of 15 POST backend endpoints (empty + malformed payloads): all reject with 400 + clear messages; zero 500 crashes on malformed JSON. Backend input handling is robust.
- VALIDATION GAP (P3): `/publish-manifest` accepts an empty `{}` body and publishes a junk manifest (deterministic empty-SHA id `44136fa3...`) while its sibling `/publish` correctly rejects with "Missing fileEntry or identity". Tighten `/publish-manifest` to require a non-empty manifest. Test artifact cleaned up (file + registry row), pre-existing manifest preserved.
- Route triage: `/balance` 307 + `/reconcile` 404 are NON-bugs (`/balance/<account>` is a param route; `/reconcile` + `/reconcile/apply` live on lattice-go `:4000` per `internal/consensus/server.go`, not supernode `:8002`).

## [11.60.83] - 2026-12-07
### Repo Sanitization + Build/Test Verified
- Branch audit: every AI-tool feature branch (`jules-*`, `fix-wasm-build-and-lattice-*`, `monorepo-unification-*`, `feat/ui-command-center-and-tray-*`) is `ahead 0` of `master` — already fully merged, nothing to integrate and no history lost. `main` == `master`.
- Build + tests verified green under the project standard `CGO_ENABLED=0`: all four binaries (supernode-go, lattice-go, dht-proxy, storage.wasm) link; all 9 Go packages pass.
- TOOLCHAIN PITFALL (documented): plain `go build`/`go test` (`CGO_ENABLED=1`) fails here with "cgo: cannot parse gcc output ... as ELF/PE object" — MinGW GCC 15.2.0 emits object files that Go 1.27.4's cgo parser rejects. `build.bat`/`build.sh` already default `CGO_ENABLED=0` to sidestep this; always use it (or build in WSL) on this box.
- Submodule worktree dirt (bobcoin 1045 + element-web 5 deleted generated artifacts: node_modules binaries, Rust `target/`, playwright snapshots) is local-only — pinned gitlink SHAs unchanged, so fresh clones are unaffected. Left as-is; see TODO owner decision to untrack them from submodule history.
- Closed the stale `qbittorrent` submodule TODO (that submodule no longer exists); rewrote `SUBMODULE_INVENTORY.md` to the real `bobcoin` + `element-web` layout. Also logs the two post-11.60.82 commits (honest README front door, retire semantic-release workflow).

## [11.60.82] - 2026-11-17
### CI Go Coverage Widened
- Fork CI Go job ran only `./cmd/... ./internal/... ./pkg/...`; it now runs `go test ./...` so the root `test` package (and any future top-level package) is covered. Local `./...` green.

## [11.60.80] - 2026-11-17
### TUI Block Feed Seeded
- Live block feed sat at 'Waiting for blocks...' on chains whose blocks predated startup (WS only pushes post-connect NEW_BLOCK events). The market poller now seeds/refreshes the feed with the chain's latest block (hash-deduped). Verified live in TUI: ACHIEVEMENT_UNLOCK entry shown, Chains 2 / Blocks 27.

## [11.60.79] - 2026-11-17
### TUI Lattice Counters Fixed
- Market poller hardcoded `publishNetworkStats(0, 0)` every 10s, wiping TUI Chains/Blocks to zero against a live 27-block chain. It now publishes real counts from the lattice status endpoint. Verified live in TUI: Lattice ONLINE, Chains 2, Blocks 27, live-decaying balance.

## [11.60.78] - 2026-11-17
### TUI Version Truth + Smoke Test
- Terminal UI hardcoded stale versions (header v2.0, footer v11.6.0). It now renders the injected build `Version` (`tui.Version` set from `main.Version`). TUI path smoke-tested live both runs: renders, honest Lattice OFFLINE state, quits cleanly on q (exit 0).

## [11.60.77] - 2026-11-17
### Submodule Repair + TODO Reconciliation
- Removed dead `MobileMessenger` gitlink (no .gitmodules mapping, target repo does not exist) that made every `git submodule` command fatal. bobcoin + element-web now list/update cleanly. Stale TODO items reconciled (port flag, operator links, submodule pointer - all already shipped).

## [11.60.76] - 2026-11-17
### DHT Proxy Live-Verified + Empty-List Fix
- `/api/announce` + `/api/torrent/add` exercised live (crawl triggers, 400 without hash, GeoIP-absent graceful). Empty peer results serialized as JSON `null`; `GetPeers` now returns a non-nil slice so consumers see `[]`. Test: `internal/dhtproxy/database_test.go`.

## [11.60.75] - 2026-11-17
### Tray Stop Actually Stops (Windows)
- Tray `stop_services` claimed success while externally-started lattice-go kept running: Windows console servers refuse graceful `taskkill /T`. Now escalates to `/F` after the graceful attempt and verifies the port is free before printing 'Stopped' (prints FAILED otherwise). Live-verified both ways; unrelated processes on managed ports still left untouched.

## [11.60.74] - 2026-11-17
### Graceful Lattice Shutdown
- lattice-go now serves HTTP in a goroutine and waits on SIGINT/SIGTERM so its deferred `StopBackgroundSync` + store `Close` actually run (previously ListenAndServe blocked main and every stop was an unclean kill for WAL recovery). Verified serving 27 blocks after change; Windows console processes still require force termination (platform signal limits).

## [11.60.73] - 2026-11-17
### UDP Tracker (BEP 15) Live-Verified
- Connect + announce exercised over UDP :6881: connection-id handshake, interval 1800, seeder counting, and compact peer exchange (second peer receives the first as 6-byte compact). Both tracker transports (HTTP + UDP) now live-proven.

## [11.60.72] - 2026-11-17
### Tracker Announce Live-Verified
- HTTP `/announce` exercised live: first peer gets empty list, second peer receives the first in compact 6-byte form, re-announce returns the other peer; parameter-less announce correctly 400. Classic tracker semantics intact in the Go port.

## [11.60.71] - 2026-11-17
### Submit-Proof Design Finding (owner decision)
- `/submit-proof` negative paths verified live (bad payload 400, score<1000 400). FINDING: its `zkVerified` gate is only `score >= 1000` - no cryptographic proof is checked, yet it mints `score/100` economy balance. Anyone who can reach the endpoint can mint with a fabricated JSON score. Bobcoin proof-of-play compatibility endpoint; hardening (signed proof, FHE-oracle linkage, or removal) is an owner call - not changed unilaterally.

## [11.60.70] - 2026-11-17
### Attestation Verifiers Live-Checked
- GitHub + ORCID real verifiers exercised against live APIs with deterministic negatives (missing Gist -> 'Gist not found'; real ORCID iD without attestation string -> correctly unverified). Positive verification requires owner-published content containing `BOBTORRENT_IDENTITY:<account>` (a Gist or ORCID biography) - owner action, not automatable here.

## [11.60.69] - 2026-11-17
### Real Attestation Verifiers Wired
- ORCID and Custom-URL attestation kinds were registered to the MockVerifier, so those dashboard options silently fake-verified (any URL containing 'verify-me' passed). They now use the real `ORCIDVerifier` and SSRF-protected `URLVerifier`; only the explicit Mock kind uses mock. Regression test `TestVerifierRoutingUsesRealVerifiers`; live loopback probe now returns the real SSRF refusal.

## [11.60.68] - 2026-11-17
### Torrent Actions Live-Verified
- Multipart `/upload` (file -> infoHash + magnet, seeded), `/add-torrent` with a valid magnet (200; garbage magnet 400 with parse reason), `/remove-torrent`, and no-file upload 400 - the full dashboard torrent action set exercised live.

## [11.60.67] - 2026-11-17
### Matchmaking Signaling Live-Verified
- `/matchmaking` exercised live: two clients matched (initiator/responder), SIGNAL relayed intact, `/status` signaling telemetry exact (2 connections, 1 match, 1 relay, 2 disconnects). No code change needed.

## [11.60.66] - 2026-11-17
### Signaling Matchmaker Instance Capture
- `handleSignalingSocket` read the mutable `signalingMatchmaker` global at operation time; a late-closing connection's deferred disconnect could mutate a different (swapped) instance - the CI failure in `TestHandleServiceStatusIncludesSignalingSnapshot` (activeConnections 2->1, disconnects 1). The handler now captures one instance per connection. Local suite x3 green.

## [11.60.65] - 2026-11-17
### Live Chat Delivery Fix (same-node)
- Dashboard chat messages published on a node never reached other clients on the SAME node live (libp2p readLoop skips own-host messages; sender saw only the UI's optimistic echo, peers saw nothing until rejoin). `Messenger.PublishFromHandler` now fans out locally to registered topic handlers (excluding the originator); wired into `/ws-messenger` and `/mega-bridge`. Regression test `TestMessengerSocketDeliversToPeerClient` (the old test tolerated the missing echo); live two-client verified.

## [11.60.64] - 2026-11-17
### Mega-Bridge Live-Verified + Log Hygiene
- `/mega-bridge` WebSocket exercised live: join/publish ack, history returns persisted message, unknown action errors cleanly. Normal client closes (1000) no longer logged as errors.

## [11.60.63] - 2026-11-17
### Shard Round-Trip Verified
- `/upload-shard` -> `/shards/<hash>` byte-identical round-trip live-verified; hash-mismatch and bad-base64 correctly 400, missing shard 404, path-traversal probes correctly 400 (Go ServeMux/ServeFile). No code change needed.

## [11.60.62] - 2026-11-17
### Publishing Pipeline Live-Verified
- Ingest -> publish -> assets -> manifest retrieval exercised end-to-end over HTTP: file ingested to torrent (400 on path traversal, 404 on missing), manifest signed+published, `GET /assets` lists it, `GET /manifests/<id>` serves it (200). Port map: bobcoin now also owns :8001 (go-casino) - bobtorrent verification uses :8002.

## [11.60.61] - 2026-11-17
### Subscribe Key Validation
- `/subscribe` accepted any non-empty string as a publisher key. Now requires a 64-char hex Ed25519 public key (400 otherwise). Test: `subscribe_validation_test.go`; live-verified (zz -> 400, valid -> 200). Found in exhaustive dashboard sweep: 21/21 GET surfaces 200, negative controls (FHE empty, bad magnet, negative mint, bogus block, empty peer) all correctly reject.

## [11.60.60] - 2026-11-17
### Disaster Recovery Verified
- Encrypted backup-bundle -> restore -> cold-boot path proven live on the real 27-block chain (wrong passphrase 400; restored node 27/27, hash-identical) and locked in as `TestSecureBundleRestorePreservesSnapshotChain`.

## [11.60.59] - 2026-11-16
### JS Gate Restored: Lint 0 + Real Bug Fixed
- `standard --fix` + manual cleanup: 669 -> 0 findings on owned JS (`index.js server.js lib test`; lint script scoped to match � unscoped standard swept submodules).
- **Bug fixed**: vendored `server.js` `listen()` referenced out-of-scope `onListening` with WebTransport enabled (ReferenceError). Local completion callback added; regression test `test/server-webtransport.test.js`.
- Restored vendored tracker modules deleted from this fork (`lib/common.js`, `lib/common-node.js`, `lib/server/{swarm,parse-http,parse-udp}.js`) from upstream � root server.js is importable again.
- `npm test` (lint + tests) green: **114/114**.

## [11.60.58] - 2026-11-14
### Opt-In Signature Enforcement (lattice-go -require-signatures)
- `Lattice.RequireSignatures` + `-require-signatures` flag (default OFF � permissive behavior unchanged). Live unsigned blocks rejected ('signature required'), signed accepted; replay of existing history never gated so cold boot cannot brick. Covered by `require_signatures_test.go` + live test on a throwaway chain. Enabling it makes the mandatory-signature policy a deployment choice instead of a code change.

## [11.60.57] - 2026-11-14
### Ledger Truncation Fix
- Dashboard `/lattice` proxy capped at 25 blocks (chain had 27 � newest blocks invisible). Limit raised to 200; verified 27/27 via dashboard at v11.60.57. Found during the v11.60.56 handoff relaunch.

## [11.60.56] - 2026-11-14
### Raw Block Submission in Dashboard
- Wallet tab gains Submit Lattice Block (Advanced): full block JSON -> `POST /process` via supernode proxy, exact consensus rejection reasons surfaced. Live-verified through the dashboard origin (block accepted, chain 26->27). Branch audit: all local branches already merged into `master`.

## [11.60.55] - 2026-11-14
### Lattice Account in Wallet Tab
- Block Lattice card shows the wallet's on-chain account: balance (demurrage-decayed, tooltip explains the rate), frontier height, staked amount � via proxied `/balance` + `/frontier`. Live-verified: genesis account height 8, balance 971348.

## [11.60.54] - 2026-11-14
### Lattice Persistence in Services Panel
- Supernode proxies `/persistence/*`; Services & Network Health gains a Lattice Persistence row (healthy, blockCount, sequence, snapshotCount, quick_check from `/persistence/verify`). Live-verified via :8001 (healthy, 22 blocks, seq 22, snapshots 0). Note: supernode lattice-feed/proxy calls can 502 if fired in the same second lattice starts � warmup race, self-heals.

## [11.60.53] - 2026-11-14
### Peer Sync Mesh Panel
- Wallet & Lattice tab gains Peer Sync Mesh: live `/peers` diagnostics (health, last sync, success/failure counts) + Add Peer & Sync form (`POST /peers`). Live-verified: peer :4002 registered through the supernode proxy, health `healthy`/`synced` 1/0. Dashboard backend coverage is now complete (all lattice + supernode surfaces).

## [11.60.52] - 2026-11-14
### Lattice Multi-Node: Port/Peer Flags + Live Bootstrap Sync
- lattice-go gains `-port` (default 4000) and `-peers` flags. **Live two-node proof**: fresh node on :4002 bootstrapped from :4000 via `POST /bootstrap` � 21/21 blocks applied in 1 fetched page, latest hash + state hash identical. (:4001 is occupied by bobcoin's go-lattice.exe; left untouched.)

## [11.60.51] - 2026-11-14
### Lattice State Panels in Dashboard
- Supernode now reverse-proxies lattice read routes (`/nfts`, `/swaps`, `/anchors`, `/market/bids`, `/frontier/`, `/balance/`, `/peers`) using the package `latticeURL` (was hardcoded + shadowed). Covered by `proxy_routes_test.go`.
- Wallet & Lattice tab renders Governance Proposals, NFT Registry, Atomic Swaps, Anchored Manifests (live chain data, HTML-escaped). Live-verified on the 20-block chain via :8001.

## [11.60.50] - 2026-11-14
### Real Lattice Ledger (Fabricated Blocks Removed)
- **`/lattice` no longer fabricates blocks**: it invented 5 synthetic blocks (heights 1024000-i, time-derived hashes) per call. Now proxies lattice-go `GET /blocks?limit=25` and maps hash/account/height/timestamp; empty or unreachable chain returns honest `[]` (dashboard reads 'No blocks confirmed yet'). Covered by `lattice_test.go` (proxy mapping + down-chain emptiness, both failed before the fix).
- **E2E verified**: lattice-go + supernode `-headless -port 8001` below-normal � lattice WS feed connected, `/lattice` `[]` on empty chain, `/status` v11.60.50.

## [11.60.49] - 2026-11-14
### Operator Tools in Command Center
- **Operator Tools** (Overview > Services & Network Health): SPoRA storage-proof runner (`GET /spora/{n}` � verified live, returns chunkHash), FHE oracle runner (`POST /fhe-oracle` � empty payload correctly 400s), pprof index/goroutine/heap links. Every backend endpoint on the supernode now has a dashboard surface.

## [11.60.48] - 2026-11-14
### Configurable HTTP Port + Lattice Feed Backoff
- **`-port` flag** on supernode-go (default 8000): dashboard/tracker HTTP bind is now configurable (`main.HTTPPort`), so bobtorrent coexists with bobcoin's go-supertorrent on :8000. Verified live on :8001 — dashboard HTML, `/status` (version 11.60.48), `/stats`, `/blobs`, `/assets`, `/bankroll`, `/transactions`, `/status/i2p`, `/filecoin/status`, `/channels/browse` all HTTP 200 while :8000 stayed untouched.
- **Tray**: honors `BOBTORRENT_PORT` env (default 8000), passes `-port` through, dashboard link follows it.
- **Lattice feed log spam**: reconnect backoff 5s→60s exponential (was a flat 5s retry forever when lattice-go is down).

## [11.60.47] - 2026-11-14
### Headless Dashboard Fix, Tray on Windows, Full Backend Coverage in UI
- **Critical fix — headless mode served nothing**: `cmd/supernode-go/main_wrapper.go` `-headless` branch never called `startTrackerServices()`, so the tray-launched daemon had no HTTP dashboard/API on :8000. Headless now starts the identical service set as the TUI path (tracker+HTTP, DHT, messenger, I2P, ingestion, Filecoin bridge, market poller, lattice feed) and blocks on SIGINT/SIGTERM.
- **Version truth**: added `main.Version` (ldflags `-X main.Version=`, already passed by build scripts); `/status` reported hardcoded `11.40.0`, now reports the build version. Covered by `cmd/supernode-go/version_status_test.go`. Footer version is overwritten live from `/status`.
- **Tray controller now works on Windows**: was gated on `$DISPLAY` (never set on Windows, so no tray icon ever appeared), used `lsof` and extensionless `./build/supernode-go`. Now: `.exe` resolution, `build.bat` builds, `taskkill`/CIM port-owner lookup that only stops processes whose image matches our binaries, below-normal priority spawns, live status title, Quit stops services. GUI tray verified running with pystray+Pillow.
- **Dashboard coverage completed** (still one page, 5 value-ordered tabs): Overview gains Services & Network Health (`/status`, `/status/i2p`, `/filecoin/status`, `/channels/browse`) plus Add Magnet / Remove / Upload & Seed (`/add-torrent`, `/remove-torrent`, `/upload`); Wallet tab gains Node Economy (`/bankroll`, `/transactions`, `/mint`, `/burn`). Every control carries a descriptive label + tooltip naming its endpoint.
- **Honesty fix**: Devnet Airdrop button fabricated a confirmed 1.0 SOL credit when the (nonexistent) endpoint failed; it now shows UNAVAILABLE and credits nothing.
- **Build scripts**: `build.bat` rebuilt — package-path builds (single-file `go build main.go` cannot compile this package), no unrelated `npm install`, no blocking `pause`, `CGO_ENABLED=0` (local mingw emits unparseable objects); `build.sh` defaults `CGO_ENABLED=0` likewise.
- **Verified**: `cmd /c build.bat` (4 artifacts), `go test ./cmd/supernode-go/ ./internal/... ./pkg/...` all pass, headless + lattice-go launched below-normal and log-watched.

## [11.60.46] - 2026-06-29
### Mobile Messenger Launcher Integration in Sovereign Command Center
- **Direct Mobile Launcher**: Integrated an intuitive mobile light node launcher button (`📱 Mobile Preview`) directly into the Decentralized Mesh Chat header within the Sovereign Command Center (`web/ui/index.html`).
- **Streamlined Workflow**: Allows operators to open the mobile messenger light client (`/mobile_preview.html`) side-by-side with the heavy node command console.
- **Automated Verification**: Validated via Playwright screenshot capture (`verification/command_center_mesh_mobile_link.png`) and full Go test suite execution.

## [11.60.45] - 2026-06-28
### Mobile Messenger Light Node Web View & Bridge Integration
- **Mobile Messenger Light Client Preview**: Implemented `web/ui/mobile_preview.html`, providing a responsive mobile messenger interface designed for Light Node clients.
- **WebSocket Control Plane Wiring**: Connected directly to `cmd/supernode-go/mega_messenger_bridge.go` (`/mega-bridge`), supporting real-time chat publishing, topic switching across `#global`, `#announcements`, `#market`, and `#support`, and automatic history hydration.
- **Automated Frontend Verification**: Verified with Playwright headless test capturing live message transmission and rendering in `verification/mobile_messenger_preview.png`.

## [11.60.44] - 2026-06-28
### Sovereign Command Center UI Consolidation & Unified System Tray Controller
- **Unified Command Console**: Redesigned and consolidated the BobTorrent Web UI (`web/ui/index.html`, `style.css`, `app.js`) from fragmented and isolated subpages into an intuitive, high-value Sovereign Command Center.
- **Categorized High-Value Modules**:
  - *Overview & Live Swarm Transfers*: Real-time peer/DHT telemetry, live swarm active transfers, and local blob chunk persistence inspect.
  - *Publishing Studio & Asset Registry*: Asset ingestion pipeline with AES-256-GCM, BEP 44 DHT mutable item channel distribution, follower tracking, and durable local SQLite manifest registry.
  - *Decentralized Mesh Chat*: Direct integration with `libp2p` GossipSub (`/ws-messenger`), topic discovery, real-time message stream, and persistent history hydration.
  - *Cryptographic Identity & Sybil Attestation*: Ed25519 identity generation, key backup, and anti-sybil validation (GitHub Gist, ORCID, and signed URL with SSRF protection).
  - *Bobcoin Wallet & Block Lattice Ledger*: Solana Devnet wallet management, devnet airdrops, and live Block Lattice consensus stream (`ws://127.0.0.1:4000/ws`).
- **Comprehensive UI Guidance & Polish**: Added informative tooltips (`data-tooltip`), descriptive input labels, live status badges, and streamlined workflow navigation.
- **Unified System Tray Controller**: Created `scripts/system_tray_controller.py` consolidating background daemon lifecycle management (ports 8000 and 4000) supporting both Pillow/pystray system tray graphical icon and headless daemon CLI fallback with graceful shutdown.
- **Frontend Verification**: Completed Playwright end-to-end automated verification across all views and verified Go backend test suites.

## [11.60.52] - 2026-06-27
### Phase 8 Completion: Mega-Messenger Architecture
- **Element-Web Integration Planning**: Finalized Phase 8 by defining the architecture for integrating the `element-web` Matrix frontend with the native Go `libp2p` GossipSub backend (documented in `element-web/ARCHITECTURE_ELEMENT.md`).

## [11.60.51] - 2026-06-27
### Lattice Dialect Compatibility
- **Bobcoin Submodule**: Updated the `bobcoin` frontend to correctly request the `/governance/proposals` endpoint, resolving a dialect mismatch.
- **Consensus Bridge**: Verified that the Go supernode correctly handles both wrapped (`{"block": {...}}`) and raw block JSON payloads to maintain legacy frontend compatibility.

## [11.60.50] - 2026-06-25
### Phase 9: UI Enhancements & Bobcoin Compat
- **Bobcoin Compatibility**: Restored missing endpoints (`/blocks`, `/bootstrap`) to natively support the legacy bobcoin frontend lattice dialect.
- **Mega-Messenger Dispatcher**: Upgraded the `mega_messenger_bridge.go` WebSocket handler to support detailed client tracking, dynamic topic leaving, and robust history synchronization via the SQLite message store.

## [11.60.25] - 2026-05-19
### Mega-Messenger Bridge Scaffold
- **Control Plane API**: Created `cmd/supernode-go/mega_messenger_bridge.go` exposing the `/mega-bridge` WebSocket endpoint.
- **Light Node Architecture**: This bridge serves as the foundation for the Phase 8 decoupled UI layer, allowing a standalone React/Flutter frontend (derived from the new `element-web` submodule) to proxy blinded Protobuf envelopes to the Heavy Go Node without participating directly in P2P mesh logic.

## [11.60.24] - 2026-05-19
### Mega-Messenger Architecture & Element Submodule
- **Submodule Integration**: Added `element-web` as a git submodule to serve as the reference frontend and porting target for the decentralized chat/storefront platform.
- **Architectural Planning**: Updated `IDEAS.md`, `ROADMAP.md`, and `TODO.md` with the "Control Plane" architectural pattern, enforcing a strict separation between Light Mobile Nodes (UI/State) and Heavy Go Nodes (libp2p routing, Tor, Bobcoin).

## [11.60.23] - 2026-05-19
### Documentation & Phase 8 Planning
- **Roadmap Assessment**: Re-analyzed remaining TODO items, halting code execution due to the ambiguous nature of Phase 8 tasks (e.g. Game Engine Ingestion, Global Launch).
- **Ideation**: Expanded `IDEAS.md` with concrete architectural directions for tackling the remaining Phase 8 backlog.
- **Handoff**: Updated `HANDOFF.md` to clearly signal the completion of Phase 7 (Pub/Sub Identity) and outline the required design work for Phase 8.

## [11.60.22] - 2026-05-19
### UI Pub/Sub Tracking Integration
- **Subscriptions Tracking**: Added backend logic `getSubscriptionCount()` to surface the active count of tracking/publishing channels from the `subscriptionStore`.
- **Dashboard Telemetry**: Updated `handleStats` to embed `subscriptions` and correct `network.status` into its standard `/stats` endpoint.
- **WebUI Unification**: Patched `web/ui/app.js` to correctly point its main `updateStatus` polling routine toward `/stats` instead of the incomplete stub `/status`, successfully hydrating the main Dashboard UI with live active Pub/Sub telemetry.

## [11.60.21] - 2026-04-21
### Added
- Added /api/lattice endpoint to BobTorrent API
- Completed Web UI integration for Bobcoin wallet display and lattice visualization.

## [11.60.20] - 2026-04-20
### Added
- Added missing Web UI tooltips and labels to complete the embedded interface polish.

## [11.60.19] - 2026-04-20
### Added
- Added ORCID and URL verification interface logic to the Web UI.

## [11.60.18] - 2026-04-20
### Added
- Complete Web UI /api/status endpoint integration with real-time stats

## [11.60.17] - 2026-04-20
### Added
- Added ORCID and custom signed-message URL verifiers to the identity API endpoint to expand trust layer options.

## [11.60.16] - 2026-04-19
### Added
- Added Bobcoin wallet integration and lattice visualization mock to Web UI

## [11.60.15] - 2026-04-19
### Added
- Added Web UI integration for Bobcoin Solana wallet display, airdrop requests, and lattice visualization mock

## [11.60.14] - 2026-04-19
### Added
- Added BEP 44 Mutable DHT targets logic for subscribing to channels
- Wired up the backend API publisher loop

## [11.60.13] - 2026-04-19
### Added
- Complete Web UI UX polish, tooltips, and labels.
- Finalized BEP 44 implementation logic stubbing for Tracker interactions.

## [11.60.12] - 2026-04-19
### Added
- Upgraded asset discovery to use SQLite-backed durable market manifest registry

## [11.60.11] - 2026-04-18
### Added
- Added BEP 44 Mutable DHT target calculation stub for Subscriptions

## [11.60.10] - 2026-04-17
### Fixed
- Restored  logic completely, properly mapped the  endpoint without stripping critical logic.

## [11.60.9] - 2026-04-17
### Fixed
- Stripped legacy /api/ prefixes from Web UI client configuration for seamless native Go routing compatibility

## [11.60.8] - 2026-04-17
### Added
- Wired /api/publish and /api/subscribe to BEP 44 Mutable DHT Items engine implementations

## [11.60.7] - 2026-04-17
### Added
- Added ORCID Verifier and Custom Signed-Message URL Verifiers to Identity Trust Layer

## [11.60.6] - 2026-04-17
### Added
- Upgraded DHT engine with standalone server instance to support BEP44 mutable item broadcasting
- Unify block hashing rules and cleanup old TODO tasks

## [11.60.5] - 2026-04-17
### Added
- Added missing Web UI tooltips, clear labels, and UI polish

## [11.60.4] - 2026-04-17
### Added
- Added /api/assets endpoint to serve durable manifest registry
- Implemented missing Web UI tooltips, labels, and polish
- ReadaheadBuffer.Seek EOF exact test

# Changelog

## [11.60.31] - 2026-05-24
### Monorepo Unification & Core Cleanup
- **Directory Flattening**: Successfully migrated all Go logic from the `bobtorrent/` submodule into the root workspace structure (`cmd/`, `internal/`, `pkg/`).
- **Legacy Removal**: Removed the `bobtorrent/` directory to eliminate code duplication and import path confusion.
- **Repository Sanitization**: Performed a comprehensive sync and merge of `origin/megatorrent-reference-client-ui-8247358214956960041`, resolving unrelated history conflicts to unify the Java and Go supernode features.
- **Documentation Overhaul**: Updated `VERSION`, `ROADMAP.md`, and `TODO.md` to reflect the newly unified kernel state and Phase 8 priorities.
- **Web UI Enhancements**: Added external attestation verification form and real-time torrent download monitoring to the reference dashboard.

## [11.60.30] - 2026-05-23
### Integrated Decentralized Chat UI
- **Embedded Web UI**: Added a dedicated "Chat" tab to the reference client interface.
- **Messenger WebSocket Bridge**: Fully wired the frontend to the `/ws-messenger` GossipSub bridge.
- **Topic Management**: Implemented dynamic topic joining and switching within the UI.
- **Persistent History**: Enabled chat history hydration upon joining topics via the `FETCH_HISTORY` backend support.

## [11.60.29] - 2026-05-22
### Readahead Performance Optimization
- **mmap Backing**: Transitioned `ReadaheadBuffer` to use memory-mapped files (`mmap`) for backing reconstructed streams.
- **Efficient Seek/Read**: Improved random access performance and reduced memory pressure by writing decrypted chunks directly to `mmap`'ed disk-backed memory.
- **Synchronization**: Implemented `sync.Cond` based coordination between chunk fetching and reading.

## [11.60.28] - 2026-05-22
### TUI Gossip Visibility and Messenger Persistence
- **TUI Integration**: Added live GOSSIP MESH feed into the terminal dashboard.
- **Messenger Store**: Implemented SQLite-backed persistence for GossipSub messages.

## [11.60.27] - 2026-05-21
### Messenger Persistence and History
- **Durable Messenger**: Wired the `libp2p` messenger to a persistent SQLite store.

## [11.60.26] - 2026-05-21
### Dynamic Topics and I2P Datagrams
- **I2P Signaling**: Activated native I2P/SAM datagram transport for anonymous signaling.
- **Dynamic topics**: Support for dynamic GossipSub topic management.

## [11.60.25] - 2026-05-19
### Mega-Messenger Scaffolding
- **libp2p Messenger**: Scaffolded a `libp2p` host and GossipSub engine.
- **Control Plane API**: Created `mega_messenger_bridge.go` for Decoupled UI support.


## [11.60.32] - 2026-06-15
### Game Engine Asset Ingestion
- **Ingestion Service**: Created `internal/ingest` package to handle high-performance, asynchronous asset ingestion.
- **Asynchronous API**: Updated `POST /api/ingest` to support an `async` flag, returning a `jobId` for tracking.
- **Progress Tracking**: Added `GET /ingest/status?id=...` to monitor encryption and sharding progress in real-time.
- **Unified Logic**: Consolidated chunking, encryption, and registration into a single streaming pipeline.

## [11.60.33] - 2026-06-15
### Mega-Messenger Protocol and Integration
- **Envelope Protocol**: Defined `pkg/messenger/envelope.go` for metadata-blinded decentralized messaging.
- **Messenger Upgrade**: Integrated Envelope marshaling and signing into the `internal/transport` layer.
- **Bridge Support**: Added `PUBLISH_ENVELOPE` to the Mega-Bridge WebSocket for Light Node UI compatibility.
- **Integration Roadmap**: Documented the Element-Web to libp2p porting strategy.

## [11.60.34] - 2026-06-15
### Robust Messaging and Optimized Ingestion
- **Envelope Verification**: Implemented Ed25519 signature verification in `pkg/messenger/envelope.go` for end-to-end mesh integrity.
- **Mmap Ingestion**: Added `ProcessLargeFile` utilizing `github.com/edsrzf/mmap-go` for high-performance ingestion of multi-gigabyte game assets.
- **Submodule Cleanup**: Purged legacy metadata from `bobcoin/research` and resolved `qbittorrent` remote synchronization issues.

## [11.60.35] - 2026-06-17
### Performance Profiling and Anonymous Signaling
- **Observability**: Integrated `net/http/pprof` into `supernode-go` and `lattice-go` for production-grade profiling.
- **I2P Discovery**: Enhanced anonymous signaling with I2P Datagrams and wired `I2P_PING` to the Mega-Bridge.
- **Persistence Refinement**: Centralized ingestion registry storage within the torrent data directory using pure-Go SQLite.

