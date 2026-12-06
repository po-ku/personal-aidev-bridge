package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const auditChunkSize = 100

// StatusInfo is the dirty comparison between data and corpus.
type StatusInfo struct {
	Dirty      bool
	CorpusHash string
	DataHash   string
	Reasons    []string
}

func canonicalEventsHash(list []AuditEvent) string {
	cp := append([]AuditEvent(nil), list...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].UUID < cp[j].UUID })
	raw, err := json.Marshal(cp)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (s *Store) corpusEventsGlob() string {
	return filepath.Join(s.Root, "corpus", "events", "chunk-*.json")
}

func (s *Store) loadCorpusEvents() ([]AuditEvent, error) {
	matches, err := filepath.Glob(s.corpusEventsGlob())
	if err != nil {
		return nil, err
	}
	var all []AuditEvent
	for _, m := range matches {
		raw, err := os.ReadFile(m)
		if err != nil {
			return nil, err
		}
		var chunk []AuditEvent
		if err := json.Unmarshal(raw, &chunk); err != nil {
			return nil, fmt.Errorf("parse corpus %s: %w", m, err)
		}
		all = append(all, chunk...)
	}
	return all, nil
}

// Status compares data jsonl and corpus without mutating either.
func (s *Store) Status() (StatusInfo, error) {
	corpus, err := s.loadCorpusEvents()
	if err != nil {
		return StatusInfo{}, err
	}
	corpusHash := canonicalEventsHash(corpus)

	data, err := s.List("")
	if err != nil {
		return StatusInfo{}, err
	}
	if len(data) == 0 {
		return StatusInfo{Dirty: false, CorpusHash: corpusHash, DataHash: canonicalEventsHash(nil)}, nil
	}
	dataHash := canonicalEventsHash(data)
	info := StatusInfo{CorpusHash: corpusHash, DataHash: dataHash}
	if dataHash != corpusHash {
		info.Dirty = true
		info.Reasons = []string{"data content differs from corpus"}
	}
	return info, nil
}

func (s *Store) corpusEventsDir() string {
	return filepath.Join(s.Root, "corpus", "events")
}

func (s *Store) corpusChunkPath() string {
	return filepath.Join(s.corpusEventsDir(), "chunk-0000.json")
}

func (s *Store) corpusManifestPath() string {
	return filepath.Join(s.Root, "corpus", "manifest.json")
}

// Distill writes audit.jsonl events into corpus/events/chunk-0000.json.
func (s *Store) Distill() error {
	list, err := s.List("")
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return fmt.Errorf("no audit data to distill")
	}
	sort.Slice(list, func(i, j int) bool { return list[i].UUID < list[j].UUID })
	if err := os.MkdirAll(s.corpusEventsDir(), 0o755); err != nil {
		return err
	}
	old, _ := filepath.Glob(s.corpusEventsGlob())
	for _, p := range old {
		_ = os.Remove(p)
	}
	payload, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	tmp := s.corpusChunkPath() + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.corpusChunkPath())
}

type corpusManifest struct {
	KDB           string        `json:"kdb"`
	FormatVersion int           `json:"format_version"`
	ContentHash   string        `json:"content_hash"`
	GeneratedAt   string        `json:"generated_at"`
	ChunkSize     int           `json:"chunk_size"`
	Chunks        []corpusChunk `json:"chunks"`
}

type corpusChunk struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Count  int    `json:"count"`
	SHA256 string `json:"sha256"`
}

// Pack updates corpus/manifest.json from event chunk files.
func (s *Store) Pack() error {
	matches, err := filepath.Glob(s.corpusEventsGlob())
	if err != nil {
		return err
	}
	sort.Strings(matches)
	var chunks []corpusChunk
	var hashParts []string
	for _, m := range matches {
		raw, err := os.ReadFile(m)
		if err != nil {
			return err
		}
		var list []AuditEvent
		if err := json.Unmarshal(raw, &list); err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		sha := hex.EncodeToString(sum[:])
		rel, err := filepath.Rel(filepath.Join(s.Root, "corpus"), m)
		if err != nil {
			rel = filepath.ToSlash(filepath.Join("events", filepath.Base(m)))
		} else {
			rel = filepath.ToSlash(rel)
		}
		chunks = append(chunks, corpusChunk{
			Path:   rel,
			Kind:   "events",
			Count:  len(list),
			SHA256: sha,
		})
		hashParts = append(hashParts, sha)
	}
	contentHash := ""
	switch len(hashParts) {
	case 0:
		empty := sha256.Sum256(nil)
		contentHash = hex.EncodeToString(empty[:])
	case 1:
		contentHash = hashParts[0]
	default:
		sum := sha256.Sum256([]byte(strings.Join(hashParts, "\n")))
		contentHash = hex.EncodeToString(sum[:])
	}
	man := corpusManifest{
		KDB:           "audit",
		FormatVersion: 1,
		ContentHash:   contentHash,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		ChunkSize:     auditChunkSize,
		Chunks:        chunks,
	}
	if man.Chunks == nil {
		man.Chunks = []corpusChunk{}
	}
	payload, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	if err := os.MkdirAll(filepath.Dir(s.corpusManifestPath()), 0o755); err != nil {
		return err
	}
	tmp := s.corpusManifestPath() + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.corpusManifestPath())
}
