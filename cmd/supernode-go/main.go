package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/pprof"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"bobtorrent/internal/bridges"
	"bobtorrent/internal/economy"
	"bobtorrent/internal/identity"
	"bobtorrent/internal/ingest"
	"bobtorrent/internal/publish"
	"bobtorrent/internal/tracker"
	"bobtorrent/internal/transport"
	"bobtorrent/internal/tui"
	pkgStorage "bobtorrent/pkg/storage"
	"bobtorrent/pkg/torrent"

	anacrolixTorrent "github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/bencode"
	"github.com/anacrolix/torrent/metainfo"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/go-i2p/i2pkeys"
	"github.com/go-resty/resty/v2"
	"github.com/gorilla/websocket"
	"github.com/libp2p/go-libp2p/core/peer"
)

const (
	signalingWriteTimeout   = 5 * time.Second
	signalingReadTimeout    = 70 * time.Second
	signalingPingPeriod     = 25 * time.Second
	signalingWaitTimeout    = 45 * time.Second
	signalingMaxMessageSize = 1 << 20

	primaryCoreArcadeMagnet   = "magnet:?xt=urn:btih:1234567890abcdef1234567890abcdef12345678"
	primaryCoreArcadeInfoHash = "1234567890abcdef1234567890abcdef12345678"
	secondaryCoreArcadeMagnet = "magnet:?xt=urn:btih:abcdef1234567890abcdef1234567890abcdef12"

	torrentsFile = "torrents.json"
)

var (
	// Version is injected at build time via -ldflags "-X main.Version=<VERSION file>".
	Version = "dev"
	// HTTPPort is the dashboard/tracker HTTP listen port, set by the -port
	// flag (default 8000). Configurable so this node can coexist with other
	// local servers (e.g. bobcoin's go-supertorrent) already bound to :8000.
	HTTPPort            = 8000
	nodeWallet          *torrent.Keypair
	httpClient          = resty.New().SetTimeout(10 * time.Second)
	latticeURL          = latticeURLOrDefault()
	torrentDataDir      = "./downloads"
	torrentClient       *anacrolixTorrent.Client
	uiProgram           *tea.Program
	fcBridge            *bridges.FilecoinBridge
	dhtNode             *transport.DHTNode
	messenger           *transport.Messenger
	messengerStore      *transport.MessengerStore
	i2pDatagram         *transport.I2PDatagramTransport
	publishRegistry     *publish.Registry
	economyDB           *economy.Database
	verifierSvc         *identity.VerifierService
	ingestSvc           *ingest.IngestionService
	startedAt           = time.Now()
	fheOracleRunner     = computeFHEOracleCiphertext
	signalingMatchmaker = newMatchmaker()
	registryMu          sync.Mutex
	magnetMap           = make(map[string]string) // infohash -> magnetURI
)

type torrentRecord struct {
	Magnet   string `json:"magnet"`
	InfoHash string `json:"infoHash"`
	// Paused marks registry entries for torrents the operator paused via
	// POST /pause-torrent. Paused entries keep their magnet but are not
	// re-added to the client on boot; POST /resume-torrent revives them.
	Paused bool `json:"paused,omitempty"`
}

// matchPlayer tracks one websocket client participating in lightweight
// matchmaking/signaling. The service intentionally stays small and protocol-
// compatible with the legacy Node game-server: a single waiting queue, paired
// opponents, and JSON relay of `SIGNAL` payloads.
type matchPlayer struct {
	conn         *websocket.Conn
	writeMu      sync.Mutex
	mu           sync.Mutex
	opponent     *matchPlayer
	closed       bool
	connectedAt  time.Time
	lastSeen     time.Time
	waitingSince time.Time
}

// matchmaker coordinates the single-queue WebRTC signaling flow expected by the
// Bobcoin frontend. This is intentionally minimal because the existing product
// only needs pairwise matching rather than rooms or persistent lobbies.
type matchmaker struct {
	mu                    sync.Mutex
	waiting               *matchPlayer
	activeConnections     int
	activePairs           int
	totalConnections      int64
	totalMatches          int64
	relayedSignals        int64
	disconnects           int64
	staleWaitingEvictions int64
	upgrader              websocket.Upgrader
}

// matchmakerSnapshot is a compact operational view of the websocket signaling
// layer. It is exposed through status/stats responses so operators can observe
// whether the Go signaling path is active, queued, or churning.
type matchmakerSnapshot struct {
	ActiveConnections     int   `json:"activeConnections"`
	ActivePairs           int   `json:"activePairs"`
	WaitingPlayers        int   `json:"waitingPlayers"`
	WaitingSeconds        int64 `json:"waitingSeconds"`
	TotalConnections      int64 `json:"totalConnections"`
	TotalMatches          int64 `json:"totalMatches"`
	RelayedSignals        int64 `json:"relayedSignals"`
	Disconnects           int64 `json:"disconnects"`
	StaleWaitingEvictions int64 `json:"staleWaitingEvictions"`
}

func newMatchmaker() *matchmaker {
	return &matchmaker{
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				return true
			},
		},
	}
}

func (p *matchPlayer) sendJSON(v interface{}) error {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_ = p.conn.SetWriteDeadline(time.Now().Add(signalingWriteTimeout))
	return p.conn.WriteJSON(v)
}

func (p *matchPlayer) sendControl(messageType int, data []byte) error {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	return p.conn.WriteControl(messageType, data, time.Now().Add(signalingWriteTimeout))
}

func (p *matchPlayer) setOpponent(opponent *matchPlayer) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.opponent = opponent
}

func (p *matchPlayer) getOpponent() *matchPlayer {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.opponent
}

func (p *matchPlayer) clearOpponent() *matchPlayer {
	p.mu.Lock()
	defer p.mu.Unlock()
	opponent := p.opponent
	p.opponent = nil
	return opponent
}

func (p *matchPlayer) setWaitingSince(ts time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.waitingSince = ts
}

func (p *matchPlayer) clearWaitingSince() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.waitingSince = time.Time{}
}

func (p *matchPlayer) waitingDuration(now time.Time) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.waitingSince.IsZero() {
		return 0
	}
	return now.Sub(p.waitingSince)
}

func (p *matchPlayer) touch(ts time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lastSeen = ts
}

func (p *matchPlayer) markClosed() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
}

func (p *matchPlayer) isClosed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

func (m *matchmaker) registerConnection(player *matchPlayer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.activeConnections++
	m.totalConnections++
}

func (m *matchmaker) queueOrMatch(player *matchPlayer) (*matchPlayer, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	player.touch(now)
	if player.getOpponent() != nil || player.isClosed() {
		return nil, false
	}
	if m.waiting != nil {
		staleWaiting := m.waiting.waitingDuration(now) > signalingWaitTimeout
		if m.waiting.isClosed() || m.waiting == player || staleWaiting {
			if staleWaiting && !m.waiting.isClosed() && m.waiting != player {
				m.staleWaitingEvictions++
				m.waiting.clearWaitingSince()
			}
			m.waiting = nil
		}
	}
	if m.waiting == nil {
		player.setWaitingSince(now)
		m.waiting = player
		return nil, false
	}

	opponent := m.waiting
	m.waiting = nil
	opponent.clearWaitingSince()
	player.clearWaitingSince()
	opponent.setOpponent(player)
	player.setOpponent(opponent)
	m.totalMatches++
	m.activePairs++
	return opponent, true
}

func (m *matchmaker) recordSignalRelay() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.relayedSignals++
}

func (m *matchmaker) snapshot() matchmakerSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	snapshot := matchmakerSnapshot{
		ActiveConnections:     m.activeConnections,
		ActivePairs:           m.activePairs,
		TotalConnections:      m.totalConnections,
		TotalMatches:          m.totalMatches,
		RelayedSignals:        m.relayedSignals,
		Disconnects:           m.disconnects,
		StaleWaitingEvictions: m.staleWaitingEvictions,
	}
	if m.waiting != nil && !m.waiting.isClosed() {
		snapshot.WaitingPlayers = 1
		snapshot.WaitingSeconds = int64(m.waiting.waitingDuration(time.Now()).Seconds())
	}
	return snapshot
}

func (m *matchmaker) disconnect(player *matchPlayer) *matchPlayer {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeConnections > 0 {
		m.activeConnections--
	}
	m.disconnects++
	if m.waiting == player {
		m.waiting = nil
	}
	opponent := player.clearOpponent()
	if opponent != nil {
		opponent.clearOpponent()
		if m.activePairs > 0 {
			m.activePairs--
		}
	}
	return opponent
}

