package store

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

// AuditEvent is an append-only close/decision log entry.
type AuditEvent struct {
	UUID     string `json:"uuid"`
	At       string `json:"at"`
	Branch   string `json:"branch"`
	Path     string `json:"path"`
	Category string `json:"category"`
	Decision string `json:"decision"`
	Copied   bool   `json:"copied"`
	Note     string `json:"note"`
}

// Store persists audit events under Root (shared/kdb/audit).
type Store struct {
	Root string
}

// Open creates a Store.
func Open(root string) (*Store, error) {
	if strings.TrimSpace(root) == "" {
		return nil, fmt.Errorf("store root is empty")
	}
	return &Store{Root: root}, nil
}

func (s *Store) dataPath() string {
	return filepath.Join(s.Root, "data", "audit.jsonl")
}

// Append writes one audit event.
func (s *Store) Append(ev AuditEvent) (AuditEvent, error) {
	if strings.TrimSpace(ev.Branch) == "" || strings.TrimSpace(ev.Path) == "" || strings.TrimSpace(ev.Category) == "" {
		return AuditEvent{}, fmt.Errorf("branch, path, and category are required")
	}
	if strings.TrimSpace(ev.Decision) == "" {
		return AuditEvent{}, fmt.Errorf("decision is required")
	}
	if ev.UUID == "" {
		ev.UUID = uuid.NewString()
	}
	if ev.At == "" {
		ev.At = time.Now().UTC().Format(time.RFC3339)
	}
	if err := os.MkdirAll(filepath.Dir(s.dataPath()), 0o755); err != nil {
		return AuditEvent{}, err
	}
	f, err := os.OpenFile(s.dataPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return AuditEvent{}, err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	if err := enc.Encode(ev); err != nil {
		return AuditEvent{}, err
	}
	return ev, nil
}

// List returns events, optionally filtered by branch.
func (s *Store) List(branch string) ([]AuditEvent, error) {
	f, err := os.Open(s.dataPath())
	if err != nil {
		if os.IsNotExist(err) {
			return []AuditEvent{}, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []AuditEvent
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var ev AuditEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			return nil, err
		}
		if branch == "" || ev.Branch == branch {
			out = append(out, ev)
		}
	}
	return out, sc.Err()
}
