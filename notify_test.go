package main

import "testing"

func TestAppleScriptString(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"simple string", "hello", `"hello"`},
		{"with double quotes", `say "hi"`, `"say \"hi\""`},
		{"with backslash", `path\to\file`, `"path\\to\\file"`},
		{"with both", `"quoted\path"`, `"\"quoted\\path\""`},
		{"empty string", "", `""`},
		{"with newline", "line1\nline2", `"line1 line2"`},
		{"with carriage return", "line1\rline2", `"line1 line2"`},
		{"with crlf", "line1\r\nline2", `"line1  line2"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := appleScriptString(tt.input)
			if got != tt.expected {
				t.Errorf("appleScriptString(%q) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}
