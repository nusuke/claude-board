package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLabelFromCWD(t *testing.T) {
	tests := []struct {
		name     string
		cwd      string
		expected string
	}{
		{"extracts basename", "/home/user/project", "project"},
		{"root path", "/", "/"},
		{"empty string", "", "(unknown)"},
		{"nested path", "/a/b/c/d", "d"},
		{"home directory", "/Users/test", "test"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := labelFromCWD(tt.cwd)
			if got != tt.expected {
				t.Errorf("labelFromCWD(%q) = %q, want %q", tt.cwd, got, tt.expected)
			}
		})
	}
}

func TestReadHookInput(t *testing.T) {
	t.Run("parses valid JSON", func(t *testing.T) {
		input := HookInput{
			SessionID: "test-session",
			CWD:       "/tmp/project",
			Prompt:    "hello",
		}
		data, _ := json.Marshal(input)

		oldStdin := os.Stdin
		r, w, _ := os.Pipe()
		os.Stdin = r
		_, _ = w.Write(data)
		w.Close()
		defer func() { os.Stdin = oldStdin }()

		got, err := readHookInput()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.SessionID != "test-session" {
			t.Errorf("expected session_id test-session, got %s", got.SessionID)
		}
		if got.CWD != "/tmp/project" {
			t.Errorf("expected cwd /tmp/project, got %s", got.CWD)
		}
		if got.Prompt != "hello" {
			t.Errorf("expected prompt hello, got %s", got.Prompt)
		}
	})

	t.Run("rejects missing session_id", func(t *testing.T) {
		data := []byte(`{"cwd":"/tmp"}`)

		oldStdin := os.Stdin
		r, w, _ := os.Pipe()
		os.Stdin = r
		_, _ = w.Write(data)
		w.Close()
		defer func() { os.Stdin = oldStdin }()

		_, err := readHookInput()
		if err == nil {
			t.Fatal("expected error for missing session_id")
		}
	})

	t.Run("rejects invalid JSON", func(t *testing.T) {
		oldStdin := os.Stdin
		r, w, _ := os.Pipe()
		os.Stdin = r
		_, _ = w.WriteString("not json")
		w.Close()
		defer func() { os.Stdin = oldStdin }()

		_, err := readHookInput()
		if err == nil {
			t.Fatal("expected error for invalid JSON")
		}
	})

	t.Run("rejects empty stdin", func(t *testing.T) {
		oldStdin := os.Stdin
		r, w, _ := os.Pipe()
		os.Stdin = r
		w.Close()
		defer func() { os.Stdin = oldStdin }()

		_, err := readHookInput()
		if err == nil {
			t.Fatal("expected error for empty stdin")
		}
	})
}

func TestHandleHook(t *testing.T) {
	t.Run("unknown event returns error", func(t *testing.T) {
		input := HookInput{SessionID: "s1", CWD: "/tmp"}
		data, _ := json.Marshal(input)

		oldStdin := os.Stdin
		r, w, _ := os.Pipe()
		os.Stdin = r
		_, _ = w.Write(data)
		w.Close()
		defer func() { os.Stdin = oldStdin }()

		err := handleHook("UnknownEvent")
		if err == nil {
			t.Fatal("expected error for unknown event")
		}
	})
}

func setupTestHome(t *testing.T) string {
	t.Helper()
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, ".config"))
	return tmpDir
}

func TestHandleSessionStart(t *testing.T) {
	t.Run("registers new session", func(t *testing.T) {
		setupTestHome(t)

		input := &HookInput{SessionID: "sess-1", CWD: "/home/user/myproject"}
		if err := handleSessionStart(input); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		reg, err := loadRegistry()
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}
		if len(reg.Sessions) != 1 {
			t.Fatalf("expected 1 session, got %d", len(reg.Sessions))
		}
		s := reg.Sessions[0]
		if s.SessionID != "sess-1" {
			t.Errorf("expected sess-1, got %s", s.SessionID)
		}
		if s.Label != "myproject" {
			t.Errorf("expected label myproject, got %s", s.Label)
		}
		if s.Status != "review" {
			t.Errorf("expected status review, got %s", s.Status)
		}
		if s.Generation != 0 {
			t.Errorf("expected generation 0, got %d", s.Generation)
		}
		expectedTitle := "[cb:sess-1] myproject"
		if s.TabTitle != expectedTitle {
			t.Errorf("expected tab_title %q, got %q", expectedTitle, s.TabTitle)
		}
	})

	t.Run("archives existing and creates new generation", func(t *testing.T) {
		setupTestHome(t)

		// Pre-register an existing session.
		input := &HookInput{SessionID: "sess-1", CWD: "/home/user/myproject"}
		if err := handleSessionStart(input); err != nil {
			t.Fatalf("setup: %v", err)
		}

		// Start the same session again — should archive gen0 and create gen1.
		if err := handleSessionStart(input); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		reg, err := loadRegistry()
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}

		// Should have the original (archived) + new generation.
		var gen0, gen1 *Session
		for i := range reg.Sessions {
			if reg.Sessions[i].SessionID == "sess-1" {
				switch reg.Sessions[i].Generation {
				case 0:
					gen0 = &reg.Sessions[i]
				case 1:
					gen1 = &reg.Sessions[i]
				}
			}
		}

		if gen0 == nil {
			t.Fatal("expected generation 0")
		}
		if gen0.Status != "done" {
			t.Errorf("expected gen0 status done, got %s", gen0.Status)
		}
		if gen1 == nil {
			t.Fatal("expected generation 1")
		}
		if gen1.Status != "review" {
			t.Errorf("expected gen1 status review, got %s", gen1.Status)
		}
		expectedTitle := "[cb:sess-1] myproject"
		if gen1.TabTitle != expectedTitle {
			t.Errorf("expected gen1 tab_title %q, got %q", expectedTitle, gen1.TabTitle)
		}
	})
}

