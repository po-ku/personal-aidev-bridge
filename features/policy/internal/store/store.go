package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Action is the next-time policy for a category.
type Action string

const (
	ActionAsk      Action = "ask"
	ActionAutoCopy Action = "auto_copy"
	ActionSkip     Action = "skip"
)

// PolicyRecord is a judgment stored in the policy knowledge DB.
type PolicyRecord struct {
	UUID      string `json:"uuid"`
	Category  string `json:"category"`
	PathGlob  string `json:"path_glob"`
	Action    Action `json:"action"`
	Reason    string `json:"reason"`
	UpdatedAt string `json:"updated_at"`
}

type policiesFile struct {
	Policies []PolicyRecord `json:"policies"`
}

// Store persists policy records under Root (shared/kdb/policy).
type Store struct {
	Root string
}

// Open creates a Store rooted at root.
func Open(root string) (*Store, error) {
	if strings.TrimSpace(root) == "" {
		return nil, fmt.Errorf("store root is empty")
	}
	return &Store{Root: root}, nil
}

func (s *Store) dataPath() string {
	return filepath.Join(s.Root, "data", "policies.json")
}

func (s *Store) corpusChunkGlob() string {
	return filepath.Join(s.Root, "corpus", "policies", "chunk-*.json")
}

// EnsureDataFromCorpus copies corpus policies into data when data is missing or empty.
func (s *Store) EnsureDataFromCorpus() error {
	if existing, err := s.load(); err == nil && len(existing) > 0 {
		return nil
	} else if err != nil && !os.IsNotExist(err) {
		// fall through to try corpus if file corrupt/empty
		_ = err
	}
	matches, err := filepath.Glob(s.corpusChunkGlob())
	if err != nil {
		return err
	}
	if len(matches) == 0 {
		return s.save(nil)
	}
	var all []PolicyRecord
	for _, m := range matches {
		raw, err := os.ReadFile(m)
		if err != nil {
			return err
		}
		var chunk []PolicyRecord
		if err := json.Unmarshal(raw, &chunk); err != nil {
			return fmt.Errorf("parse corpus %s: %w", m, err)
		}
		all = append(all, chunk...)
	}
	return s.save(all)
}

func (s *Store) load() ([]PolicyRecord, error) {
	raw, err := os.ReadFile(s.dataPath())
	if err != nil {
		return nil, err
	}
	var f policiesFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	return f.Policies, nil
}

func (s *Store) save(list []PolicyRecord) error {
	if list == nil {
		list = []PolicyRecord{}
	}
	dir := filepath.Dir(s.dataPath())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(policiesFile{Policies: list}, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	tmp := s.dataPath() + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.dataPath())
}

func validAction(a Action) bool {
	switch a {
	case ActionAsk, ActionAutoCopy, ActionSkip:
		return true
	default:
		return false
	}
}

// Lookup returns the policy for category.
func (s *Store) Lookup(category string) (PolicyRecord, bool, error) {
	if err := s.EnsureDataFromCorpus(); err != nil {
		return PolicyRecord{}, false, err
	}
	list, err := s.load()
	if err != nil {
		if os.IsNotExist(err) {
			return PolicyRecord{}, false, nil
		}
		return PolicyRecord{}, false, err
	}
	for _, p := range list {
		if p.Category == category {
			return p, true, nil
		}
	}
	return PolicyRecord{}, false, nil
}

// Upsert inserts or updates a policy keyed by Category.
func (s *Store) Upsert(in PolicyRecord) (PolicyRecord, error) {
	if strings.TrimSpace(in.Category) == "" {
		return PolicyRecord{}, fmt.Errorf("category is required")
	}
	if !validAction(in.Action) {
		return PolicyRecord{}, fmt.Errorf("invalid action %q", in.Action)
	}
	if err := s.EnsureDataFromCorpus(); err != nil {
		return PolicyRecord{}, err
	}
	list, err := s.load()
	if err != nil {
		if os.IsNotExist(err) {
			list = nil
		} else {
			return PolicyRecord{}, err
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for i := range list {
		if list[i].Category == in.Category {
			list[i].PathGlob = in.PathGlob
			list[i].Action = in.Action
			list[i].Reason = in.Reason
			list[i].UpdatedAt = now
			if err := s.save(list); err != nil {
				return PolicyRecord{}, err
			}
			return list[i], nil
		}
	}
	out := in
	if out.UUID == "" {
		out.UUID = uuid.NewString()
	}
	out.UpdatedAt = now
	list = append(list, out)
	if err := s.save(list); err != nil {
		return PolicyRecord{}, err
	}
	return out, nil
}

// List returns all policies.
func (s *Store) List() ([]PolicyRecord, error) {
	if err := s.EnsureDataFromCorpus(); err != nil {
		return nil, err
	}
	list, err := s.load()
	if err != nil {
		if os.IsNotExist(err) {
			return []PolicyRecord{}, nil
		}
		return nil, err
	}
	return list, nil
}
