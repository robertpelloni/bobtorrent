package publish

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Registry persists uploaded storage shards and published manifests to disk.
//
// Why this exists:
//   1. The Bobcoin WASM workbench can now perform real browser-side preprocessing.
//   2. The Go supernode needs a durable place to accept those prepared shards.
//   3. We want a simple, local-first publication flow before introducing full
//      lattice anchoring or cross-peer replication.
//
// This registry is intentionally conservative:
//   - shards are content-addressed by SHA-256 hash
//   - manifests are stored as JSON files under a deterministic ID
//   - duplicate uploads are safe and idempotent
//   - no process-global state is required beyond the filesystem paths
//
// Future directions:
//   - replicate manifests across peers
//   - anchor published manifest IDs on the lattice
//   - add signature verification and uploader authorization
//   - expose pagination/listing/search over published assets

type Registry struct {
	baseDir      string
	shardsDir    string
	manifestsDir string
	db           *sql.DB
	mu           sync.Mutex
}

type StoredShard struct {
	Hash string `json:"hash"`
	Size int64  `json:"size"`
	Path string `json:"path"`
	URL  string `json:"url"`
}

type StoredManifest struct {
	ID          string                 `json:"id"`
	Locator     string                 `json:"locator"`
	Path        string                 `json:"path"`
	ManifestURL string                 `json:"manifestUrl"`
	PublishedAt int64                  `json:"publishedAt"`
	Manifest    map[string]interface{} `json:"manifest"`
}

