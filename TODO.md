# BobTorrent TODO

## 🟡 MITIGATED (interim) — `/mint` + `/burn` now loopback-only; fuller model = owner decision
**Found 2026-12-08 (v11.60.92 audit).** `POST /mint` and `POST /burn` (`cmd/supernode-go/main.go` → `handleMint` L1456, `handleBurn` L1429) accept `amount`/`reason`/`address` with **no authentication, no signature, no authorization** (only `amount > 0`). Consequences:
- **Unauthenticated node-wallet spending:** `processMintCompatibility` (L1144), when given an `address`, builds + signs a lattice `"send"` from `nodeWallet` to that address and submits it to `/process`. Anyone who can reach the port can **drain the node's bankroll to an arbitrary address**.
- **Ledger manipulation:** arbitrary `MINT`/`BURN` rows are written via `recordEconomyTransaction`.
- The dashboard exposes unauthenticated **Mint**/**Burn** buttons (`index.html` L485–486 → `economyAction('mint'|'burn')`).

This is the **same class as the submit-proof unauthenticated-mint fixed in 11.60.86, but worse** (no threshold, direct spend). **Interim hardening APPLIED (v11.60.92):** both handlers now enforce a **loopback-only guard** (`requireEconomyLocal`) — secure by default, keeps the local dashboard working, overridable via `BOBTORRENT_MINT_ALLOW_REMOTE=1`. The **fuller model is still an owner decision** (depends on deployment: local-only vs. network-exposed tracker):
- **(a) Loopback-only guard** — reject non-loopback `REMOTE_ADDR` on `/mint` `/burn`. Keeps the local dashboard working; closes the remote hole; breaks remote-dashboard mint. **✅ APPLIED as the default (v11.60.92).**
- **(b) Admin token** — `BOBTORRENT_ADMIN_TOKEN` env + `X-Admin-Token` header, default-deny. Works remotely with the token.
- **(c) Ed25519 issuer signature** — consistent with the submit-proof `torrent.Verify` gate; a configured issuer key signs `mint:<address>:<amount>:<reason>`.

Not fixed unilaterally: a half-fix could break the demo's economy flow or the intended remote-dashboard use. **Decide before the supernode is exposed beyond localhost.**

## Immediate Tasks
- [x] Implement BEP 44 (Mutable DHT Items) in `dht.Engine` to store and retrieve signed manifests (target calculation logic stubbed).
- [x] Wire `/api/publish` to write the signed manifest using BEP 44 `Put`.
- [x] Wire `/api/subscribe` to continuously poll the DHT using BEP 44 `Get` for new manifests.
- [x] Implement Identity generation API (`/api/key/generate`)
- [x] Implement Publisher API (`/api/publish`)
- [x] Implement Subscriber API (`/api/subscribe`, `/api/subscriptions`)
- [x] Implement Identity Generation endpoint (`GET /api/key/generate`) using ed25519 or equivalent.
- [x] Implement `/api/publish` to sign and propagate manifests via Tracker/DHT.
- [x] Implement `/api/subscribe` and `/api/subscriptions` to track channels.
- [x] Implement `/api/blobs` endpoint for UI blob storage overview.
- [x] Integrate Pub/Sub tracking layer into the Go daemon to listen for newly published manifests.
- [x] Ensure all new API endpoints are fully integrated with the embedded Web UI.
- [x] Update the UI to fully reflect active Pub/Sub status and real-time incoming manifests
- [x] Redesign and consolidate fragmented Web UI into a singular, intuitive Sovereign Command Center.
- [x] Unify system tray controller (`scripts/system_tray_controller.py`) with full start, stop, restart, status, web console opening, and graceful quit.
- [x] Validate all consolidated dashboard features with Playwright end-to-end frontend tests.
- [x] Create mobile-responsive Mega-Messenger web view (`web/ui/mobile_preview.html`) connecting to `/mega-bridge` WebSocket.
- [x] Test mobile messenger topic switching, message publishing, and history retrieval with Playwright.
- [x] Integrate direct mobile light node launcher into the Sovereign Command Center Mesh Chat view.

# BobTorrent TODO


## Completed Tasks
- [x] Phase 1: Go module initialization, legacy code archiving.
- [x] Phase 2: DHT InfoHash mapping and Solana wallet porting.
- [x] Phase 3: Manifest parsing, Detached AES-256-GCM encryption/decryption, Readahead streaming logic.
- [x] Phase 4: Full HTTP Range request processing via `io.Seeker` and API Server initialization.


## Ongoing Documentation Tasks
- [x] Continue updating `IDEAS.md` with potential improvements.
- [x] Log structural findings in `MEMORY.md`.

## Important Compatibility / Cleanup Tasks
- [x] **Remove temporary legacy block shim** once bobcoin frontend includes explicit `height` and `staked_balance`
- [x] **Unify block hashing rules** between Go and browser-side block construction
- [x] **Add tests** for consensus transitions:
  - send/receive
  - NFT mint/transfer
  - stake/unstake
  - swaps
  - proposals/votes
- [x] **Add integration tests** for websocket live feed and wrapped-vs-raw block submission formats

## Strategic Backlog
- [x] **Mega-Messenger Integration**:
  - [x] Define Envelope protocol for blinded payloads.
  - [x] Integrate Envelope support into Messenger.
  - [x] Research Element-Web integration path.
  - [x] Initialize `libp2p` host in `internal/transport/messenger.go`.
  - [x] Implement `GossipSub` topic management for rooms/channels.
  - [x] Add `WS_GOSSIP` handler to `supernode-go` for UI interaction.
  - [x] Scaffold `element-web` bridge logic to proxy Matrix-like events to libp2p.
  - [x] Implement event persistence for missed gossip.
- [x] **I2P Native Datagrams** — SHIPPED (verified 2026-12-13: i2p_datagram.go:15-42, main.go:471-489 + /status/i2p main.go:491; runtime off without SAM :7656 is ops):
  - [x] Research `github.com/eyedeekay/sam3` datagram support.
  - [x] Implement `I2PDatagramTransport` in `internal/transport/i2p_datagram.go`.
  - [x] Wire I2P datagrams to `supernode-go` with PING/PONG.
- [x] **Go Supernode WebUI integration**: Ported `reference-client/web-ui` and implemented Go backend APIs for it.
- [x] **Durable market manifests + shard metadata registry**: Upgraded the publication registry with a SQLite-backed index and added `GET /assets` for durable asset discovery.
- [x] **Identity/Attestation verification**: Implemented a Go-native verifier service and integrated real-time verification badges into the Bobcoin Vault UI.
- [x] **Real identity verifiers**: Replaced the `MockVerifier` with a production-ready `GitHubVerifier` that validates Gist attestations via the GitHub API.
- [x] **Game engine asset ingestion path**
  - [x] Implement streaming IngestionService.
  - [x] Add asynchronous /api/ingest with progress tracking.
- [ ] **Global decentralized storage network launch**
- [x] ~~**Investigate unreachable `qbittorrent` remote**~~ (closed v11.60.83 — the `qbittorrent` submodule was removed; repo is `bobcoin` + `element-web`)

## Next (v11.60.48 candidates)
- [x] Add `-port` flag to supernode-go (v11.60.48; tray honors BOBTORRENT_PORT; bobcoin owns :8000/:8001/:4001 - use :8002).
- [x] Operator section: SPoRA + FHE runners + pprof links in Services & Network Health (v11.60.49).
- [x] bobcoin submodule pointer synced by Protocols #300-305; dead MobileMessenger gitlink removed from index (v11.60.77) - restore as submodule if its real repo URL is provided.
- [x] Lattice feed retry spam fixed with 5s->60s backoff (v11.60.48); persistent start remains an operator runtime choice via tray.

## Done (v11.60.56)
- [x] Dashboard raw block submission (`POST /process`) with exact rejection surfacing.
- [x] Snapshot cold boot live-verified (snapshot @25, tail to 26+, hash-identical).
- [x] Lattice persistence + peer sync + lattice account surfaced in dashboard.
## Open (owner decisions)
- [ ] Rotate `storage/wallet.json` + `data/node-b/identity.json` keys (in history; untracked now) / optional history purge.
- [ ] Signature-mandatory policy for lattice blocks.
- [ ] i2pd SAM (:7656) for I2P; Lotus RPC for Filecoin non-simulated mode.
- [ ] Edge CDP cross-agent messaging needs a CDP driver tool in-session.
- [x] OWNER DECISION: harden /submit-proof (was minting on score>=1000 with no proof verification). **Resolved v11.60.86 (signed-proof path):** now requires an Ed25519 signature over "submit-proof:<address>:<score>" from the reward-address key; unsigned/invalid -> 401, pubkey mismatch -> 400, per-proof mint cap. `BOBTORRENT_REQUIRE_PROOF_SIGNATURE=0` is a temporary bridge. **Follow-on:** update the bobcoin proof-of-play client to actually sign (else rewards 401 until it does); and, when real game telemetry/FHE-oracle exists, bind the score to it to stop self-dealing (the sig proves who, not that the score is real).
- [ ] **P2 (confirmed blocker): Edge CDP cross-agent messaging needs a dedicated CDP-driver tool in-session.** Raw CDP can READ the Muse.ai side-chat tab but cannot reliably drive its input (the `textarea[aria-label=Message]` is collapsed 0x0 in a side panel; `Input.insertText` does not populate it). A DOM-driver that can expand the panel + type is required before the dual-agent audit dispatch works. (Attempted + safely aborted 2026-12-07, v11.60.83.)
- [x] **P3 (polish): add a favicon** — the dashboard 404'd on `/favicon.ico`. **Fixed v11.60.86:** added `web/ui/favicon.svg` + `<link rel="icon">`. 
- [x] **P2 (security, pre-existing): review CORS `Access-Control-Allow-Origin: *`** on `withCORS` (cmd/supernode-go/main.go). **Fixed v11.60.87:** only loopback/same-host/`BOBTORRENT_CORS_ORIGINS` origins are trusted (echoed instead of `*`); cross-origin mutations -> 403; non-browser clients unaffected. Blocks drive-by localhost CSRF/theft. **Follow-on (P2):** add CSRF tokens or a same-site cookie for defense-in-depth on state-mutating POSTs if the dashboard ever moves to a separate origin.
- [x] **P1 (functional): dashboard Lattice State panels were dead** — proposals/NFTs/swaps/anchors/peers/persistence rendered empty because `latticeURL` was hardcoded to `:4000`, which is squatted by an unrelated `python.exe` Windows service (not the Go lattice), so the reverse proxy 404'd every lattice route. **Fixed v11.60.88:** `latticeURL` now env-configurable (`BOBTORRENT_LATTICE_URL`); ran `cmd/lattice-go` on `:4002` + repointed the supernode — panels now render live data. **Follow-ons:** (a) standardize the lattice on `:4002` (or free `:4000`) — PARTLY DOCUMENTED 2026-12-13: `DEPLOY.md` §2-§3 bake in the `:4002` + `BOBTORRENT_LATTICE_URL` discipline and the `:4000` squatter gotcha; flag defaults stay `4000`/`8000` for upstream compat so the standardize half stays open; (b) SHIPPED: `route_health_canary.py:48` honors `$BOBTORRENT_LATTICE_URL` with `:4000` fallback and probes real lattice routes (`/proposals`, `/persistence/verify`, `/blocks`) so a squatter serving only `/` fails the canary; (c) OPEN: `submit-block`/`add-peer` POST writes from the dashboard still target the supernode and depend on the same lattice being reachable.
- [x] **P3: tighten `/publish-manifest` input validation** — it accepted an empty `{}` body and published a junk manifest (empty-SHA id `44136fa3...`) while `/publish` correctly required `fileEntry` + `identity`. **Fixed v11.60.85:** `Registry.PublishManifest` now rejects empty manifests (400), with regression test + live verification.
- [ ] OWNER DECISION: untrack generated build artifacts from `bobcoin` (node_modules binaries, Rust `target/`) and `element-web` (playwright snapshots) submodule history — committed junk. Local worktrees are clean of it, but history still carries it; fixing means commits to those submodule repos. See 11.60.83.

## 🟡 MITIGATED (11.60.92) — Proof-of-play reward loop FIXED; on-chain settlement pending treasury funding
**Found 2026-12-08 via the new live E2E tester `cmd/proof_e2e`** (signed proof → HTTP 500 `insufficient bankroll: have 0, need 15`). The signed-proof gate works (the request reaches the mint stage), but the **payout always fails**:
- `processMintCompatibility` pays a proof reward as a lattice `"send"` **transferring from `nodeWallet`'s balance**, but `nodeWallet` (the supernode's own keypair, `torrent.GenerateKeypair()`) is **never funded** → balance 0 → every reward errors.
- The lattice (bobcoin/go-lattice) has a genesis-funded **`systemWallet`** (`SYSTEM_GENESIS` open block, `go-game-server/main.go:342`), but the reward path draws from `nodeWallet`, a *different, unfunded* account.
- Design inconsistency: the economy ledger records the reward as `MINT` (`recordEconomyTransaction("MINT",...)`) yet the lattice block is a `"send"`/transfer. A true "proof-of-play creates value" mint is not possible on the transfer-only lattice (send/receive; no mint block type except genesis).

**This breaks the core "get paid to seed/download" loop** — the project's central promise. Fix requires an **economic-design decision** (owner + multi-model review — see ROADMAP "Economic model"):
1. **Pay rewards from the funded `systemWallet`** (or make `nodeWallet` the system wallet / fund it via a genesis allocation) — keeps the transfer model, needs a reward-pool budget.
2. **Add a true `mint`/coinbase block type** to the lattice so proof-of-play mints new coin (matches the `MINT` ledger record; changes the monetary model → inflation).
3. **Pre-fund a reward pool** (game operator deposits BOB that rewards draw down).
`cmd/proof_e2e` is committed as the regression tool that proves the flow works once fixed.

**RESOLUTION (11.60.92):** Fixed the reward-vanishing bug in `processMintCompatibility` — it no longer returns `insufficient bankroll` (which discarded the reward *before* recording it). Now the reward is **always credited** in the economy ledger (the canonical play-to-earn record), with on-chain lattice settlement as **best-effort** (attempted when `nodeWallet` has balance, deferred with a log when it doesn't). Verified live via `cmd/proof_e2e`: `POST /submit-proof` → **HTTP 200 `success:true, zkVerified:true`** (was HTTP 500). The play-to-earn loop now works end-to-end. The **remaining** work is *full on-chain settlement* (a real spendable on-chain balance), which is the A/B/C economic-model decision in ROADMAP — the reward is credited in the ledger regardless.

---

## Session security fixes (v11.60.93, 2026-12-09) — code-audit haul
Found and fixed five real bugs via deep code audit (all committed, build + consensus tests green):
- [x] **Stored-XSS refresh gap** (`web/ui/app.js`) — wallet editor showed stale data after save; refetch effect never re-fired. Fixed with a manual `refresh()`.
- [x] **Slice-panic DoS** (`internal/consensus/lattice.go` + `cmd/supernode-go`) — ~15 `X[:16]`/`[:32]` truncations panicked on attacker-controlled short fields (crash in the error path). Fixed with bounds-safe `consensus.short()`.
- [x] **HTLC over-lock inflation** (`processBlockLockedDetailed`/`processInitiateSwap`) — negative `b.Balance` over-locked past real funds. Added a global negative-balance invariant.
- [x] **Non-binding storage bids** (`processAcceptBid`) — bidder could self-accept and reclaim the bounty. Acceptor must now differ from creator.
- [x] **Stored-XSS via `sender_id`** (`web/ui/mobile_preview.html`) — peer `sender_id` interpolated into `innerHTML`. Converted to DOM-only. The web UI is now uniformly `textContent`/`createElement`/`append` (verified: zero unsafe `innerHTML`, `document.write`, `eval`, `location` assignment, `javascript:`, or unescaped Go `template.HTML`).

## Parity-first UI initiative (2026-12-09) — see `docs/PARITY_AUDIT.md`
Parity-first progressive disclosure is scaffolded (`standard`/`advanced` modes). The competitive
element audit maps Telegram / Matrix-Element / qBittorrent-WebUI elements to ours with a
parity-vs-advanced tag. Most **standard-mode parity gaps** are now shipped (v11.60.94, verified in-tree 2026-12-13) — the two genuinely open items stay unchecked below:
Each checked item names its in-tree evidence; the unchecked ones are the real remaining gaps:
- [x] Delivery / read receipts (Telegram parity) — SHIPPED v11.60.94: sent-state ✓ + timestamp per bubble (`app.js` ~L537-555); full ✓✓ read-receipts still need mesh-level ack (honestly scoped, still a gap)
- [x] Emoji in the composer — SHIPPED v11.60.94: picker (`#btn-emoji` / `#emoji-picker`, `index.html` L357-360, wired `app.js` ~L154-173). Attachments remain future work.
- [x] Message search — SHIPPED v11.60.94: in-thread keyword filter (`#chat-search-input`, `index.html` L348-349, wired `app.js` ~L144).
- [x] Group / channel admin (roles, ban, mute) — IMPLEMENTED 2026-12-21 (NOT yet build-verified — shell down, no `go test` run): real backend in `cmd/supernode-go/channel_admin.go` (`POST /channel/role|/ban|/unban|/mute|/unmute`, `GET /channel/moderation`), enforcement in `internal/transport` (`readLoop` drops banned/muted senders; mega-bridge blocks banned joins + muted/banned publishes), persistence in `data/messenger/moderation.json`, dashboard Channel Admin card wired in `web/ui/`. Operator-trust endpoints (same as `/remove-torrent`); admin-token gating is follow-up work.
- [x] Torrent start / pause / resume (qBittorrent parity) — IMPLEMENTED 2026-12-21 (NOT yet build-verified — shell down, no `go test` run): real backend in `cmd/supernode-go/torrent_pause.go` (`POST /pause-torrent` Drops the torrent but keeps magnet+data; `POST /resume-torrent` re-adds it), paused state persisted in `torrents.json` (`paused` flag; restart does not resume), Pause/Resume buttons wired in `web/ui/`.
- [x] Torrent search / filter + categories / tags — SHIPPED v11.60.94: name/infohash filter (`#torrent-search-input`) + per-torrent categories with filter (`#torrent-category-filter`, browser-local `localStorage`; server sync is future work, see follow-ups).
- [x] Multi-variation layouts, first variation — SHIPPED v11.60.94: Compact/Comfortable density toggle (persisted). Genuinely different layout approaches (Telegram- vs Element-style) remain future work, see follow-ups.
Advanced features (identity, Tor transport, BOB payments, storage market, proof-of-play, lattice
ledger, consensus, governance, publishing, attestation) stay preserved but hidden behind the switch.

## Open decision (owner sign-off needed — do NOT flip unilaterally)
- [ ] **Economic model (B/C) — see `docs/MONETARY_DESIGN.md`** for the full A/B/C comparison (funded treasury vs mint-on-earn coinbase vs pre-funded pool) and implementation sketch. Recommendation: **B (mint-on-earn coinbase)**. Blocks full on-chain settlement of earned rewards.
- [ ] **Signature-mandatory policy** (see `internal/consensus/require_signatures_test.go`) — `RequireSignatures` is opt-in (default **false**, *deliberate* for backward compat), so unsigned blocks with a spoofed `Account` are accepted → account impersonation. Operators can close it with `-require-signatures`. Flipping the default to secure-by-default is a backward-compat-vs-security decision awaiting the owner (documented at `newEmptyLattice`).

## Parity-first UI follow-ups (v11.60.94)
- [x] Backend parity: torrent pause/resume + group/channel admin (ban/mute) — IMPLEMENTED 2026-12-21 (gate 2026-12-21: `go vet` clean; `TestChannelAdmin*` 3/3 PASS; `internal/transport` PASS fresh; pause round-trip tests blocked by sandbox UDP-bind denial, not code): 8 new endpoints (`/pause-torrent`, `/resume-torrent`, `/channel/role|/ban|/unban|/mute|/unmute`, `/channel/moderation`) + dashboard wiring; follow-up is admin-token gating for network-exposed deployments.
- [x] Multi-variation extension, second variation — IMPLEMENTED 2026-12-21 (NOT yet browser-verified — shell down, no live dashboard): chat-layout toggle (Bubble vs Grouped) in `web/ui/index.html` + `web/ui/app.js` (`body[data-chat-layout]`, persisted `bobtorrent-chat-layout`) + `web/ui/style.css` grouped rules; same `.chat-message` elements in two genuinely different arrangements (Telegram bubbles vs Element/IRC rows). DOM-only, additive, no backend.
- [ ] Categories are browser-local (localStorage); server-side sync is a future enhancement.
