#!/usr/bin/env python3
"""
Route-health canary for the bobtorrent supernode + lattice pair.

Purpose: a reusable, CI-friendly operational check that catches the exact outage
class found on 2026-12-08 — when `lattice-go` (:4000) is not running, the supernode
(:8002) silently returns 502 on 14 chain/economy routes and the lattice WS feed dies.
This script would have flagged that in seconds instead of needing a manual audit.

It is a QA/verification tool (NOT production code): it performs read-only HTTP probes,
makes no state changes, and exits non-zero on any unexpected 5xx / missing service.

Usage:
    python verification/route_health_canary.py [--supernode http://localhost:8002] [--lattice http://localhost:4000]
Exit codes: 0 = healthy, 1 = unhealthy (unexpected 5xx or a required service is down).
"""
import argparse, sys, urllib.request, urllib.error

# Core GET routes that MUST return 200 when the pair is healthy.
CORE_GET = ["/", "/status", "/stats", "/blocks", "/nfts", "/peers", "/bankroll",
            "/transactions", "/assets", "/channels/browse", "/lattice", "/matchmaking",
            "/filecoin/status", "/filecoin/deals", "/persistence/export", "/persistence/verify",
            "/proposals", "/swaps", "/anchors", "/market/bids", "/governance/proposals"]
# Param/WS routes: reachable = 200/400/405, but a 502 here still means the backend is down.
SOFT_GET = ["/balance", "/lattice-ws", "/ingest/status", "/spora/"]
# POST-only routes: expected 405 on GET (proves the route is registered, not 404/502).
POST_ONLY = ["/mint", "/burn", "/publish", "/submit-proof", "/ingest", "/upload",
             "/upload-shard", "/add-torrent", "/remove-torrent", "/subscribe",
             "/verify-attestation", "/fhe-oracle", "/key/generate"]

def probe(base, path, method="GET"):
    url = base.rstrip("/") + path
    req = urllib.request.Request(url, method=method)
    try:
        with urllib.request.urlopen(req, timeout=5) as r:
            return r.status
    except urllib.error.HTTPError as e:
        return e.code
    except Exception:
        return 0  # 0 = connection failure

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--supernode", default="http://localhost:8002")
    ap.add_argument("--lattice", default="http://localhost:4000")
    a = ap.parse_args()
    failures = []

    # 1) required services reachable
    for name, base in (("supernode", a.supernode), ("lattice", a.lattice)):
        if probe(base, "/") == 0 and probe(base, "/status") == 0:
            failures.append(f"SERVICE DOWN: {name} ({base})")

    # 2) lattice backend is the dependency that gates 14 supernode routes
    lattice_ok = probe(a.lattice, "/") not in (0,)
    if not lattice_ok:
        failures.append("LATTICE BACKEND UNREACHABLE -> supernode chain/economy routes will 502")

    # 3) core routes must not 5xx
    for p in CORE_GET:
        code = probe(a.supernode, p)
        if code >= 500 or code == 0:
            failures.append(f"CORE {p} -> {code} (expect 200)")
    # 4) soft routes: flag only 5xx (400/307/405 are acceptable for param/WS routes)
    for p in SOFT_GET:
        code = probe(a.supernode, p)
        if code >= 500 or code == 0:
            failures.append(f"SOFT  {p} -> {code} (5xx/0 = backend down)")
    # 5) POST-only routes must be registered (405), not 404 or 5xx
    for p in POST_ONLY:
        code = probe(a.supernode, p)
        if code not in (405, 400, 200):
            failures.append(f"POST  {p} -> {code} (expect 405/400/200)")

    total = len(CORE_GET) + len(SOFT_GET) + len(POST_ONLY)
    if failures:
        print(f"CANARY FAIL — {len(failures)}/{total} checks unhealthy")
        for f in failures:
            print("  -", f)
        return 1
    print(f"CANARY PASS — {total} route checks healthy across {a.supernode} + {a.lattice}")
    return 0

if __name__ == "__main__":
    sys.exit(main())