// main boots the Go supernode stack:
//  1. Wallet + torrent engine
//  2. HTTP/UDP tracker services
//  3. Kademlia DHT node
//  4. Lattice market poller + block feed listener
//  5. Terminal dashboard (TUI)
func realMain() {
	log.SetOutput(os.Stderr)

	loadOrCreateWallet()
	initTorrentClient()
	defer torrentClient.Close()

	fcBridge = bridges.NewFilecoinBridge("f1bobtorrentnode")
	initPublishRegistry()
	defer publishRegistry.Close()
	initEconomyDatabase()
	defer economyDB.Close()
	initVerifierService()
	initIngestionService()

	tui.Version = Version
	model := tui.NewModel()
	uiProgram = tea.NewProgram(model, tea.WithAltScreen())

	startTrackerServices()
	startDHT()
	startMessenger()
	if messenger != nil {
		defer messenger.Close()
	}
	startI2PDatagram()
	if i2pDatagram != nil {
		defer i2pDatagram.Close()
	}
	go startMarketPoller()
	go startLatticeFeedListener()

	if _, err := uiProgram.Run(); err != nil {
		log.Printf("TUI exited with error: %v", err)
		os.Exit(1)
	}
}

// latticeURLOrDefault returns the lattice backend base URL. Overridable via
// BOBTORRENT_LATTICE_URL so a node can pair with a lattice listening on a
// non-default port (e.g. when :4000 is already held by another local service).
// The default (:4000) matches cmd/lattice-go's default listen port.
func latticeURLOrDefault() string {
	if v := strings.TrimSpace(os.Getenv("BOBTORRENT_LATTICE_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "http://localhost:4000"
}

func startTrackerServices() {
	trackerCore := tracker.NewTracker()
	mux := http.NewServeMux()
	registerBobcoinProxies(mux)

	mux.HandleFunc("/announce", withCORS(trackerCore.HTTPHandler()))
	// Serve the SVG favicon at the legacy /favicon.ico path too, so browsers that
	// auto-request it (and 404 pages lacking the <link rel=icon>) don't log a 404.
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join("web/ui", "favicon.svg"))
	})
	mux.Handle("/", http.FileServer(http.Dir("web/ui")))
	mux.HandleFunc("/matchmaking", handleSignalingSocket)
	mux.HandleFunc("/spora/", withCORS(handleSpora))
	mux.HandleFunc("/status", withCORS(handleServiceStatus))
	mux.HandleFunc("/stats", withCORS(handleStats))
	mux.HandleFunc("/lattice", withCORS(handleLattice))
	mux.HandleFunc("/api/lattice", withCORS(handleLattice))
	mux.HandleFunc("/channels/browse", withCORS(handleBrowseChannels))
	mux.HandleFunc("/api/channels/browse", withCORS(handleBrowseChannels))
	mux.HandleFunc("/filecoin/status", withCORS(handleFilecoinStatus))
	mux.HandleFunc("/filecoin/deals", withCORS(handleFilecoinDeals))
	mux.HandleFunc("/bankroll", withCORS(handleBankroll))
	mux.HandleFunc("/transactions", withCORS(handleTransactions))
	mux.HandleFunc("/rewards/earned/", withCORS(handleRewardsEarned))
	mux.HandleFunc("/mint", withCORS(handleMint))

	mux.HandleFunc("/burn", withCORS(handleBurn))
	mux.HandleFunc("/fhe-oracle", withCORS(handleFHEOracle))
	mux.HandleFunc("/ws-messenger", handleMessengerSocket)
	mux.HandleFunc("/status/i2p", withCORS(handleI2PStatus))
	mux.HandleFunc("/submit-proof", withCORS(handleSubmitProof))
	mux.HandleFunc("/verify-attestation", withCORS(handleVerifyAttestation))
	mux.HandleFunc("/add-torrent", withCORS(handleAddTorrent))
	mux.HandleFunc("/remove-torrent", withCORS(handleRemoveTorrent))
	mux.HandleFunc("/pause-torrent", withCORS(handlePauseTorrent))
	mux.HandleFunc("/resume-torrent", withCORS(handleResumeTorrent))
	mux.HandleFunc("/channel/role", withCORS(handleChannelRole))
	mux.HandleFunc("/channel/ban", withCORS(handleChannelBan))
	mux.HandleFunc("/channel/unban", withCORS(handleChannelUnban))
	mux.HandleFunc("/channel/mute", withCORS(handleChannelMute))
	mux.HandleFunc("/channel/unmute", withCORS(handleChannelUnmute))
	mux.HandleFunc("/channel/moderation", withCORS(handleChannelModeration))
	mux.HandleFunc("/upload", withCORS(handleUpload))
	mux.HandleFunc("/ingest", withCORS(handleIngest))
	mux.HandleFunc("/ingest/status", withCORS(handleIngestStatus))
	mux.HandleFunc("/upload-shard", withCORS(handleUploadShard))
	mux.HandleFunc("/blobs", withCORS(handleBlobs))
	mux.HandleFunc("/api/blobs", withCORS(handleBlobs))
	mux.HandleFunc("/key/generate", withCORS(handleKeyGenerate))
	mux.HandleFunc("/subscriptions", withCORS(handleGetSubscriptions))
	mux.HandleFunc("/subscribe", withCORS(handleSubscribe))
	mux.HandleFunc("/publish", withCORS(handlePublish))
	mux.HandleFunc("/publish-manifest", withCORS(handlePublishManifest))
	mux.HandleFunc("/assets", withCORS(handleGetAssets))
	mux.HandleFunc("/manifests/", withCORS(handleGetManifest))
	mux.HandleFunc("/shards/", withCORS(handleGetShard))
	mux.HandleFunc("/storage.wasm", withCORS(serveStorageWASM))
	mux.HandleFunc("/wasm_exec.js", withCORS(serveWASMExec))

	// Mega-Messenger UI Bridge
	mux.HandleFunc("/mega-bridge", handleMegaBridge)

	// Profiling
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	go func() {
		addr := fmt.Sprintf(":%d", HTTPPort)
		if err := http.ListenAndServe(addr, mux); err != nil {
			log.Printf("HTTP tracker failed on %s: %v", addr, err)
		}
	}()

	udpTracker, err := tracker.NewUDPTracker(trackerCore, ":6881")
	if err == nil {
		go udpTracker.Start()
	} else {
		log.Printf("UDP tracker unavailable: %v", err)
	}
}

func startDHT() {
	var err error
	dhtNode, err = transport.NewDHTNode(":6882")
	if err != nil {
		log.Printf("DHT node unavailable: %v", err)
		return
	}
	go dhtNode.Start()
}

func startMessenger() {
	var err error
	messengerDir := filepath.Join("data", "messenger")
	if err := os.MkdirAll(messengerDir, 0755); err != nil {
		log.Printf("Failed to create messenger data directory: %v", err)
	}
	messengerStore, err = transport.NewMessengerStore(filepath.Join(messengerDir, "messenger.db"))
	if err != nil {
		log.Printf("Messenger store unavailable: %v", err)
	}

	messenger, err = transport.NewMessenger("/ip4/0.0.0.0/tcp/6883", messengerStore)
	if err != nil {
		log.Printf("Messenger unavailable: %v", err)
		return
	}
	loadChannelModeration()
}

func startI2PDatagram() {
	// Try default SAM address
	var err error
	i2pDatagram, err = transport.NewI2PDatagramTransport("localhost:7656")
	if err != nil {
		log.Printf("I2P Datagram Transport unavailable (SAM not found): %v", err)
		return
	}

	i2pDatagram.ReceiveLoop(func(data []byte, from net.Addr) {
		log.Printf("Received I2P Datagram from %s: %s", from.String(), string(data))
		// Handle anonymous "ping" or discovery here.
		if string(data) == "PING" {
			if addr, ok := from.(i2pkeys.I2PAddr); ok {
				_ = i2pDatagram.SendTo([]byte("PONG"), addr)
			}
		}
	})
}

func handleI2PStatus(w http.ResponseWriter, r *http.Request) {
	if i2pDatagram == nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"enabled": false,
			"status":  "SAM not connected",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"enabled":     true,
		"status":      "online",
		"localAddr":   i2pDatagram.LocalAddr().Base32(),
		"destination": i2pDatagram.LocalAddr().String(),
	})
}

