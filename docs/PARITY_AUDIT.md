# Competitive Element Audit — Parity-First UI Spec

**Purpose:** Before building or refactoring any customer-facing screen, this audit maps each
competing product's UI element — its intent, visual placement, descriptive copy, and
functional behavior — to an equivalent in BobTorrent, and tags it `standard` (parity, shown
by default) or `advanced` (our superiority, hidden by default until the switch is flipped).

**Competitive references** (from `VISION.md` "Telegram/Matrix clone" + the qBittorrent WebUI
integration): **Telegram** (messenger surface), **Matrix/Element** (open reference, the
`element-web` submodule), **qBittorrent WebUI** (transfers surface).

**Governing rule:** the `standard` view must be visually and functionally indistinguishable
from the competitor for every shared capability. Anything we do that the competitor does
*not* is preserved, never deleted or regressed, but hidden behind the **Advanced** switch so
the default baseline stays uncluttered and zero-friction.

---

## 1. Messenger surface — Telegram parity (maps to `section-mesh`)

| Element | Intent | Placement | Copy / label | Behavior | BobTorrent equivalent | Mode |
|---|---|---|---|---|---|---|
| Chat list sidebar | Choose a conversation | Left column | Contact/room name + last message + time | Click to open thread | Channel/topic list (GossipSub) | `standard` |
| Message thread | Read history | Center column | Bubbles, sender, timestamp | Auto-scroll, grouped by sender | `chat-messages` render (DOM-only) | `standard` |
| Message composer | Send a message | Bottom bar | "Write a message…" | Enter to send, Shift+Enter newline | `chat-form` input | `standard` |
| Send button | Dispatch message | Composer right | Paper-plane icon | Submits payload to topic | Publish to GossipSub topic | `standard` |
| Sender identity | Who sent this | Bubble header | Sender name | — | `msg.from` (peer id) | `standard` |
| Delivery/read state | Confidence it sent | Bubble footer | ✓ / ✓✓ | — | (parity gap — build) | `standard` |
| Emoji / attach | Rich media | Composer row | Icons | — | (parity gap — build) | `standard` |
| Search messages | Find history | Top bar | Magnifier | Filter | (parity gap — build) | `standard` |
| **Group/channel admin** | Manage membership | Settings | Roles, ban, mute | — | Topic moderation | `standard` |
| **Sovereign identity keys** | Self-sovereign auth | — | — | Ed25519 keypair per user | `section-identity` | `advanced` |
| **E2E / Tor routing** | Anonymity | — | — | I2P/Tor transport | transport layer | `advanced` |
| **Paid messages / BOB tips** | Micropayments in chat | — | — | Lattice transfer in-thread | economy bridge | `advanced` |

## 2. Transfers surface — qBittorrent WebUI parity (maps to `section-overview`)

| Element | Intent | Placement | Copy / label | Behavior | BobTorrent equivalent | Mode |
|---|---|---|---|---|---|---|
| Torrent list | See downloads | Main table | Name, size, progress, speed, peers | Sort, select | `downloads-table` | `standard` |
| Add torrent (magnet) | Start a download | Toolbar | "Add torrent link" | Paste magnet → add | `POST /add-torrent` | `standard` |
| Remove torrent | Clean up | Toolbar/context | "Delete" | Confirm → `POST /remove-torrent` | wired | `standard` |
| Start / pause / resume | Control | Context menu | Action verbs | Per-torrent control | (parity gap — build) | `standard` |
| Global speed up/down | Throttle | Status bar | "↓ 1.2 MB/s ↑ 300 kB/s" | Live rates | live transfer metrics | `standard` |
| Peer list | Who am I connected to | Detail panel | IP, client, flags | Live | peers view | `standard` |
| Tracker status | Discovery health | Detail panel | Announce state | Live | `dash-tracker` | `standard` |
| Search / filter torrents | Find a torrent | Toolbar | Search box | Filter list | (parity gap — build) | `standard` |
| Categories / tags | Organize | Sidebar | Tags | Group torrents | (parity gap — build) | `standard` |
| **Storage market / bids** | Monetize storage | — | — | BOB bids for storage | `section-publish` market | `advanced` |
| **Proof-of-play rewards** | Earn while downloading | — | — | Signed proof → BOB | rewards engine | `advanced` |
| **Shard / SPoRA storage** | Decentralized durability | — | — | Erasure-coded shards | storage kernel | `advanced` |

## 3. Node/operator surface — (maps to `section-overview` status + `section-lattice`)

| Element | Intent | Placement | Behavior | BobTorrent equivalent | Mode |
|---|---|---|---|---|---|
| Node status cards | Health at a glance | Top grid | Live metrics | `stat-card` (DHT, mesh, tracker) | `standard` |
| Services table | What's running | Card | Live | `services-table` | `standard` |
| **Wallet / balance** | Hold/spend BOB | — | — | `section-lattice` Solana/Bobcoin wallet | `advanced` |
| **Block lattice ledger** | Audit the chain | — | — | live lattice feed | `advanced` |
| **Consensus / staking** | Secure the network | — | — | consensus controls | `advanced` |
| **Governance / proposals** | Direct the protocol | — | — | proposals + voting | `advanced` |
| **Publishing studio** | Sign + publish manifests | — | — | `section-publish` ingest pipeline | `advanced` |
| **Attestation verification** | Prove identity | — | — | `section-identity` verifier | `advanced` |

---

## Parity gaps — status v11.60.94 (verified in-tree 2026-12-13/21, build-unverified 2026-12-21)
Most `standard` gaps are now shipped: delivery/read receipts (sent-state + timestamp; full mesh ack still open), emoji picker, message search, torrent filter + categories (browser-local), Compact/Comfortable density, torrent pause/resume (`POST /pause-torrent`, `/resume-torrent`), group/channel admin (`POST /channel/role|/ban|/unban|/mute|/unmute`, `GET /channel/moderation`), chat-layout toggle (Bubble/Grouped). Remaining: attachments, full read-receipt mesh ack, server-side category sync. Each shipped element matches the competitor's intent, placement, copy, and behavior in `standard`.

## Advanced features to keep (all `advanced`, hidden by default)
Sovereign identity keys, Tor/I2P transport, in-chat BOB payments, storage market/bids,
proof-of-play rewards, shard/SPoRA storage, wallet + block-lattice ledger, consensus/staking,
governance, publishing studio, attestation verification. **Never delete or regress these** —
they are our superiority. They live behind the Advanced switch so the `standard` view is a
clean, zero-friction clone of competing products, and flipping the switch reveals we also do
much more.

## Multi-variation note
Implement each shared element in more than one reference style where ergonomics differ
(e.g., Telegram's bubble-thread vs Element's room-list; compact vs guided layouts), compare,
and converge on the most intuitive, most efficient arrangement — prioritizing the most
frequently used controls in the primary focal zones and tucking edge-case/admin controls into
secondary drawers.