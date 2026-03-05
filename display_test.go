package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mattn/go-runewidth"
)

func TestPadRight(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		width     int
		wantWidth int
		contains  string
	}{
		{"pads short string", "hi", 10, 10, "hi"},
		{"truncates long string", "hello world", 5, 5, ""},
		{"exact width unchanged", "hello", 5, 5, "hello"},
		{"empty string padded", "", 5, 5, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := padRight(tt.input, tt.width)
			gotWidth := runewidth.StringWidth(got)
			if gotWidth != tt.wantWidth {
				t.Errorf("padRight(%q, %d) display width = %d, want %d", tt.input, tt.width, gotWidth, tt.wantWidth)
			}
			if tt.contains != "" && !strings.Contains(got, tt.contains) {
				t.Errorf("padRight(%q, %d) = %q, expected to contain %q", tt.input, tt.width, got, tt.contains)
			}
		})
	}
}

func TestShortenHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("cannot determine home dir")
	}

	tests := []struct {
		name     string
		path     string
		expected string
	}{
		{"shortens home path", home + "/projects/foo", "~/projects/foo"},
		{"home itself", home, "~"},
		{"non-home path unchanged", "/tmp/foo", "/tmp/foo"},
		{"empty path", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shortenHome(tt.path)
			if got != tt.expected {
				t.Errorf("shortenHome(%q) = %q, want %q", tt.path, got, tt.expected)
			}
		})
	}
}

func TestRelativeTime(t *testing.T) {
	tests := []struct {
		name     string
		duration time.Duration
		expected string
	}{
		{"seconds", 30 * time.Second, "30s ago"},
		{"zero", 0, "0s ago"},
		{"minutes", 5 * time.Minute, "5m ago"},
		{"hours", 3 * time.Hour, "3h ago"},
		{"days", 48 * time.Hour, "2d ago"},
		{"just under a minute", 59 * time.Second, "59s ago"},
		{"exactly one minute", time.Minute, "1m ago"},
		{"exactly one hour", time.Hour, "1h ago"},
		{"exactly one day", 24 * time.Hour, "1d ago"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := relativeTime(tt.duration)
			if got != tt.expected {
				t.Errorf("relativeTime(%v) = %q, want %q", tt.duration, got, tt.expected)
			}
		})
	}
}

func TestShortenCWD(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		maxWidth int
		expected string
	}{
		{"within limit", "~/projects/foo", 30, "~/projects/foo"},
		{"exact limit", "~/projects/foo", 14, "~/projects/foo"},
		{"mid ellipsis", "~/src/github.com/user/my-project", 30, "~/…/my-project"},
		{"absolute path", "/usr/local/share/deep/path/project", 20, "/usr/…/project"},
		{"tail too long", "~/src/github.com/user/very-long-project-name-here", 20, "~/…/very-long-proje…"},
		{"two segments only", "~/foo", 3, "~/foo"},
		{"empty path", "", 30, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shortenCWD(tt.path, tt.maxWidth)
			if got != tt.expected {
				t.Errorf("shortenCWD(%q, %d) = %q, want %q", tt.path, tt.maxWidth, got, tt.expected)
			}
		})
	}
}

func TestRenderWelcome(t *testing.T) {
	var buf bytes.Buffer
	renderWelcome(&buf)
	output := buf.String()

	keywords := []string{"Claude Board", "No active sessions"}
	for _, kw := range keywords {
		if !strings.Contains(output, kw) {
			t.Errorf("renderWelcome() output missing keyword %q", kw)
		}
	}
}

func TestDisplayDashboard(t *testing.T) {
	t.Run("no sessions", func(t *testing.T) {
		reg := &Registry{}
		var buf bytes.Buffer
		renderDashboard(&buf, reg, false, -1)
		if !strings.Contains(buf.String(), "No active sessions") {
			t.Error("expected welcome message for empty registry")
		}
	})

	t.Run("with sessions", func(t *testing.T) {
		now := time.Now()
		reg := &Registry{
			Sessions: []Session{
				{
					SessionID:    "abcdef123456",
					Label:        "my project",
					CWD:          "/tmp/test",
					Status:       "running",
					StartedAt:    now,
					LastActivity: now,
				},
				{
					SessionID:    "xyz789000000",
					Label:        "another",
					CWD:          "/home/user/work",
					Status:       "done",
					StartedAt:    now.Add(-time.Hour),
					LastActivity: now.Add(-10 * time.Minute),
				},
			},
		}
		var buf bytes.Buffer
		renderDashboard(&buf, reg, false, -1)
		output := buf.String()
		if !strings.Contains(output, "abcdef") {
			t.Error("expected session ID abcdef in output")
		}
		if !strings.Contains(output, "my project") {
			t.Error("expected label 'my project' in output")
		}
		if !strings.Contains(output, "2 sessions") {
			t.Error("expected '2 sessions' in output")
		}
	})
}