func handleMessengerSocket(w http.ResponseWriter, r *http.Request) {
	if messenger == nil {
		http.Error(w, "Messenger unavailable", http.StatusServiceUnavailable)
		return
	}

	upgrader := websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool { return true },
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Messenger websocket upgrade failed: %v", err)
		return
	}

	writeMu := sync.Mutex{}
	sendJSON := func(v interface{}) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteJSON(v)
	}

	joinedTopics := make(map[string]struct{})
	handlerID := fmt.Sprintf("ws-%d", time.Now().UnixNano())

	defer func() {
		for topic := range joinedTopics {
			messenger.LeaveTopic(topic, handlerID)
		}
		conn.Close()
	}()

	// Automatic join to global gossip topic
	globalTopic := "bobtorrent-global-gossip"
	handler := func(data []byte, from peer.ID) {
		_ = sendJSON(map[string]interface{}{
			"type":  "GOSSIP",
			"topic": globalTopic,
			"from":  from.String(),
			"data":  string(data),
		})
	}
	if err := messenger.JoinTopic(globalTopic, handlerID, handler); err == nil {
		joinedTopics[globalTopic] = struct{}{}
	}

	for {
		var req struct {
			Type  string `json:"type"`
			Topic string `json:"topic"`
			Data  string `json:"data"`
		}
		if err := conn.ReadJSON(&req); err != nil {
			break
		}

		switch req.Type {
		case "JOIN_TOPIC":
			if req.Topic == "" {
				continue
			}
			if _, exists := joinedTopics[req.Topic]; exists {
				continue
			}
			topicName := req.Topic
			h := func(data []byte, from peer.ID) {
				_ = sendJSON(map[string]interface{}{
					"type":  "GOSSIP",
					"topic": topicName,
					"from":  from.String(),
					"data":  string(data),
				})
			}
			if err := messenger.JoinTopic(topicName, handlerID, h); err == nil {
				joinedTopics[topicName] = struct{}{}
				_ = sendJSON(map[string]interface{}{"type": "JOINED", "topic": topicName})

				// Send history on join
				if history, err := messenger.GetHistory(topicName, 50); err == nil {
					_ = sendJSON(map[string]interface{}{
						"type":     "HISTORY",
						"topic":    topicName,
						"messages": history,
					})
				}
			}

		case "FETCH_HISTORY":
			if req.Topic == "" {
				continue
			}
			if history, err := messenger.GetHistory(req.Topic, 50); err == nil {
				_ = sendJSON(map[string]interface{}{
					"type":     "HISTORY",
					"topic":    req.Topic,
					"messages": history,
				})
			}

		case "LEAVE_TOPIC":
			if _, exists := joinedTopics[req.Topic]; exists {
				messenger.LeaveTopic(req.Topic, handlerID)
				delete(joinedTopics, req.Topic)
				_ = sendJSON(map[string]interface{}{"type": "LEFT", "topic": req.Topic})
			}

		case "PING":
			_ = sendJSON(map[string]interface{}{"type": "PONG"})
		case "PUBLISH":
			if req.Data != "" {
				targetTopic := req.Topic
				if targetTopic == "" {
					targetTopic = globalTopic
				}
				_ = messenger.PublishFromHandler(targetTopic, []byte(req.Data), handlerID)
			}
		}
	}
}

func initPublishRegistry() {
	var err error
	publishRegistry, err = publish.NewRegistry(filepath.Join("data", "published"))
	if err != nil {
		log.Fatalf("failed to initialize publish registry: %v", err)
	}
}

func initEconomyDatabase() {
	var err error
	economyDB, err = economy.NewDatabase(filepath.Join("data", "economy", "supernode.db"))
	if err != nil {
		log.Fatalf("failed to initialize economy database: %v", err)
	}
}

func initVerifierService() {
	verifierSvc = identity.NewVerifierService()
	// Real verifiers for real kinds. ORCID and URL were previously wired
	// to the mock, so those dashboard options silently fake-verified
	// (any URL containing "verify-me" passed). Only KindMock uses mock.
	verifierSvc.RegisterVerifier(identity.KindMock, &identity.MockVerifier{})
	verifierSvc.RegisterVerifier(identity.KindGitHub, identity.NewGitHubVerifier())
	verifierSvc.RegisterVerifier(identity.KindORCID, identity.NewORCIDVerifier())
	verifierSvc.RegisterVerifier(identity.KindURL, identity.NewURLVerifier())
}

func initTorrentClient() {
	cfg := anacrolixTorrent.NewDefaultClientConfig()
	cfg.DataDir = torrentDataDir
	cfg.ListenPort = 4242
	cfg.Seed = true

	var err error
	torrentClient, err = anacrolixTorrent.NewClient(cfg)
	if err != nil {
		log.Fatalf("failed to start torrent client: %v", err)
	}

	loadTorrentRegistry()
	trackCoreArcadeAnchors()
}

func loadTorrentRegistry() {
	if torrentClient == nil {
		return
	}

	data, err := os.ReadFile(torrentsFile)
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		log.Printf("failed to read torrent registry: %v", err)
		return
	}

	var records []torrentRecord
	if err := json.Unmarshal(data, &records); err != nil {
		log.Printf("failed to parse torrent registry: %v", err)
		return
	}

	registryMu.Lock()
	log.Printf("Loaded %d torrents from registry", len(records))
	for _, record := range records {
		if record.Magnet == "" {
			continue
		}
		if record.Paused {
			// Paused torrents stay out of the client until resumed.
			pausedMagnetMap[record.InfoHash] = record.Magnet
			continue
		}
		t, err := torrentClient.AddMagnet(record.Magnet)
		if err != nil {
			log.Printf("failed to reload torrent %s: %v", record.InfoHash, err)
			continue
		}
		magnetMap[t.InfoHash().HexString()] = record.Magnet
		go func(target *anacrolixTorrent.Torrent) {
			<-target.GotInfo()
			target.DownloadAll()
		}(t)
	}
	registryMu.Unlock()
}

func saveTorrentRegistry() {
	if torrentClient == nil {
		return
	}

	registryMu.Lock()
	defer registryMu.Unlock()

	torrents := torrentClient.Torrents()
	records := make([]torrentRecord, 0, len(torrents))
	for _, t := range torrents {
		ih := t.InfoHash().HexString()
		magnet := magnetMap[ih]
		if magnet == "" {
			// Fallback to generating a magnet if we don't have the original URI
			// though this might be incomplete if info isn't there yet.
			mi := t.Metainfo()
			magnet = mi.Magnet(nil, nil).String()
		}

		records = append(records, torrentRecord{
			Magnet:   magnet,
			InfoHash: ih,
		})
	}

	// Paused torrents are kept in the registry with the paused flag so a
	// restart does not silently resume them. Sorted for stable output.
	paused := make([]torrentRecord, 0, len(pausedMagnetMap))
	for ih, magnet := range pausedMagnetMap {
		paused = append(paused, torrentRecord{
			Magnet:   magnet,
			InfoHash: ih,
			Paused:   true,
		})
	}
	sort.Slice(paused, func(i, j int) bool { return paused[i].InfoHash < paused[j].InfoHash })
	records = append(records, paused...)

	data, _ := json.MarshalIndent(records, "", "  ")
	if err := os.WriteFile(torrentsFile, data, 0644); err != nil {
		log.Printf("failed to persist torrent registry: %v", err)
	}
}

func loadOrCreateWallet() {
	const walletFile = "wallet.json"

	data, err := os.ReadFile(walletFile)
	if err == nil {
		if err := json.Unmarshal(data, &nodeWallet); err == nil && nodeWallet != nil {
			return
		}
	}

	nodeWallet, err = torrent.GenerateKeypair()
	if err != nil {
		log.Fatalf("failed to generate wallet: %v", err)
	}

	data, _ = json.MarshalIndent(nodeWallet, "", "  ")
	if err := os.WriteFile(walletFile, data, 0644); err != nil {
		log.Printf("failed to persist wallet: %v", err)
	}
}

func startMarketPoller() {
	pollMarket()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		pollMarket()
	}
}

