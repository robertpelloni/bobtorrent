package transport

import (
	"encoding/json"
	"testing"
)

func TestChannelRoleBootstrap(t *testing.T) {
	mod := NewChannelModeration()
	if err := mod.SetRole("chan-a", "alice", "admin"); err == nil {
		t.Fatalf("expected bootstrap rejection when first role is not owner")
	}
	if err := mod.SetRole("chan-a", "alice", "owner"); err != nil {
		t.Fatalf("expected owner bootstrap to succeed, got %v", err)
	}
	if err := mod.SetRole("chan-a", "bob", "moderator"); err != nil {
		t.Fatalf("expected moderator grant after bootstrap, got %v", err)
	}
	if got := mod.Role("chan-a", "bob"); got != ChannelRoleModerator {
		t.Fatalf("expected moderator, got %q", got)
	}
	if got := mod.Role("chan-a", "carol"); got != "" {
		t.Fatalf("expected empty role for unknown member, got %q", got)
	}
}

func TestChannelRoleValidation(t *testing.T) {
	mod := NewChannelModeration()
	for _, bad := range []struct{ topic, id, role string }{
		{"", "alice", "owner"},
		{"chan-a", "", "owner"},
		{"chan-a", "alice", "superuser"},
		{"chan-a", "alice", ""},
	} {
		if err := mod.SetRole(bad.topic, bad.id, bad.role); err == nil {
			t.Fatalf("expected rejection for %+v", bad)
		}
	}
	if err := mod.SetRole("chan-a", "alice", "  ADMIN "); err == nil {
		t.Fatalf("expected bootstrap rejection for admin with different case/whitespace")
	}
}

func TestChannelBanMute(t *testing.T) {
	mod := NewChannelModeration()
	if mod.Banned("chan-a", "mallory") || mod.Muted("chan-a", "mallory") {
		t.Fatalf("expected fresh directory to ban/mute nobody")
	}
	mod.SetBanned("chan-a", "mallory", true)
	mod.SetMuted("chan-a", "mallory", true)
	mod.SetMuted("chan-a", "dave", true)
	if !mod.Banned("chan-a", "mallory") || !mod.Muted("chan-a", "mallory") {
		t.Fatalf("expected mallory banned and muted")
	}
	if mod.Banned("chan-a", "dave") || !mod.Muted("chan-a", "dave") {
		t.Fatalf("expected dave muted only")
	}
	mod.SetBanned("chan-a", "mallory", false)
	mod.SetMuted("chan-a", "mallory", false)
	if mod.Banned("chan-a", "mallory") || mod.Muted("chan-a", "mallory") {
		t.Fatalf("expected mallory cleared after unban/unmute")
	}
	// Blank keys are ignored, never stored.
	mod.SetBanned("", "x", true)
	mod.SetMuted("chan-a", "", true)
	if mod.Banned("", "x") || mod.Muted("chan-a", "") {
		t.Fatalf("expected blank topic/peer to be ignored")
	}
}

func TestChannelSnapshotSorted(t *testing.T) {
	mod := NewChannelModeration()
	if err := mod.SetRole("chan-a", "alice", "owner"); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	mod.SetBanned("chan-a", "zed", true)
	mod.SetBanned("chan-a", "amy", true)
	mod.SetMuted("chan-a", "zed", true)
	snap := mod.Snapshot("chan-a")
	if len(snap.Banned) != 2 || snap.Banned[0] != "amy" || snap.Banned[1] != "zed" {
		t.Fatalf("expected sorted banned [amy zed], got %v", snap.Banned)
	}
	if len(snap.Muted) != 1 || snap.Muted[0] != "zed" {
		t.Fatalf("expected muted [zed], got %v", snap.Muted)
	}
	if snap.Roles["alice"] != ChannelRoleOwner {
		t.Fatalf("expected alice owner in snapshot, got %v", snap.Roles)
	}
	empty := mod.Snapshot("missing")
	if empty.Roles == nil || empty.Banned == nil || empty.Muted == nil {
		t.Fatalf("expected non-nil empty snapshot collections")
	}
	raw, err := json.Marshal(empty)
	if err != nil {
		t.Fatalf("snapshot must stay JSON-encodable: %v", err)
	}
	var decoded map[string]interface{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("snapshot must round-trip JSON: %v", err)
	}
}

func TestChannelModerationExportImport(t *testing.T) {
	mod := NewChannelModeration()
	if err := mod.SetRole("chan-a", "alice", "owner"); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	if err := mod.SetRole("chan-a", "bob", "moderator"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	mod.SetBanned("chan-a", "mallory", true)
	mod.SetMuted("chan-b", "dave", true)

	raw, err := json.Marshal(mod.Export())
	if err != nil {
		t.Fatalf("export must be JSON-encodable: %v", err)
	}
	var data ChannelModerationData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("export must round-trip: %v", err)
	}
	restored := NewChannelModeration()
	restored.Import(data)
	if restored.Role("chan-a", "alice") != ChannelRoleOwner {
		t.Fatalf("expected alice owner after import")
	}
	if restored.Role("chan-a", "bob") != ChannelRoleModerator {
		t.Fatalf("expected bob moderator after import")
	}
	if !restored.Banned("chan-a", "mallory") || !restored.Muted("chan-b", "dave") {
		t.Fatalf("expected bans/mutes to survive import")
	}
	if restored.Banned("chan-a", "bob") || restored.Muted("chan-a", "alice") {
		t.Fatalf("import must not invent bans/mutes")
	}
}
