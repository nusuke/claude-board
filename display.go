package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mattn/go-runewidth"
	"golang.org/x/term"
)

const staleThreshold = 90 * time.Minute
const reviewTimeout = 10 * time.Minute
const idleReviewThreshold = 30 * time.Second

// Braille spinner frames (pnpm-style).
var spinnerFrames = [10]string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// Stale animation: horizontal line descending through braille cell.
var staleFrames = [4]string{"⠉", "⠒", "⠤", "⣀"}

// displayFrame is incremented by watch mode to animate waiting status.
var displayFrame atomic.Int64

func displayDashboard(reg *Registry) {
	var buf bytes.Buffer
	renderDashboard(&buf, reg, false, -1)
	buf.WriteTo(os.Stdout) //nolint:errcheck
}

func renderDashboard(w *bytes.Buffer, reg *Registry, deleteMode bool, cursor int) {
	sessions := reg.Sessions
	if len(sessions) == 0 {
		renderWelcome(w)
		return
	}

	const (
		colID     = 8
		colStatus = 12
		colCWD    = 20
		colLast   = 8
	)

	tw := termWidth()

	// Responsive layout: hide columns when terminal is narrow.
	// Thresholds chosen so the PROMPT column gets at least 20 chars.
	showCWD := tw >= 80
	showLast := tw >= 60

	fixedWidth := 1 + colID + 1 + colStatus + 1 // " ID STATUS PROMPT"
	if showCWD {
		fixedWidth += 1 + colCWD // " CWD"
	}
	if showLast {
		fixedWidth += 1 + colLast // " LAST"
	}
	colLabel := max(tw-fixedWidth, 16)

	sessionCount := fmt.Sprintf("%d sessions", len(sessions))
	headerGap := max(tw-12-len(sessionCount), 1)
	fmt.Fprintf(w, "Claude Board%s%s\n",
		strings.Repeat(" ", headerGap),
		sessionCount)

	header := fmt.Sprintf(" %s %s %s",
		padRight("ID", colID),
		padRight("STATUS", colStatus),
		padRight("PROMPT", colLabel),
	)
	if showCWD {
		header += " " + padRight("CWD", colCWD)
	}
	if showLast {
		header += " " + padRight("LAST", colLast)
	}
	fmt.Fprintln(w, header)

	now := time.Now()

	for i := range sessions {
		s := &sessions[i]
		selected := i == cursor

		id := s.SessionID
		if len(id) > 6 {
			id = id[:6]
		}

		displayStatus := s.Status
		inactive := now.Sub(s.LastActivity)
		switch {
		case s.Status == "review" && inactive > reviewTimeout:
			displayStatus = "stale"
		case s.Status == "running" && inactive > idleReviewThreshold:
			// If no hook events for a while, the session is likely waiting for user review.
			displayStatus = "review"
		case s.Status != "done" && s.Status != "review" && inactive > staleThreshold:
			displayStatus = "stale"
		}

		frame := int(displayFrame.Load())
		var icon string
		var displayLabel string
		var statusColor string // ANSI color prefix for the status column
		switch displayStatus {
		case "running":
			icon = spinnerFrames[frame%len(spinnerFrames)]
			displayLabel = "running"
		case "confirm":
			icon = spinnerFrames[frame%len(spinnerFrames)]
			displayLabel = "confirm"
			// Blink: alternate between bright red and dim red.
			if frame/5%2 == 0 {
				statusColor = "\033[31m" // red
			} else {
				statusColor = "\033[2;31m" // dim red
			}
		case "review":
			icon = spinnerFrames[frame%len(spinnerFrames)]
			displayLabel = "for review"
			// Blink: alternate between bright green and dim green.
			if frame/5%2 == 0 {
				statusColor = "\033[32m" // green
			} else {
				statusColor = "\033[2;32m" // dim green
			}
		case "stale":
			icon = staleFrames[frame%len(staleFrames)]
			displayLabel = "stale"
		default: // "done"
			icon = "⣿"
			displayLabel = displayStatus
		}
		status := padRight(icon+" "+displayLabel, colStatus)
		if statusColor != "" {
			status = statusColor + status + "\033[0m"
		}

		label := s.Label

		prefix := " "
		if selected {
			prefix = ">"
		}
		line := fmt.Sprintf("%s%s %s %s",
			prefix,
			padRight(id, colID),
			status,
			padRight(label, colLabel),
		)
		if showCWD {
			line += " " + padRight(shortenCWD(shortenHome(s.CWD), colCWD), colCWD)
		}
		if showLast {
			line += " " + padRight(relativeTime(now.Sub(s.LastActivity)), colLast)
		}
		if selected {
			// Reverse video for selected row.
			line = "\033[7m" + line + "\033[0m"
		} else if displayStatus == "done" || displayStatus == "stale" {
			line = "\033[2m" + line + "\033[0m" // dim (gray out)
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintln(w)
}

func padRight(s string, width int) string {
	w := runewidth.StringWidth(s)
	if w >= width {
		return runewidth.Truncate(s, width, "…")
	}
	return s + strings.Repeat(" ", width-w)
}

// shortenCWD shortens a path by replacing middle segments with "…" if it exceeds maxWidth.
func shortenCWD(path string, maxWidth int) string {
	if runewidth.StringWidth(path) <= maxWidth {
		return path
	}

	parts := strings.Split(path, "/")
	if len(parts) <= 2 {
		return path
	}

	// For absolute paths, parts[0] is "" and parts[1] is the first real segment.
	// Use the first real segment as head in that case.
	head := parts[0]
	if head == "" && len(parts) > 2 {
		head = "/" + parts[1]
	}
	tail := parts[len(parts)-1]

	short := head + "/…/" + tail
	if runewidth.StringWidth(short) <= maxWidth {
		return short
	}

	// Tail is too long; truncate it from the right.
	return runewidth.Truncate(short, maxWidth, "…")
}

func shortenHome(path string) string {
	home, err := os.UserHomeDir()
	if err == nil && strings.HasPrefix(path, home) {
		return "~" + path[len(home):]
	}
	return path
}

func renderWelcome(w *bytes.Buffer) {
	entries, _ := loadLog()
	var todayCount int
	if len(entries) > 0 {
		now := time.Now()
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		for _, e := range entries {
			if !e.Timestamp.In(now.Location()).Before(today) {
				todayCount++
			}
		}
	}

	stats := ""
	if len(entries) > 0 {
		stats = fmt.Sprintf("  %d prompts (today %d)", len(entries), todayCount)
	}
	fmt.Fprintf(w, "  \033[2m/\\\033[0m  Claude Board — No active sessions%s\n", stats)
}

func termWidth() int {
	w, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 {
		return 80
	}
	return w
}

func renderHistory(w *bytes.Buffer, entries []LogEntry) {
	if len(entries) == 0 {
		fmt.Fprintln(w, "  No prompt history.")
		return
	}

	const (
		colTime = 8
		colCWD  = 30
	)

	tw := termWidth()
	fixedWidth := 1 + colTime + 1 + colCWD + 1 // " TIME CWD PROMPT"
	colPrompt := max(tw-fixedWidth, 20)

	fmt.Fprintf(w, " %s %s %s\n",
		padRight("TIME", colTime),
		padRight("CWD", colCWD),
		padRight("PROMPT", colPrompt),
	)

	// Show newest first.
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		t := e.Timestamp.Local().Format("15:04")
		cwd := shortenCWD(shortenHome(e.CWD), colCWD)
		prompt := e.Prompt

		fmt.Fprintf(w, " %s %s %s\n",
			padRight(t, colTime),
			padRight(cwd, colCWD),
			padRight(prompt, colPrompt),
		)
	}
}

func relativeTime(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}