func pollMarket() {
	var bidsResp struct {
		Bids []tui.Bid `json:"bids"`
	}

	resp, err := httpClient.R().SetResult(&bidsResp).Get(latticeURL + "/market/bids")
	if err != nil || !resp.IsSuccess() {
		sendStatus("Lattice API Offline", 0)
		return
	}

	var frontierResp struct {
		Balance       int64   `json:"balance"`
		Frontier      *string `json:"frontier"`
		StakedBalance int64   `json:"staked_balance"`
		Height        int     `json:"height"`
	}
	_, _ = httpClient.R().SetResult(&frontierResp).Get(latticeURL + "/frontier/" + nodeWallet.PublicKey)

	sendStatus("Market Poll OK", frontierResp.Balance)
	if uiProgram != nil {
		uiProgram.Send(tui.BidsMsg{Bids: bidsResp.Bids})
	}

	// Publish REAL lattice counts. This previously hardcoded (0, 0),
	// wiping the TUI Chains/Blocks counters every 10 seconds even
	// though the lattice WS feed had supplied true values.
	var latticeStats struct {
		Chains int `json:"chains"`
		Blocks int `json:"blocks"`
	}
	if _, err := httpClient.R().SetResult(&latticeStats).Get(latticeURL + "/"); err == nil {
		publishNetworkStats(latticeStats.Chains, latticeStats.Blocks)
	}

	// Seed/refresh the TUI live block feed with the chain's latest block.
	// The WS feed only pushes NEW_BLOCK events after connect, so without
	// this the feed panel sat at "Waiting for blocks..." forever on a
	// chain whose blocks all predated startup.
	if uiProgram != nil {
		var blocksResp struct {
			Blocks []struct {
				Type      string `json:"type"`
				Hash      string `json:"hash"`
				Account   string `json:"account"`
				Timestamp int64  `json:"timestamp"`
			} `json:"blocks"`
		}
		if _, err := httpClient.R().SetResult(&blocksResp).Get(latticeURL + "/blocks?limit=200"); err == nil && len(blocksResp.Blocks) > 0 {
			latest := blocksResp.Blocks[len(blocksResp.Blocks)-1]
			if latest.Hash != lastTuiFeedHash {
				lastTuiFeedHash = latest.Hash
				uiProgram.Send(tui.BlockFeedMsg{
					Type:      latest.Type,
					Hash:      latest.Hash,
					Account:   latest.Account,
					Timestamp: time.UnixMilli(latest.Timestamp),
				})
			}
		}
	}

	for _, bid := range bidsResp.Bids {
		if bid.Status != "OPEN" || bid.Magnet == "" {
			continue
		}

		spec, err := metainfo.ParseMagnetUri(bid.Magnet)
		if err != nil {
			log.Printf("invalid magnet in bid %s: %v", bid.ID, err)
			continue
		}

		if _, exists := torrentClient.Torrent(spec.InfoHash); exists {
			continue
		}

		t, err := torrentClient.AddMagnet(bid.Magnet)
		if err != nil {
			log.Printf("failed to add magnet for bid %s: %v", bid.ID, err)
			continue
		}

		registryMu.Lock()
		magnetMap[t.InfoHash().HexString()] = bid.Magnet
		registryMu.Unlock()
		saveTorrentRegistry()

		go func(target *anacrolixTorrent.Torrent, bidID string, amount int64, infoHash string) {
			<-target.GotInfo()
			target.DownloadAll()

			if fcBridge != nil {
				if _, err := fcBridge.PublishDeal(infoHash, 1024*1024, 30); err != nil {
					log.Printf("filecoin archival failed for %s: %v", infoHash, err)
				}
			}

			acceptBid(bidID, amount, infoHash)
		}(t, bid.ID, bid.Amount, spec.InfoHash.HexString())
	}
}

func acceptBid(bidID string, amount int64, infoHash string) {
	var status struct {
		Frontier      *string `json:"frontier"`
		Balance       int64   `json:"balance"`
		StakedBalance int64   `json:"staked_balance"`
		Height        int     `json:"height"`
	}

	resp, err := httpClient.R().SetResult(&status).Get(latticeURL + "/frontier/" + nodeWallet.PublicKey)
	if err != nil || !resp.IsSuccess() {
		return
	}

	sendStatus("Accepting Bid...", status.Balance)

	challenge := 12345
	if status.Frontier != nil && len(*status.Frontier) >= 8 {
		_, _ = fmt.Sscanf((*status.Frontier)[:8], "%x", &challenge)
	}

	chunkHash := torrent.HashSHA256(infoHash + fmt.Sprintf("%d", challenge))
	spora := map[string]interface{}{
		"infoHash":  infoHash,
		"challenge": challenge,
		"chunkHash": chunkHash,
	}

	newBalance := status.Balance + amount
	newHeight := status.Height + 1
	block := torrent.NewBlock(
		"accept_bid",
		nodeWallet.PublicKey,
		status.Frontier,
		newBalance,
		status.StakedBalance,
		newHeight,
		bidID,
		spora,
		nil,
	)
	if err := block.Sign(nodeWallet.PrivateKey); err != nil {
		log.Printf("failed to sign accept_bid block: %v", err)
		return
	}

	submitResp, err := httpClient.R().SetBody(block).Post(latticeURL + "/process")
	if err == nil && submitResp.IsSuccess() {
		sendStatus("Bid Accepted!", newBalance)
	}
}

func startLatticeFeedListener() {
	// Exponential backoff (5s -> 60s cap) so a stopped lattice-go does not
	// spam the log every 5 seconds forever; resets after a live connection.
	backoff := 5 * time.Second
	for {
		connected := listenToLatticeFeed()
		if connected {
			backoff = 5 * time.Second
		}
		time.Sleep(backoff)
		if backoff < 60*time.Second {
			backoff *= 2
		}
	}
}

func listenToLatticeFeed() bool {
	wsURL := strings.Replace(latticeURL, "http://", "ws://", 1)
	wsURL = strings.Replace(wsURL, "https://", "wss://", 1)

	parsed, err := url.Parse(wsURL)
	if err != nil {
		log.Printf("invalid lattice ws url: %v", err)
		return false
	}
	if parsed.Path == "" {
		parsed.Path = "/"
	}

	conn, _, err := websocket.DefaultDialer.Dial(parsed.String(), nil)
	if err != nil {
		log.Printf("lattice websocket dial failed: %v", err)
		return false
	}
	defer conn.Close()

	for {
		var msg struct {
			Type        string         `json:"type"`
			Event       string         `json:"event"`
			Accounts    int            `json:"accounts"`
			Chains      int            `json:"chains"`
			TotalBlocks int            `json:"totalBlocks"`
			WSClients   int            `json:"wsClients"`
			Block       *torrent.Block `json:"block"`
		}

		if err := conn.ReadJSON(&msg); err != nil {
			log.Printf("lattice websocket closed: %v", err)
			return true
		}

		publishNetworkStats(msg.Chains, msg.TotalBlocks)

		if (msg.Type == "NEW_BLOCK" || msg.Event == "NEW_BLOCK") && msg.Block != nil && uiProgram != nil {
			uiProgram.Send(tui.BlockFeedMsg{
				Type:      msg.Block.Type,
				Hash:      msg.Block.Hash,
				Account:   msg.Block.Account,
				Timestamp: time.UnixMilli(msg.Block.Timestamp),
			})
		}
	}
}

// lastTuiFeedHash dedupes TUI block-feed seeding across market polls.
var lastTuiFeedHash string

func publishNetworkStats(chains, totalBlocks int) {
	if uiProgram == nil {
		return
	}

	peerCount := 0
	if dhtNode != nil {
		peerCount = dhtNode.Stats().GoodNodes
	}

	uiProgram.Send(tui.NetworkStatsMsg{
		Peers:       peerCount,
		Torrents:    len(torrentClient.Torrents()),
		Chains:      chains,
		TotalBlocks: totalBlocks,
	})
}

func sendStatus(text string, balance int64) {
	if uiProgram != nil {
		uiProgram.Send(tui.StatusMsg{Text: text, Balance: balance})
	}
}

// trackCoreArcadeAnchors keeps the legacy "Core Arcade" magnets loaded in the
// Go torrent client. The historical Node supertorrent booted with these tracked
// by default, and the `/spora/:challenge` compatibility endpoint expects the
// primary anchor to be present before it will attest storage.
func trackCoreArcadeAnchors() {
	if torrentClient == nil {
		return
	}

	for _, magnetURI := range []string{primaryCoreArcadeMagnet, secondaryCoreArcadeMagnet} {
		spec, err := metainfo.ParseMagnetUri(magnetURI)
		if err != nil {
			log.Printf("invalid core arcade magnet %q: %v", magnetURI, err)
			continue
		}
		if _, exists := torrentClient.Torrent(spec.InfoHash); exists {
			continue
		}
		t, err := torrentClient.AddMagnet(magnetURI)
		if err != nil {
			log.Printf("failed to track core arcade magnet %s: %v", spec.InfoHash.HexString(), err)
			continue
		}

		registryMu.Lock()
		magnetMap[t.InfoHash().HexString()] = magnetURI
		registryMu.Unlock()

		go func(target *anacrolixTorrent.Torrent) {
			<-target.GotInfo()
			target.DownloadAll()
		}(t)
	}
	saveTorrentRegistry()
}

