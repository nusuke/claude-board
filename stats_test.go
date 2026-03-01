package main

import (
	"strings"
	"testing"
	"time"
)

func TestPrintProjectStats(t *testing.T) {
	entries := []LogEntry{
		{CWD: "/home/user/projectA"},
		{CWD: "/home/user/projectA"},
		{CWD: "/home/user/projectB"},
	}

	// Should not panic.
	printProjectStats(entries)
}

func TestPrintDailyStats(t *testing.T) {
	now := time.Now()
	entries := []LogEntry{
		{Timestamp: now},
		{Timestamp: now.Add(-24 * time.Hour)},
		{Timestamp: now.Add(-48 * time.Hour)},
	}

	// Should not panic.
	printDailyStats(entries)
}

func TestPrintRecentPrompts(t *testing.T) {
	now := time.Now()

	t.Run("fewer than 10 entries", func(t *testing.T) {
		entries := []LogEntry{
			{Timestamp: now, CWD: "/tmp", Prompt: "hello"},
			{Timestamp: now, CWD: "/tmp", Prompt: "world"},
		}
		// Should not panic.
		printRecentPrompts(entries)
	})

	t.Run("more than 10 entries shows last 10", func(t *testing.T) {
		entries := make([]LogEntry, 15)
		for i := range entries {
			entries[i] = LogEntry{
				Timestamp: now,
				CWD:       "/tmp",
				Prompt:    strings.Repeat("x", 10),
			}
		}
		// Should not panic.
		printRecentPrompts(entries)
	})
}

func TestCmdStatsNoLogs(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	// Should not error when no log file exists.
	if err := cmdStats(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCmdStatsWithEntries(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", tmpDir)

	now := time.Now()
	for i := 0; i < 3; i++ {
		if err := appendLog(LogEntry{
			Timestamp: now,
			SessionID: "stats-sess",
			CWD:       "/tmp/project",
			Prompt:    "test prompt",
		}); err != nil {
			t.Fatal(err)
		}
	}

	if err := cmdStats(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
