package main

import (
	"fmt"
	"sort"
	"time"
)

func cmdStats() error {
	entries, err := loadLog()
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		fmt.Println("No prompt logs yet.")
		return nil
	}

	fmt.Printf("Claude Board Stats (%d prompts)\n", len(entries))

	printProjectStats(entries)
	printDailyStats(entries)
	printRecentPrompts(entries)

	return nil
}

type projectCount struct {
	cwd   string
	count int
}

func printProjectStats(entries []LogEntry) {
	counts := map[string]int{}
	for _, e := range entries {
		counts[shortenHome(e.CWD)]++
	}

	sorted := make([]projectCount, 0, len(counts))
	for cwd, c := range counts {
		sorted = append(sorted, projectCount{cwd, c})
	}
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].count > sorted[j].count
	})

	fmt.Println("\nBy project:")
	limit := 10
	if len(sorted) < limit {
		limit = len(sorted)
	}
	for _, pc := range sorted[:limit] {
		pct := float64(pc.count) / float64(len(entries)) * 100
		fmt.Printf("  %-40s %4d (%4.1f%%)\n", pc.cwd, pc.count, pct)
	}
}

func printDailyStats(entries []LogEntry) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	days := make([]time.Time, 7)
	counts := make([]int, 7)
	for i := range days {
		days[i] = today.AddDate(0, 0, -i)
	}

	for _, e := range entries {
		local := e.Timestamp.In(now.Location())
		d := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, now.Location())
		for i, day := range days {
			if d.Equal(day) {
				counts[i]++
				break
			}
		}
	}

	weekdays := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

	fmt.Println("\nLast 7 days:")
	for i, day := range days {
		wd := weekdays[day.Weekday()]
		fmt.Printf("  %s (%s)  %d\n", day.Format("2006-01-02"), wd, counts[i])
	}
}

func printRecentPrompts(entries []LogEntry) {
	fmt.Println("\nRecent prompts:")
	start := 0
	if len(entries) > 10 {
		start = len(entries) - 10
	}
	// Show newest first.
	for i := len(entries) - 1; i >= start; i-- {
		e := entries[i]
		t := e.Timestamp.Local().Format("15:04")
		cwd := shortenHome(e.CWD)
		prompt := truncateLabel(e.Prompt, 50)
		fmt.Printf("  %s  %-30s  %s\n", t, cwd, prompt)
	}
}
