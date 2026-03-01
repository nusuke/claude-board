package main

import (
	"fmt"
	"os"
	"os/exec"
)

// tabTitleTag returns a short tag like "[cb:abcdef]" for the given session ID.
func tabTitleTag(sessionID string) string {
	id := sessionID
	if len(id) > 6 {
		id = id[:6]
	}
	return "[cb:" + id + "]"
}

// formatTabTitle returns a tab title like "[cb:abcdef] label".
func formatTabTitle(sessionID, label string) string {
	return tabTitleTag(sessionID) + " " + label
}

// setTabTitle writes an OSC 2 escape sequence to /dev/tty to set the terminal tab title.
// No-op if GHOSTTY_RESOURCES_DIR is not set (i.e. not running in Ghostty).
func setTabTitle(title string) error {
	if os.Getenv("GHOSTTY_RESOURCES_DIR") == "" {
		return nil
	}

	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("open /dev/tty: %w", err)
	}
	defer tty.Close()

	// OSC 2 ; <title> ST
	_, err = fmt.Fprintf(tty, "\033]2;%s\033\\", title)
	return err
}

// focusGhosttyTab uses AppleScript to find and click a Ghostty window menu item
// whose title contains the given tag string.
func focusGhosttyTab(tag string) error {
	script := fmt.Sprintf(`
tell application "Ghostty" to activate
tell application "System Events"
	tell process "Ghostty"
		set menuItems to every menu item of menu 1 of menu bar item "Window" of menu bar 1
		repeat with mi in menuItems
			if name of mi contains %s then
				click mi
				return
			end if
		end repeat
	end tell
end tell
error %s
`, appleScriptString(tag), appleScriptString("tab not found: "+tag))

	out, err := exec.Command("osascript", "-e", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("focus tab: %v: %s", err, out)
	}
	return nil
}
