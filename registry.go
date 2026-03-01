package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unicode/utf8"
)

type Session struct {
	SessionID      string    `json:"session_id"`
	Label          string    `json:"label"`
	CWD            string    `json:"cwd"`
	Status         string    `json:"status"`
	TabTitle       string    `json:"tab_title,omitempty"`
	StartedAt      time.Time `json:"started_at"`
	LastActivity   time.Time `json:"last_activity"`
	Generation     int       `json:"generation,omitempty"`
	PendingConfirm int       `json:"pending_confirm,omitempty"`
}

type Registry struct {
	Sessions []Session `json:"sessions"`
}

func dataDir() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "claude-board")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "claude-board: cannot determine home directory: %v\n", err)
		os.Exit(1)
	}
	return filepath.Join(home, ".config", "claude-board")
}

func registryPath() string {
	return filepath.Join(dataDir(), "board.json")
}

func loadRegistry() (*Registry, error) {
	path := registryPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Registry{}, nil
		}
		return nil, err
	}
	var reg Registry
	if err := json.Unmarshal(data, &reg); err != nil {
		return nil, fmt.Errorf("corrupt registry %s: %w", path, err)
	}
	return &reg, nil
}

func saveRegistry(reg *Registry) error {
	path := registryPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// withRegistry opens the registry file with an exclusive lock, runs fn, then saves.
func withRegistry(fn func(reg *Registry) error) error {
	path := registryPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	lockPath := path + ".lock"
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lockFile.Close()

	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer func() { _ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN) }()
	defer os.Remove(lockPath)

	reg, err := loadRegistry()
	if err != nil {
		return err
	}

	if err := fn(reg); err != nil {
		return err
	}

	return saveRegistry(reg)
}

// findSession returns the latest-generation session for the given ID.
func (reg *Registry) findSession(id string) *Session {
	var best *Session
	for i := range reg.Sessions {
		if reg.Sessions[i].SessionID == id {
			if best == nil || reg.Sessions[i].Generation > best.Generation {
				best = &reg.Sessions[i]
			}
		}
	}
	return best
}

// findByPrefix returns the latest-generation session whose SessionID starts
// with prefix, but only if exactly one distinct SessionID matches.
func (reg *Registry) findByPrefix(prefix string) *Session {
	// Map from SessionID to pointer to latest-generation entry.
	best := map[string]*Session{}
	for i := range reg.Sessions {
		sid := reg.Sessions[i].SessionID
		if len(sid) >= len(prefix) && sid[:len(prefix)] == prefix {
			if prev, ok := best[sid]; !ok || reg.Sessions[i].Generation > prev.Generation {
				best[sid] = &reg.Sessions[i]
			}
		}
	}
	if len(best) == 1 {
		for _, s := range best {
			return s
		}
	}
	return nil
}

// truncateLabel truncates a string to maxRunes, breaking at word boundaries when possible.
func truncateLabel(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}

	runes := []rune(s)
	truncated := runes[:maxRunes]

	// Try to break at last space within the truncated portion.
	lastSpace := -1
	for i := len(truncated) - 1; i >= 0; i-- {
		if truncated[i] == ' ' || truncated[i] == '\n' || truncated[i] == '\t' {
			lastSpace = i
			break
		}
	}
	if lastSpace > maxRunes/2 {
		truncated = truncated[:lastSpace]
	}

	return string(truncated) + "…"
}

// clearDone removes sessions with status "done", stale (no activity for staleThreshold), or older than maxAge.
func (reg *Registry) clearDone(maxAge time.Duration) int {
	now := time.Now()
	kept := make([]Session, 0, len(reg.Sessions))
	removed := 0
	for i := range reg.Sessions {
		s := &reg.Sessions[i]
		inactive := now.Sub(s.LastActivity)
		stale := s.Status != "done" && s.Status != "review" && inactive > staleThreshold
		reviewExpired := s.Status == "review" && inactive > reviewTimeout
		// A "running" session idle beyond idleReviewThreshold is displayed as "for review";
		// treat it as clearable so the user's expectation matches.
		idleRunning := s.Status == "running" && inactive > idleReviewThreshold
		if s.Status == "done" || stale || reviewExpired || idleRunning || inactive > maxAge {
			removed++
		} else {
			kept = append(kept, reg.Sessions[i])
		}
	}
	reg.Sessions = kept
	return removed
}