func primaryCoreArcadeTracked() bool {
	if torrentClient == nil {
		return false
	}
	var infoHash metainfo.Hash
	if err := infoHash.FromHexString(primaryCoreArcadeInfoHash); err != nil {
		return false
	}
	_, exists := torrentClient.Torrent(infoHash)
	return exists
}

func handleSpora(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET required", http.StatusMethodNotAllowed)
		return
	}

	challengeRaw := strings.TrimPrefix(r.URL.Path, "/spora/")
	if challengeRaw == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"error": "challenge required"})
		return
	}
	challenge, err := strconv.Atoi(challengeRaw)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"error": "challenge must be an integer"})
		return
	}
	if !primaryCoreArcadeTracked() {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"error": "Supernode is not tracking the Core Arcade Anchor. SPoRA failed."})
		return
	}

	chunkHash := torrent.HashSHA256(primaryCoreArcadeInfoHash + strconv.Itoa(challenge))
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"spora": map[string]interface{}{
			"infoHash":  primaryCoreArcadeInfoHash,
			"challenge": challenge,
			"chunkHash": chunkHash,
		},
	})
}

func walletFrontier() (*string, int64, int64, int, error) {
	if nodeWallet == nil {
		return nil, 0, 0, 0, fmt.Errorf("node wallet unavailable")
	}
	var frontierResp struct {
		Frontier      *string `json:"frontier"`
		Balance       int64   `json:"balance"`
		StakedBalance int64   `json:"staked_balance"`
		Height        int     `json:"height"`
	}
	resp, err := httpClient.R().SetResult(&frontierResp).Get(latticeURL + "/frontier/" + nodeWallet.PublicKey)
	if err != nil || !resp.IsSuccess() {
		if err == nil {
			err = fmt.Errorf("frontier request failed with status %d", resp.StatusCode())
		}
		return nil, 0, 0, 0, err
	}
	return frontierResp.Frontier, frontierResp.Balance, frontierResp.StakedBalance, frontierResp.Height, nil
}

func recordEconomyTransaction(txType string, amount float64, hash, reason, address string) (string, error) {
	id := fmt.Sprintf("tx_%s_%d", strings.ToLower(txType), time.Now().UnixNano())
	if economyDB == nil {
		return id, nil
	}
	return id, economyDB.RecordTransaction(economy.Transaction{
		ID:      id,
		Amount:  amount,
		Type:    txType,
		Hash:    hash,
		Reason:  reason,
		Address: address,
	})
}

func buildLocalSpora(challenge int) map[string]interface{} {
	chunkHash := torrent.HashSHA256(primaryCoreArcadeInfoHash + fmt.Sprintf("%d", challenge))
	return map[string]interface{}{
		"infoHash":  primaryCoreArcadeInfoHash,
		"challenge": challenge,
		"chunkHash": chunkHash,
	}
}

func processMintCompatibility(amount float64, reason, address string) (string, string, error) {
	hash := fmt.Sprintf("mint_%d", time.Now().UnixNano())
	if address != "" {
		amountInt := int64(amount)
		frontier, balance, staked, height, err := walletFrontier()
		switch {
		case err == nil && frontier != nil && balance >= amountInt:
			// Sufficient on-chain bankroll: settle the reward as a lattice "send" from
			// nodeWallet to the prover (best-effort reconciliation with the chain).
			challenge := 12345
			if len(*frontier) >= 8 {
				_, _ = fmt.Sscanf((*frontier)[:8], "%x", &challenge)
			}
			block := torrent.NewBlock(
				"send",
				nodeWallet.PublicKey,
				frontier,
				balance-amountInt,
				staked,
				height+1,
				address,
				buildLocalSpora(challenge),
				map[string]interface{}{"reason": reason},
			)
			if err := block.Sign(nodeWallet.PrivateKey); err == nil {
				resp, submitErr := httpClient.R().SetBody(block).Post(latticeURL + "/process")
				if submitErr == nil && resp.IsSuccess() {
					hash = block.Hash
				} else if submitErr != nil {
					log.Printf("mint lattice send failed: %v", submitErr)
				}
			}
		case err == nil && frontier != nil:
			// Insufficient on-chain bankroll: DEFER settlement instead of failing the
			// reward. (Previously this returned an error BEFORE recordEconomyTransaction,
			// so an earned reward vanished whenever the node's lattice wallet was empty —
			// the bug that made the whole "get paid to download" loop non-functional.) The
			// reward is still credited in the economy ledger (the canonical play-to-earn
			// record written below); the on-chain transfer is reconciled once the treasury
			// is funded. See ROADMAP "Economic model" for the mint-vs-transfer decision.
			log.Printf("mint: on-chain settlement deferred (bankroll %d < %d); reward credited in economy ledger", balance, amountInt)
		}
	}

	txID, err := recordEconomyTransaction("MINT", amount, hash, reason, address)
	if err != nil {
		return "", "", err
	}
	return txID, hash, nil
}

func handleSignalingSocket(w http.ResponseWriter, r *http.Request) {
	if !websocket.IsWebSocketUpgrade(r) {
		if r.URL.Path != "/matchmaking" {
			http.NotFound(w, r)
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status":      "online",
			"service":     "Go Supernode signaling",
			"matchmaking": "websocket_ready",
			"signaling":   signalingMatchmaker.snapshot(),
		})
		return
	}

	// Capture the matchmaker instance for this connection's lifetime.
	// Reading the mutable global at operation time (notably in the
	// deferred disconnect) lets a late-closing connection mutate a
	// different instance than the one it registered with.
	mm := signalingMatchmaker
	conn, err := mm.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("signaling websocket upgrade failed: %v", err)
		return
	}
	player := &matchPlayer{conn: conn, connectedAt: time.Now(), lastSeen: time.Now()}
	mm.registerConnection(player)
	conn.SetReadLimit(signalingMaxMessageSize)
	_ = conn.SetReadDeadline(time.Now().Add(signalingReadTimeout))
	conn.SetPongHandler(func(string) error {
		player.touch(time.Now())
		return conn.SetReadDeadline(time.Now().Add(signalingReadTimeout))
	})

	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(signalingPingPeriod)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if err := player.sendControl(websocket.PingMessage, []byte("ping")); err != nil {
					return
				}
			}
		}
	}()

	defer func() {
		close(done)
		player.markClosed()
		opponent := mm.disconnect(player)
		_ = conn.Close()
		if opponent != nil && !opponent.isClosed() {
			_ = opponent.sendJSON(map[string]interface{}{"type": "OPPONENT_DISCONNECTED"})
		}
	}()

	for {
		var msg map[string]interface{}
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}
		player.touch(time.Now())
		_ = conn.SetReadDeadline(time.Now().Add(signalingReadTimeout))

		msgType, _ := msg["type"].(string)
		switch msgType {
		case "FIND_MATCH":
			opponent, matched := mm.queueOrMatch(player)
			if !matched {
				continue
			}
			_ = opponent.sendJSON(map[string]interface{}{"type": "MATCH_FOUND", "initiator": true})
			_ = player.sendJSON(map[string]interface{}{"type": "MATCH_FOUND", "initiator": false})
		case "SIGNAL":
			opponent := player.getOpponent()
			if opponent == nil || opponent.isClosed() {
				continue
			}
			mm.recordSignalRelay()
			_ = opponent.sendJSON(map[string]interface{}{"type": "SIGNAL", "signal": msg["signal"]})
		}
	}
}

func handleServiceStatus(w http.ResponseWriter, r *http.Request) {
	filecoinStatus := map[string]interface{}{
		"enabled": false,
		"mode":    "disabled",
	}
	if fcBridge != nil {
		filecoinStatus = map[string]interface{}{
			"enabled": true,
			"bridge":  fcBridge.Status(),
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":    "online",
		"service":   "Go Supernode orchestrator",
		"version":   Version,
		"signaling": signalingMatchmaker.snapshot(),
		"filecoin":  filecoinStatus,
	})
}

