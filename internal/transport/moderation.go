package transport

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Channel roles, weakest to strongest. Roles are an operator-managed
// directory: the dashboard uses them to badge members and gate its admin
// controls, while bans and mutes are what the node actually enforces.
const (
	ChannelRoleOwner     = "owner"
	ChannelRoleAdmin     = "admin"
	ChannelRoleModerator = "moderator"
	ChannelRoleMember    = "member"
)

// ChannelModeration tracks per-topic roles, bans, and mutes for gossip
// channels.
//
// Enforcement model (deliberate, see channel_admin.go): bans and mutes are
// keyed by peer ID and enforced on the receive path (Messenger.readLoop
// drops matching messages before persistence and fan-out), plus by client ID
// on the local WebSocket bridges. GossipSub peer IDs are libp2p identities
// and cannot be spoofed by a remote sender; the HTTP/WebSocket operator
// surface is trusted the same way the rest of the dashboard is.
type ChannelModeration struct {
	mu     sync.RWMutex
	roles  map[string]map[string]string // topic -> peer/client ID -> role
	banned map[string]map[string]bool   // topic -> ID -> banned
	muted  map[string]map[string]bool   // topic -> ID -> muted
}

// NewChannelModeration returns an empty moderation directory.
func NewChannelModeration() *ChannelModeration {
	return &ChannelModeration{
		roles:  make(map[string]map[string]string),
		banned: make(map[string]map[string]bool),
		muted:  make(map[string]map[string]bool),
	}
}

// NormalizeChannelRole lowercases and trims a role string.
func NormalizeChannelRole(role string) string {
	return strings.ToLower(strings.TrimSpace(role))
}

// ValidChannelRole reports whether role is a known channel role.
func ValidChannelRole(role string) bool {
	switch NormalizeChannelRole(role) {
	case ChannelRoleOwner, ChannelRoleAdmin, ChannelRoleModerator, ChannelRoleMember:
		return true
	}
	return false
}

// SetRole assigns a role to an ID on a topic. The first role ever assigned
// on a channel must be owner (bootstrap); anything else is rejected so a
// channel cannot start with admins and no owner.
func (c *ChannelModeration) SetRole(topic, id, role string) error {
	topic = strings.TrimSpace(topic)
	id = strings.TrimSpace(id)
	role = NormalizeChannelRole(role)
	if topic == "" || id == "" {
		return fmt.Errorf("channel and peer are required")
	}
	if !ValidChannelRole(role) {
		return fmt.Errorf("unknown role %q (want owner, admin, moderator, or member)", role)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.roles[topic]) == 0 && role != ChannelRoleOwner {
		return fmt.Errorf("first role on a channel must be owner (bootstrap)")
	}
	if c.roles[topic] == nil {
		c.roles[topic] = make(map[string]string)
	}
	c.roles[topic][id] = role
	return nil
}

// Role returns the role of an ID on a topic, or "" when unset.
func (c *ChannelModeration) Role(topic, id string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.roles[strings.TrimSpace(topic)][strings.TrimSpace(id)]
}

// SetBanned bans (true) or unbans (false) an ID on a topic.
func (c *ChannelModeration) SetBanned(topic, id string, banned bool) {
	topic = strings.TrimSpace(topic)
	id = strings.TrimSpace(id)
	if topic == "" || id == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.banned[topic] == nil {
		c.banned[topic] = make(map[string]bool)
	}
	if banned {
		c.banned[topic][id] = true
	} else {
		delete(c.banned[topic], id)
	}
}

// Banned reports whether an ID is banned on a topic.
func (c *ChannelModeration) Banned(topic, id string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.banned[strings.TrimSpace(topic)][strings.TrimSpace(id)]
}

// SetMuted mutes (true) or unmutes (false) an ID on a topic.
func (c *ChannelModeration) SetMuted(topic, id string, muted bool) {
	topic = strings.TrimSpace(topic)
	id = strings.TrimSpace(id)
	if topic == "" || id == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.muted[topic] == nil {
		c.muted[topic] = make(map[string]bool)
	}
	if muted {
		c.muted[topic][id] = true
	} else {
		delete(c.muted[topic], id)
	}
}

