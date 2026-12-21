package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"bobtorrent/internal/transport"
)

// moderationFilePath persists the channel moderation directory (roles,
// bans, mutes) as JSON. It is a variable so tests can point it at a temp
// dir instead of the daemon data dir.
var moderationFilePath = filepath.Join("data", "messenger", "moderation.json")

// Trust model: these endpoints share the dashboard's operator trust — the
// same trust as /add-torrent and /remove-torrent, which carry no auth
// either. On a network-exposed deployment they should sit behind the same
// admin-token gate proposed for /mint and /burn (see TODO.md). Bans and
// mutes are enforced by peer ID on the gossip receive path
// (Messenger.readLoop) and by client ID on the local WebSocket bridges;
// roles badge members and gate the dashboard's admin buttons.
func requireMessengerAdmin(w http.ResponseWriter) *transport.Messenger {
	if messenger == nil {
		http.Error(w, "Messenger unavailable", http.StatusServiceUnavailable)
		return nil
	}
	return messenger
}

func loadChannelModeration() {
	if messenger == nil {
		return
	}
	data, err := os.ReadFile(moderationFilePath)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("failed to read channel moderation: %v", err)
		}
		return
	}
	var snapshot transport.ChannelModerationData
	if err := json.Unmarshal(data, &snapshot); err != nil {
		log.Printf("failed to parse channel moderation: %v", err)
		return
	}
	messenger.Moderation().Import(snapshot)
}

func saveChannelModeration() {
	if messenger == nil {
		return
	}
	data, err := json.MarshalIndent(messenger.Moderation().Export(), "", "  ")
	if err != nil {
		log.Printf("failed to encode channel moderation: %v", err)
		return
	}
	if err := os.MkdirAll(filepath.Dir(moderationFilePath), 0755); err != nil {
		log.Printf("failed to create channel moderation directory: %v", err)
		return
	}
	if err := os.WriteFile(moderationFilePath, data, 0644); err != nil {
		log.Printf("failed to persist channel moderation: %v", err)
	}
}

func handleChannelRole(w http.ResponseWriter, r *http.Request) {
	m := requireMessengerAdmin(w)
	if m == nil {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Channel string `json:"channel"`
		Peer    string `json:"peer"`
		Role    string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Channel == "" || req.Peer == "" || req.Role == "" {
		http.Error(w, "channel, peer, and role are required", http.StatusBadRequest)
		return
	}
	if err := m.Moderation().SetRole(req.Channel, req.Peer, req.Role); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	saveChannelModeration()

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"channel": req.Channel,
		"peer":    req.Peer,
		"role":    transport.NormalizeChannelRole(req.Role),
	})
}

// channelFlagHandler builds the ban/unban/mute/unmute handlers. Banned
// senders are dropped on receive (no history, no fan-out); muted senders
// are dropped the same way but keep their role. Unban/unmute clear the flag.
func channelFlagHandler(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m := requireMessengerAdmin(w)
		if m == nil {
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}

		var req struct {
			Channel string `json:"channel"`
			Peer    string `json:"peer"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Channel == "" || req.Peer == "" {
			http.Error(w, "channel and peer are required", http.StatusBadRequest)
			return
		}

		switch action {
		case "ban":
			m.Moderation().SetBanned(req.Channel, req.Peer, true)
		case "unban":
			m.Moderation().SetBanned(req.Channel, req.Peer, false)
		case "mute":
			m.Moderation().SetMuted(req.Channel, req.Peer, true)
		case "unmute":
			m.Moderation().SetMuted(req.Channel, req.Peer, false)
		default:
			http.Error(w, "unknown moderation action", http.StatusInternalServerError)
			return
		}
		saveChannelModeration()

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"success": true,
			"channel": req.Channel,
			"peer":    req.Peer,
			"action":  action,
		})
	}
}

func handleChannelBan(w http.ResponseWriter, r *http.Request) {
	channelFlagHandler("ban").ServeHTTP(w, r)
}

func handleChannelUnban(w http.ResponseWriter, r *http.Request) {
	channelFlagHandler("unban").ServeHTTP(w, r)
}

func handleChannelMute(w http.ResponseWriter, r *http.Request) {
	channelFlagHandler("mute").ServeHTTP(w, r)
}

func handleChannelUnmute(w http.ResponseWriter, r *http.Request) {
	channelFlagHandler("unmute").ServeHTTP(w, r)
}

func handleChannelModeration(w http.ResponseWriter, r *http.Request) {
	m := requireMessengerAdmin(w)
	if m == nil {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "GET required", http.StatusMethodNotAllowed)
		return
	}
	channel := r.URL.Query().Get("channel")
	if channel == "" {
		http.Error(w, "channel query parameter required", http.StatusBadRequest)
		return
	}
	snap := m.Moderation().Snapshot(channel)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"channel": channel,
		"roles":   snap.Roles,
		"banned":  snap.Banned,
		"muted":   snap.Muted,
	})
}
