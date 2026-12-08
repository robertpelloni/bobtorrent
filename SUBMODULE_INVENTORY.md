# Submodule Inventory

Structural map of the `bobtorrent` monorepo's submodules: remote source, current pinned commit, and
location. Refreshed during repo-sanitization passes. The pinned gitlink SHA below is the source of
truth for clones; local working-tree dirt (e.g. deleted generated artifacts) never changes it.

## Submodules

### `bobcoin`
- **Location:** `./bobcoin`
- **Source:** `https://github.com/robertpelloni/bobcoin`
- **Pinned commit:** `eb8e46a5` (branch `main`)
- **Purpose:** The Bobcoin economy / game layer — consensus lattice, wallet, and game-server. Supplies
  the on-mesh token economy and proof-of-play hooks that `supernode-go` mints against.

### `element-web`
- **Location:** `./element-web`
- **Source:** `https://github.com/robertpelloni/element-web`
- **Pinned commit:** `9e7918b6` (tag `v1.12.18-443`)
- **Purpose:** Flagship web client for the Matrix protocol. Kept as a research / R&D target to extract
  UI and client logic for the custom decentralized, Go-backed "Mega-Messenger" running over the
  Bobtorrent P2P mesh.

## Notes
- Both submodules are forks under `github.com/robertpelloni`.
- A prior `qbittorrent` submodule (upstream `qbittorrent/qBittorrent`) was **removed**; it is no longer
  part of this repo. Do not look for it in `.gitmodules`.
- Recursive nesting: neither current submodule declares its own submodules at the top level, so the
  tree is a single submodule layer deep here.
