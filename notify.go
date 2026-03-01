package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func sendNotification(label, cwd string) {
	subtitle := label
	body := fmt.Sprintf("%s awaiting input", cwd)

	script := fmt.Sprintf(
		`display notification %s with title "Claude Code" subtitle %s sound name "Glass"`,
		appleScriptString(body),
		appleScriptString(subtitle),
	)

	if out, err := exec.Command("osascript", "-e", script).CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "claude-board: notification failed: %v: %s\n", err, out)
	}
}

// appleScriptString escapes a string for use in AppleScript.
func appleScriptString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return `"` + s + `"`
}