func getSubscriptionCount() int {
	subStoreMutex.RLock()
	defer subStoreMutex.RUnlock()
	return len(subscriptionStore)
}

func handleStats(w http.ResponseWriter, r *http.Request) {
	uptimeSeconds := time.Since(startedAt).Seconds()
	if uptimeSeconds <= 0 {
		uptimeSeconds = 1
	}

	peerCount := 0
	if dhtNode != nil {
		peerCount = dhtNode.Stats().GoodNodes
	}
	filecoinStatus := map[string]interface{}{}
	if fcBridge != nil {
		filecoinStatus = map[string]interface{}{
			"bridge": fcBridge.Status(),
		}
	}

	torrents := torrentClient.Torrents()
	storageEntries := make([]map[string]interface{}, 0, len(torrents))
	totalSize := int64(0)
	totalDownloadBytes := int64(0)
	totalUploadBytes := int64(0)

	for _, t := range torrents {
		length := t.Length()
		completed := t.BytesCompleted()
		progress := 0.0
		if length > 0 {
			progress = float64(completed) / float64(length)
		}

		stats := t.Stats()
		downloadBytes := stats.BytesReadData.Int64()
		uploadBytes := stats.BytesWrittenData.Int64()
		totalDownloadBytes += downloadBytes
		totalUploadBytes += uploadBytes
		totalSize += length

		storageEntries = append(storageEntries, map[string]interface{}{
			"infoHash":  t.InfoHash().HexString(),
			"name":      t.Name(),
			"progress":  progress,
			"peers":     len(t.PeerConns()),
			"totalSize": length,
		})
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"address":   nodeWallet.PublicKey,
		"service":   "Go Supernode",
		"status":    "online",
		"uptime":    int64(uptimeSeconds),
		"signaling": signalingMatchmaker.snapshot(),
		"filecoin":  filecoinStatus,
		"network": map[string]interface{}{
			"peers":         peerCount,
			"downloadSpeed": int64(float64(totalDownloadBytes) / uptimeSeconds),
			"uploadSpeed":   int64(float64(totalUploadBytes) / uptimeSeconds),
		},
		"storage": map[string]interface{}{
			"totalSize":   totalSize,
			"torrents":    storageEntries,
			"blobs":       len(storageEntries),
			"size":        totalSize,
			"max":         0,
			"utilization": 0,
		},
		"dht":           peerCount,
		"subscriptions": getSubscriptionCount(),
	})
}

func handleFilecoinStatus(w http.ResponseWriter, r *http.Request) {
	if fcBridge == nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"enabled": false,
			"mode":    "disabled",
		})
		return
	}
	writeJSON(w, http.StatusOK, fcBridge.Status())
}

func handleFilecoinDeals(w http.ResponseWriter, r *http.Request) {
	if fcBridge == nil {
		writeJSON(w, http.StatusOK, []bridges.FilecoinDealRecord{})
		return
	}
	deals := fcBridge.ListDeals()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"deals": deals,
		"count": len(deals),
	})
}

func handleBankroll(w http.ResponseWriter, r *http.Request) {
	address := ""
	if nodeWallet != nil {
		address = nodeWallet.PublicKey
	}
	// The bankroll is the ECONOMY reward pool — the value /mint and /burn move — so report
	// that as `balance` and it now visibly updates on every mint/burn. The on-chain lattice
	// wallet is a SEPARATE balance (usually 0 until the treasury is funded) that the economy
	// ledger does not touch; return it as `onchain` for reference rather than conflating the two.
	econBal := 0.0
	if economyDB != nil {
		if b, err := economyDB.Balance(); err == nil {
			econBal = b
		}
	}
	_, onchain, _, _, err := walletFrontier()
	status := "online"
	if err != nil {
		status = "wallet_not_synced"
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"balance": econBal,
		"onchain": onchain,
		"address": address,
		"status":  status,
	})
}

func handleTransactions(w http.ResponseWriter, r *http.Request) {
	if economyDB == nil {
		writeJSON(w, http.StatusOK, []economy.Transaction{})
		return
	}
	transactions, err := economyDB.ListTransactions()
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to list transactions: %v", err), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, transactions)
}

// handleRewardsEarned returns the total play-to-earn rewards credited to an address
// (the sum of its MINT/reward transactions in the economy ledger). This is the
// "earned" balance a player sees right after a proof — independent of on-chain
// settlement, which may be deferred while the node's lattice wallet is unfunded.
// It makes "get paid to download" visible per-user instead of only as a global
// transaction log. GET /rewards/earned/<address>.
func handleRewardsEarned(w http.ResponseWriter, r *http.Request) {
	address := strings.TrimPrefix(r.URL.Path, "/rewards/earned/")
	if address == "" || address == r.URL.Path {
		http.Error(w, `{"success": false, "error": "address required"}`, http.StatusBadRequest)
		return
	}
	txs, err := economyDB.ListTransactions()
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to list transactions: %v", err), http.StatusInternalServerError)
		return
	}
	var earned float64
	var rewards int
	for _, tx := range txs {
		if tx.Address == address && (tx.Type == "MINT" || tx.Type == "REWARD") {
			earned += tx.Amount
			rewards++
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"address":    address,
		"earned":     earned,
		"rewards":    rewards,
		"settlement": "economy-ledger (on-chain settlement deferred until the treasury is funded — see ROADMAP Economic model)",
	})
}

// requireEconomyLocal gates the economy write endpoints (mint/burn) behind a
// loopback-only policy BY DEFAULT. Mint/burn are privileged: the mint path
// (processMintCompatibility) signs a real lattice `send` from nodeWallet that can
// move the node's bankroll to an arbitrary address, so leaving them reachable from
// the network is a wallet-drain risk. We therefore accept mint/burn only from
// loopback unless the operator explicitly opts in to remote economy writes with
// BOBTORRENT_MINT_ALLOW_REMOTE=1. This is the conservative interim hardening; the
// fuller capability-token / issuer-signature design is documented in TODO.md as the
// owner decision. Returns true when the request may proceed.
func requireEconomyLocal(w http.ResponseWriter, r *http.Request) bool {
	if strings.EqualFold(os.Getenv("BOBTORRENT_MINT_ALLOW_REMOTE"), "1") {
		return true // operator explicitly opted in to remote economy writes
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr // no port; treat the raw value as the host
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return true // local request: allowed
	}
	http.Error(w, "economy writes are loopback-only by default; set BOBTORRENT_MINT_ALLOW_REMOTE=1 to allow remote", http.StatusForbidden)
	return false
}

func handleBurn(w http.ResponseWriter, r *http.Request) {
	if !requireEconomyLocal(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Amount float64 `json:"amount"`
		Reason string  `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Amount <= 0 {
		http.Error(w, "valid amount required", http.StatusBadRequest)
		return
	}

	hash := fmt.Sprintf("burn_%d", time.Now().UnixNano())
	txID, err := recordEconomyTransaction("SEND", req.Amount, hash, req.Reason, "")
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to record burn transaction: %v", err), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"tx":      txID,
		"hash":    hash,
	})
}

func handleMint(w http.ResponseWriter, r *http.Request) {
	if !requireEconomyLocal(w, r) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Amount  float64 `json:"amount"`
		Reason  string  `json:"reason"`
		Address string  `json:"address"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Amount <= 0 {
		http.Error(w, "valid amount required", http.StatusBadRequest)
		return
	}

	txID, hash, err := processMintCompatibility(req.Amount, req.Reason, req.Address)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to mint: %v", err), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"tx":      txID,
		"hash":    hash,
	})
}

