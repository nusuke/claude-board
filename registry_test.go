package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFindSession(t *testing.T) {
	reg := &Registry{
		Sessions: []Session{
			{SessionID: "aaa", Generation: 0, Status: "done"},
			{SessionID: "bbb", Generation: 0, Status: "running"},
			{SessionID: "aaa", Generation: 1, Status: "running"},
		},
	}

	t.Run("returns latest generation", func(t *testing.T) {
		s := reg.findSession("aaa")
		if s == nil {
			t.Fatal("expected session, got nil")
		}
		if s.Generation != 1 {
			t.Errorf("expected generation 1, got %d", s.Generation)
		}
		if s.Status != "running" {
			t.Errorf("expected status running, got %s", s.Status)
		}
	})

	t.Run("returns nil for unknown ID", func(t *testing.T) {
		s := reg.findSession("zzz")
		if s != nil {
			t.Errorf("expected nil, got %+v", s)
		}
	})

	t.Run("returns single session", func(t *testing.T) {
		s := reg.findSession("bbb")
		if s == nil {
			t.Fatal("expected session, got nil")
		}
		if s.SessionID != "bbb" {
			t.Errorf("expected session bbb, got %s", s.SessionID)
		}
	})
}

func TestFindByPrefix(t *testing.T) {
	reg := &Registry{
		Sessions: []Session{
			{SessionID: "abc123", Generation: 0, Status: "done"},
			{SessionID: "abc123", Generation: 1, Status: "running"},
			{SessionID: "abd456", Generation: 0, Status: "running"},
			{SessionID: "xyz789", Generation: 0, Status: "running"},
		},
	}

	t.Run("unique prefix returns latest generation", func(t *testing.T) {
		s := reg.findByPrefix("abd")
		if s == nil {
			t.Fatal("expected session, got nil")
		}
		if s.SessionID != "abd456" {
			t.Errorf("expected abd456, got %s", s.SessionID)
		}
	})

	t.Run("ambiguous prefix returns nil", func(t *testing.T) {
		s := reg.findByPrefix("ab")
		if s != nil {
			t.Errorf("expected nil for ambiguous prefix, got %+v", s)
		}
	})

	t.Run("no match returns nil", func(t *testing.T) {
		s := reg.findByPrefix("zzz")
		if s != nil {
			t.Errorf("expected nil, got %+v", s)
		}
	})

	t.Run("full ID matches", func(t *testing.T) {
		s := reg.findByPrefix("xyz789")
		if s == nil {
			t.Fatal("expected session, got nil")
		}
		if s.SessionID != "xyz789" {
			t.Errorf("expected xyz789, got %s", s.SessionID)
		}
	})

	t.Run("prefix with multiple generations returns latest", func(t *testing.T) {
		s := reg.findByPrefix("abc")
		if s == nil {
			t.Fatal("expected session, got nil")
		}
		if s.Generation != 1 {
			t.Errorf("expected generation 1, got %d", s.Generation)
		}
	})
}

func TestTruncateLabel(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		max      int
		expected string
	}{
		{"short string unchanged", "hello", 10, "hello"},
		{"exact length unchanged", "hello", 5, "hello"},
		{"truncates with ellipsis", "hello world foo", 10, "hello worl…"},
		{"breaks at word boundary", "hello world", 8, "hello…"},
		{"no space to break at falls back to hard cut", "abcdefghij", 5, "abcde…"},
		{"empty string", "", 10, ""},
		{"single rune max", "abc", 1, "a…"},
		{"japanese text", "日本語のテスト", 4, "日本語の…"},
		{"mixed text", "hello こんにちは world", 10, "hello こんにち…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := truncateLabel(tt.input, tt.max)
			if got != tt.expected {
				t.Errorf("truncateLabel(%q, %d) = %q, want %q", tt.input, tt.max, got, tt.expected)
			}
		})
	}
}

