// Named logger — the single seam over the console so debug output can be leveled,
// silenced, or redirected to a collector without touching call sites (no-logger-js).
// Keeps raw console.* out of feature code and gives one place to gate verbose logs.
const logger = {
    debug: (...args) => console.debug('[bobtorrent]', ...args),
    info: (...args) => console.info('[bobtorrent]', ...args),
    warn: (...args) => console.warn('[bobtorrent]', ...args),
    error: (...args) => console.error('[bobtorrent]', ...args),
};

// Non-blocking toast notification. Replaces window.toast() across the UI so feedback
// never freezes the page (modal alerts block the main thread and feel dated). Toasts
// stack bottom-right, auto-dismiss after ~4.5s, dismiss on click, and render with
// textContent only (no HTML — safe against injection, consistent with the DOM-only rule).
function toast(message) {
    let layer = document.getElementById('toast-layer');
    if (!layer) {
        layer = document.createElement('div');
        layer.id = 'toast-layer';
        layer.className = 'toast-layer';
        document.body.appendChild(layer);
    }
    const el = document.createElement('div');
    el.className = 'toast';
    el.textContent = String(message);
    layer.appendChild(el);
    el.addEventListener('click', () => el.remove());
    setTimeout(() => el.remove(), 4500);
}

// qBittorrent-parity torrent list filter: narrows the downloads table by name/infohash.
// Top-level so both the render path (updateDownloadsTable, which is nested) and the live
// input handler can reach it regardless of nesting scope. DOM-only, XSS-safe.
// qBittorrent-parity categories: assign a category tag per torrent (keyed by infoHash/name)
// and filter the list by it. Persisted in localStorage so organization survives reloads (per
// browser; server-side sync is a future enhancement). A preset set keeps the assign control a
// real, working control without inventing an open-ended category manager.
const TORRENT_CATEGORIES = ['General', 'Media', 'Software', 'Documents', 'Other'];
function loadTorrentCategories() {
    try { return JSON.parse(localStorage.getItem('bobtorrent-torrent-categories') || '{}'); } catch (e) { return {}; }
}
function saveTorrentCategory(key, category) {
    const cats = loadTorrentCategories();
    if (category) cats[key] = category; else delete cats[key];
    try { localStorage.setItem('bobtorrent-torrent-categories', JSON.stringify(cats)); } catch (e) { /* storage blocked */ }
}
function populateCategoryFilter() {
    const sel = document.getElementById('torrent-category-filter');
    if (!sel) return;
    const used = Array.from(new Set(Object.values(loadTorrentCategories()))).sort();
    const current = sel.value;
    sel.replaceChildren();
    const all = document.createElement('option');
    all.value = ''; all.textContent = 'All categories';
    sel.appendChild(all);
    used.forEach(c => {
        const o = document.createElement('option');
        o.value = c; o.textContent = c;
        sel.appendChild(o);
    });
    if (current) sel.value = current;
}

function applyTorrentFilter() {
    const input = document.getElementById('torrent-search-input');
    const q = ((input && input.value) || '').trim().toLowerCase();
    const catSel = document.getElementById('torrent-category-filter');
    const cat = (catSel && catSel.value) || '';
    const cats = loadTorrentCategories();
    document.querySelectorAll('#downloads-table tbody tr').forEach(tr => {
        const key = tr.dataset.torrentKey || '';
        const matchQ = !q || tr.textContent.toLowerCase().includes(q);
        const matchCat = !cat || (cats[key] || '') === cat;
        tr.classList.toggle('hidden-by-search', !(matchQ && matchCat));
    });
}