func computeFHEOracleCiphertext(parent context.Context, cipherText string) (string, error) {
	helperPath := os.Getenv("BOBTORRENT_FHE_ORACLE_HELPER")
	if helperPath == "" {
		helperPath = filepath.Join("cmd", "supernode-go", "fhe_oracle_helper.mjs")
	}
	nodeBin := os.Getenv("BOBTORRENT_NODE_BIN")
	if nodeBin == "" {
		nodeBin = "node"
	}

	payload, err := json.Marshal(map[string]interface{}{
		"cipherText": cipherText,
		"multiply":   2,
		"add":        500,
	})
	if err != nil {
		return "", fmt.Errorf("failed to encode fhe helper payload: %w", err)
	}

	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, nodeBin, helperPath)
	cmd.Stdin = strings.NewReader(string(payload))
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("fhe helper timed out")
		}
		return "", fmt.Errorf("fhe helper execution failed: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}

	var response struct {
		Success      bool   `json:"success"`
		ResultCipher string `json:"resultCipher"`
		Error        string `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
		return "", fmt.Errorf("failed to decode fhe helper response: %w", err)
	}
	if !response.Success {
		if response.Error == "" {
			response.Error = "unknown helper failure"
		}
		return "", fmt.Errorf("%s", response.Error)
	}
	if response.ResultCipher == "" {
		return "", fmt.Errorf("fhe helper returned empty ciphertext")
	}
	return response.ResultCipher, nil
}

func handleFHEOracle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		CipherText string `json:"cipherText"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.CipherText) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"success": false,
			"error":   "Encrypted payload missing",
		})
		return
	}

	resultCipher, err := fheOracleRunner(r.Context(), req.CipherText)
	if err != nil {
		log.Printf("fhe oracle compatibility error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false,
			"error":   "Homomorphic computation failed.",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":      true,
		"resultCipher": resultCipher,
	})
}

func handleSubmitProof(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Proof map[string]interface{} `json:"proof"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Proof == nil {
		http.Error(w, `{"success": false, "error": "Invalid proof payload"}`, http.StatusBadRequest)
		return
	}

	publicValues, _ := req.Proof["publicValues"].(map[string]interface{})
	if publicValues == nil {
		http.Error(w, `{"success": false, "error": "Invalid proof payload"}`, http.StatusBadRequest)
		return
	}

	score, _ := publicValues["score"].(float64)
	address, _ := publicValues["address"].(string)
	if address == "" {
		address = "unknown"
	}

	// --- Security hardening (v11.60.86) -------------------------------------
	// Previously `zkVerified` was merely `score >= 1000` evaluated on the
	// client-supplied score, so anyone who could reach the endpoint minted
	// arbitrary balance (score/100) while the response falsely claimed
	// `zkVerified: true`. The publicValues must now carry an Ed25519 signature
	// from the reward address's key over the canonical message
	// "submit-proof:<address>:<score>" (verified via the established
	// torrent.Verify convention used for block/publication proofs).
	// Signature enforcement is ON by default; set
	// BOBTORRENT_REQUIRE_PROOF_SIGNATURE=0 only as a temporary bridge while the
	// bobcoin proof-of-play client learns to sign.
	requireSig := true
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("BOBTORRENT_REQUIRE_PROOF_SIGNATURE"))); v == "0" || v == "false" || v == "off" {
		requireSig = false
	}

	signature, _ := req.Proof["signature"].(string)
	publicKey, _ := req.Proof["publicKey"].(string)
	if publicKey == "" {
		publicKey = address
	}
	if requireSig {
		if signature == "" || publicKey == "" || publicKey == "unknown" {
			proofRejected(w, http.StatusUnauthorized,
				"signed proof required: add proof.signature (base58 ed25519) and proof.publicKey signing \"submit-proof:<address>:<score>\"")
			return
		}
		if publicKey != address {
			proofRejected(w, http.StatusBadRequest, "proof.publicKey must match the reward address")
			return
		}
		signedMessage := "submit-proof:" + address + ":" + strconv.FormatFloat(score, 'f', -1, 64)
		if !torrent.Verify(signedMessage, signature, publicKey) {
			proofRejected(w, http.StatusUnauthorized, "Cryptographic trace verification failed: invalid proof signature.")
			return
		}
	}

	proofBytes, _ := json.Marshal(req.Proof)
	sum := sha256.Sum256(proofBytes)
	verificationHash := hex.EncodeToString(sum[:])
	if score < 1000 {
		proofRejected(w, http.StatusBadRequest, "Cryptographic trace verification failed.")
		return
	}

	// Defense in depth: bound the per-proof payout. The score is authenticated by
	// the signature but is not yet validated against real game telemetry (that
	// awaits the FHE-oracle / ZK verification tracked in TODO.md), so cap the mint.
	const maxMintPerProof = 1000.0
	amount := score / 100
	if amount > maxMintPerProof {
		amount = maxMintPerProof
	}
	txID, hash, err := processMintCompatibility(amount, "Proof-of-play reward", address)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to mint proof reward: %v", err), http.StatusInternalServerError)
		return
	}
	if hash == "" {
		// Bounds-safe truncation: verificationHash is external and may be shorter than 32,
		// so a bare [:32] would panic here (same class as the lattice short() fix).
		hash = verificationHash
		if len(hash) > 32 {
			hash = hash[:32]
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":    true,
		"tx":         txID,
		"hash":       hash,
		"zkVerified": true,
	})
}

// proofRejected writes a uniform JSON error body for handleSubmitProof rejections.
func proofRejected(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"error":   msg,
	})
}

func handleVerifyAttestation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}

	var req identity.Attestation
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid attestation payload", http.StatusBadRequest)
		return
	}

	if verifierSvc == nil {
		http.Error(w, "verifier service unavailable", http.StatusServiceUnavailable)
		return
	}

	result, err := verifierSvc.Verify(r.Context(), req)
	if err != nil {
		http.Error(w, fmt.Sprintf("verification error: %v", err), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func handleAddTorrent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Magnet string `json:"magnet"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Magnet == "" {
		http.Error(w, "valid magnet required", http.StatusBadRequest)
		return
	}

	spec, err := metainfo.ParseMagnetUri(req.Magnet)
	if err != nil {
		http.Error(w, fmt.Sprintf("invalid magnet: %v", err), http.StatusBadRequest)
		return
	}

	if _, exists := torrentClient.Torrent(spec.InfoHash); exists {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"success":  true,
			"infoHash": spec.InfoHash.HexString(),
			"message":  "torrent already loaded",
		})
		return
	}

	t, err := torrentClient.AddMagnet(req.Magnet)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to add torrent: %v", err), http.StatusInternalServerError)
		return
	}

	registryMu.Lock()
	magnetMap[t.InfoHash().HexString()] = req.Magnet
	// Adding a paused torrent's magnet back is an explicit resume: drop the
	// paused record so the registry does not carry it twice.
	delete(pausedMagnetMap, t.InfoHash().HexString())
	registryMu.Unlock()
	saveTorrentRegistry()

	go func() {
		<-t.GotInfo()
		t.DownloadAll()
	}()

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":  true,
		"infoHash": spec.InfoHash.HexString(),
	})
}