func TestRenderHistory(t *testing.T) {
	t.Run("empty entries", func(t *testing.T) {
		var buf bytes.Buffer
		renderHistory(&buf, nil)
		output := buf.String()
		if !strings.Contains(output, "No prompt history") {
			t.Error("expected 'No prompt history' for empty entries")
		}
	})

	t.Run("multiple entries shown newest first", func(t *testing.T) {
		now := time.Now()
		entries := []LogEntry{
			{Timestamp: now.Add(-2 * time.Hour), CWD: "/home/user/project-a", Prompt: "First prompt"},
			{Timestamp: now.Add(-1 * time.Hour), CWD: "/home/user/project-b", Prompt: "Second prompt"},
			{Timestamp: now, CWD: "/home/user/project-c", Prompt: "Third prompt"},
		}
		var buf bytes.Buffer
		renderHistory(&buf, entries)
		output := buf.String()

		if !strings.Contains(output, "TIME") {
			t.Error("expected header with TIME column")
		}
		if !strings.Contains(output, "First prompt") {
			t.Error("expected 'First prompt' in output")
		}
		if !strings.Contains(output, "Third prompt") {
			t.Error("expected 'Third prompt' in output")
		}

		// Verify newest first ordering.
		thirdIdx := strings.Index(output, "Third prompt")
		firstIdx := strings.Index(output, "First prompt")
		if thirdIdx > firstIdx {
			t.Error("expected newest entry (Third prompt) to appear before oldest (First prompt)")
		}
	})
}

func TestRenderDashboardDisplayStatus(t *testing.T) {
	now := time.Now()

	t.Run("running session shown as running", func(t *testing.T) {
		reg := &Registry{
			Sessions: []Session{{
				SessionID:    "running-sess",
				Status:       "running",
				LastActivity: now,
			}},
		}
		var buf bytes.Buffer
		renderDashboard(&buf, reg, false, -1)
		if !strings.Contains(buf.String(), "running") {
			t.Error("expected running session to display as 'running'")
		}
	})

	t.Run("confirm session shown as confirm", func(t *testing.T) {
		reg := &Registry{
			Sessions: []Session{{
				SessionID:    "confirm-sess",
				Status:       "confirm",
				LastActivity: now,
			}},
		}
		var buf bytes.Buffer
		renderDashboard(&buf, reg, false, -1)
		if !strings.Contains(buf.String(), "confirm") {
			t.Error("expected confirm session to display as 'confirm'")
		}
	})

	t.Run("review session shown as for review", func(t *testing.T) {
		reg := &Registry{
			Sessions: []Session{{
				SessionID:    "review-sess",
				Status:       "review",
				LastActivity: now,
			}},
		}
		var buf bytes.Buffer
		renderDashboard(&buf, reg, false, -1)
		if !strings.Contains(buf.String(), "for review") {
			t.Error("expected review session to display as 'for review'")
		}
	})

	t.Run("idle running session inferred as review", func(t *testing.T) {
		reg := &Registry{
			Sessions: []Session{{
				SessionID:    "idle-sess",
				Status:       "running",
				LastActivity: now.Add(-35 * time.Second),
			}},
		}
		var buf bytes.Buffer
		renderDashboard(&buf, reg, false, -1)
		if !strings.Contains(buf.String(), "for review") {
			t.Error("expected idle running session to display as 'for review'")
		}
	})

	t.Run("stale session shown as stale", func(t *testing.T) {
		reg := &Registry{
			Sessions: []Session{{
				SessionID:    "stale-sess",
				Status:       "running",
				LastActivity: now.Add(-91 * time.Minute),
			}},
		}
		var buf bytes.Buffer
		renderDashboard(&buf, reg, false, -1)
		if !strings.Contains(buf.String(), "stale") {
			t.Error("expected stale session to display as 'stale'")
		}
	})

	t.Run("expired review session shown as stale", func(t *testing.T) {
		reg := &Registry{
			Sessions: []Session{{
				SessionID:    "expired-review",
				Status:       "review",
				LastActivity: now.Add(-11 * time.Minute),
			}},
		}
		var buf bytes.Buffer
		renderDashboard(&buf, reg, false, -1)
		if !strings.Contains(buf.String(), "stale") {
			t.Error("expected expired review session to display as 'stale'")
		}
	})
}
