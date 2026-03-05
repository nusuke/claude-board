package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// version is set by goreleaser via -ldflags.
var version = "dev"

func main() {
	rootCmd := &cobra.Command{
		Use:           "claude-board",
		Short:         "Session management dashboard for Claude Code",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmdList()
		},
	}

	historyCmd := &cobra.Command{
		Use:   "history",
		Short: "Show recent prompt history",
		RunE: func(cmd *cobra.Command, args []string) error {
			n, _ := cmd.Flags().GetInt("n")
			return cmdHistory(n)
		},
	}
	historyCmd.Flags().IntP("n", "n", 20, "Number of entries to show")

	rootCmd.AddCommand(
		&cobra.Command{
			Use:   "resume [id-prefix]",
			Short: "Resume a Claude Code session (exec claude --resume)",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return cmdResume(args[0])
			},
		},
		&cobra.Command{
			Use:   "watch",
			Short: "Auto-refresh dashboard every 2 seconds",
			RunE: func(cmd *cobra.Command, args []string) error {
				return cmdWatch()
			},
		},
		&cobra.Command{
			Use:   "hook <event>",
			Short: "Handle Claude Code hook event",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return handleHook(args[0])
			},
		},
		&cobra.Command{
			Use:   "clear",
			Short: "Remove done / stale sessions",
			RunE: func(cmd *cobra.Command, args []string) error {
				return cmdClear()
			},
		},
		&cobra.Command{
			Use:   "rm <id>",
			Short: "Remove a specific session by ID prefix",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return cmdRm(args[0])
			},
		},
		&cobra.Command{
			Use:   "stats",
			Short: "Show prompt log statistics",
			RunE: func(cmd *cobra.Command, args []string) error {
				return cmdStats()
			},
		},
		&cobra.Command{
			Use:   "log-path",
			Short: "Print the prompt log file path",
			RunE: func(cmd *cobra.Command, args []string) error {
				fmt.Println(logPath())
				return nil
			},
		},
		historyCmd,
	)

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "claude-board: %s\n", err)
		os.Exit(1)
	}
}

func cmdList() error {
	reg, err := loadRegistry()
	if err != nil {
		return err
	}
	displayDashboard(reg)
	return nil
}

// watchAction represents a user command issued during watch mode.
type watchAction int

const (
	actionNone watchAction = iota
	actionClear
	actionReload
	actionHistory
	actionDeleteMode
	actionEsc
	actionUp
	actionDown
	actionEnter
)

