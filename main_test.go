package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCmdRm(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))

	err := withRegistry(func(reg *Registry) error {
		reg.Sessions = append(reg.Sessions,
			Session{SessionID: "rm-sess-aaa", Status: "running", LastActivity: time.Now()},
			Session{SessionID: "rm-sess-bbb", Status: "running", LastActivity: time.Now()},
		)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("removes session by prefix", func(t *testing.T) {
		if err := cmdRm("rm-sess-a"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		reg, _ := loadRegistry()
		if len(reg.Sessions) != 1 {
			t.Fatalf("expected 1 session, got %d", len(reg.Sessions))
		}
		if reg.Sessions[0].SessionID != "rm-sess-bbb" {
			t.Errorf("expected rm-sess-bbb to remain, got %s", reg.Sessions[0].SessionID)
		}
	})

	t.Run("returns error for unknown prefix", func(t *testing.T) {
		err := cmdRm("zzz")
		if err == nil {
			t.Fatal("expected error for unknown prefix")
		}
	})
}

func TestCmdClear(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))

	now := time.Now()
	err := withRegistry(func(reg *Registry) error {
		reg.Sessions = append(reg.Sessions,
			Session{SessionID: "active-sess", Status: "running", LastActivity: now},
			Session{SessionID: "done-sess", Status: "done", LastActivity: now},
			Session{SessionID: "stale-sess", Status: "running", LastActivity: now.Add(-31 * time.Minute)},
		)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := cmdClear(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	reg, _ := loadRegistry()
	if len(reg.Sessions) != 1 {
		t.Fatalf("expected 1 session remaining, got %d", len(reg.Sessions))
	}
	if reg.Sessions[0].SessionID != "active-sess" {
		t.Errorf("expected active-sess to remain, got %s", reg.Sessions[0].SessionID)
	}
}

func TestCmdFocus(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))

	t.Run("returns error for unknown prefix", func(t *testing.T) {
		err := cmdFocus("zzz")
		if err == nil {
			t.Fatal("expected error for unknown prefix")
		}
	})
}
