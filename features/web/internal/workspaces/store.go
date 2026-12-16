package workspaces

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

var (
	ErrInvalidWorkspace   = errors.New("invalid workspace")
	ErrDuplicateWorkspace = errors.New("workspace already exists")
	ErrNotFound           = errors.New("workspace not found")
)

// Workspace represents a registered project directory.
type Workspace struct {
	Name string `yaml:"name" json:"name"`
	Path string `yaml:"path" json:"path"`
}

type fileData struct {
	Workspaces []Workspace `yaml:"workspaces"`
}

// Store persists registered workspaces in a YAML file with atomic writes.
type Store struct {
	mu   sync.Mutex
	path string
}

// NewStore creates a Store backed by path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// List returns all registered workspaces. Missing file yields an empty slice.
func (s *Store) List() ([]Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

// Contains reports whether path (cleaned) equals a registered workspace path.
func (s *Store) Contains(path string) (bool, error) {
	if path == "" {
		return false, nil
	}
	items, err := s.List()
	if err != nil {
		return false, err
	}
	target := filepath.Clean(path)
	for _, w := range items {
		if filepath.Clean(w.Path) == target {
			return true, nil
		}
	}
	return false, nil
}

// Add validates and appends a workspace, persisting atomically.
func (s *Store) Add(w Workspace) (Workspace, error) {
	name := strings.TrimSpace(w.Name)
	rawPath := strings.TrimSpace(w.Path)
	if name == "" || strings.Contains(name, "/") || rawPath == "" {
		return Workspace{}, ErrInvalidWorkspace
	}
	cleaned := filepath.Clean(rawPath)
	if !filepath.IsAbs(cleaned) {
		return Workspace{}, ErrInvalidWorkspace
	}
	normalized := Workspace{Name: name, Path: cleaned}

	s.mu.Lock()
	defer s.mu.Unlock()

	items, err := s.loadLocked()
	if err != nil {
		return Workspace{}, err
	}
	for _, existing := range items {
		if existing.Name == normalized.Name || filepath.Clean(existing.Path) == normalized.Path {
			return Workspace{}, ErrDuplicateWorkspace
		}
	}
	items = append(items, normalized)
	if err := s.saveLocked(items); err != nil {
		return Workspace{}, err
	}
	return normalized, nil
}

// Remove unregisters a workspace by name without touching the project directory on disk.
func (s *Store) Remove(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	items, err := s.loadLocked()
	if err != nil {
		return err
	}
	idx := -1
	for i, w := range items {
		if w.Name == name {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrNotFound
	}
	items = append(items[:idx], items[idx+1:]...)
	return s.saveLocked(items)
}

func (s *Store) loadLocked() ([]Workspace, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Workspace{}, nil
		}
		return nil, fmt.Errorf("read workspaces %q: %w", s.path, err)
	}
	var fd fileData
	if err := yaml.Unmarshal(data, &fd); err != nil {
		return nil, fmt.Errorf("parse workspaces %q: %w", s.path, err)
	}
	if fd.Workspaces == nil {
		return []Workspace{}, nil
	}
	return fd.Workspaces, nil
}

func (s *Store) saveLocked(items []Workspace) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mkdir %q: %w", dir, err)
	}
	data, err := yaml.Marshal(fileData{Workspaces: items})
	if err != nil {
		return fmt.Errorf("marshal workspaces: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".workspaces-*.yaml")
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
