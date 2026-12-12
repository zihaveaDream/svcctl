package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"svcctl/internal/power"
)

func runPower() error {
	snapshot, err := power.Capture()
	if snapshot != nil {
		printPower(os.Stdout, snapshot)
	}
	return err
}

func printPower(w io.Writer, snapshot *power.Snapshot) {
	if len(snapshot.Items) > 0 {
		fmt.Fprintln(w, "人类可读结论")
		for _, item := range snapshot.Items {
			fmt.Fprintf(w, "[%s] %s\n", item.Severity, item.Title)
			if item.Human != "" {
				fmt.Fprintf(w, "  %s\n", item.Human)
			}
			if item.Raw != "" {
				fmt.Fprintf(w, "  原文: %s\n", item.Raw)
			}
		}

		fmt.Fprintln(w)
		fmt.Fprintln(w, "原始输出: pmset -g assertions")
		fmt.Fprint(w, strings.TrimRight(snapshot.RawAssertions, "\n"))
		fmt.Fprintln(w)
	}
	if snapshot.ScheduleErr != nil {
		fmt.Fprintln(w, snapshot.ScheduleErr)
	}
	if strings.TrimSpace(snapshot.RawSchedule) != "" {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "原始输出: pmset -g sched")
		fmt.Fprint(w, strings.TrimRight(snapshot.RawSchedule, "\n"))
		fmt.Fprintln(w)
	}

	if snapshot.SettingsErr != nil {
		fmt.Fprintln(w, snapshot.SettingsErr)
	}
	if strings.TrimSpace(snapshot.RawSettings) != "" {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "原始输出: pmset -g custom")
		fmt.Fprint(w, strings.TrimRight(snapshot.RawSettings, "\n"))
		fmt.Fprintln(w)
	}
}
