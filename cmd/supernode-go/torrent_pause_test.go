package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	anacrolixTorrent "github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/metainfo"
)

// seedUploadViaHandler registers a torrent from in-memory bytes through the
// real /upload handler and returns its infoHash.
func seedUploadViaHandler(t *testing.T, payload string) string {
	t.Helper()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", "pause.bin")
	if err != nil {
		t.Fatalf("failed to create multipart file: %v", err)
	}
	if _, err := part.Write([]byte(payload)); err != nil {
		t.Fatalf("failed to write upload payload: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("failed to finalize multipart upload: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	handleUpload(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected upload status %d, got %d with %s", http.StatusOK, rec.Code, rec.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode upload response: %v", err)
	}
	infoHash, _ := resp["infoHash"].(string)
	if infoHash == "" {
		t.Fatalf("expected upload response to include infoHash, got %#v", resp)
	}
	return infoHash
}

func postInfoHash(t *testing.T, handler http.HandlerFunc, path, infoHash string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(fmt.Sprintf(`{"infoHash":%q}`, infoHash)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

func TestPauseResumeTorrentRoundTrip(t *testing.T) {
	originalClient := torrentClient
	originalDataDir := torrentDataDir
	savedMagnet := make(map[string]string, len(magnetMap))
	for k, v := range magnetMap {
		savedMagnet[k] = v
	}
	savedPaused := make(map[string]string, len(pausedMagnetMap))
	for k, v := range pausedMagnetMap {
		savedPaused[k] = v
	}
	defer func() {
		if torrentClient != nil {
			torrentClient.Close()
		}
		torrentClient = originalClient
		torrentDataDir = originalDataDir
		for k := range magnetMap {
			delete(magnetMap, k)
		}
		for k, v := range savedMagnet {
			magnetMap[k] = v
		}
		for k := range pausedMagnetMap {
			delete(pausedMagnetMap, k)
		}
		for k, v := range savedPaused {
			pausedMagnetMap[k] = v
		}
	}()

	torrentDataDir = t.TempDir()
	cfg := anacrolixTorrent.NewDefaultClientConfig()
	cfg.DataDir = torrentDataDir
	cfg.ListenPort = 0
	cfg.Seed = true

	client, err := anacrolixTorrent.NewClient(cfg)
	if err != nil {
		t.Fatalf("failed to start test torrent client: %v", err)
	}
	torrentClient = client

	infoHash := seedUploadViaHandler(t, "pause-resume regression payload")
	var ih metainfo.Hash
	if err := ih.FromHexString(infoHash); err != nil {
		t.Fatalf("failed to parse returned info hash: %v", err)
	}

	rec := postInfoHash(t, handlePauseTorrent, "/pause-torrent", infoHash)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected pause status %d, got %d with %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	if _, exists := torrentClient.Torrent(ih); exists {
		t.Fatalf("expected paused torrent %s to leave the client", infoHash)
	}

	rec = postInfoHash(t, handlePauseTorrent, "/pause-torrent", infoHash)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected second pause to be rejected with %d, got %d", http.StatusBadRequest, rec.Code)
	}

	rec = postInfoHash(t, handleResumeTorrent, "/resume-torrent", infoHash)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected resume status %d, got %d with %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	if _, exists := torrentClient.Torrent(ih); !exists {
		t.Fatalf("expected resumed torrent %s to be registered with client", infoHash)
	}

	rec = postInfoHash(t, handleResumeTorrent, "/resume-torrent", infoHash)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected second resume to be rejected with %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestPauseTorrentValidation(t *testing.T) {
	originalClient := torrentClient
	originalDataDir := torrentDataDir
	savedPaused := make(map[string]string, len(pausedMagnetMap))
	for k, v := range pausedMagnetMap {
		savedPaused[k] = v
	}
	defer func() {
		if torrentClient != nil {
			torrentClient.Close()
		}
		torrentClient = originalClient
		torrentDataDir = originalDataDir
		for k := range pausedMagnetMap {
			delete(pausedMagnetMap, k)
		}
		for k, v := range savedPaused {
			pausedMagnetMap[k] = v
		}
	}()

	torrentDataDir = t.TempDir()
	cfg := anacrolixTorrent.NewDefaultClientConfig()
	cfg.DataDir = torrentDataDir
	cfg.ListenPort = 0
	cfg.Seed = true

	client, err := anacrolixTorrent.NewClient(cfg)
	if err != nil {
		t.Fatalf("failed to start test torrent client: %v", err)
	}
	torrentClient = client

	for _, tc := range []struct {
		name     string
		method   string
		body     string
		wantCode int
	}{
		{"method", http.MethodGet, `{"infoHash":"1234567890abcdef1234567890abcdef12345678"}`, http.StatusMethodNotAllowed},
		{"malformed", http.MethodPost, `{not json`, http.StatusBadRequest},
		{"empty", http.MethodPost, `{}`, http.StatusBadRequest},
		{"bad hex", http.MethodPost, `{"infoHash":"zzz"}`, http.StatusBadRequest},
		{"unknown", http.MethodPost, `{"infoHash":"1234567890abcdef1234567890abcdef12345678"}`, http.StatusNotFound},
	} {
		req := httptest.NewRequest(tc.method, "/pause-torrent", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handlePauseTorrent(rec, req)
		if rec.Code != tc.wantCode {
			t.Fatalf("%s: expected status %d, got %d with %s", tc.name, tc.wantCode, rec.Code, rec.Body.String())
		}
	}
}

func TestRemoveTorrentClearsPausedRecord(t *testing.T) {
	originalClient := torrentClient
	originalDataDir := torrentDataDir
	savedMagnet := make(map[string]string, len(magnetMap))
	for k, v := range magnetMap {
		savedMagnet[k] = v
	}
	savedPaused := make(map[string]string, len(pausedMagnetMap))
	for k, v := range pausedMagnetMap {
		savedPaused[k] = v
	}
	defer func() {
		if torrentClient != nil {
			torrentClient.Close()
		}
		torrentClient = originalClient
		torrentDataDir = originalDataDir
		for k := range magnetMap {
			delete(magnetMap, k)
		}
		for k, v := range savedMagnet {
			magnetMap[k] = v
		}
		for k := range pausedMagnetMap {
			delete(pausedMagnetMap, k)
		}
		for k, v := range savedPaused {
			pausedMagnetMap[k] = v
		}
	}()

	torrentDataDir = t.TempDir()
	cfg := anacrolixTorrent.NewDefaultClientConfig()
	cfg.DataDir = torrentDataDir
	cfg.ListenPort = 0
	cfg.Seed = true

	client, err := anacrolixTorrent.NewClient(cfg)
	if err != nil {
		t.Fatalf("failed to start test torrent client: %v", err)
	}
	torrentClient = client

	infoHash := seedUploadViaHandler(t, "remove-while-paused payload")
	if rec := postInfoHash(t, handlePauseTorrent, "/pause-torrent", infoHash); rec.Code != http.StatusOK {
		t.Fatalf("expected pause status %d, got %d", http.StatusOK, rec.Code)
	}
	if rec := postInfoHash(t, handleRemoveTorrent, "/remove-torrent", infoHash); rec.Code != http.StatusOK {
		t.Fatalf("expected remove status %d, got %d with %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	if rec := postInfoHash(t, handleResumeTorrent, "/resume-torrent", infoHash); rec.Code != http.StatusNotFound {
		t.Fatalf("expected resume after remove to 404, got %d", rec.Code)
	}
}