func TestHandleUserPromptSubmit(t *testing.T) {
	setupTestHome(t)

	t.Run("auto-registers and sets active", func(t *testing.T) {
		// Capture stderr to suppress log write warnings.
		oldStderr := os.Stderr
		os.Stderr, _ = os.Open(os.DevNull)
		defer func() { os.Stderr = oldStderr }()

		input := &HookInput{SessionID: "prompt-sess", CWD: "/tmp/proj", Prompt: "do something"}
		if err := handleUserPromptSubmit(input); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		reg, err := loadRegistry()
		if err != nil {
			t.Fatalf("load failed: %v", err)
		}
		s := reg.findSession("prompt-sess")
		if s == nil {
			t.Fatal("expected session to be auto-registered")
		}
		if s.Status != "running" {
			t.Errorf("expected status running, got %s", s.Status)
		}
		if s.Label != "do something" {
			t.Errorf("expected label 'do something', got %s", s.Label)
		}
		expectedTitle := "[cb:prompt] do something"
		if s.TabTitle != expectedTitle {
			t.Errorf("expected tab_title %q, got %q", expectedTitle, s.TabTitle)
		}
	})

}

func TestHandlePreToolUse(t *testing.T) {
	t.Run("confirmable tool sets confirm", func(t *testing.T) {
		setupTestHome(t)

		err := withRegistry(func(reg *Registry) error {
			reg.Sessions = append(reg.Sessions, Session{
				SessionID:    "tool-sess",
				Status:       "running",
				LastActivity: time.Now(),
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		input := &HookInput{
			SessionID: "tool-sess",
			ToolName:  "Bash",
			ToolInput: json.RawMessage(`{"command":"ls"}`),
		}
		if err := handlePreToolUse(input); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		reg, _ := loadRegistry()
		s := reg.findSession("tool-sess")
		if s.Status != "confirm" {
			t.Errorf("expected status confirm, got %s", s.Status)
		}
		if s.PendingConfirm != 1 {
			t.Errorf("expected PendingConfirm 1, got %d", s.PendingConfirm)
		}
	})

	t.Run("auto-allowed tool keeps running", func(t *testing.T) {
		setupTestHome(t)

		err := withRegistry(func(reg *Registry) error {
			reg.Sessions = append(reg.Sessions, Session{
				SessionID:    "auto-sess",
				Status:       "running",
				LastActivity: time.Now(),
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		for _, tool := range []string{"Agent", "Read", "Glob", "Grep"} {
			input := &HookInput{SessionID: "auto-sess", ToolName: tool}
			if err := handlePreToolUse(input); err != nil {
				t.Fatalf("PreToolUse(%s): %v", tool, err)
			}
		}

		reg, _ := loadRegistry()
		s := reg.findSession("auto-sess")
		if s.Status != "running" {
			t.Errorf("expected status running, got %s", s.Status)
		}
		if s.PendingConfirm != 0 {
			t.Errorf("expected PendingConfirm 0, got %d", s.PendingConfirm)
		}
	})
}

func TestHandlePostToolUse(t *testing.T) {
	setupTestHome(t)

	err := withRegistry(func(reg *Registry) error {
		reg.Sessions = append(reg.Sessions, Session{
			SessionID:    "post-tool-sess",
			Status:       "review",
			LastActivity: time.Now(),
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Simulate a PreToolUse first so PendingConfirm is set.
	preInput := &HookInput{SessionID: "post-tool-sess", ToolName: "Bash"}
	if err := handlePreToolUse(preInput); err != nil {
		t.Fatalf("unexpected error on pre: %v", err)
	}

	input := &HookInput{SessionID: "post-tool-sess", ToolName: "Bash"}
	if err := handlePostToolUse(input); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	reg, _ := loadRegistry()
	s := reg.findSession("post-tool-sess")
	if s.Status != "running" {
		t.Errorf("expected status running, got %s", s.Status)
	}
	if s.PendingConfirm != 0 {
		t.Errorf("expected PendingConfirm 0, got %d", s.PendingConfirm)
	}
}

func TestHandleStop(t *testing.T) {
	setupTestHome(t)

	err := withRegistry(func(reg *Registry) error {
		reg.Sessions = append(reg.Sessions, Session{
			SessionID:    "stop-sess",
			Status:       "running",
			LastActivity: time.Now(),
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	input := &HookInput{SessionID: "stop-sess"}
	if err := handleStop(input); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	reg, _ := loadRegistry()
	s := reg.findSession("stop-sess")
	if s.Status != "review" {
		t.Errorf("expected status review, got %s", s.Status)
	}
}

func TestHandleNotification(t *testing.T) {
	setupTestHome(t)

	err := withRegistry(func(reg *Registry) error {
		reg.Sessions = append(reg.Sessions, Session{
			SessionID:    "notify-sess",
			Status:       "running",
			LastActivity: time.Now(),
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Suppress notification (osascript will fail in test but that's fine).
	oldStderr := os.Stderr
	devNull, _ := os.Open(os.DevNull)
	os.Stderr = devNull
	defer func() { os.Stderr = oldStderr; devNull.Close() }()

	input := &HookInput{SessionID: "notify-sess"}
	if err := handleNotification(input); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	reg, _ := loadRegistry()
	s := reg.findSession("notify-sess")
	if s.Status != "review" {
		t.Errorf("expected status review, got %s", s.Status)
	}
}

func TestHandleNotificationUnknownSession(t *testing.T) {
	setupTestHome(t)

	input := &HookInput{SessionID: "unknown-sess"}
	if err := handleNotification(input); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestHandleSessionEnd(t *testing.T) {
	setupTestHome(t)

	err := withRegistry(func(reg *Registry) error {
		reg.Sessions = append(reg.Sessions, Session{
			SessionID:    "end-sess",
			Status:       "running",
			LastActivity: time.Now(),
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	input := &HookInput{SessionID: "end-sess"}
	if err := handleSessionEnd(input); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	reg, _ := loadRegistry()
	s := reg.findSession("end-sess")
	if s.Status != "done" {
		t.Errorf("expected status done, got %s", s.Status)
	}
}

func TestHandlePreToolUseUnknownSession(t *testing.T) {
	setupTestHome(t)

	input := &HookInput{SessionID: "nonexistent"}
	if err := handlePreToolUse(input); err != nil {
		t.Fatalf("expected no error for unknown session, got %v", err)
	}
}

func TestHandlePostToolUseUnknownSession(t *testing.T) {
	setupTestHome(t)

	input := &HookInput{SessionID: "nonexistent"}
	if err := handlePostToolUse(input); err != nil {
		t.Fatalf("expected no error for unknown session, got %v", err)
	}
}

func TestHandleStopUnknownSession(t *testing.T) {
	setupTestHome(t)

	input := &HookInput{SessionID: "nonexistent"}
	if err := handleStop(input); err != nil {
		t.Fatalf("expected no error for unknown session, got %v", err)
	}
}

func TestParallelToolUseKeepsConfirm(t *testing.T) {
	setupTestHome(t)

	// Pre-register a session.
	err := withRegistry(func(reg *Registry) error {
		reg.Sessions = append(reg.Sessions, Session{
			SessionID:    "parallel-sess",
			Status:       "running",
			LastActivity: time.Now(),
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	bashInput := &HookInput{SessionID: "parallel-sess", ToolName: "Bash"}
	editInput := &HookInput{SessionID: "parallel-sess", ToolName: "Edit"}

	// Two parallel PreToolUse events (both confirmable).
	if err := handlePreToolUse(bashInput); err != nil {
		t.Fatalf("PreToolUse Bash: %v", err)
	}
	if err := handlePreToolUse(editInput); err != nil {
		t.Fatalf("PreToolUse Edit: %v", err)
	}

	reg, _ := loadRegistry()
	s := reg.findSession("parallel-sess")
	if s.PendingConfirm != 2 {
		t.Errorf("after 2 PreToolUse: expected PendingConfirm 2, got %d", s.PendingConfirm)
	}
	if s.Status != "confirm" {
		t.Errorf("after 2 PreToolUse: expected status confirm, got %s", s.Status)
	}

	// First PostToolUse — one tool done, but another still pending.
	if err := handlePostToolUse(bashInput); err != nil {
		t.Fatalf("PostToolUse Bash: %v", err)
	}

	reg, _ = loadRegistry()
	s = reg.findSession("parallel-sess")
	if s.PendingConfirm != 1 {
		t.Errorf("after 1 PostToolUse: expected PendingConfirm 1, got %d", s.PendingConfirm)
	}
	if s.Status != "confirm" {
		t.Errorf("after 1 PostToolUse: expected status confirm, got %s", s.Status)
	}

	// Second PostToolUse — all tools done, should transition to running.
	if err := handlePostToolUse(editInput); err != nil {
		t.Fatalf("PostToolUse Edit: %v", err)
	}

	reg, _ = loadRegistry()
	s = reg.findSession("parallel-sess")
	if s.PendingConfirm != 0 {
		t.Errorf("after 2 PostToolUse: expected PendingConfirm 0, got %d", s.PendingConfirm)
	}
	if s.Status != "running" {
		t.Errorf("after 2 PostToolUse: expected status running, got %s", s.Status)
	}
}