func TestClearDone(t *testing.T) {
	now := time.Now()

	t.Run("removes done sessions", func(t *testing.T) {
		reg := &Registry{
			Sessions: []Session{
				{SessionID: "a", Status: "done", LastActivity: now},
				{SessionID: "b", Status: "running", LastActivity: now},
			},
		}
		removed := reg.clearDone(24 * time.Hour)
		if removed != 1 {
			t.Errorf("expected 1 removed, got %d", removed)
		}
		if len(reg.Sessions) != 1 {
			t.Errorf("expected 1 session remaining, got %d", len(reg.Sessions))
		}
		if reg.Sessions[0].SessionID != "b" {
			t.Errorf("expected session b to remain, got %s", reg.Sessions[0].SessionID)
		}
	})

	t.Run("removes stale sessions", func(t *testing.T) {
		reg := &Registry{
			Sessions: []Session{
				{SessionID: "a", Status: "running", LastActivity: now.Add(-91 * time.Minute)},
				{SessionID: "b", Status: "running", LastActivity: now},
			},
		}
		removed := reg.clearDone(24 * time.Hour)
		if removed != 1 {
			t.Errorf("expected 1 removed, got %d", removed)
		}
		if reg.Sessions[0].SessionID != "b" {
			t.Errorf("expected session b to remain, got %s", reg.Sessions[0].SessionID)
		}
	})

	t.Run("removes expired review sessions", func(t *testing.T) {
		reg := &Registry{
			Sessions: []Session{
				{SessionID: "a", Status: "review", LastActivity: now.Add(-11 * time.Minute)},
				{SessionID: "b", Status: "review", LastActivity: now},
			},
		}
		removed := reg.clearDone(24 * time.Hour)
		if removed != 1 {
			t.Errorf("expected 1 removed, got %d", removed)
		}
		if reg.Sessions[0].SessionID != "b" {
			t.Errorf("expected session b to remain, got %s", reg.Sessions[0].SessionID)
		}
	})

	t.Run("removes sessions exceeding maxAge", func(t *testing.T) {
		reg := &Registry{
			Sessions: []Session{
				{SessionID: "a", Status: "running", LastActivity: now.Add(-25 * time.Hour)},
				{SessionID: "b", Status: "running", LastActivity: now},
			},
		}
		removed := reg.clearDone(24 * time.Hour)
		if removed != 1 {
			t.Errorf("expected 1 removed, got %d", removed)
		}
	})

	t.Run("removes idle running sessions displayed as for review", func(t *testing.T) {
		reg := &Registry{
			Sessions: []Session{
				{SessionID: "a", Status: "running", LastActivity: now.Add(-1 * time.Minute)},
				{SessionID: "b", Status: "running", LastActivity: now},
			},
		}
		removed := reg.clearDone(24 * time.Hour)
		if removed != 1 {
			t.Errorf("expected 1 removed, got %d", removed)
		}
		if reg.Sessions[0].SessionID != "b" {
			t.Errorf("expected session b to remain, got %s", reg.Sessions[0].SessionID)
		}
	})

	t.Run("keeps active recent sessions", func(t *testing.T) {
		reg := &Registry{
			Sessions: []Session{
				{SessionID: "a", Status: "running", LastActivity: now},
				{SessionID: "b", Status: "review", LastActivity: now},
			},
		}
		removed := reg.clearDone(24 * time.Hour)
		if removed != 0 {
			t.Errorf("expected 0 removed, got %d", removed)
		}
		if len(reg.Sessions) != 2 {
			t.Errorf("expected 2 sessions remaining, got %d", len(reg.Sessions))
		}
	})
}

func TestLoadSaveRegistry(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))

	t.Run("load returns empty registry when file missing", func(t *testing.T) {
		reg, err := loadRegistry()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(reg.Sessions) != 0 {
			t.Errorf("expected empty sessions, got %d", len(reg.Sessions))
		}
	})

	t.Run("save and load roundtrip", func(t *testing.T) {
		now := time.Now().Truncate(time.Millisecond)
		reg := &Registry{
			Sessions: []Session{
				{
					SessionID:    "test-id",
					Label:        "test label",
					CWD:          "/tmp/test",
					Status:       "running",
					StartedAt:    now,
					LastActivity: now,
				},
			},
		}
		if err := saveRegistry(reg); err != nil {
			t.Fatalf("save failed: %v", err)
		}

		loaded, err := loadRegistry()
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}

		if len(loaded.Sessions) != 1 {
			t.Fatalf("expected 1 session, got %d", len(loaded.Sessions))
		}
		s := loaded.Sessions[0]
		if s.SessionID != "test-id" {
			t.Errorf("expected session_id test-id, got %s", s.SessionID)
		}
		if s.Label != "test label" {
			t.Errorf("expected label 'test label', got %s", s.Label)
		}
		if s.Status != "running" {
			t.Errorf("expected status running, got %s", s.Status)
		}
	})

	t.Run("load returns error for corrupt file", func(t *testing.T) {
		path := filepath.Join(tmpDir, ".config", "claude-board", "board.json")
		if err := os.WriteFile(path, []byte("not json"), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := loadRegistry()
		if err == nil {
			t.Fatal("expected error for corrupt file, got nil")
		}
	})
}

func TestWithRegistry(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))

	t.Run("creates and persists session", func(t *testing.T) {
		err := withRegistry(func(reg *Registry) error {
			reg.Sessions = append(reg.Sessions, Session{
				SessionID: "new-session",
				Status:    "running",
			})
			return nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Verify persisted.
		data, err := os.ReadFile(filepath.Join(tmpDir, ".config", "claude-board", "board.json"))
		if err != nil {
			t.Fatalf("read failed: %v", err)
		}
		var reg Registry
		if err := json.Unmarshal(data, &reg); err != nil {
			t.Fatalf("unmarshal failed: %v", err)
		}
		if len(reg.Sessions) != 1 {
			t.Fatalf("expected 1 session, got %d", len(reg.Sessions))
		}
		if reg.Sessions[0].SessionID != "new-session" {
			t.Errorf("expected new-session, got %s", reg.Sessions[0].SessionID)
		}
	})

	t.Run("does not save when fn returns error", func(t *testing.T) {
		// First, save a known state.
		if err := saveRegistry(&Registry{
			Sessions: []Session{{SessionID: "before-error", Status: "running"}},
		}); err != nil {
			t.Fatal(err)
		}

		// Call withRegistry that adds a session but returns an error.
		errExpected := fmt.Errorf("intentional error")
		err := withRegistry(func(reg *Registry) error {
			reg.Sessions = append(reg.Sessions, Session{
				SessionID: "should-not-persist",
				Status:    "running",
			})
			return errExpected
		})
		if err != errExpected {
			t.Fatalf("expected intentional error, got %v", err)
		}

		// Verify the registry was not modified.
		reg, err := loadRegistry()
		if err != nil {
			t.Fatal(err)
		}
		if len(reg.Sessions) != 1 {
			t.Fatalf("expected 1 session (unchanged), got %d", len(reg.Sessions))
		}
		if reg.Sessions[0].SessionID != "before-error" {
			t.Errorf("expected before-error, got %s", reg.Sessions[0].SessionID)
		}
	})
}
