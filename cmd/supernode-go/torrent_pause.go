package main

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/anacrolix/torrent/metainfo"
)

// pausedMagnetMap holds infohash -> magnetURI for torrents the operator
// paused. Pausing Drops the torrent from the client (stopping all traffic)
// while keeping its magnet so resume can re-add it; downloaded bytes stay in
// torrentDataDir, so resume continues rather than restarting. The map is
// persisted through the torrent registry (see torrentRecord.Paused).
var pausedMagnetMap = make(map[string]string)

func handlePauseTorrent(w http.ResponseWriter, r *http.Request) {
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
	key := ih.HexString()

	t, exists := torrentClient.Torrent(ih)
	if !exists {
		registryMu.Lock()
		_, alreadyPaused := pausedMagnetMap[key]
		registryMu.Unlock()
		if alreadyPaused {
			http.Error(w, "torrent already paused", http.StatusBadRequest)
			return
		}
		http.Error(w, "torrent not found", http.StatusNotFound)
		return
	}

	magnet := magnetMap[key]
	if magnet == "" {
		// Same fallback as saveTorrentRegistry: regenerate a magnet when the
		// original URI was not retained.
		mi := t.Metainfo()
		magnet = mi.Magnet(nil, nil).String()
	}
	if magnet == "" {
		http.Error(w, "cannot pause torrent before its metadata is known", http.StatusBadRequest)
		return
	}

	// Drop stops all swarm activity for the torrent. Data files already on
	// disk stay in torrentDataDir; resume re-adds this same magnet.
	t.Drop()

	registryMu.Lock()
	delete(magnetMap, key)
	pausedMagnetMap[key] = magnet
	registryMu.Unlock()
	saveTorrentRegistry()

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":  true,
		"infoHash": key,
		"paused":   true,
	})
}

func handleResumeTorrent(w http.ResponseWriter, r *http.Request) {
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
	key := ih.HexString()

	if _, exists := torrentClient.Torrent(ih); exists {
		registryMu.Lock()
		delete(pausedMagnetMap, key)
		registryMu.Unlock()
		http.Error(w, "torrent already active", http.StatusBadRequest)
		return
	}

	registryMu.Lock()
	magnet, paused := pausedMagnetMap[key]
	registryMu.Unlock()
	if !paused {
		http.Error(w, "no paused torrent with this infoHash", http.StatusNotFound)
		return
	}

	t, err := torrentClient.AddMagnet(magnet)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to resume torrent: %v", err), http.StatusInternalServerError)
		return
	}

	registryMu.Lock()
	magnetMap[t.InfoHash().HexString()] = magnet
	delete(pausedMagnetMap, t.InfoHash().HexString())
	registryMu.Unlock()
	saveTorrentRegistry()

	go func() {
		<-t.GotInfo()
		t.DownloadAll()
	}()

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"success":  true,
		"infoHash": t.InfoHash().HexString(),
		"resumed":  true,
	})
}
