package slacknotify

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"gopkg.in/yaml.v3"
)

// ThreadRecord maps a session to a Slack thread.
type ThreadRecord struct {
	WorkDir   string `yaml:"work_dir"`
	SessionID string `yaml:"session_id"`
	Channel   string `yaml:"channel"`
	ThreadTS  string `yaml:"thread_ts"`
}

type fileData struct {
	Threads []ThreadRecord `yaml:"threads"`
}

// Store persists Slack thread mappings in a YAML file with atomic writes.
type Store struct {
	mu   sync.Mutex
	path string
}

// NewStore creates a Store backed by path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// Get returns the record for (workDir, sessionID).
func (s *Store) Get(workDir, sessionID string) (ThreadRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.loadLocked()
	if err != nil {
		return ThreadRecord{}, false, err
	}
	for _, rec := range items {
		if rec.WorkDir == workDir && rec.SessionID == sessionID {
			return rec, true, nil
		}
	}
	return ThreadRecord{}, false, nil
}

// Put upserts a thread record by (work_dir, session_id).
func (s *Store) Put(rec ThreadRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	items, err := s.loadLocked()
	if err != nil {
		return err
	}
	replaced := false
	for i, existing := range items {
		if existing.WorkDir == rec.WorkDir && existing.SessionID == rec.SessionID {
			items[i] = rec
			replaced = true
			break
		}
	}
	if !replaced {
		items = append(items, rec)
	}
	return s.saveLocked(items)
}

func (s *Store) loadLocked() ([]ThreadRecord, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []ThreadRecord{}, nil
		}
		return nil, fmt.Errorf("read slack threads %q: %w", s.path, err)
	}
	var fd fileData
	if err := yaml.Unmarshal(data, &fd); err != nil {
		return nil, fmt.Errorf("parse slack threads %q: %w", s.path, err)
	}
	if fd.Threads == nil {
		return []ThreadRecord{}, nil
	}
	return fd.Threads, nil
}

func (s *Store) saveLocked(items []ThreadRecord) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mkdir %q: %w", dir, err)
	}
	data, err := yaml.Marshal(fileData{Threads: items})
	if err != nil {
		return fmt.Errorf("marshal slack threads: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".slack-threads-*.yaml")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("rename temp file: %w", err)
	}
	return nil
}
