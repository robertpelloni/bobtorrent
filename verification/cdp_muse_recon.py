#!/usr/bin/env python3
"""Recon: attach to the Muse.ai tab (read-only DOM inspection) to find a reliable chat input + confirm thread identity."""
import asyncio, json, urllib.request
import websockets

def tabs():
    with urllib.request.urlopen("http://127.0.0.1:9222/json/list", timeout=6) as r:
        return json.load(r)

async def main():
    tgt = None
    for t in tabs():
        if "muse.ai/thread" in t.get("url",""):
            tgt = t
            break
    if not tgt:
        print("NO_MUSE_TAB")
        return
    print("TITLE:", tgt.get("title"))
    print("URL:", tgt.get("url"))
    ws_url = tgt["webSocketDebuggerUrl"]
    mid = 0
    async with websockets.connect(ws_url, max_size=20*1024*1024) as ws:
        async def ev(expr):
            nonlocal mid
            mid += 1
            await ws.send(json.dumps({"id":mid,"method":"Runtime.evaluate","params":{"expression":expr,"returnByValue":True,"awaitPromise":True}}))
            while True:
                m = json.loads(await ws.recv())
                if m.get("id")==mid:
                    return m.get("result",{}).get("result",{}).get("value")
        # find candidate chat inputs (read-only)
        info = await ev("""
          (() => {
            const out = [];
            for (const el of document.querySelectorAll('textarea, input, [contenteditable="true"]')) {
              const r = el.getBoundingClientRect();
              if (r.width>120 && r.height>15)
                out.push({tag:el.tagName, type:el.type||'', ph:el.placeholder||'', aria:el.getAttribute('aria-label')||'', cls:(el.className||'').toString().slice(0,60), visible:r.top>0});
            }
            return JSON.stringify({title:document.title, inputs:out.slice(0,12)});
          })()
        """)
        print("DOM:", info)

asyncio.run(main())