func cmdWatch() error {
	const (
		spinnerInterval = 100 * time.Millisecond
		reloadInterval  = 2 * time.Second
		flashDuration   = 3 * time.Second
	)

	// Switch terminal to raw mode so we can read individual keystrokes.
	fd := int(os.Stdin.Fd())
	oldState, err := term.MakeRaw(fd)
	if err != nil {
		return fmt.Errorf("failed to set raw mode: %w", err)
	}
	restore := func() {
		term.Restore(fd, oldState) //nolint:errcheck
		fmt.Print("\033[?25h")     // show cursor
	}
	defer restore()

	// Hide cursor during watch mode.
	fmt.Print("\033[?25l")

	// Restore terminal on signal (defer won't run on signal exit).
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	go func() {
		<-sigCh
		restore()
		os.Exit(0)
	}()

	// Read keystrokes in a background goroutine.
	quit := make(chan struct{})
	actionCh := make(chan watchAction, 1)
	go func() {
		buf := make([]byte, 3)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				return
			}
			// Handle escape sequences (arrow keys: ESC [ A/B).
			if n == 3 && buf[0] == 0x1b && buf[1] == '[' {
				switch buf[2] {
				case 'A': // Up
					select {
					case actionCh <- actionUp:
					default:
					}
					continue
				case 'B': // Down
					select {
					case actionCh <- actionDown:
					default:
					}
					continue
				}
			}
			for i := 0; i < n; i++ {
				switch {
				case buf[i] == 'q' || buf[i] == 'Q' || buf[i] == 0x03: // q, Q, Ctrl-C
					close(quit)
					return
				case buf[i] == 0x1b: // Esc (standalone, not part of a sequence)
					select {
					case actionCh <- actionEsc:
					default:
					}
				case buf[i] == 0x0d || buf[i] == 0x0a: // Enter
					select {
					case actionCh <- actionEnter:
					default:
					}
				case buf[i] == 'k' || buf[i] == 'K':
					select {
					case actionCh <- actionUp:
					default:
					}
				case buf[i] == 'j' || buf[i] == 'J':
					select {
					case actionCh <- actionDown:
					default:
					}
				case buf[i] == 'c' || buf[i] == 'C':
					select {
					case actionCh <- actionClear:
					default:
					}
				case buf[i] == 'r' || buf[i] == 'R':
					select {
					case actionCh <- actionReload:
					default:
					}
				case buf[i] == 'h' || buf[i] == 'H':
					select {
					case actionCh <- actionHistory:
					default:
					}
				case buf[i] == 'd' || buf[i] == 'D':
					select {
					case actionCh <- actionDeleteMode:
					default:
					}
				}
			}
		}
	}()

	var reg *Registry
	lastReload := time.Time{}
	var flashMsg string
	var flashExpiry time.Time
	var showHistory bool
	var deleteMode bool
	cursor := 0

	for {
		select {
		case <-quit:
			return nil
		default:
		}

		// Process pending action.
		select {
		case act := <-actionCh:
			switch {
			case act == actionEsc:
				if deleteMode {
					deleteMode = false
				} else {
					return nil // quit
				}
			case act == actionUp:
				if cursor > 0 {
					cursor--
				}
			case act == actionDown:
				if reg != nil && cursor < len(reg.Sessions)-1 {
					cursor++
				}
			case act == actionEnter:
				if reg != nil && cursor < len(reg.Sessions) {
					if deleteMode {
						sid := reg.Sessions[cursor].SessionID
						short := sid
						if len(short) > 6 {
							short = short[:6]
						}
						if wErr := withRegistry(func(r *Registry) error {
							kept := make([]Session, 0, len(r.Sessions)-1)
							for i := range r.Sessions {
								if r.Sessions[i].SessionID != sid {
									kept = append(kept, r.Sessions[i])
								}
							}
							r.Sessions = kept
							return nil
						}); wErr == nil {
							flashMsg = fmt.Sprintf("removed %s", short)
						} else {
							flashMsg = fmt.Sprintf("rm error: %v", wErr)
						}
						flashExpiry = time.Now().Add(flashDuration)
						lastReload = time.Time{} // force reload
						deleteMode = false
					} else {
						s := &reg.Sessions[cursor]
						resumeCmd := fmt.Sprintf("cd %s && claude --resume %s", s.CWD, s.SessionID)
						if copyToClipboard(resumeCmd) == nil {
							short := s.SessionID
							if len(short) > 6 {
								short = short[:6]
							}
							flashMsg = fmt.Sprintf("copied resume %s", short)
						} else {
							flashMsg = "clipboard copy failed"
						}
						flashExpiry = time.Now().Add(flashDuration)
					}
				}
			case act == actionDeleteMode:
				if !deleteMode && reg != nil && len(reg.Sessions) > 0 {
					deleteMode = true
					showHistory = false
				}
			case act == actionClear:
				var removed int
				if wErr := withRegistry(func(r *Registry) error {
					removed = r.clearDone(24 * time.Hour)
					return nil
				}); wErr == nil {
					flashMsg = fmt.Sprintf("cleared %d session(s)", removed)
				} else {
					flashMsg = fmt.Sprintf("clear error: %v", wErr)
				}
				flashExpiry = time.Now().Add(flashDuration)
				lastReload = time.Time{} // force reload
			case act == actionReload:
				lastReload = time.Time{} // force reload
				flashMsg = "reloaded"
				flashExpiry = time.Now().Add(flashDuration)
			case act == actionHistory:
				showHistory = !showHistory
				deleteMode = false
			}
		default:
		}

		if time.Since(lastReload) >= reloadInterval {
			r, err := loadRegistry()
			if err != nil {
				return err
			}
			reg = r
			lastReload = time.Now()
		}

		// Clamp cursor to valid range after reload.
		if reg != nil && len(reg.Sessions) > 0 {
			if cursor >= len(reg.Sessions) {
				cursor = len(reg.Sessions) - 1
			}
		} else {
			cursor = 0
		}

		// Build the entire frame in a buffer, then write it in one shot to avoid flicker.
		var buf bytes.Buffer
		buf.WriteString("\033[H\033[J") // move home + clear

		if showHistory {
			entries, _ := loadLogTail(20)
			renderHistory(&buf, entries)
		} else {
			renderDashboard(&buf, reg, deleteMode, cursor)
		}

		// Flash message.
		if flashMsg != "" && time.Now().Before(flashExpiry) {
			fmt.Fprintf(&buf, " \033[33m%s\033[0m\n", flashMsg)
		} else {
			flashMsg = ""
			buf.WriteString("\n")
		}

		// Footer with key hints.
		if deleteMode {
			fmt.Fprintf(&buf, " \033[33m↑↓\033[0m\033[33m select  \033[0m\033[33mEnter\033[0m\033[33m remove  \033[0m\033[33mEsc\033[0m\033[33m cancel\033[0m")
		} else {
			fmt.Fprintf(&buf, " \033[2m↑↓\033[0m select  \033[2mEnter\033[0m resume  \033[2mc\033[0m clear  \033[2md\033[0m delete  \033[2mr\033[0m reload  \033[2mh\033[0m history  \033[2mq\033[0m quit")
		}

		buf.WriteTo(os.Stdout) //nolint:errcheck
		displayFrame.Add(1)
		time.Sleep(spinnerInterval)
	}
}

