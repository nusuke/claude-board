package main

import "testing"

func TestTabTitleTag(t *testing.T) {
	tests := []struct {
		name      string
		sessionID string
		expected  string
	}{
		{"long ID truncated to 6", "abcdef123456", "[cb:abcdef]"},
		{"exact 6 chars", "abcdef", "[cb:abcdef]"},
		{"short ID used as-is", "abc", "[cb:abc]"},
		{"empty ID", "", "[cb:]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tabTitleTag(tt.sessionID)
			if got != tt.expected {
				t.Errorf("tabTitleTag(%q) = %q, want %q", tt.sessionID, got, tt.expected)
			}
		})
	}
}

func TestFormatTabTitle(t *testing.T) {
	tests := []struct {
		name      string
		sessionID string
		label     string
		expected  string
	}{
		{"normal", "abcdef123456", "my project", "[cb:abcdef] my project"},
		{"empty label", "abcdef123456", "", "[cb:abcdef] "},
		{"short ID", "abc", "hello", "[cb:abc] hello"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatTabTitle(tt.sessionID, tt.label)
			if got != tt.expected {
				t.Errorf("formatTabTitle(%q, %q) = %q, want %q", tt.sessionID, tt.label, got, tt.expected)
			}
		})
	}
}

func TestSetTabTitle_NoGhostty(t *testing.T) {
	t.Setenv("GHOSTTY_RESOURCES_DIR", "")

	err := setTabTitle("test title")
	if err != nil {
		t.Errorf("expected no-op when GHOSTTY_RESOURCES_DIR is unset, got error: %v", err)
	}
}
