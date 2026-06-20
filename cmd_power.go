package main

import (
	"fmt"
	"strings"

	"svcctl/internal/power"
)

func runPower() error {
	snapshot, err := power.Capture()
	if err != nil {
		return err
	}

	fmt.Println("人类可读结论")
	for _, item := range snapshot.Items {
		fmt.Printf("[%s] %s\n", item.Severity, item.Title)
		if item.Human != "" {
			fmt.Printf("  %s\n", item.Human)
		}
		if item.Raw != "" {
			fmt.Printf("  原文: %s\n", item.Raw)
		}
	}

	fmt.Println()
	fmt.Println("原始输出: pmset -g assertions")
	fmt.Print(strings.TrimRight(snapshot.RawAssertions, "\n"))
	fmt.Println()

	if strings.TrimSpace(snapshot.RawSchedule) != "" {
		fmt.Println()
		fmt.Println("原始输出: pmset -g sched")
		fmt.Print(strings.TrimRight(snapshot.RawSchedule, "\n"))
		fmt.Println()
	}

	if strings.TrimSpace(snapshot.RawSettings) != "" {
		fmt.Println()
		fmt.Println("原始输出: pmset -g custom")
		fmt.Print(strings.TrimRight(snapshot.RawSettings, "\n"))
		fmt.Println()
	}
	return nil
}
