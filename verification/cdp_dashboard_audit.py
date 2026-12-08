#!/usr/bin/env python3
"""
CDP console/network auditor for the bobtorrent dashboard.
Attaches to the running MS Edge instance (CDP :9222), opens the dashboard,
enables Runtime/Log/Network/Page telemetry, and reports:
  - console errors/warnings
  - uncaught JS exceptions (full stack)
  - browser-level (CSP/CORS/worker/security) log entries
  - failed network requests and any HTTP >= 400
Read-only: it never clicks, submits, or mutates state.
"""
import asyncio, json, urllib.request
import websockets

BASE = "http://localhost:8002"
# Exhaustive GET-route manifest (from cmd/supernode-go/main.go mux.HandleFunc +
# registerBobcoinProxies lattice routes). The SPA at / auto-fetches many of these;
# sweeping them explicitly gives per-route status for the coverage matrix.
ROUTES = ["/", "/blocks", "/nfts", "/peers", "/bankroll", "/transactions",
          "/channels/browse", "/stats", "/assets", "/matchmaking",
          "/blobs", "/lattice", "/proposals", "/swaps", "/anchors",
          "/persistence/verify", "/status", "/status/i2p", "/filecoin/status",
          "/filecoin/deals", "/subscriptions", "/ingest/status",
          "/api/blobs", "/api/lattice", "/api/channels/browse",
          "/spora/123", "/ingest/status?id=probe", "/favicon.ico", "/storage.wasm", "/wasm_exec.js"]
# Note: /spora/<challenge> and /ingest/status?id= need a path/query param; the
# bare forms correctly 400 (validated live 2026-12-08), so sweep them with params.
CAPTURE_SECONDS_PER_ROUTE = 3.0

def browser_ws():
    with urllib.request.urlopen("http://127.0.0.1:9222/json/version", timeout=6) as r:
        return json.load(r)["webSocketDebuggerUrl"]

async def main():
    ws_url = browser_ws()
    console_errs, exceptions, log_entries, net_fail, http_err = [], [], [], [], []
    mid = 0
    async with websockets.connect(ws_url, max_size=20*1024*1024) as ws:
        async def send(method, params=None, session=None):
            nonlocal mid
            mid += 1
            msg = {"id": mid, "method": method, "params": params or {}}
            if session:
                msg["sessionId"] = session
            await ws.send(json.dumps(msg))
            return mid

        # create + attach a fresh audit tab
        await send("Target.createTarget", {"url": "about:blank"})
        target_id = None
        # read the targetId from the createTarget reply
        while True:
            m = json.loads(await ws.recv())
            if m.get("id") == 1:
                target_id = m["result"]["targetId"]
                break
        await send("Target.attachToTarget", {"targetId": target_id, "flatten": True})
        session = None
        while True:
            m = json.loads(await ws.recv())
            if m.get("id") == 2:
                session = m["result"]["sessionId"]
                break

        for dom in ("Runtime.enable", "Log.enable", "Network.enable", "Page.enable"):
            await send(dom, {}, session)

        async def pump(seconds):
            end = asyncio.get_event_loop().time() + seconds
            while asyncio.get_event_loop().time() < end:
                try:
                    raw = await asyncio.wait_for(ws.recv(), timeout=1.0)
                except asyncio.TimeoutError:
                    continue
                m = json.loads(raw)
                meth = m.get("method", "")
                p = m.get("params", {})
                if meth == "Runtime.consoleAPICalled" and p.get("type") in ("error", "warning", "assert"):
                    console_errs.append((p.get("type"), [a.get("value", a.get("description","")) for a in p.get("args",[])], p.get("stackTrace",{}).get("callFrames",[])[:2]))
                elif meth == "Runtime.exceptionThrown":
                    d = p.get("exceptionDetails", {})
                    exceptions.append((d.get("text"), d.get("exception",{}).get("description",""), d.get("url",""), d.get("lineNumber")))
                elif meth == "Log.entryAdded":
                    e = p.get("entry", {})
                    if e.get("level") in ("error", "warning"):
                        log_entries.append((e.get("level"), e.get("source"), e.get("text"), e.get("url","")))
                elif meth == "Network.loadingFailed":
                    net_fail.append((p.get("type"), p.get("errorText"), p.get("blockedReason","")))
                elif meth == "Network.responseReceived":
                    r = p.get("response", {})
                    if r.get("status", 0) >= 400:
                        http_err.append((r.get("status"), r.get("url","")))

        for route in ROUTES:
            await send("Page.navigate", {"url": BASE + route}, session)
            await pump(CAPTURE_SECONDS_PER_ROUTE)

        await send("Target.closeTarget", {"targetId": target_id})

    def dump(title, items, fmt):
        print(f"\n=== {title}: {len(items)} ===")
        for it in items[:40]:
            print(fmt(it))

    dump("CONSOLE error/warning", console_errs, lambda x: f"[{x[0]}] {x[1]} @ {x[2]}")
    dump("UNCAUGHT exceptions", exceptions, lambda x: f"{x[0]}: {x[1][:120]} @ {x[2]}:{x[3]}")
    dump("BROWSER log (CSP/CORS/worker)", log_entries, lambda x: f"[{x[0]}/{x[1]}] {x[2][:120]} {x[3]}")
    dump("NETWORK loadingFailed", net_fail, lambda x: f"[{x[0]}] {x[1]} {x[2]}")
    dump("HTTP >=400", http_err, lambda x: f"{x[0]} {x[1]}")
    print(f"\nROUTES SWEPT: {len(ROUTES)} -> {', '.join(ROUTES)}")

asyncio.run(main())
