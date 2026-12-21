package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bobtorrent/internal/transport"
)

// withTestMessenger installs a throwaway Messenger (ephemeral loopback port,
// no store) and points moderation persistence at a temp file.
func withTestMessenger(t *testing.T) {
	t.Helper()

	originalMessenger := messenger
	originalPath := moderationFilePath
	msg, err := transport.NewMessenger("/ip4/127.0.0.1/tcp/0", nil)
	if err != nil {
		t.Fatalf("failed to start test messenger: %v", err)
	}
	messenger = msg
	moderationFilePath = filepath.Join(t.TempDir(), "moderation.json")

	t.Cleanup(func() {
		msg.Close()
		messenger = originalMessenger
		moderationFilePath = originalPath
	})
}

func postChannelJSON(t *testing.T, handler http.HandlerFunc, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

func TestChannelAdminRequiresMessenger(t *testing.T) {
	originalMessenger := messenger
	messenger = nil
	defer func() { messenger = originalMessenger }()

	req := httptest.NewRequest(http.MethodGet, "/channel/moderation?channel=x", nil)
	rec := httptest.NewRecorder()
	handleChannelModeration(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected status %d, got %d", http.StatusServiceUnavailable, rec.Code)
	}
}

func TestChannelAdminValidation(t *testing.T) {
	withTestMessenger(t)

	for _, tc := range []struct {
		name     string
		handler  http.HandlerFunc
		method   string
		body     string
		wantCode int
	}{
		{"role method", handleChannelRole, http.MethodGet, `{}`, http.StatusMethodNotAllowed},
		{"role malformed", handleChannelRole, http.MethodPost, `{not json`, http.StatusBadRequest},
		{"role missing", handleChannelRole, http.MethodPost, `{"channel":"c"}`, http.StatusBadRequest},
		{"role unknown", handleChannelRole, http.MethodPost, `{"channel":"c","peer":"p","role":"superuser"}`, http.StatusBadRequest},
		{"role bootstrap", handleChannelRole, http.MethodPost, `{"channel":"fresh","peer":"p","role":"admin"}`, http.StatusBadRequest},
		{"ban method", handleChannelBan, http.MethodGet, `{}`, http.StatusMethodNotAllowed},
		{"ban missing", handleChannelBan, http.MethodPost, `{"channel":"c"}`, http.StatusBadRequest},
		{"moderation method", handleChannelModeration, http.MethodPost, ``, http.StatusMethodNotAllowed},
	} {
		var req *http.Request
		if tc.method == http.MethodGet && tc.body == "" {
			req = httptest.NewRequest(tc.method, "/channel/moderation?channel=c", nil)
		} else {
			req = httptest.NewRequest(tc.method, "/channel/x", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		tc.handler(rec, req)
		if rec.Code != tc.wantCode {
			t.Fatalf("%s: expected status %d, got %d with %s", tc.name, tc.wantCode, rec.Code, rec.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/channel/moderation", nil)
	rec := httptest.NewRecorder()
	handleChannelModeration(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected missing channel param to be rejected with %d, got %d", http.StatusBadRequest, rec.Code)
	}
}

func TestChannelAdminRoleBanMuteRoundTrip(t *testing.T) {
	withTestMessenger(t)

	if rec := postChannelJSON(t, handleChannelRole, "/channel/role", `{"channel":"ops","peer":"alice","role":"owner"}`); rec.Code != http.StatusOK {
		t.Fatalf("expected owner bootstrap %d, got %d with %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	for _, tc := range []struct {
		handler http.HandlerFunc
		path    string
		body    string
	}{
		{handleChannelRole, "/channel/role", `{"channel":"ops","peer":"bob","role":"moderator"}`},
		{handleChannelBan, "/channel/ban", `{"channel":"ops","peer":"mallory"}`},
		{handleChannelMute, "/channel/mute", `{"channel":"ops","peer":"mallory"}`},
	} {
		if rec := postChannelJSON(t, tc.handler, tc.path, tc.body); rec.Code != http.StatusOK {
			t.Fatalf("expected %s %d, got %d with %s", tc.path, http.StatusOK, rec.Code, rec.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/channel/moderation?channel=ops", nil)
	rec := httptest.NewRecorder()
	handleChannelModeration(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected moderation snapshot %d, got %d", http.StatusOK, rec.Code)
	}
	var snap map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("failed to decode moderation snapshot: %v", err)
	}
	roles, _ := snap["roles"].(map[string]interface{})
	if roles["alice"] != "owner" || roles["bob"] != "moderator" {
		t.Fatalf("expected alice owner + bob moderator, got %v", roles)
	}
	banned, _ := snap["banned"].([]interface{})
	muted, _ := snap["muted"].([]interface{})
	if len(banned) != 1 || banned[0] != "mallory" {
		t.Fatalf("expected banned [mallory], got %v", banned)
	}
	if len(muted) != 1 || muted[0] != "mallory" {
		t.Fatalf("expected muted [mallory], got %v", muted)
	}

	if !messenger.Moderation().Banned("ops", "mallory") || !messenger.Moderation().Muted("ops", "mallory") {
		t.Fatalf("expected HTTP bans/mutes to land in the messenger directory")
	}

	// Persistence: the moderation file must exist and reload identically.
	raw, err := os.ReadFile(moderationFilePath)
	if err != nil {
		t.Fatalf("expected moderation file to be written: %v", err)
	}
	restored := transport.NewChannelModeration()
	var data transport.ChannelModerationData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("expected moderation file to be valid JSON: %v", err)
	}
	restored.Import(data)
	if restored.Role("ops", "alice") != transport.ChannelRoleOwner || !restored.Banned("ops", "mallory") {
		t.Fatalf("expected persisted directory to restore roles and bans")
	}

	for _, tc := range []struct {
		handler http.HandlerFunc
		path    string
		body    string
	}{
		{handleChannelUnban, "/channel/unban", `{"channel":"ops","peer":"mallory"}`},
		{handleChannelUnmute, "/channel/unmute", `{"channel":"ops","peer":"mallory"}`},
	} {
		if rec := postChannelJSON(t, tc.handler, tc.path, tc.body); rec.Code != http.StatusOK {
			t.Fatalf("expected %s %d, got %d", tc.path, http.StatusOK, rec.Code)
		}
	}
	if messenger.Moderation().Banned("ops", "mallory") || messenger.Moderation().Muted("ops", "mallory") {
		t.Fatalf("expected mallory cleared after unban/unmute")
	}
}