// Muted reports whether an ID is muted on a topic.
func (c *ChannelModeration) Muted(topic, id string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.muted[strings.TrimSpace(topic)][strings.TrimSpace(id)]
}

// ChannelModerationSnapshot is a JSON-ready view of one topic's directory.
type ChannelModerationSnapshot struct {
	Roles  map[string]string `json:"roles"`
	Banned []string          `json:"banned"`
	Muted  []string          `json:"muted"`
}

// Snapshot returns the roles, bans, and mutes for a topic. The ban/mute
// lists are sorted for stable output; empty state encodes as {} and [].
func (c *ChannelModeration) Snapshot(topic string) ChannelModerationSnapshot {
	topic = strings.TrimSpace(topic)
	snap := ChannelModerationSnapshot{
		Roles:  make(map[string]string),
		Banned: []string{},
		Muted:  []string{},
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	for id, role := range c.roles[topic] {
		snap.Roles[id] = role
	}
	for id := range c.banned[topic] {
		snap.Banned = append(snap.Banned, id)
	}
	for id := range c.muted[topic] {
		snap.Muted = append(snap.Muted, id)
	}
	sort.Strings(snap.Banned)
	sort.Strings(snap.Muted)
	return snap
}

// ChannelModerationData is the persisted form of the whole directory.
type ChannelModerationData struct {
	Roles  map[string]map[string]string `json:"roles"`
	Banned map[string][]string          `json:"banned"`
	Muted  map[string][]string          `json:"muted"`
}

// Export converts the directory to its persisted form.
func (c *ChannelModeration) Export() ChannelModerationData {
	c.mu.RLock()
	defer c.mu.RUnlock()
	data := ChannelModerationData{
		Roles:  make(map[string]map[string]string),
		Banned: make(map[string][]string),
		Muted:  make(map[string][]string),
	}
	for topic, members := range c.roles {
		cp := make(map[string]string, len(members))
		for id, role := range members {
			cp[id] = role
		}
		data.Roles[topic] = cp
	}
	for topic, ids := range c.banned {
		for id := range ids {
			data.Banned[topic] = append(data.Banned[topic], id)
		}
		sort.Strings(data.Banned[topic])
	}
	for topic, ids := range c.muted {
		for id := range ids {
			data.Muted[topic] = append(data.Muted[topic], id)
		}
		sort.Strings(data.Muted[topic])
	}
	return data
}

// Import replaces the directory with persisted data, skipping blank keys.
func (c *ChannelModeration) Import(data ChannelModerationData) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.roles = make(map[string]map[string]string)
	c.banned = make(map[string]map[string]bool)
	c.muted = make(map[string]map[string]bool)
	for topic, members := range data.Roles {
		if strings.TrimSpace(topic) == "" {
			continue
		}
		for id, role := range members {
			if strings.TrimSpace(id) == "" || !ValidChannelRole(role) {
				continue
			}
			if c.roles[topic] == nil {
				c.roles[topic] = make(map[string]string)
			}
			c.roles[topic][id] = NormalizeChannelRole(role)
		}
	}
	for topic, ids := range data.Banned {
		if strings.TrimSpace(topic) == "" {
			continue
		}
		for _, id := range ids {
			if strings.TrimSpace(id) == "" {
				continue
			}
			if c.banned[topic] == nil {
				c.banned[topic] = make(map[string]bool)
			}
			c.banned[topic][id] = true
		}
	}
	for topic, ids := range data.Muted {
		if strings.TrimSpace(topic) == "" {
			continue
		}
		for _, id := range ids {
			if strings.TrimSpace(id) == "" {
				continue
			}
			if c.muted[topic] == nil {
				c.muted[topic] = make(map[string]bool)
			}
			c.muted[topic][id] = true
		}
	}
}
