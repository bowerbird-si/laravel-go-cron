package cron_test

import (
	"fmt"
	"time"

	cron "github.com/bowerbird-si/laravel-go-cron"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	expr, err := cron.Parse("0 9 * * MON-FRI")
	if err != nil {
		panic(err)
	}

	now := time.Date(2026, 6, 12, 10, 0, 0, 0, time.UTC) // Friday 10:00 UTC
	next, err := expr.NextRunDate(now)
	if err != nil {
		panic(err)
	}

	fmt.Println(expr.IsDue(now), next.Format(time.RFC3339))
	// Output: false 2026-06-15T09:00:00Z
}

func ExampleRegistry() {
	reg := cron.NewRegistry()
	if err := reg.RegisterAlias("@workday", "0 9 * * MON-FRI"); err != nil {
		panic(err)
	}

	expr, err := reg.Parse("@workday")
	if err != nil {
		panic(err)
	}
	fmt.Println(expr.Expression())
	// Output: 0 9 * * MON-FRI
}
