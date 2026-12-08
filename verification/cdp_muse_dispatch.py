#!/usr/bin/env python3
"""
Attempt a cross-agent dispatch to the Muse.ai side chat via Edge CDP.
Expands/focuses the chat input, inserts the coordination prompt, and sends ONLY if
the textarea actually accepted the text (verified before pressing Enter).
Read-mostly; the only outward action is the one coordination message.
"""
import asyncio, json, urllib.request
import websockets

PROMPT = (
    "Cross-agent review request (from Robert's bobtorrent lane). Please independently "
    "review the bobtorrent project (github.com/robertpelloni/bobtorrent) - a Go BitTorrent "
    "tracker/DHT/lattice node with a 'bobcoin' economy submodule. Verified so far on my side: "
    "all 4 Go binaries build and 9 test packages pass under CGO_ENABLED=0; the supernode "
    "dashboard (:8002) is clean at the browser level (0 console errors / 0 uncaught exceptions). "
    "Key finding: supernode-go requires its lattice-go backend on :4000 - without it, 14 "
    "chain/economy routes return 502 and the lattice websocket feed dies. Give me your blunt, "
    "pragmatic independent take: (1) biggest architectural/operational risks, (2) anything I've "
    "mis-assessed, (3) top 3 next steps. Note: the dashboard is localhost-only so you cannot "
    "reach it directly - review from the repo/docs. Keep it concise."
)

def muse_tab():
    with urllib.request.urlopen("http://127.0.0.1:9222/json/list", timeout=6) as r:
        for t in json.load(r):
            if "muse.ai/thread" in t.get("url", ""):
                return t
    return None

async def main():
    t = muse_tab()
    if not t:
        print("RESULT: NO_MUSE_TAB")
        return
    print("target:", t["url"])
    mid = 0
    async with websockets.connect(t["webSocketDebuggerUrl"], max_size=20*1024*1024) as ws:
        async def send(method, params):
            nonlocal mid
            mid += 1
            await ws.send(json.dumps({"id": mid, "method": method, "params": params}))
            while True:
                m = json.loads(await ws.recv())
                if m.get("id") == mid:
                    return m.get("result", {})

        async def ev(expr):
            r = await send("Runtime.evaluate", {"expression": expr, "returnByValue": True, "awaitPromise": True})
            return r.get("result", {}).get("value")

        # 1) expand/focus the side-chat textarea (try several strategies)
        focused = await ev("""
          (() => {
            const ta = [...document.querySelectorAll('textarea')].find(x => (x.getAttribute('aria-label')||x.placeholder||'').toLowerCase().includes('message'));
            if (!ta) return 'NO_TEXTAREA';
            ta.scrollIntoView({block:'center'});
            // expand a collapsed panel if a known toggle exists
            const tog = [...document.querySelectorAll('button')].find(b => /side chat|expand|open|show/i.test(b.getAttribute('aria-label')||b.innerText||''));
            if (tog) tog.click();
            ta.focus();
            return 'FOCUSED';
          })()
        """)
        print("focus:", focused)
        if focused != "FOCUSED":
            print("RESULT: ABORT_NO_INPUT")
            return

        await asyncio.sleep(0.4)

        # 2) insert the prompt as native text (works with rich editors)
        await send("Input.insertText", {"text": PROMPT})
        await asyncio.sleep(0.4)

        # 3) verify the textarea actually holds text BEFORE sending
        val = await ev("""
          (() => {
            const ta = [...document.querySelectorAll('textarea')].find(x => (x.getAttribute('aria-label')||x.placeholder||'').toLowerCase().includes('message'));
            return ta ? (ta.value||'').length : -1;
          })()
        """)
        print("typed_len:", val)
        if not isinstance(val, int) or val < 20:
            print("RESULT: ABORT_TEXT_NOT_ACCEPTED len=", val)
            return

        # 4) send with Enter (keyDown + keyUp)
        for typ in ("keyDown", "keyUp"):
            await send("Input.dispatchKeyEvent", {"type": typ, "key": "Enter", "code": "Enter",
                                                  "windowsVirtualKeyCode": 13, "nativeVirtualKeyCode": 13})
        await asyncio.sleep(1.0)
        print("RESULT: DISPATCHED (message sent to Muse.ai)")

asyncio.run(main())