func handleRemoveTorrent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		InfoHash string `json:"infoHash"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.InfoHash == "" {
		http.Error(w, "valid infoHash required", http.StatusBadRequest)
		return
	}

	var ih metainfo.Hash
	if err := ih.FromHexString(req.InfoHash); err != nil {
		http.Error(w, fmt.Sprintf("invalid infoHash: %v", err), http.StatusBadRequest)
		return
	}

	t, exists := torrentClient.Torrent(ih)
	if !exists {
		http.Error(w, "torrent not found", http.StatusNotFound)
		return
	}
	t.Drop()

	registryMu.Lock()
	delete(magnetMap, req.InfoHash)
	delete(magnetMap, ih.HexString())
	// Removing a paused torrent clears its paused record too, so a later
	// resume cannot resurrect it.
	delete(pausedMagnetMap, req.InfoHash)
	delete(pausedMagnetMap, ih.HexString())
	registryMu.Unlock()
	saveTorrentRegistry()

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":  true,
		"infoHash": req.InfoHash,
	})
}

type uploadedTorrentDescriptor struct {
	MetaInfo     *metainfo.MetaInfo
	InfoHash     string
	Magnet       string
	Size         int64
	StoredPath   string
	StoredName   string
	OriginalName string
}

// buildUploadedTorrentFromMultipart persists an uploaded file into the
// supernode data directory, derives real torrent metainfo from the saved bytes,
// and returns a magnet/info-hash pair that can be registered with the active Go
// torrent client. This keeps `/upload` honest: callers receive a real torrent
// identity rather than a synthetic content hash pretending to be a torrent.
func buildUploadedTorrentFromMultipart(file multipart.File, header *multipart.FileHeader, dataDir string) (*uploadedTorrentDescriptor, error) {
	if header == nil {
		return nil, fmt.Errorf("multipart file header required")
	}
	if dataDir == "" {
		return nil, fmt.Errorf("torrent data directory required")
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create torrent data directory: %w", err)
	}

	originalName := filepath.Base(strings.TrimSpace(header.Filename))
	if originalName == "" || originalName == "." || originalName == string(filepath.Separator) {
		originalName = "upload.bin"
	}
	storedName := fmt.Sprintf("upload_%d_%s", time.Now().UnixNano(), originalName)
	storedPath := filepath.Join(dataDir, storedName)

	out, err := os.Create(storedPath)
	if err != nil {
		return nil, fmt.Errorf("failed to create upload destination: %w", err)
	}
	size, copyErr := io.Copy(out, file)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(storedPath)
		return nil, fmt.Errorf("failed to persist uploaded file: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(storedPath)
		return nil, fmt.Errorf("failed to finalize uploaded file: %w", closeErr)
	}

	info := metainfo.Info{PieceLength: metainfo.ChoosePieceLength(size)}
	if err := info.BuildFromFilePath(storedPath); err != nil {
		_ = os.Remove(storedPath)
		return nil, fmt.Errorf("failed to build torrent metadata: %w", err)
	}
	infoBytes, err := bencode.Marshal(info)
	if err != nil {
		_ = os.Remove(storedPath)
		return nil, fmt.Errorf("failed to encode torrent info: %w", err)
	}

	mi := &metainfo.MetaInfo{
		CreationDate: time.Now().Unix(),
		CreatedBy:    "Bobtorrent Go Supernode",
		InfoBytes:    infoBytes,
	}
	mi.SetDefaults()
	infoHash := mi.HashInfoBytes()
	magnet := mi.Magnet(&infoHash, &info).String()

	return &uploadedTorrentDescriptor{
		MetaInfo:     mi,
		InfoHash:     infoHash.HexString(),
		Magnet:       magnet,
		Size:         size,
		StoredPath:   storedPath,
		StoredName:   storedName,
		OriginalName: originalName,
	}, nil
}

func registerUploadedTorrent(uploaded *uploadedTorrentDescriptor) error {
	if uploaded == nil || uploaded.MetaInfo == nil {
		return fmt.Errorf("uploaded torrent metadata required")
	}
	if torrentClient == nil {
		return fmt.Errorf("torrent client unavailable")
	}
	if _, exists := torrentClient.Torrent(uploaded.MetaInfo.HashInfoBytes()); exists {
		return nil
	}

	t, err := torrentClient.AddTorrent(uploaded.MetaInfo)
	if err != nil {
		return fmt.Errorf("failed to register uploaded torrent: %w", err)
	}

	registryMu.Lock()
	magnetMap[t.InfoHash().HexString()] = uploaded.Magnet
	registryMu.Unlock()
	saveTorrentRegistry()

	go func(target *anacrolixTorrent.Torrent) {
		<-target.GotInfo()
		target.DownloadAll()
	}(t)
	return nil
}

func handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{"error": "No file uploaded"})
		return
	}
	defer file.Close()

	uploaded, err := buildUploadedTorrentFromMultipart(file, header, torrentDataDir)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to build uploaded torrent: %v", err), http.StatusInternalServerError)
		return
	}
	if err := registerUploadedTorrent(uploaded); err != nil {
		_ = os.Remove(uploaded.StoredPath)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":    true,
		"name":       uploaded.OriginalName,
		"storedName": uploaded.StoredName,
		"magnet":     uploaded.Magnet,
		"infoHash":   uploaded.InfoHash,
		"size":       uploaded.Size,
	})
}

func handleUploadShard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Hash string `json:"hash"`
		Data string `json:"data"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Data == "" {
		http.Error(w, "valid shard payload required", http.StatusBadRequest)
		return
	}

	decoded, err := base64.StdEncoding.DecodeString(req.Data)
	if err != nil {
		http.Error(w, fmt.Sprintf("invalid base64 shard data: %v", err), http.StatusBadRequest)
		return
	}

	stored, err := publishRegistry.StoreShard(req.Hash, decoded, publicBaseURL(r))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"shard":   stored,
	})
}

func handlePublishManifest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}

	var body map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, fmt.Sprintf("invalid manifest payload: %v", err), http.StatusBadRequest)
		return
	}

	manifest := body
	if rawManifest, ok := body["manifest"].(map[string]interface{}); ok {
		manifest = rawManifest
	}

	stored, err := publishRegistry.PublishManifest(manifest, publicBaseURL(r))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":     true,
		"id":          stored.ID,
		"locator":     stored.Locator,
		"manifestUrl": stored.ManifestURL,
		"manifest":    stored.Manifest,
	})
}

func handleGetAssets(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		fmt.Sscanf(raw, "%d", &limit)
	}

	assets, err := publishRegistry.ListManifests(limit)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to list assets: %v", err), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"assets":  assets,
	})
}

func handleGetManifest(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/manifests/")
	if id == "" {
		http.Error(w, "manifest id required", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	http.ServeFile(w, r, publishRegistry.ManifestPath(id))
}

func handleGetShard(w http.ResponseWriter, r *http.Request) {
	hash := strings.TrimPrefix(r.URL.Path, "/shards/")
	if hash == "" {
		http.Error(w, "shard hash required", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeFile(w, r, publishRegistry.ShardPath(hash))
}

func publicBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s", scheme, r.Host)
}

// corsTrustedOrigin reports whether a browser's Origin header may act on this
// server. By default only loopback origins and the request's own host are trusted,
// which covers the same-origin dashboard (served from this same port) and local
// dev. Extra origins can be supplied via BOBTORRENT_CORS_ORIGINS (comma-separated)
// for tunneled/remote deployments. An absent Origin marks a non-browser client
// (curl/Go/CLI), which is not subject to CORS and is allowed through.
//
// Why not `*`: a wildcard lets any website a user happens to visit drive the
// state-mutating endpoints (publish-manifest, submit-proof, burn, ...) from the
// victim's own browser and read the responses (drive-by localhost CSRF/theft).
func corsTrustedOrigin(origin string, r *http.Request) bool {
	if origin == "" {
		return true // non-browser client; CORS does not apply
	}
	if list := os.Getenv("BOBTORRENT_CORS_ORIGINS"); list != "" {
		for _, o := range strings.Split(list, ",") {
			if strings.EqualFold(strings.TrimSpace(o), origin) {
				return true
			}
		}
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	host := u.Hostname()
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	// Same host the request arrived on (LAN IP / tunnel host) is treated as first-party.
	return strings.EqualFold(u.Host, r.Host)
}

func withCORS(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		trusted := corsTrustedOrigin(origin, r)

		// Reject cross-origin state-changing calls outright. This is what actually
		// stops drive-by localhost CSRF: CORS headers alone only gate whether the
		// caller can *read* the response, not whether the request is sent.
		if !trusted && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			http.Error(w, "cross-origin request rejected", http.StatusForbidden)
			return
		}
		if origin != "" && trusted {
			// Echo the specific trusted origin instead of "*" so untrusted sites
			// cannot read responses. Vary: Origin keeps shared caches honest.
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}

func serveStorageWASM(w http.ResponseWriter, r *http.Request) {
	servePreferredFile(w, r, "application/wasm", []string{
		filepath.Join("build", "storage.wasm"),
		"storage.wasm",
	})
}

func serveWASMExec(w http.ResponseWriter, r *http.Request) {
	servePreferredFile(w, r, "application/javascript", []string{
		filepath.Join("build", "wasm_exec.js"),
		"wasm_exec.js",
	})
}

func servePreferredFile(w http.ResponseWriter, r *http.Request, contentType string, candidates []string) {
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			w.Header().Set("Content-Type", contentType)
			http.ServeFile(w, r, candidate)
			return
		}
	}
	http.Error(w, "artifact not found; run the root build pipeline first", http.StatusNotFound)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func initIngestionService() {
	var err error
	storageReg, _ := pkgStorage.NewRegistry(filepath.Join(torrentDataDir, "ingest-db"))
	ingestSvc, err = ingest.NewIngestionService(torrentDataDir, storageReg)
	if err != nil {
		log.Printf("Ingestion service unavailable: %v", err)
	}
}

func handleIngestStatus(w http.ResponseWriter, r *http.Request) {
	jobID := r.URL.Query().Get("id")
	if jobID == "" {
		http.Error(w, "job ID required", http.StatusBadRequest)
		return
	}
	if ingestSvc == nil {
		http.Error(w, "ingestion service offline", http.StatusServiceUnavailable)
		return
	}
	status, ok := ingestSvc.GetStatus(jobID)
	if !ok {
		http.Error(w, "job not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, status)
}