func NewRegistry(baseDir string) (*Registry, error) {
	shardsDir := filepath.Join(baseDir, "shards")
	manifestsDir := filepath.Join(baseDir, "manifests")

	for _, dir := range []string{baseDir, shardsDir, manifestsDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create publish directory %s: %w", dir, err)
		}
	}

	dbPath := filepath.Join(baseDir, "registry.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open registry database: %w", err)
	}

	// Create tables if they don't exist.
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS shards (
			hash TEXT PRIMARY KEY,
			size INTEGER NOT NULL,
			url TEXT NOT NULL,
			created_at INTEGER NOT NULL
		);
		CREATE TABLE IF NOT EXISTS manifests (
			id TEXT PRIMARY KEY,
			name TEXT,
			size INTEGER,
			locator TEXT NOT NULL,
			url TEXT NOT NULL,
			published_at INTEGER NOT NULL
		);
	`)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to initialize registry schema: %w", err)
	}

	return &Registry{
		baseDir:      baseDir,
		shardsDir:    shardsDir,
		manifestsDir: manifestsDir,
		db:           db,
	}, nil
}

func (r *Registry) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.db == nil {
		return nil
	}
	return r.db.Close()
}

// StoreShard validates the claimed hash against the provided bytes and stores
// the shard under a content-addressed filename. Duplicate uploads are accepted.
func (r *Registry) StoreShard(hash string, data []byte, publicBaseURL string) (*StoredShard, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	computed := sha256.Sum256(data)
	computedHex := hex.EncodeToString(computed[:])
	if hash == "" {
		hash = computedHex
	}
	if hash != computedHex {
		return nil, fmt.Errorf("shard hash mismatch: claimed %s, computed %s", hash, computedHex)
	}

	path := filepath.Join(r.shardsDir, hash+".bin")
	if _, err := os.Stat(path); err == nil {
		return &StoredShard{
			Hash: hash,
			Size: int64(len(data)),
			Path: path,
			URL:  fmt.Sprintf("%s/shards/%s", publicBaseURL, hash),
		}, nil
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return nil, fmt.Errorf("failed to write shard %s: %w", hash, err)
	}

	if _, err := r.db.Exec(`INSERT OR IGNORE INTO shards (hash, size, url, created_at) VALUES (?, ?, ?, ?)`,
		hash, int64(len(data)), fmt.Sprintf("%s/shards/%s", publicBaseURL, hash), time.Now().UnixMilli()); err != nil {
		log.Printf("failed to index shard %s: %v", hash, err)
	}

	return &StoredShard{
		Hash: hash,
		Size: int64(len(data)),
		Path: path,
		URL:  fmt.Sprintf("%s/shards/%s", publicBaseURL, hash),
	}, nil
}

// PublishManifest enriches and persists a manifest after all referenced shards
// have been uploaded. The manifest ID defaults to encryption.ciphertextHash if
// available, otherwise it is derived from the manifest JSON bytes.
func (r *Registry) PublishManifest(manifest map[string]interface{}, publicBaseURL string) (*StoredManifest, error) {
	// Reject empty manifests up front. Without this, an empty request body derives
	// the deterministic SHA-256-of-empty id and persists a junk manifest (found in
	// the 2026-12-08 E2E audit, v11.60.85). /publish already requires fileEntry +
	// identity; this gates every caller of the shared publish path uniformly.
	if len(manifest) == 0 {
		return nil, fmt.Errorf("manifest is empty")
	}
	if err := validateManifestShape(manifest); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	manifestID := deriveManifestID(manifest)
	publishedAt := time.Now().UnixMilli()

	manifest["publishedAt"] = publishedAt
	manifest["manifestId"] = manifestID
	manifest["locator"] = fmt.Sprintf("bobtorrent://manifest/%s", manifestID)
	manifest["manifestUrl"] = fmt.Sprintf("%s/manifests/%s", publicBaseURL, manifestID)

	// Enrich shard entries with downloadable URLs when the standard erasure
	// structure is present.
	if erasure, ok := manifest["erasure"].(map[string]interface{}); ok {
		if shards, ok := erasure["shards"].([]interface{}); ok {
			for _, rawShard := range shards {
				shardMap, ok := rawShard.(map[string]interface{})
				if !ok {
					continue
				}
				hash, _ := shardMap["hash"].(string)
				if hash != "" {
					shardMap["url"] = fmt.Sprintf("%s/shards/%s", publicBaseURL, hash)
				}
			}
		}
	}

	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal manifest: %w", err)
	}

	path := filepath.Join(r.manifestsDir, manifestID+".json")
	if err := os.WriteFile(path, encoded, 0644); err != nil {
		return nil, fmt.Errorf("failed to write manifest %s: %w", manifestID, err)
	}

	name, _ := manifest["name"].(string)
	var size int64
	if s, ok := manifest["size"].(float64); ok {
		size = int64(s)
	}

	if _, err := r.db.Exec(`INSERT OR REPLACE INTO manifests (id, name, size, locator, url, published_at) VALUES (?, ?, ?, ?, ?, ?)`,
		manifestID, name, size, fmt.Sprintf("bobtorrent://manifest/%s", manifestID), fmt.Sprintf("%s/manifests/%s", publicBaseURL, manifestID), publishedAt); err != nil {
		log.Printf("failed to index manifest %s: %v", manifestID, err)
	}

	return &StoredManifest{
		ID:          manifestID,
		Locator:     fmt.Sprintf("bobtorrent://manifest/%s", manifestID),
		Path:        path,
		ManifestURL: fmt.Sprintf("%s/manifests/%s", publicBaseURL, manifestID),
		PublishedAt: publishedAt,
		Manifest:    manifest,
	}, nil
}

// validateManifestShape rejects structurally malformed manifests before they are
// persisted. The gate is shape-only: sections that are absent are accepted
// (e.g. erasure-free manifests, which the durability path relies on), but a
// section that is present must have the expected types, and every listed shard
// must carry a non-empty hash. This keeps junk out of the registry while
// leaving shard-existence policy to the caller.
func validateManifestShape(manifest map[string]interface{}) error {
	if raw, ok := manifest["encryption"]; ok {
		enc, ok := raw.(map[string]interface{})
		if !ok {
			return fmt.Errorf("manifest encryption must be an object")
		}
		if h, ok := enc["ciphertextHash"]; ok {
			s, ok := h.(string)
			if !ok || s == "" {
				return fmt.Errorf("manifest encryption.ciphertextHash must be a non-empty string")
			}
		}
	}
	if raw, ok := manifest["erasure"]; ok {
		erasure, ok := raw.(map[string]interface{})
		if !ok {
			return fmt.Errorf("manifest erasure must be an object")
		}
		if rawShards, ok := erasure["shards"]; ok {
			shards, ok := rawShards.([]interface{})
			if !ok {
				return fmt.Errorf("manifest erasure.shards must be an array")
			}
			for i, rawShard := range shards {
				shardMap, ok := rawShard.(map[string]interface{})
				if !ok {
					return fmt.Errorf("manifest erasure.shards[%d] must be an object", i)
				}
				hash, _ := shardMap["hash"].(string)
				if hash == "" {
					return fmt.Errorf("manifest erasure.shards[%d].hash must be a non-empty string", i)
				}
			}
		}
	}
	return nil
}

func (r *Registry) ManifestPath(id string) string {
	return filepath.Join(r.manifestsDir, id+".json")
}

func (r *Registry) ShardPath(hash string) string {
	return filepath.Join(r.shardsDir, hash+".bin")
}

func (r *Registry) ListManifests(limit int) ([]StoredManifest, error) {
	if limit <= 0 {
		limit = 100
	}

	rows, err := r.db.Query(`SELECT id, name, size, locator, url, published_at FROM manifests ORDER BY published_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query manifests: %w", err)
	}
	defer rows.Close()

	var results []StoredManifest
	for rows.Next() {
		var m StoredManifest
		var name sql.NullString
		var size sql.NullInt64
		if err := rows.Scan(&m.ID, &name, &size, &m.Locator, &m.ManifestURL, &m.PublishedAt); err != nil {
			return nil, fmt.Errorf("failed to scan manifest: %w", err)
		}
		
		// Load the full manifest from disk for each entry.
		// In a production scenario with many manifests, we might want to 
		// store more fields in the DB or use a summary structure.
		data, err := os.ReadFile(r.ManifestPath(m.ID))
		if err == nil {
			_ = json.Unmarshal(data, &m.Manifest)
		}
		m.Path = r.ManifestPath(m.ID)
		results = append(results, m)
	}
	return results, nil
}

func deriveManifestID(manifest map[string]interface{}) string {
	if encryption, ok := manifest["encryption"].(map[string]interface{}); ok {
		if ciphertextHash, ok := encryption["ciphertextHash"].(string); ok && ciphertextHash != "" {
			return ciphertextHash
		}
	}

	encoded, _ := json.Marshal(manifest)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}
