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

const policyChunkSize = 100

// StatusInfo is the dirty comparison between data and corpus.
type StatusInfo struct {
	Dirty      bool
	CorpusHash string
	DataHash   string
	Reasons    []string
}

func canonicalHash(list []PolicyRecord) string {
	cp := append([]PolicyRecord(nil), list...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].Category < cp[j].Category })
	raw, err := json.Marshal(cp)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (s *Store) loadCorpusPolicies() ([]PolicyRecord, error) {
	matches, err := filepath.Glob(s.corpusChunkGlob())
	if err != nil {
		return nil, err
	}
	var all []PolicyRecord
	for _, m := range matches {
		raw, err := os.ReadFile(m)
		if err != nil {
			return nil, err
		}
		var chunk []PolicyRecord
		if err := json.Unmarshal(raw, &chunk); err != nil {
			return nil, fmt.Errorf("parse corpus %s: %w", m, err)
		}
		all = append(all, chunk...)
	}
	return all, nil
}

// Status compares data and corpus without EnsureDataFromCorpus.
func (s *Store) Status() (StatusInfo, error) {
	corpus, err := s.loadCorpusPolicies()
	if err != nil {
		return StatusInfo{}, err
	}
	corpusHash := canonicalHash(corpus)

	data, err := s.load()
	if err != nil {
		if os.IsNotExist(err) {
			// Missing data with or without corpus: treat as clean (unused / not expanded).
			return StatusInfo{Dirty: false, CorpusHash: corpusHash, DataHash: ""}, nil
		}
		return StatusInfo{}, err
	}
	if len(data) == 0 {
		return StatusInfo{Dirty: false, CorpusHash: corpusHash, DataHash: canonicalHash(nil)}, nil
	}
	dataHash := canonicalHash(data)
	info := StatusInfo{CorpusHash: corpusHash, DataHash: dataHash}
	if dataHash != corpusHash {
		info.Dirty = true
		info.Reasons = []string{"data content differs from corpus"}
	}
	return info, nil
}

func (s *Store) corpusPoliciesDir() string {
	return filepath.Join(s.Root, "corpus", "policies")
}

func (s *Store) corpusChunkPath() string {
	return filepath.Join(s.corpusPoliciesDir(), "chunk-0000.json")
}

func (s *Store) corpusManifestPath() string {
	return filepath.Join(s.Root, "corpus", "manifest.json")
}

// Distill writes data policies into a single corpus chunk-0000.json.
func (s *Store) Distill() error {
	list, err := s.load()
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("no policy data to distill")
		}
		return err
	}
	if len(list) == 0 {
		return fmt.Errorf("no policy data to distill")
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Category < list[j].Category })
	if err := os.MkdirAll(s.corpusPoliciesDir(), 0o755); err != nil {
		return err
	}
	// MVP: keep a single chunk-0000 only.
	old, _ := filepath.Glob(s.corpusChunkGlob())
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
	KDB          string        `json:"kdb"`
	FormatVersion int          `json:"format_version"`
	ContentHash  string        `json:"content_hash"`
	GeneratedAt  string        `json:"generated_at"`
	ChunkSize    int           `json:"chunk_size"`
	Chunks       []corpusChunk `json:"chunks"`
}

type corpusChunk struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Count  int    `json:"count"`
	SHA256 string `json:"sha256"`
}

// Pack updates corpus/manifest.json from chunk files.
func (s *Store) Pack() error {
	matches, err := filepath.Glob(s.corpusChunkGlob())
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
		var list []PolicyRecord
		if err := json.Unmarshal(raw, &list); err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		sha := hex.EncodeToString(sum[:])
		rel, err := filepath.Rel(filepath.Join(s.Root, "corpus"), m)
		if err != nil {
			rel = filepath.ToSlash(filepath.Join("policies", filepath.Base(m)))
		} else {
			rel = filepath.ToSlash(rel)
		}
		chunks = append(chunks, corpusChunk{
			Path:   rel,
			Kind:   "policies",
			Count:  len(list),
			SHA256: sha,
		})
		hashParts = append(hashParts, sha)
	}
	contentHash := ""
	if len(hashParts) == 1 {
		contentHash = hashParts[0]
	} else if len(hashParts) > 1 {
		sum := sha256.Sum256([]byte(strings.Join(hashParts, "\n")))
		contentHash = hex.EncodeToString(sum[:])
	} else {
		empty := sha256.Sum256(nil)
		contentHash = hex.EncodeToString(empty[:])
	}
	man := corpusManifest{
		KDB:           "policy",
		FormatVersion: 1,
		ContentHash:   contentHash,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		ChunkSize:     policyChunkSize,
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
