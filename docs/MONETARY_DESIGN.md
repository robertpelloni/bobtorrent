# BobTorrent Monetary Design — How earned BOB becomes spendable

**Status:** DECISION REQUIRED (owner sign-off). This is a foundational monetary-policy
choice, so it is deliberately left open rather than implemented unilaterally.
**Version:** 11.60.93 · **Date:** 2026-12-09

## The problem

The play-to-earn loop ("get paid to download") already works end to end: a signed
proof-of-play is verified (`score ≥ 1000`, Ed25519, payout capped at `maxMintPerProof`)
and the reward is **always credited in the economy ledger** (the canonical record —
`processMintCompatibility` → `recordEconomyTransaction("MINT", …)`).

The gap is **on-chain settlement**. Rewards settle on-chain only as a *transfer*
(`lattice "send"`) from `nodeWallet` to the prover, and only when `nodeWallet` already has
a balance. `nodeWallet` is never genesis-funded, so in practice settlement is **deferred**
(see `cmd/supernode-go/main.go` `processMintCompatibility`): the reward exists in the
economy ledger but the prover's on-chain balance never grows, so it cannot be spent,
staked, or swapped on the lattice. Three ways to close that gap:

## Option A — Funded system wallet (a treasury the node spends from)

The operator funds `nodeWallet` once (genesis allocation or a top-up). Rewards settle as
on-chain `send`s drawn down that treasury.

- ✅ Simplest change to the reward path (it already does exactly this when funded).
- ✅ No new consensus semantics — reuses the existing `send` block type.
- ❌ Requires a **funded treasury** with real, pre-existing BOB — someone has to allocate
  and keep topping it up.
- ❌ The treasury is a **honeypot** and a **single point of failure/exhaustion**: if it runs
  dry, settlement defers again (the current bug returns).
- ❌ Doesn't scale: reward issuance is bounded by treasury size, not by work done.

## Option B — Mint-on-earn coinbase (RECOMMENDED)

Rewards are **minted** on-chain to the prover at earn time — a `coinbase`/`mint` block type
that creates new supply, validated by the consensus (proof verified + payout cap enforced
in the ledger rules, not just the handler). No treasury.

- ✅ **No treasury to fund or drain** — issuance is elastic and tracks work done.
- ✅ Earned BOB is **immediately spendable** on-chain (the whole point of the loop).
- ✅ The issuance rule lives in **consensus** (verifiable, replayable, tamper-evident),
  matching how the chain already validates every other block type.
- ⚠️ Requires a **real monetary policy**: a defined emission schedule / inflation cap, and
  consensus support for a mint block that mints to a third party on verified proof.
- ⚠️ The proof-verification gate must be **in the consensus rules**, not just the HTTP
  handler, or a malicious node could mint unbacked supply.

## Option C — Pre-funded reward pool (escrowed, minted once)

A fixed pool of BOB is minted once into a reward escrow account; rewards are paid from it
until exhausted, then replenished by governance.

- ✅ **Bounded, predictable inflation** — total reward supply is capped by the pool.
- ✅ No per-earn mint; settlement is a plain `send` from the escrow (like A but ring-fenced).
- ❌ Still needs an **initial mint/allocation** and a **replenishment policy** (who mints
  more, when, and how much — a governance question).
- ❌ Pool exhaustion again defers rewards (a softer version of A's failure mode).

## Recommendation: **B (mint-on-earn coinbase)**, with C as a conservative fallback

B is the only option where "get paid to download" is *inherently* true rather than
dependent on a funded wallet existing at the right moment. It matches the project's core
vision (value earned from real work) and keeps issuance transparent and consensus-enforced.

If you want a hard supply cap and are willing to manage a pool, **C** is the safer,
more conservative choice. **A** is the quick patch but preserves the exhaustion bug.

### Concrete B implementation sketch (once decided)
1. Add a `coinbase` block type to `internal/consensus` whose validity rule is: issuer is a
   configured mint authority (or consensus-verified proof), `link` names the beneficiary,
   and the minted amount ≤ the protocol payout cap for the referenced proof.
2. Make the proof-verification gate (`torrent.Verify` of `submit-proof:<addr>:<score>`,
   `score ≥ 1000`) a **consensus-level** validity check on the coinbase block, not just an
   HTTP-handler check.
3. Define the **emission policy** (per-proof cap, per-epoch cap, and total supply rule).
4. Rewire `processMintCompatibility` to submit a `coinbase` instead of deferring a `send`.
5. Surface issued supply + per-user earned balances in the dashboard (the `/rewards/earned`
   endpoint already exists).

### Open questions for the owner
- Issuance cap: per-proof (`maxMintPerProof`), per-epoch, and/or a total-supply ceiling?
- Who is authorized to mint — a single issuer key, a quorum, or "any valid proof"?
- Should the economy ledger and on-chain supply be **reconciled** (the ledger becomes a
  view of the chain) or stay dual-track?