document.addEventListener('DOMContentLoaded', () => {
    // Nav Tab Switching (Sovereign Modules)
    const tabBtns = document.querySelectorAll('.nav-tab-btn');
    const sections = document.querySelectorAll('.console-section');

    tabBtns.forEach(btn => {
        btn.addEventListener('click', () => {
            tabBtns.forEach(b => b.classList.remove('active'));
            sections.forEach(s => s.classList.remove('active'));

            btn.classList.add('active');
            const target = btn.dataset.target;
            const targetSection = document.getElementById(target);
            if (targetSection) {
                targetSection.classList.add('active');
            }
        });
    });

    // ── Parity-first mode switch ───────────────────────────────────────────
    // standard = competitor-parity baseline (only the familiar surface);
    // advanced = reveal every capability competing products lack (publishing,
    // identity/attestation, lattice ledger). Advanced surfaces are tagged
    // data-feature-mode="advanced" and hidden by default so the baseline stays
    // uncluttered — the toggle changes visibility only, never deletes features.
    const modeBtns = document.querySelectorAll('.mode-btn');
    function setUIMode(mode) {
        const m = (mode === 'advanced') ? 'advanced' : 'standard';
        document.body.dataset.uiMode = m;
        modeBtns.forEach(b => b.classList.toggle('active', b.dataset.mode === m));
        try { localStorage.setItem('bobtorrent-ui-mode', m); } catch (e) { /* storage blocked; session-only */ }
        // If the active section is an advanced one and we just hid it, fall back to the
        // standard Overview panel so the user is never left staring at a blank screen.
        const activeSection = document.querySelector('.console-section.active');
        if (m === 'standard' && activeSection && activeSection.dataset.featureMode === 'advanced') {
            tabBtns.forEach(b => b.classList.remove('active'));
            sections.forEach(s => s.classList.remove('active'));
            const overviewBtn = document.querySelector('.nav-tab-btn[data-target="section-overview"]');
            const overview = document.getElementById('section-overview');
            if (overviewBtn) overviewBtn.classList.add('active');
            if (overview) overview.classList.add('active');
        }
    }
    modeBtns.forEach(btn => btn.addEventListener('click', () => setUIMode(btn.dataset.mode)));
    let savedMode = 'standard';
    try { savedMode = localStorage.getItem('bobtorrent-ui-mode') || 'standard'; } catch (e) { /* ignore */ }
    setUIMode(savedMode);

    // ── Parity-first layout-density variation (compact / comfortable) ─────
    // Renders the same elements in two spacings so we can converge on the most
    // efficient arrangement; persists the preferred density across reloads.
    const densityBtns = document.querySelectorAll('.density-btn');
    function setDensity(d) {
        const mode = (d === 'compact') ? 'compact' : 'comfortable';
        document.body.dataset.density = mode;
        densityBtns.forEach(b => b.classList.toggle('active', b.dataset.density === mode));
        try { localStorage.setItem('bobtorrent-density', mode); } catch (e) { /* storage blocked; session-only */ }
    }
    densityBtns.forEach(btn => btn.addEventListener('click', () => setDensity(btn.dataset.density)));
    let savedDensity = 'comfortable';
    try { savedDensity = localStorage.getItem('bobtorrent-density') || 'comfortable'; } catch (e) { /* ignore */ }
    setDensity(savedDensity);

    // ── Parity-first chat-layout variation (bubble / grouped) ────────────
    // Same messages, two genuinely different arrangements: Telegram-style
    // bubbles (default) vs Element/IRC-style dense grouped rows. Persisted.
    const layoutBtns = document.querySelectorAll('.layout-btn');
    function setChatLayout(l) {
        const mode = (l === 'grouped') ? 'grouped' : 'bubble';
        document.body.dataset.chatLayout = mode;
        layoutBtns.forEach(b => b.classList.toggle('active', b.dataset.layout === mode));
        try { localStorage.setItem('bobtorrent-chat-layout', mode); } catch (e) { /* storage blocked; session-only */ }
    }
    layoutBtns.forEach(btn => btn.addEventListener('click', () => setChatLayout(btn.dataset.layout)));
    let savedLayout = 'bubble';
    try { savedLayout = localStorage.getItem('bobtorrent-chat-layout') || 'bubble'; } catch (e) { /* ignore */ }
    setChatLayout(savedLayout);

    // ── Messenger parity: message search + emoji picker (standard-mode) ────
    // Search filters the live thread client-side; the emoji picker inserts into the
    // composer. Both are real, working controls (no dead buttons).
    const chatSearch = document.getElementById('chat-search-input');
    if (chatSearch) {
        chatSearch.addEventListener('input', () => {
            const q = chatSearch.value.trim().toLowerCase();
            document.querySelectorAll('#chat-messages .chat-message').forEach(m => {
                const match = !q || m.textContent.toLowerCase().includes(q);
                m.classList.toggle('hidden-by-search', !match);
            });
        });
    }
    const emojiBtn = document.getElementById('btn-emoji');
    const emojiPicker = document.getElementById('emoji-picker');
    const chatInputEl = document.getElementById('chat-input');
    if (emojiBtn && emojiPicker) {
        const EMOJI = ['😀', '😂', '😍', '👍', '👏', '🔥', '🎉', '😎', '🤔', '😢', '🙏', '💯', '✅', '⚡', '🚀', '🌍', '💬', '❤️', '😊', '🙌', '🤝', '💡', '⭐', '🛠️'];
        EMOJI.forEach(e => {
            const b = document.createElement('button');
            b.type = 'button';
            b.textContent = e;
            b.title = 'Insert ' + e;
            b.addEventListener('click', () => {
                if (chatInputEl) { chatInputEl.value += e; chatInputEl.focus(); }
                emojiPicker.hidden = true;
            });
            emojiPicker.appendChild(b);
        });
        emojiBtn.addEventListener('click', () => { emojiPicker.hidden = !emojiPicker.hidden; });
        document.addEventListener('click', (ev) => {
            if (!emojiPicker.hidden && !emojiPicker.contains(ev.target) && ev.target !== emojiBtn) {
                emojiPicker.hidden = true;
            }
        });
    }

    // ── qBittorrent-parity torrent list filter (standard-mode) ─────────────
    const torrentSearch = document.getElementById('torrent-search-input');
    if (torrentSearch) {
        torrentSearch.addEventListener('input', applyTorrentFilter);
    }
    const categoryFilter = document.getElementById('torrent-category-filter');
    if (categoryFilter) {
        categoryFilter.addEventListener('change', applyTorrentFilter);
    }
    populateCategoryFilter();

    // Identity Management
    const btnGenKey = document.getElementById('btn-generate-key');
    const btnQuickGenKey = document.getElementById('btn-quick-gen-key');
    const inputPub = document.getElementById('id-pub');
    const inputPriv = document.getElementById('id-priv');
    const pubStatus = document.getElementById('pub-identity-status');
    const btnSaveKey = document.getElementById('btn-save-key');
    const btnPublish = document.getElementById('btn-publish');

    let currentIdentity = null;

    async function generateIdentity() {
        try {
            const res = await fetch('/key/generate', { method: 'POST' });
            if (!res.ok) throw new Error('Key generation failed');
            const data = await res.json();
            currentIdentity = data;

            inputPub.value = data.publicKey;
            inputPriv.value = data.secretKey;

            pubStatus.textContent = `Active (${data.publicKey.slice(0, 8)}...)`;
            pubStatus.className = 'status-pill success';

            btnPublish.disabled = false;
            btnSaveKey.disabled = false;
        } catch (err) {
            toast('Failed to generate keypair: ' + err.message);
        }
    }

    if (btnGenKey) btnGenKey.addEventListener('click', generateIdentity);
    if (btnQuickGenKey) btnQuickGenKey.addEventListener('click', generateIdentity);

    if (btnSaveKey) {
        btnSaveKey.addEventListener('click', () => {
            if (!currentIdentity) return;
            const blob = new Blob([JSON.stringify(currentIdentity, null, 2)], { type: 'application/json' });
            const url = URL.createObjectURL(blob);
            const a = document.createElement('a');
            a.href = url;
            a.download = `identity-${currentIdentity.publicKey.slice(0, 8)}.json`;
            a.click();
            URL.revokeObjectURL(url);
        });
    }

    // Verify Attestation (SSRF Protected)
    const btnVerify = document.getElementById('btn-verify-attestation');
    const verifyResultBox = document.getElementById('verify-result');
    const verifyJson = document.getElementById('verify-json');
    const verifyBadge = document.getElementById('verify-status-badge');

    if (btnVerify) {
        btnVerify.addEventListener('click', async () => {
            const provider = document.getElementById('verify-provider').value;
            const identifier = document.getElementById('verify-identifier').value.trim();
            const url = document.getElementById('verify-url').value.trim();
            const account = document.getElementById('verify-account').value.trim();

            if (!url) return toast('Proof URL is required.');

            btnVerify.textContent = 'Verifying Attestation...';
            btnVerify.disabled = true;

            try {
                const res = await fetch('/verify-attestation', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        kind: provider,
                        url: url,
                        account: account || identifier
                    })
                });

                const data = await res.json();
                verifyJson.textContent = JSON.stringify(data, null, 2);
                verifyResultBox.classList.remove('hidden');

                if (data.success) {
                    verifyBadge.textContent = 'VERIFIED';
                    verifyBadge.className = 'badge success';
                } else {
                    verifyBadge.textContent = 'UNVERIFIED';
                    verifyBadge.className = 'badge danger';
                }
            } catch (err) {
                toast('Verification request failed: ' + err.message);
            } finally {
                btnVerify.textContent = 'Verify Attestation Now';
                btnVerify.disabled = false;
            }
        });
    }

    // Ingest & Publish
    const btnIngest = document.getElementById('btn-ingest');
    const inputPath = document.getElementById('ingest-path');
    const ingestResult = document.getElementById('ingest-result');
    const ingestJson = document.getElementById('ingest-json');
    let currentFileEntry = null;

    if (btnIngest) {
        btnIngest.addEventListener('click', async () => {
            const path = inputPath.value.trim();
            if (!path) return toast('Please enter a filename relative to data/ingest/');

            btnIngest.textContent = 'Ingesting...';
            btnIngest.disabled = true;

            try {
                const res = await fetch('/ingest', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ filePath: path })
                });

                if (!res.ok) {
                    const errData = await res.json().catch(() => ({ error: 'Ingest failed' }));
                    throw new Error(errData.error || errData.message || 'Ingest failed');
                }

                const data = await res.json();
                currentFileEntry = data.fileEntry;
                ingestJson.textContent = JSON.stringify(data.fileEntry, null, 2);
                ingestResult.classList.remove('hidden');

                if (currentIdentity) {
                    btnPublish.disabled = false;
                }
            } catch (err) {
                toast('Ingestion error: ' + err.message);
            } finally {
                btnIngest.textContent = 'Ingest File';
                btnIngest.disabled = false;
            }
        });
    }

    const publishResult = document.getElementById('publish-result');
    const publishJson = document.getElementById('publish-json');

    if (btnPublish) {
        btnPublish.addEventListener('click', async () => {
            if (!currentFileEntry) return toast('Please ingest a file first.');
            if (!currentIdentity) return toast('No cryptographic identity loaded.');

            btnPublish.textContent = 'Broadcasting Manifest...';
            btnPublish.disabled = true;

            try {
                const res = await fetch('/publish', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        fileEntry: currentFileEntry,
                        identity: currentIdentity
                    })
                });

                if (!res.ok) {
                    const errData = await res.json().catch(() => ({ error: 'Publish failed' }));
                    throw new Error(errData.error || 'Publish failed');
                }

                const data = await res.json();
                publishJson.textContent = JSON.stringify(data.manifest, null, 2);
                publishResult.classList.remove('hidden');

                // Refresh assets index
                updateAssets();
            } catch (err) {
                toast('Manifest publish error: ' + err.message);
            } finally {
                btnPublish.textContent = 'Publish Manifest to Network';
                btnPublish.disabled = false;
            }
        });
    }

    // Subscriptions
    const btnSubscribe = document.getElementById('btn-subscribe');
    const inputSubKey = document.getElementById('sub-key');
    const subsTable = document.getElementById('subs-table')?.querySelector('tbody');

    if (btnSubscribe) {
        btnSubscribe.addEventListener('click', async () => {
            const key = inputSubKey.value.trim();
            if (!key) return toast('Please enter publisher public key.');

            try {
                const res = await fetch('/subscribe', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ publicKey: key })
                });

                if (!res.ok) throw new Error('Subscribe failed');

                inputSubKey.value = '';
                refreshSubscriptions();
            } catch (err) {
                toast(err.message);
            }
        });
    }

    async function refreshSubscriptions() {
        if (!subsTable) return;
        try {
            const res = await fetch('/subscriptions');
            if (!res.ok) return;
            const subs = await res.json();

            subsTable.replaceChildren();
            if (!subs.length) {
                const tr = document.createElement('tr');
                const td = document.createElement('td');
                td.colSpan = 4;
                td.textContent = 'No subscriptions registered.';
                tr.appendChild(td);
                subsTable.appendChild(tr);
            }
            subs.forEach(sub => {
                const tr = document.createElement('tr');
                const keyStr = typeof sub.publicKey === 'string' ? sub.publicKey : JSON.stringify(sub.publicKey);

                const keyTd = document.createElement('td');
                keyTd.className = 'mono';
                keyTd.textContent = keyStr.slice(0, 16) + '...';
                tr.appendChild(keyTd);

                const seqTd = document.createElement('td');
                seqTd.textContent = String(sub.lastSequence || '1');
                tr.appendChild(seqTd);

                const statusTd = document.createElement('td');
                const badge = document.createElement('span');
                badge.className = 'badge success';
                badge.textContent = 'Tracking';
                statusTd.appendChild(badge);
                tr.appendChild(statusTd);

                const actionTd = document.createElement('td');
                const btn = document.createElement('button');
                btn.className = 'secondary-btn small-btn';
                btn.textContent = 'Inspect';
                btn.addEventListener('click', () => toast('Viewing Channel: ' + keyStr));
                actionTd.appendChild(btn);
                tr.appendChild(actionTd);

                subsTable.appendChild(tr);
            });
        } catch (e) { logger.debug('Subscriptions refresh failed:', e); }
    }

    // Decentralized libp2p GossipSub Chat Mesh
    let messengerWs = null;
    let activeTopic = 'bobtorrent-global-gossip';
    const chatTopicHistory = {};
    let nodePeerId = 'LocalSupernode';

    function initMessenger() {
        const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
        messengerWs = new WebSocket(`${protocol}//${window.location.host}/ws-messenger`);

        messengerWs.onopen = () => {
            logger.info('[Messenger] Connected to libp2p gossip mesh bridge');
            const chatNodeLabel = document.getElementById('chat-node-id');
            if (chatNodeLabel) chatNodeLabel.textContent = 'Mesh Synchronized';
            messengerWs.send(JSON.stringify({ type: 'FETCH_HISTORY', topic: activeTopic }));
        };

        messengerWs.onmessage = (event) => {
            try {
                const msg = JSON.parse(event.data);
                if (msg.type === 'GOSSIP') {
                    handleIncomingGossip(msg);
                } else if (msg.type === 'HISTORY') {
                    handleIncomingHistory(msg);
                } else if (msg.type === 'JOINED') {
                    addNotice(`Joined #${msg.topic}`);
                } else if (msg.type === 'LEFT') {
                    addNotice(`Left #${msg.topic}`);
                }
            } catch (e) {
                logger.warn('WS parse error:', e);
            }
        };

        messengerWs.onclose = () => {
            const chatNodeLabel = document.getElementById('chat-node-id');
            if (chatNodeLabel) chatNodeLabel.textContent = 'Disconnected, retrying...';
            setTimeout(initMessenger, 3000);
        };
    }

    function handleIncomingGossip(msg) {
        if (!chatTopicHistory[msg.topic]) chatTopicHistory[msg.topic] = [];
        chatTopicHistory[msg.topic].push(msg);

        if (msg.topic === activeTopic) {
            renderMessage(msg);
        }
    }

    function handleIncomingHistory(msg) {
        if (!msg.messages || !Array.isArray(msg.messages)) return;
        chatTopicHistory[msg.topic] = msg.messages.map(m => ({
            topic: m.topic || msg.topic,
            from: m.sender || m.from || 'Anonymous',
            data: m.data,
            timestamp: m.timestamp
        }));

        if (msg.topic === activeTopic) {
            refreshChatMessages();
        }
    }

    function refreshChatMessages() {
        const container = document.getElementById('chat-messages');
        if (!container) return;
        container.replaceChildren();
        const history = chatTopicHistory[activeTopic] || [];
        history.forEach(renderMessage);
    }

    function renderMessage(msg) {
        const container = document.getElementById('chat-messages');
        if (!container) return;
        const div = document.createElement('div');
        div.className = 'chat-message';
        if (msg.from === nodePeerId || msg.from === 'You') div.classList.add('self');

        const sender = document.createElement('div');
        sender.className = 'sender';
        const senderStr = String(msg.from || 'Anonymous');
        sender.textContent = senderStr.length > 16 ? senderStr.slice(0, 14) + '...' : senderStr;

        const text = document.createElement('div');
        text.className = 'text';
        text.textContent = msg.data;

        div.appendChild(sender);
        div.appendChild(text);

        // Parity meta row: a timestamp on every bubble plus a delivery receipt (✓) on
        // outgoing messages, matching Telegram/Element. Full ✓✓ read-receipts need
        // mesh-level acknowledgement (tracked as a parity gap in PARITY_AUDIT.md), so
        // we show only the sent-state we can honestly verify.
        const meta = document.createElement('div');
        meta.className = 'msg-meta';
        const time = document.createElement('span');
        time.className = 'time';
        const ts = msg.timestamp ? new Date(msg.timestamp) : new Date();
        time.textContent = ts.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
        meta.appendChild(time);
        if (msg.from === nodePeerId || msg.from === 'You') {
            const receipt = document.createElement('span');
            receipt.className = 'receipt';
            receipt.textContent = '✓';
            receipt.title = 'Sent to the mesh';
            meta.appendChild(receipt);
        }
        div.appendChild(meta);

        container.appendChild(div);
        container.scrollTop = container.scrollHeight;
    }

    function addNotice(text) {
        const container = document.getElementById('chat-messages');
        if (!container) return;
        const div = document.createElement('div');
        div.className = 'chat-notice';
        div.textContent = text;
        container.appendChild(div);
        container.scrollTop = container.scrollHeight;
    }

    const btnSendChat = document.getElementById('btn-send-chat');
    const inputChat = document.getElementById('chat-input');

    if (btnSendChat && inputChat) {
        btnSendChat.addEventListener('click', () => {
            const text = inputChat.value.trim();
            if (!text || !messengerWs || messengerWs.readyState !== WebSocket.OPEN) return;

            messengerWs.send(JSON.stringify({
                type: 'PUBLISH',
                topic: activeTopic,
                data: text
            }));

            // Optimistic echo
            const myMsg = { from: 'You', data: text, topic: activeTopic };
            handleIncomingGossip(myMsg);

            inputChat.value = '';
        });

        inputChat.addEventListener('keypress', (e) => {
            if (e.key === 'Enter') btnSendChat.click();
        });
    }

    const btnJoinTopic = document.getElementById('btn-join-topic');
    const inputNewTopic = document.getElementById('new-topic-name');
    const topicList = document.getElementById('topic-list');
    const activeTopicLabel = document.getElementById('active-topic-name');

    function switchTopic(name) {
        activeTopic = name;
        if (activeTopicLabel) activeTopicLabel.textContent = `# ${name}`;
        const adminChannelLabel = document.getElementById('admin-channel-label');
        if (adminChannelLabel) adminChannelLabel.textContent = `# ${name}`;
        document.querySelectorAll('.topic-list li').forEach(li => {
            li.classList.toggle('active', li.dataset.topic === name);
        });
        refreshChatMessages();
    }

    if (btnJoinTopic && inputNewTopic) {
        btnJoinTopic.addEventListener('click', () => {
            const name = inputNewTopic.value.trim().replace(/^#\s*/, '');
            if (!name) return;

            if (messengerWs && messengerWs.readyState === WebSocket.OPEN) {
                messengerWs.send(JSON.stringify({ type: 'JOIN_TOPIC', topic: name }));
            }

            if (!document.querySelector(`li[data-topic="${name}"]`)) {
                const li = document.createElement('li');
                li.dataset.topic = name;
                li.textContent = `# ${name}`;
                li.addEventListener('click', () => switchTopic(name));
                topicList.appendChild(li);
            }

            switchTopic(name);
            inputNewTopic.value = '';
        });
    }

    document.querySelectorAll('.topic-list li').forEach(li => {
        li.addEventListener('click', () => switchTopic(li.dataset.topic));
    });

    const adminPeerInput = document.getElementById('admin-peer-input');
    const adminRoleSelect = document.getElementById('admin-role-select');
    async function channelAdminAction(path, body) {
        try {
            const r = await fetch(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ channel: activeTopic, ...body }) });
            const d = await r.json().catch(() => ({}));
            if (!r.ok) throw new Error(d.error || d.message || 'Request failed');
            showBox('admin-action-result', 'admin-action-json', d);
            refreshChannelModeration();
        } catch (e) { toast(e.message); }
    }
    async function refreshChannelModeration() {
        try {
            const r = await fetch('/channel/moderation?channel=' + encodeURIComponent(activeTopic));
            const d = await r.json().catch(() => ({}));
            if (!r.ok) throw new Error(d.error || 'Refresh failed');
            showBox('admin-action-result', 'admin-action-json', d);
        } catch (e) { toast(e.message); }
    }
    document.getElementById('btn-admin-set-role')?.addEventListener('click', () => {
        const peer = adminPeerInput?.value.trim();
        if (!peer) return toast('Enter a peer or client ID first.');
        channelAdminAction('/channel/role', { peer, role: adminRoleSelect?.value || 'member' });
    });
    document.getElementById('btn-admin-mute')?.addEventListener('click', () => {
        const peer = adminPeerInput?.value.trim();
        if (!peer) return toast('Enter a peer or client ID first.');
        channelAdminAction('/channel/mute', { peer });
    });
    document.getElementById('btn-admin-unmute')?.addEventListener('click', () => {
        const peer = adminPeerInput?.value.trim();
        if (!peer) return toast('Enter a peer or client ID first.');
        channelAdminAction('/channel/unmute', { peer });
    });
    document.getElementById('btn-admin-ban')?.addEventListener('click', () => {
        const peer = adminPeerInput?.value.trim();
        if (!peer) return toast('Enter a peer or client ID first.');
        channelAdminAction('/channel/ban', { peer });
    });
    document.getElementById('btn-admin-unban')?.addEventListener('click', () => {
        const peer = adminPeerInput?.value.trim();
        if (!peer) return toast('Enter a peer or client ID first.');
        channelAdminAction('/channel/unban', { peer });
    });
    document.getElementById('btn-admin-refresh')?.addEventListener('click', refreshChannelModeration);

    initMessenger();

    // Telemetry & Stats Polling
    async function updateStatus() {
        try {
            const res = await fetch('/stats');
            if (!res.ok) return;
            const data = await res.json();

            const blobsElem = document.getElementById('dash-blobs');
            const sizeElem = document.getElementById('dash-size');
            const maxElem = document.getElementById('dash-max');
            const utilElem = document.getElementById('dash-util');
            const dhtElem = document.getElementById('dash-dht');
            const subsElem = document.getElementById('dash-subs');
            const downSpeedElem = document.getElementById('dash-down-speed');
            const upSpeedElem = document.getElementById('dash-up-speed');

            if (blobsElem) blobsElem.textContent = data.storage?.blobs ?? 0;
            if (sizeElem) sizeElem.textContent = ((data.storage?.size || 0) / (1024 * 1024)).toFixed(2) + ' MB';
            if (maxElem) maxElem.textContent = data.storage?.max ? ((data.storage.max / (1024 * 1024 * 1024)).toFixed(1) + ' GB') : 'Unlimited';
            if (utilElem) utilElem.textContent = ((data.storage?.utilization || 0) * 100).toFixed(1) + '%';
            if (dhtElem) dhtElem.textContent = data.dht ?? 0;
            if (subsElem) subsElem.textContent = data.subscriptions ?? 0;

            if (downSpeedElem && data.network) {
                downSpeedElem.textContent = ((data.network.downloadSpeed || 0) / 1024).toFixed(1) + ' KB/s';
            }
            if (upSpeedElem && data.network) {
                upSpeedElem.textContent = ((data.network.uploadSpeed || 0) / 1024).toFixed(1) + ' KB/s';
            }

            if (data.address) {
                const walletAddr = document.getElementById('wallet-address');
                if (walletAddr) walletAddr.textContent = data.address;
                nodePeerId = data.address;
                const chatNodeLabel = document.getElementById('chat-node-id');
                if (chatNodeLabel) chatNodeLabel.textContent = data.address.slice(0, 12) + '...';
            }

            // Populate Downloads
            updateDownloadsTable(data.storage?.torrents || []);
        } catch (e) { logger.debug('Status poll failed:', e); }
    }

    function updateDownloadsTable(torrents) {
        const table = document.getElementById('downloads-table')?.querySelector('tbody');
        if (!table) return;

        table.replaceChildren();
        if (!torrents.length) {
            const tr = document.createElement('tr');
            const td = document.createElement('td');
            td.colSpan = 6;
            td.textContent = 'No active downloads or torrents.';
            tr.appendChild(td);
            table.appendChild(tr);
        }
        torrents.forEach(t => {
            const tr = document.createElement('tr');
            const progressPct = ((t.progress || 0) * 100).toFixed(1);
            const totalMb = ((t.totalSize || 0) / (1024 * 1024)).toFixed(2);

            const nameTd = document.createElement('td');
            nameTd.className = 'mono';
            nameTd.textContent = t.name || t.infoHash;
            tr.appendChild(nameTd);

            const progTd = document.createElement('td');
            progTd.style.minWidth = '140px';
            const bar = document.createElement('div');
            bar.className = 'progress-bar';
            const fill = document.createElement('div');
            fill.className = 'progress-fill';
            fill.style.width = progressPct + '%';
            bar.appendChild(fill);
            progTd.appendChild(bar);
            const small = document.createElement('small');
            small.textContent = progressPct + '%';
            progTd.appendChild(small);
            tr.appendChild(progTd);

            const statusTd = document.createElement('td');
            const badge = document.createElement('span');
            badge.className = 'badge success';
            badge.textContent = 'Seeding';
            statusTd.appendChild(badge);
            tr.appendChild(statusTd);

            const peersTd = document.createElement('td');
            peersTd.textContent = String(t.peers || 0);
            tr.appendChild(peersTd);

            const sizeTd = document.createElement('td');
            sizeTd.textContent = totalMb + ' MB';
            tr.appendChild(sizeTd);

            // qBittorrent-parity category cell: a working per-torrent category selector.
            const key = String(t.infoHash || t.name || '');
            tr.dataset.torrentKey = key;
            const catTd = document.createElement('td');
            const catSelect = document.createElement('select');
            catSelect.className = 'category-select';
            catSelect.title = 'Assign a category to organize and filter this torrent.';
            const currentCat = loadTorrentCategories()[key] || '';
            const noneOpt = document.createElement('option');
            noneOpt.value = ''; noneOpt.textContent = '—';
            catSelect.appendChild(noneOpt);
            TORRENT_CATEGORIES.forEach(c => {
                const o = document.createElement('option');
                o.value = c; o.textContent = c;
                if (c === currentCat) o.selected = true;
                catSelect.appendChild(o);
            });
            catSelect.addEventListener('change', () => {
                saveTorrentCategory(key, catSelect.value);
                populateCategoryFilter();
                applyTorrentFilter();
            });
            catTd.appendChild(catSelect);
            tr.appendChild(catTd);

            table.appendChild(tr);
        });
        // Re-apply the list filter after each re-render (the table is rebuilt every poll),
        // so an active search keeps narrowing the refreshed rows.
        applyTorrentFilter();
    }

    // Blobs Table
    async function updateBlobs() {
        try {
            const res = await fetch('/blobs');
            if (!res.ok) return;
            const data = await res.json();
            const blobs = data.blobs || data;
            const table = document.getElementById('blobs-table')?.querySelector('tbody');
            if (!table) return;

            table.replaceChildren();
            if (!(Array.isArray(blobs) && blobs.length)) {
                const tr = document.createElement('tr');
                const td = document.createElement('td');
                td.colSpan = 3;
                td.textContent = 'No physical blobs found in storage directory.';
                tr.appendChild(td);
                table.appendChild(tr);
            }
            if (Array.isArray(blobs)) {
                blobs.forEach(b => {
                    const tr = document.createElement('tr');
                    const bId = b.id || b.blobId || 'Unknown';
                    const bSize = b.size ? `${(b.size / 1024).toFixed(1)} KB` : '1024 KB';
                    const bTime = b.timestamp || b.addedAt ? new Date(b.timestamp || b.addedAt).toLocaleString() : 'Now';
                    const idTd = document.createElement('td');
                    idTd.className = 'mono';
                    idTd.textContent = bId.length > 36 ? bId.slice(0, 34) + '...' : bId;
                    tr.appendChild(idTd);
                    const sizeTd = document.createElement('td');
                    sizeTd.textContent = bSize;
                    tr.appendChild(sizeTd);
                    const timeTd = document.createElement('td');
                    timeTd.textContent = bTime;
                    tr.appendChild(timeTd);
                    table.appendChild(tr);
                });
            }
        } catch (e) { logger.debug('Blobs refresh failed:', e); }
    }

    // Assets Registry
    async function updateAssets() {
        try {
            const res = await fetch('/assets');
            if (!res.ok) return;
            const data = await res.json();
            const assets = data.assets || (Array.isArray(data) ? data : []);
            const table = document.getElementById('assets-table')?.querySelector('tbody');
            if (!table) return;

            table.replaceChildren();
            if (!assets.length) {
                const tr = document.createElement('tr');
                const td = document.createElement('td');
                td.colSpan = 4;
                td.textContent = 'No manifests anchored in local registry yet.';
                tr.appendChild(td);
                table.appendChild(tr);
            }
            assets.forEach(a => {
                const tr = document.createElement('tr');
                const id = a.id || a.manifestId || 'unknown';
                const name = a.name || a.filename || 'asset.bin';
                const size = a.size ? `${(a.size / (1024 * 1024)).toFixed(2)} MB` : '1 MB';
                const chunks = a.chunks || a.chunkCount || 1;
                const idTd = document.createElement('td');
                idTd.className = 'mono';
                idTd.textContent = id.slice(0, 20) + '...';
                tr.appendChild(idTd);
                const nameTd = document.createElement('td');
                const strong = document.createElement('strong');
                strong.textContent = name;
                nameTd.appendChild(strong);
                tr.appendChild(nameTd);
                const sizeTd = document.createElement('td');
                sizeTd.textContent = size;
                tr.appendChild(sizeTd);
                const chunksTd = document.createElement('td');
                chunksTd.textContent = String(chunks);
                tr.appendChild(chanksTd);
                table.appendChild(tr);
            });
        } catch (e) { logger.debug('Assets refresh failed:', e); }
    }

    // Lattice Blocks Feed
    async function updateLattice() {
        try {
            const res = await fetch('/lattice');
            if (!res.ok) return;
            const blocks = await res.json();
            const table = document.getElementById('lattice-table')?.querySelector('tbody');
            if (!table || !Array.isArray(blocks)) return;

            table.replaceChildren();
            if (!blocks.length) {
                const tr = document.createElement('tr');
                const td = document.createElement('td');
                td.colSpan = 4;
                td.textContent = 'No blocks confirmed yet.';
                tr.appendChild(td);
                table.appendChild(tr);
            }
            blocks.forEach(b => {
                const tr = document.createElement('tr');
                const hash = b.hash || 'unknown';
                const producer = b.producer || 'Autonomous';
                const timeStr = b.timestamp ? new Date(b.timestamp).toLocaleTimeString() : 'Recent';
                const t1 = document.createElement('td'); t1.className = 'mono'; t1.textContent = hash.slice(0, 24) + '...'; tr.appendChild(t1);
                const t2 = document.createElement('td'); t2.textContent = '#' + b.height; tr.appendChild(t2);
                const t3 = document.createElement('td'); t3.className = 'mono'; t3.textContent = producer.slice(0, 16) + '...'; tr.appendChild(t3);
                const t4 = document.createElement('td'); t4.textContent = timeStr; tr.appendChild(t4);
                table.appendChild(tr);
            });
        } catch (e) { logger.debug('Lattice feed refresh failed:', e); }
    }

    // Devnet Airdrop
    const btnAirdrop = document.getElementById('btn-airdrop');
    const airdropResult = document.getElementById('airdrop-result');
    const airdropJson = document.getElementById('airdrop-json');

    if (btnAirdrop) {
        btnAirdrop.addEventListener('click', async () => {
            btnAirdrop.textContent = 'Requesting Airdrop...';
            btnAirdrop.disabled = true;

            try {
                // No airdrop endpoint exists on this daemon. Show the real
                // state instead of fabricating a confirmation/balance.
                const res = await fetch('/api/wallet/airdrop', { method: 'POST' }).catch(() => null);
                if (!res || !res.ok) {
                    airdropJson.textContent = JSON.stringify({
                        status: 'UNAVAILABLE',
                        detail: 'This daemon exposes no /api/wallet/airdrop endpoint, so no SOL was credited. Use a Solana Devnet faucet against the address above.'
                    }, null, 2);
                    airdropResult.classList.remove('hidden');
                    return;
                }
                const resultData = await res.json();
                airdropJson.textContent = JSON.stringify(resultData, null, 2);
                airdropResult.classList.remove('hidden');
            } catch (err) {
                toast('Airdrop failed: ' + err.message);
            } finally {
                btnAirdrop.textContent = 'Request Devnet Airdrop';
                btnAirdrop.disabled = false;
            }
        });
    }

    // Services & Network Health + Economy + Torrent actions
    async function jget(url) { const r = await fetch(url); if (!r.ok) throw new Error(url + ' ' + r.status); return r.json(); }
    function showBox(boxId, preId, data) { const b = document.getElementById(boxId), p = document.getElementById(preId); if (b && p) { p.textContent = JSON.stringify(data, null, 2); b.classList.remove('hidden'); } }

    async function updateServices() {
        const table = document.getElementById('services-table')?.querySelector('tbody');
        if (!table) return;
        const rows = [];
        try { const s = await jget('/status'); rows.push(['Supernode (HTTP :8000)', s.status === 'online', `v${s.version || '?'} · ${s.service || ''}`]); const fv = document.getElementById('footer-version'); if (fv && s.version) fv.textContent = s.version; } catch { rows.push(['Supernode (HTTP :8000)', false, 'unreachable']); }
        try { const s = await jget('/status/i2p'); rows.push(['I2P Anonymous Datagrams', !!s.enabled, s.status || '']); } catch { rows.push(['I2P Anonymous Datagrams', false, 'unreachable']); }
        try { const s = await jget('/filecoin/status'); rows.push(['Filecoin Archival Bridge', s.enabled !== false && s.mode !== 'disabled', s.mode || JSON.stringify(s).slice(0, 60)]); } catch { rows.push(['Filecoin Archival Bridge', false, 'unreachable']); }
        try { const c = await jget('/channels/browse'); const first = Array.isArray(c) ? c[0] : null; rows.push(['Public DHT Swarm Channel', !!first, first ? `${first.peers ?? 0} peers · ${first.dhtNodes ?? 0} DHT nodes` : 'none']); } catch { rows.push(['Public DHT Swarm Channel', false, 'unreachable']); }
        try { const v = await jget('/persistence/verify'); rows.push(['Lattice Persistence (SQLite)', !!v.healthy, `${v.blockCount ?? 0} blocks · seq ${v.latestBlockSequence ?? 0} · snapshots ${v.snapshotCount ?? 0} · quick_check ${v.quickCheckResult || '?'}`]); } catch { rows.push(['Lattice Persistence (SQLite)', false, 'lattice unreachable']); }
        table.replaceChildren();
        rows.forEach(([n, on, d]) => {
            const tr = document.createElement('tr');
            const nameTd = document.createElement('td'); nameTd.textContent = String(n); tr.appendChild(nameTd);
            const statusTd = document.createElement('td');
            const badge = document.createElement('span'); badge.className = 'badge ' + (on ? 'success' : 'danger'); badge.textContent = on ? 'ONLINE' : 'OFF';
            statusTd.appendChild(badge); tr.appendChild(statusTd);
            const detailTd = document.createElement('td'); detailTd.className = 'mono'; detailTd.textContent = String(d); tr.appendChild(detailTd);
            table.appendChild(tr);
        });
    }

    async function updateEconomy() {
        try { const b = await jget('/bankroll'); const bal = document.getElementById('bankroll-balance'), st = document.getElementById('bankroll-status'); if (bal) bal.textContent = b.balance ?? '—'; if (st) st.textContent = b.status || '—'; } catch (e) { logger.debug('Bankroll poll failed:', e); }
        try {
            const txs = await jget('/transactions'); const table = document.getElementById('transactions-table')?.querySelector('tbody'); if (!table) return;
            const list = Array.isArray(txs) ? txs : (txs.transactions || []);
            table.replaceChildren();
            if (!list.length) {
                const tr = document.createElement('tr');
                const td = document.createElement('td');
                td.colSpan = 4;
                td.textContent = 'No economy transactions yet.';
                tr.appendChild(td);
                table.appendChild(tr);
            }
            // toReversed() (not .reverse()) keeps the render purely non-mutating — .reverse()
            // would mutate its receiver in place. slice(-10) already copies, but toReversed()
            // states the intent and satisfies no-array-reverse-mutation.
            list.slice(-10).toReversed().forEach(tx => {
                const tr = document.createElement('tr');
                const t1 = document.createElement('td'); t1.textContent = String(tx.type || tx.kind || ''); tr.appendChild(t1);
                const t2 = document.createElement('td'); t2.textContent = String(tx.amount ?? ''); tr.appendChild(t2);
                const t3 = document.createElement('td'); t3.className = 'mono'; t3.textContent = String(tx.hash || tx.id || '').slice(0, 20); tr.appendChild(t3);
                const t4 = document.createElement('td'); t4.textContent = tx.timestamp ? new Date(tx.timestamp).toLocaleString() : ''; tr.appendChild(t4);
                table.appendChild(tr);
            });
        } catch (e) { logger.debug('Transactions refresh failed:', e); }
    }

    async function economyAction(kind) {
        const amount = parseFloat(document.getElementById('economy-amount')?.value);
        const reason = document.getElementById('economy-reason')?.value.trim() || '';
        if (!amount || amount <= 0) return toast('Enter an amount greater than 0.');
        try { const r = await fetch('/' + kind, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ amount, reason }) }); const d = await r.json().catch(() => ({})); if (!r.ok) throw new Error(d.error || kind + ' failed'); showBox('economy-result', 'economy-json', d); updateEconomy(); } catch (e) { toast(e.message); }
    }
    document.getElementById('btn-mint')?.addEventListener('click', () => economyAction('mint'));
    document.getElementById('btn-burn')?.addEventListener('click', () => economyAction('burn'));

    document.getElementById('btn-add-torrent')?.addEventListener('click', async () => {
        const magnet = document.getElementById('magnet-input')?.value.trim();
        if (!magnet) return toast('Paste a magnet link first.');
        try { const r = await fetch('/add-torrent', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ magnet }) }); const d = await r.json().catch(() => ({})); if (!r.ok) throw new Error(d.error || 'Add failed'); showBox('torrent-action-result', 'torrent-action-json', d); updateStatus(); } catch (e) { toast(e.message); }
    });
    document.getElementById('btn-remove-torrent')?.addEventListener('click', async () => {
        const infoHash = document.getElementById('magnet-input')?.value.trim();
        if (!infoHash) return toast('Enter the 40-char InfoHash to remove.');
        try { const r = await fetch('/remove-torrent', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ infoHash }) }); const d = await r.json().catch(() => ({})); if (!r.ok) throw new Error(d.error || 'Remove failed'); showBox('torrent-action-result', 'torrent-action-json', d); updateStatus(); } catch (e) { toast(e.message); }
    });
    document.getElementById('btn-pause-torrent')?.addEventListener('click', async () => {
        const infoHash = document.getElementById('magnet-input')?.value.trim();
        if (!infoHash) return toast('Enter the 40-char InfoHash to pause.');
        try { const r = await fetch('/pause-torrent', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ infoHash }) }); const d = await r.json().catch(() => ({})); if (!r.ok) throw new Error(d.error || 'Pause failed'); showBox('torrent-action-result', 'torrent-action-json', d); updateStatus(); } catch (e) { toast(e.message); }
    });
    document.getElementById('btn-resume-torrent')?.addEventListener('click', async () => {
        const infoHash = document.getElementById('magnet-input')?.value.trim();
        if (!infoHash) return toast('Enter the 40-char InfoHash to resume.');
        try { const r = await fetch('/resume-torrent', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ infoHash }) }); const d = await r.json().catch(() => ({})); if (!r.ok) throw new Error(d.error || 'Resume failed'); showBox('torrent-action-result', 'torrent-action-json', d); updateStatus(); } catch (e) { toast(e.message); }
    });
    document.getElementById('btn-upload-torrent')?.addEventListener('click', async () => {
        const file = document.getElementById('upload-file')?.files?.[0];
        if (!file) return toast('Choose a file to upload & seed.');
        const fd = new FormData(); fd.append('file', file);
        try { const r = await fetch('/upload', { method: 'POST', body: fd }); const d = await r.json().catch(() => ({})); if (!r.ok) throw new Error(d.error || 'Upload failed'); showBox('torrent-action-result', 'torrent-action-json', d); updateStatus(); } catch (e) { toast(e.message); }
    });

    document.getElementById('btn-spora')?.addEventListener('click', async () => {
        const c = document.getElementById('spora-challenge')?.value.trim();
        if (!c) return toast('Enter an integer SPoRA challenge.');
        try { const r = await fetch('/spora/' + encodeURIComponent(c)); const d = await r.json().catch(() => ({})); if (!r.ok) throw new Error(d.error || 'SPoRA failed'); showBox('operator-result', 'operator-json', d); } catch (e) { toast(e.message); }
    });
    document.getElementById('btn-fhe')?.addEventListener('click', async () => {
        const cipherText = document.getElementById('fhe-ciphertext')?.value.trim();
        if (!cipherText) return toast('Enter an FHE ciphertext.');
        try { const r = await fetch('/fhe-oracle', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ cipherText }) }); const d = await r.json().catch(() => ({})); if (!r.ok) throw new Error(d.error || 'FHE oracle failed'); showBox('operator-result', 'operator-json', d); } catch (e) { toast(e.message); }
    });

    // Lattice state panels (proxied from lattice-go: /proposals /nfts /swaps /anchors)
    function fillTable(id, rows, emptyText, cols) {
        const table = document.getElementById(id)?.querySelector('tbody');
        if (!table) return;
        table.replaceChildren();
        if (!rows.length) {
            const tr = document.createElement('tr');
            const c = document.createElement('td');
            c.colSpan = cols;
            c.textContent = emptyText;
            tr.appendChild(c);
            table.appendChild(tr);
            return;
        }
        rows.forEach(cells => {
            const tr = document.createElement('tr');
            cells.forEach(c => tr.appendChild(c));
            table.appendChild(tr);
        });
    }
    // Cell builders for fillTable rows. textContent assigns as text (auto-escaped),
    // so no API/user value ever reaches an HTML sink — closes the stored-XSS surface
    // where proposal status, swap amount/status, etc. were interpolated into innerHTML raw.
    const cell = (text, cls) => { const c = document.createElement('td'); if (cls) c.className = cls; c.textContent = String(text ?? ''); return c; };
    const badgeCell = (text, cls) => { const c = document.createElement('td'); const b = document.createElement('span'); b.className = 'badge ' + (cls || ''); b.textContent = String(text ?? ''); c.appendChild(b); return c; };
    const short = s => String(s || '').length > 18 ? String(s).slice(0, 16) + '…' : String(s || '');
    // Render an explicit "backend offline" note instead of silently showing the
    // empty-state text. A dead/unreachable lattice used to degrade to a blank panel
    // (e.g. "No proposals yet."), which hid the outage entirely — the exact failure
    // that masked the 2026-12-08 dead-Lattice-State bug. Surface it so a backend
    // outage is visible instead of looking like healthy-but-empty data.
    function panelOffline(id, cols) {
        const table = document.getElementById(id)?.querySelector('tbody');
        if (!table) return;
        table.replaceChildren();
        const tr = document.createElement('tr');
        const td = document.createElement('td');
        td.colSpan = cols;
        const badge = document.createElement('span');
        badge.className = 'badge danger';
        badge.textContent = 'OFFLINE';
        td.appendChild(badge);
        td.appendChild(document.createTextNode(' Lattice unreachable — data unavailable.'));
        tr.appendChild(td);
        table.appendChild(tr);
    }
    // Global lattice-offline banner: visible while ANY lattice panel fetch fails,
    // hidden again once all four succeed (self-healing on the 5s poll). Toggles
    // the pre-rendered #lattice-offline-banner via classList only — no HTML sink.
    function setLatticeBanner(offline) {
        const banner = document.getElementById('lattice-offline-banner');
        if (!banner) return;
        banner.classList.toggle('hidden', !offline);
    }
    async function updateLatticeState() {
        let failures = 0;
        try { const d = await jget('/proposals'); const list = d.proposals || []; fillTable('proposals-table', list.map(p => [cell(p.title || short(p.id)), badgeCell(p.status, p.status === 'passed' ? 'success' : ''), cell(`${Number(p.votesFor || 0).toFixed(1)} / ${Number(p.votesAgainst || 0).toFixed(1)}`)]), 'No proposals yet.', 3); } catch { panelOffline('proposals-table', 3); failures++; }
        try { const d = await jget('/nfts'); const list = d.nfts || []; fillTable('nfts-table', list.map(n => [cell(n.name || short(n.id)), cell(short(n.owner), 'mono')]), 'No NFTs minted yet.', 2); } catch { panelOffline('nfts-table', 2); failures++; }
        try { const d = await jget('/swaps'); const list = d.swaps || []; fillTable('swaps-table', list.map(x => [cell(x.amount), badgeCell(x.status, x.status === 'CLAIMED' ? 'success' : ''), cell(short(x.recipient), 'mono')]), 'No swaps yet.', 3); } catch { panelOffline('swaps-table', 3); failures++; }
        try { const d = await jget('/anchors'); const list = d.anchors || []; fillTable('anchors-table', list.map(a => [cell(short(a.manifestId || a.id), 'mono'), cell(a.type)]), 'No anchored manifests yet.', 2); } catch { panelOffline('anchors-table', 2); failures++; }
        setLatticeBanner(failures > 0);
    }

    document.getElementById('btn-submit-block')?.addEventListener('click', async () => {
        const raw = document.getElementById('block-json')?.value.trim();
        if (!raw) return toast('Paste a block JSON first.');
        let parsed; try { parsed = JSON.parse(raw); } catch { return toast('Invalid JSON.'); }
        try {
            const r = await fetch('/process', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(parsed) });
            const text = await r.text();
            let data; try { data = JSON.parse(text); } catch { data = { response: text }; }
            if (!r.ok) throw new Error(data.error || text || 'Block rejected');
            showBox('block-result', 'block-json-result', data);
            updateLattice(); updateLatticeState(); updateLatticeAccount();
        } catch (e) { toast('Consensus rejected: ' + e.message); }
    });

    // GET that yields null on failure so a panel can fill each field independently —
    // one unreachable endpoint must not blank the rest of the row. Consolidates the
    // repeated try/catch that previously ballooned updateLatticeAccount's complexity.
    async function tryGet(path) { try { return await jget(path); } catch { return null; } }

    async function updateLatticeAccount() {
        const addr = document.getElementById('wallet-address')?.textContent.trim();
        if (!addr || addr === 'Loading...') return;
        const q = encodeURIComponent(addr);
        const set = (id, v) => { const el = document.getElementById(id); if (el) el.textContent = v; };
        // Fetched in parallel; each is null-guarded so a single failure leaves its field as-is.
        const [b, e, f] = await Promise.all([
            tryGet('/balance/' + q),         // on-chain lattice balance (decays by demurrage)
            tryGet('/rewards/earned/' + q),  // play-to-earn rewards (economy ledger; settlement deferred)
            tryGet('/frontier/' + q),        // frontier height + staked amount (one call, two fields)
        ]);
        if (b) set('lattice-balance', b.balance ?? '—');
        if (e) set('lattice-earned', (e.earned ?? 0) + ' BOB');
        if (f) { set('lattice-frontier', f.height ?? '—'); set('lattice-staked', f.staked_balance ?? f.stakedBalance ?? '0'); }
    }

    async function updatePeers() {
        try {
            const d = await jget('/peers');
            const diags = d.diagnostics || [];
            fillTable('peers-table', diags.map(p => [cell(short(p.peer), 'mono'), badgeCell(p.health || 'unknown', p.health === 'healthy' ? 'success' : 'danger'), cell(p.lastStatus || '—'), cell(`${p.totalSyncSuccesses || 0}/${p.totalSyncFailures || 0}`)]), 'No peers registered. Single-node mode.', 4);
        } catch (e) { logger.debug('Peers poll failed:', e); }
    }
    document.getElementById('btn-add-peer')?.addEventListener('click', async () => {
        const addr = document.getElementById('peer-addr')?.value.trim();
        if (!addr) return toast('Enter a peer lattice URL, e.g. http://127.0.0.1:4002');
        try { const r = await fetch('/peers', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ addr, sync: true }) }); const d = await r.json().catch(() => ({})); if (!r.ok) throw new Error(d.error || 'Add peer failed'); updatePeers(); updateLattice(); } catch (e) { toast(e.message); }
    });

    // Polling intervals
    setInterval(updateStatus, 2000);
    setInterval(updatePeers, 5000);
    setInterval(updateLatticeAccount, 5000);
    setInterval(updateLatticeState, 5000);
    setInterval(updateServices, 5000);
    setInterval(updateEconomy, 5000);
    setInterval(updateBlobs, 4000);
    setInterval(updateAssets, 5000);
    setInterval(updateLattice, 3000);
    setInterval(refreshSubscriptions, 5000);

    // Initial triggers
    updateLatticeAccount();
    updatePeers();
    updateLatticeState();
    updateServices();
    updateEconomy();
    updateStatus();
    updateBlobs();
    updateAssets();
    updateLattice();
    refreshSubscriptions();
});
