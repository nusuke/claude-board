package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type HookInput struct {
	SessionID string          `json:"session_id"`
	CWD       string          `json:"cwd"`
	Prompt    string          `json:"prompt"`
	ToolName  string          `json:"tool_name"`
	ToolInput json.RawMessage `json:"tool_input"`
}

func readHookInput() (*HookInput, error) {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return nil, fmt.Errorf("reading stdin: %w", err)
	}
	var input HookInput
	if err := json.Unmarshal(data, &input); err != nil {
		return nil, fmt.Errorf("parsing JSON: %w", err)
	}
	if input.SessionID == "" {
		return nil, fmt.Errorf("session_id is required")
	}
	return &input, nil
}

func handleHook(event string) error {
	input, err := readHookInput()
	if err != nil {
		return err
	}

	switch event {
	case "SessionStart":
		return handleSessionStart(input)
	case "UserPromptSubmit":
		return handleUserPromptSubmit(input)
	case "PreToolUse":
		return handlePreToolUse(input)
	case "PostToolUse":
		return handlePostToolUse(input)
	case "Notification":
		return handleNotification(input)
	case "Stop":
		return handleStop(input)
	case "SessionEnd":
		return handleSessionEnd(input)
	default:
		return fmt.Errorf("unknown event: %s", event)
	}
}

func labelFromCWD(cwd string) string {
	if cwd == "" {
		return "(unknown)"
	}
	label := filepath.Base(cwd)
	if label == "" || label == "." {
		return cwd
	}
	return label
}

func handleSessionStart(input *HookInput) error {
	now := time.Now()
	label := labelFromCWD(input.CWD)
	title := formatTabTitle(input.SessionID, label)

	if err := setTabTitle(title); err != nil {
		fmt.Fprintf(os.Stderr, "claude-board: set tab title failed: %v\n", err)
	}

	return withRegistry(func(reg *Registry) error {
		if s := reg.findSession(input.SessionID); s != nil {
			// Archive existing session and create a new generation.
			s.Status = "done"
			s.LastActivity = now
			reg.Sessions = append(reg.Sessions, Session{
				SessionID:    input.SessionID,
				Label:        label,
				CWD:          input.CWD,
				Status:       "review",
				TabTitle:     title,
				StartedAt:    now,
				LastActivity: now,
				Generation:   s.Generation + 1,
			})
			return nil
		}
		reg.Sessions = append(reg.Sessions, Session{
			SessionID:    input.SessionID,
			Label:        label,
			CWD:          input.CWD,
			Status:       "review",
			TabTitle:     title,
			StartedAt:    now,
			LastActivity: now,
		})
		return nil
	})
}

func handleUserPromptSubmit(input *HookInput) error {
	now := time.Now()
	prompt := strings.TrimSpace(input.Prompt)

	// Append to prompt log (best-effort, don't block on failure).
	if prompt != "" {
		if err := appendLog(LogEntry{
			Timestamp: now,
			SessionID: input.SessionID,
			CWD:       input.CWD,
			Prompt:    prompt,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "claude-board: log write failed: %v\n", err)
		}
	}

	return withRegistry(func(reg *Registry) error {
		s := reg.findSession(input.SessionID)
		if s == nil {
			// Auto-register if not found.
			reg.Sessions = append(reg.Sessions, Session{
				SessionID:    input.SessionID,
				Label:        labelFromCWD(input.CWD),
				CWD:          input.CWD,
				Status:       "running",
				StartedAt:    now,
				LastActivity: now,
			})
			s = &reg.Sessions[len(reg.Sessions)-1]
		}

		s.Status = "running"
		s.PendingConfirm = 0
		s.LastActivity = now

		if prompt != "" {
			s.Label = truncateLabel(strings.Join(strings.Fields(prompt), " "), 50)
		}

		// Update tab title to reflect the current label.
		title := formatTabTitle(input.SessionID, s.Label)
		if err := setTabTitle(title); err != nil {
			fmt.Fprintf(os.Stderr, "claude-board: set tab title failed: %v\n", err)
		}
		s.TabTitle = title

		return nil
	})
}

func handleNotification(input *HookInput) error {
	now := time.Now()
	var session *Session
	err := withRegistry(func(reg *Registry) error {
		s := reg.findSession(input.SessionID)
		if s == nil {
			return nil
		}
		s.Status = "review"
		s.PendingConfirm = 0
		s.LastActivity = now
		// Copy for notification.
		cp := *s
		session = &cp
		return nil
	})
	if err != nil {
		return err
	}

	if session != nil {
		sendNotification(session.Label, session.CWD)
	}
	return nil
}

// confirmTools lists tool names that may require user confirmation.
// Tools not in this set (Agent, Read, Glob, Grep, etc.) are auto-allowed
// and should not flip the session status to "confirm".
var confirmTools = map[string]bool{
	"Bash":         true,
	"Write":        true,
	"Edit":         true,
	"NotebookEdit": true,
}

func needsConfirm(toolName string) bool {
	return confirmTools[toolName]
}

func handlePreToolUse(input *HookInput) error {
	now := time.Now()
	return withRegistry(func(reg *Registry) error {
		s := reg.findSession(input.SessionID)
		if s == nil {
			return nil
		}
		s.LastActivity = now
		if needsConfirm(input.ToolName) {
			s.PendingConfirm++
			s.Status = "confirm"
		}
		return nil
	})
}

func handlePostToolUse(input *HookInput) error {
	now := time.Now()
	return withRegistry(func(reg *Registry) error {
		s := reg.findSession(input.SessionID)
		if s == nil {
			return nil
		}
		s.LastActivity = now
		if needsConfirm(input.ToolName) {
			s.PendingConfirm--
			if s.PendingConfirm <= 0 {
				s.PendingConfirm = 0
				s.Status = "running"
			}
		}
		return nil
	})
}

func handleStop(input *HookInput) error {
	now := time.Now()
	return withRegistry(func(reg *Registry) error {
		s := reg.findSession(input.SessionID)
		if s == nil {
			return nil
		}
		s.Status = "review"
		s.PendingConfirm = 0
		s.LastActivity = now
		return nil
	})
}

func handleSessionEnd(input *HookInput) error {
	now := time.Now()
	return withRegistry(func(reg *Registry) error {
		s := reg.findSession(input.SessionID)
		if s == nil {
			return nil
		}
		s.Status = "done"
		s.PendingConfirm = 0
		s.LastActivity = now
		return nil
	})
}
