package push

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
	ErrInvalidSubscription = errors.New("invalid subscription")
	ErrNotFound            = errors.New("subscription not found")
)

// Keys holds the Web Push encryption keys from a browser PushSubscription.
type Keys struct {
	P256dh string `yaml:"p256dh" json:"p256dh"`
	Auth   string `yaml:"auth" json:"auth"`
}

// Subscription is a persisted browser PushSubscription.
type Subscription struct {
	Endpoint string `yaml:"endpoint" json:"endpoint"`
	Keys     Keys   `yaml:"keys" json:"keys"`
}

type fileData struct {
	Subscriptions []Subscription `yaml:"subscriptions"`
}

// Store persists push subscriptions in a YAML file with atomic writes.
type Store struct {
	mu   sync.Mutex
	path string
}

// NewStore creates a Store backed by path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// List returns all subscriptions. Missing file yields an empty slice.
func (s *Store) List() ([]Subscription, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

// Add validates and upserts a subscription by endpoint.
func (s *Store) Add(sub Subscription) error {
	sub.Endpoint = strings.TrimSpace(sub.Endpoint)
	sub.Keys.P256dh = strings.TrimSpace(sub.Keys.P256dh)
	sub.Keys.Auth = strings.TrimSpace(sub.Keys.Auth)
	if sub.Endpoint == "" || sub.Keys.P256dh == "" || sub.Keys.Auth == "" {
		return ErrInvalidSubscription
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	items, err := s.loadLocked()
	if err != nil {
		return err
	}
	replaced := false
	for i, existing := range items {
		if existing.Endpoint == sub.Endpoint {
			items[i] = sub
			replaced = true
			break
		}
	}
	if !replaced {
		items = append(items, sub)
	}
	return s.saveLocked(items)
}

// RemoveByEndpoint deletes a subscription by endpoint.
func (s *Store) RemoveByEndpoint(endpoint string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	items, err := s.loadLocked()
	if err != nil {
		return err
	}
	idx := -1
	for i, sub := range items {
		if sub.Endpoint == endpoint {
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

func (s *Store) loadLocked() ([]Subscription, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Subscription{}, nil
		}
		return nil, fmt.Errorf("read push subscriptions %q: %w", s.path, err)
	}
	var fd fileData
	if err := yaml.Unmarshal(data, &fd); err != nil {
		return nil, fmt.Errorf("parse push subscriptions %q: %w", s.path, err)
	}
	if fd.Subscriptions == nil {
		return []Subscription{}, nil
	}
	return fd.Subscriptions, nil
}

func (s *Store) saveLocked(items []Subscription) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mkdir %q: %w", dir, err)
	}
	data, err := yaml.Marshal(fileData{Subscriptions: items})
	if err != nil {
		return fmt.Errorf("marshal push subscriptions: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".push-subs-*.yaml")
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
