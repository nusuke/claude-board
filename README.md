# claude-board

[![Test](https://github.com/nusuke/claude-board/actions/workflows/test.yml/badge.svg)](https://github.com/nusuke/claude-board/actions/workflows/test.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/nusuke/claude-board)](https://goreportcard.com/report/github.com/nusuke/claude-board)
[![Go Reference](https://pkg.go.dev/badge/github.com/nusuke/claude-board.svg)](https://pkg.go.dev/github.com/nusuke/claude-board)

A session management dashboard for [Claude Code](https://docs.anthropic.com/en/docs/claude-code).

When running multiple Claude Code sessions in parallel across terminals, **claude-board** gives you a single view of what each session is doing. Each session status is **color-coded** so you can instantly spot which sessions need your attention.

<p align="center">
  <img src="assets/demo.gif" alt="claude-board demo" width="600">
</p>

> **`done`** is dimmed, **`for review`** is green, and **`confirm`** blinks red — you never miss a session waiting for input.

## Features

- **Dashboard** — View status, label, cwd, and activity of all sessions at a glance
- **Watch mode** — Auto-refresh with animated braille spinners and color-coded statuses
- **Auto-labeling** — Labels are automatically generated from the latest prompt
- **Usage stats** — Aggregated prompt logs with per-project breakdowns and daily trends
- **Enhanced notifications** — macOS notifications include the session label and cwd
- **File locking** — Safe concurrent writes from multiple sessions

## Install

```bash
go install github.com/nusuke/claude-board@latest
```

Or build from source:

```bash
git clone https://github.com/nusuke/claude-board.git
cd claude-board
go install .
```

## Setup

Add the following hooks to `~/.claude/settings.json`:

```json
{
  "hooks": {
    "SessionStart": [
      {
        "matcher": "",
        "hooks": [
          { "type": "command", "command": "claude-board hook SessionStart" }
        ]
      }
    ],
    "UserPromptSubmit": [
      {
        "matcher": "",
        "hooks": [
          { "type": "command", "command": "claude-board hook UserPromptSubmit" }
        ]
      }
    ],
    "PreToolUse": [
      {
        "matcher": "",
        "hooks": [
          { "type": "command", "command": "claude-board hook PreToolUse" }
        ]
      }
    ],
    "PostToolUse": [
      {
        "matcher": "",
        "hooks": [
          { "type": "command", "command": "claude-board hook PostToolUse" }
        ]
      }
    ],
    "Notification": [
      {
        "matcher": "idle_prompt",
        "hooks": [
          { "type": "command", "command": "claude-board hook Notification" }
        ]
      }
    ],
    "Stop": [
      {
        "matcher": "",
        "hooks": [
          { "type": "command", "command": "claude-board hook Stop" }
        ]
      }
    ],
    "SessionEnd": [
      {
        "matcher": "",
        "hooks": [
          { "type": "command", "command": "claude-board hook SessionEnd" }
        ]
      }
    ]
  }
}
```

> **Note:** If you have an existing `Notification` hook (e.g. a direct `osascript` call), replace it with `claude-board hook Notification`. claude-board will handle sending the notification.

## Usage

```bash
# Show the dashboard (default command)
claude-board

# Auto-refresh every 2 seconds
claude-board watch

# Remove a specific session by ID prefix
claude-board rm a1b2

# Remove done / stale sessions
claude-board clear

# Show usage stats
claude-board stats

# Show recent prompt history (default: last 20)
claude-board history
claude-board history -n 50

# Focus a Ghostty tab by session ID prefix
claude-board focus a1b2

# Print the prompt log file path
claude-board log-path
```

## Session Status

Each session has a status with an animated braille spinner and ANSI colors:

| Icon | Status | Color | Meaning | Action needed? |
|------|--------|-------|---------|----------------|
| `⠋` | `running` | — | Claude is working (thinking, running tools) | No |
| `⠋` | `confirm` | Red (blinking) | Tool requires permission | **Yes** |
| `⠋` | `for review` | Green (blinking) | Claude finished, waiting for your input | **Yes** |
| `⠉` | `stale` | Dim | No activity for 30+ minutes (likely a ghost) | Clean up with `clear` or `rm` |
| `⣿` | `done` | Dim | Session ended normally | No |

In `watch` mode, all spinners animate. `confirm` blinks red and `for review` blinks green to draw your attention. `done` and `stale` sessions are dimmed (grayed out).

A `running` session that has had no hook events for 30 seconds is automatically shown as `for review`, since it likely finished and is waiting for your input. A `for review` session with no activity for 10 minutes is treated as `stale`.

Sessions become `stale` when their process was terminated without triggering any hook (e.g. closing a terminal tab). Use `claude-board clear` to remove them.

When `/clear` is used in Claude Code, the same session ID restarts as a new generation. The previous session is marked as `done` and the new one appears as a separate entry. `claude-board rm` removes all generations of a session at once.

## Stats

Aggregates prompt logs and shows usage trends. Prompts are automatically logged to `~/.config/claude-board/board-log.jsonl` via the `UserPromptSubmit` hook.

```bash
claude-board stats
```

```
Claude Board Stats (142 prompts)

By project:
  ~/workspace/project-a                     58 (40.8%)
  ~/workspace/project-b                     45 (31.7%)
  ~/workspace/claude-board                  39 (27.5%)

Last 7 days:
  2026-03-01 (Sat)  12
  2026-02-28 (Fri)  23
  2026-02-27 (Thu)  18
  ...

Recent prompts:
  16:00  ~/workspace/project-a              Implement login feature
  15:45  ~/workspace/project-b              Add tests for auth module
  ...
```

## Data

| File | Description |
|------|-------------|
| `~/.config/claude-board/board.json` | Session data |
| `~/.config/claude-board/board-log.jsonl` | Prompt logs |

## Requirements

- Go 1.26+
- macOS (notifications use `osascript`)

## License

MIT