func cmdRm(prefix string) error {
	return withRegistry(func(reg *Registry) error {
		s := reg.findByPrefix(prefix)
		if s == nil {
			return fmt.Errorf("no unique session matching prefix %q", prefix)
		}
		id := s.SessionID
		kept := make([]Session, 0, len(reg.Sessions)-1)
		for i := range reg.Sessions {
			if reg.Sessions[i].SessionID != id {
				kept = append(kept, reg.Sessions[i])
			}
		}
		reg.Sessions = kept
		fmt.Printf("removed session %s\n", id[:6])
		return nil
	})
}

func cmdClear() error {
	var removed int
	err := withRegistry(func(reg *Registry) error {
		removed = reg.clearDone(24 * time.Hour)
		return nil
	})
	if err != nil {
		return err
	}
	fmt.Printf("removed %d session(s)\n", removed)
	return nil
}

func cmdHistory(n int) error {
	entries, err := loadLogTail(n)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	renderHistory(&buf, entries)
	buf.WriteTo(os.Stdout) //nolint:errcheck
	return nil
}

func cmdResume(prefix string) error {
	reg, err := loadRegistry()
	if err != nil {
		return err
	}
	s := reg.findByPrefix(prefix)
	if s == nil {
		return fmt.Errorf("no unique session matching prefix %q", prefix)
	}

	claudeBin, err := exec.LookPath("claude")
	if err != nil {
		return fmt.Errorf("claude not found in PATH: %w", err)
	}

	fmt.Printf("resuming session %s ...\n", s.SessionID[:min(6, len(s.SessionID))])
	return syscall.Exec(claudeBin, []string{"claude", "--resume", s.SessionID}, os.Environ())
}

// copyToClipboard copies text to the system clipboard using pbcopy (macOS).
func copyToClipboard(text string) error {
	cmd := exec.Command("pbcopy")
	cmd.Stdin = bytes.NewBufferString(text)
	return cmd.Run()
}
