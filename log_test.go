package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAppendLog(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))

	now := time.Now()
	entry := LogEntry{
		Timestamp: now,
		SessionID: "log-sess",
		CWD:       "/tmp/project",
		Prompt:    "test prompt",
	}

	if err := appendLog(entry); err != nil {
		t.Fatalf("appendLog failed: %v", err)
	}

	// Verify file was written.
	path := filepath.Join(tmpDir, ".config", "claude-board", "board-log.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log file failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 line, got %d", len(lines))
	}

	var got LogEntry
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if got.SessionID != "log-sess" {
		t.Errorf("expected session_id log-sess, got %s", got.SessionID)
	}
	if got.Prompt != "test prompt" {
		t.Errorf("expected prompt 'test prompt', got %s", got.Prompt)
	}
}

func TestAppendLogMultiple(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))

	for i := 0; i < 5; i++ {
		entry := LogEntry{
			Timestamp: time.Now(),
			SessionID: "multi-sess",
			Prompt:    "prompt",
		}
		if err := appendLog(entry); err != nil {
			t.Fatalf("appendLog %d failed: %v", i, err)
		}
	}

	path := filepath.Join(tmpDir, ".config", "claude-board", "board-log.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 5 {
		t.Errorf("expected 5 lines, got %d", len(lines))
	}
}

func TestRotateLog(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.jsonl")

	// Write 10 lines.
	var sb strings.Builder
	for i := 0; i < 10; i++ {
		entry := LogEntry{
			Timestamp: time.Now(),
			SessionID: "rotate-sess",
			Prompt:    strings.Repeat("x", 100),
		}
		data, _ := json.Marshal(entry)
		sb.Write(data)
		sb.WriteByte('\n')
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0600); err != nil {
		t.Fatal(err)
	}

	if err := rotateLog(path); err != nil {
		t.Fatalf("rotateLog failed: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 5 {
		t.Errorf("expected 5 lines after rotation, got %d", len(lines))
	}
}

func TestRotateLogMissingFile(t *testing.T) {
	err := rotateLog("/nonexistent/path/log.jsonl")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestLoadLogTail(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))

	t.Run("returns nil for missing file", func(t *testing.T) {
		entries, err := loadLogTail(10)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if entries != nil {
			t.Errorf("expected nil entries, got %d", len(entries))
		}
	})

	t.Run("returns all when fewer than n", func(t *testing.T) {
		for i := 0; i < 3; i++ {
			_ = appendLog(LogEntry{
				Timestamp: time.Now(),
				SessionID: "tail-sess",
				Prompt:    "prompt",
			})
		}
		entries, err := loadLogTail(10)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 3 {
			t.Errorf("expected 3 entries, got %d", len(entries))
		}
	})

	t.Run("returns last n when more than n", func(t *testing.T) {
		// Reset log file with 5 entries.
		path := filepath.Join(tmpDir, ".config", "claude-board", "board-log.jsonl")
		var sb strings.Builder
		for i := 0; i < 5; i++ {
			data, _ := json.Marshal(LogEntry{
				Timestamp: time.Now(),
				SessionID: "tail-sess",
				Prompt:    fmt.Sprintf("prompt-%d", i),
			})
			sb.Write(data)
			sb.WriteByte('\n')
		}
		if err := os.WriteFile(path, []byte(sb.String()), 0600); err != nil {
			t.Fatal(err)
		}

		entries, err := loadLogTail(2)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 2 {
			t.Errorf("expected 2 entries, got %d", len(entries))
		}
		if entries[0].Prompt != "prompt-3" {
			t.Errorf("expected first entry prompt-3, got %s", entries[0].Prompt)
		}
		if entries[1].Prompt != "prompt-4" {
			t.Errorf("expected second entry prompt-4, got %s", entries[1].Prompt)
		}
	})
}

func TestLoadLog(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))

	t.Run("returns nil for missing file", func(t *testing.T) {
		entries, err := loadLog()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if entries != nil {
			t.Errorf("expected nil entries, got %d", len(entries))
		}
	})

	t.Run("reads entries", func(t *testing.T) {
		now := time.Now()
		for i := 0; i < 3; i++ {
			_ = appendLog(LogEntry{
				Timestamp: now,
				SessionID: "load-sess",
				Prompt:    "test",
			})
		}

		entries, err := loadLog()
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 3 {
			t.Errorf("expected 3 entries, got %d", len(entries))
		}
	})

	t.Run("skips malformed lines", func(t *testing.T) {
		// Write 2 valid entries + 1 malformed line explicitly.
		path := filepath.Join(tmpDir, ".config", "claude-board", "board-log.jsonl")
		now := time.Now()
		var sb strings.Builder
		for i := 0; i < 2; i++ {
			data, _ := json.Marshal(LogEntry{
				Timestamp: now,
				SessionID: "malformed-test",
				Prompt:    "valid",
			})
			sb.Write(data)
			sb.WriteByte('\n')
		}
		sb.WriteString("not valid json\n")
		if err := os.WriteFile(path, []byte(sb.String()), 0600); err != nil {
			t.Fatal(err)
		}

		entries, err := loadLog()
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 2 {
			t.Errorf("expected 2 valid entries, got %d", len(entries))
		}
	})
}
