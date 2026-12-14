package cron_test

import (
	"testing"
	"time"

	cron "github.com/bowerbird-si/laravel-go-cron"
)

func FuzzParseAndRunDate(f *testing.F) {
	seeds := []string{
		"* * * * *",
		"@daily",
		"@WEEKLY",
		"*/5 8-17 15W * MON-FRI",
		"0 20 L 6,12 ?",
		"0 10 LW * *",
		"* * * * 5#2",
		"* * * * 5L",
		"0-59/65 10 * * *",
		"0 0 30 2 *",
		"0 8 ? * ?",
		"1/10 * * * *",
		"* * 5W,L * *",
		"1,2,3,4,5 0 1 1 0",
		"invalid",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	ref := time.Date(2026, 3, 28, 1, 30, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, input string) {
		expr, err := cron.Parse(input, cron.WithMaxIterations(64))
		if err != nil {
			if cron.IsValid(input) {
				t.Fatalf("IsValid(%q) = true while Parse failed: %v", input, err)
			}
			return
		}
		// Canonical round-trip must always parse.
		if _, err := cron.Parse(expr.Expression()); err != nil {
			t.Fatalf("canonical %q failed to re-parse: %v", expr.Expression(), err)
		}
		_ = expr.IsDue(ref)
		_, _ = expr.NextRunDate(ref)
		_, _ = expr.PreviousRunDate(ref)
		_, _ = expr.MultipleRunDates(2, ref)
	})
}

func FuzzRegisterAlias(f *testing.F) {
	f.Add("@custom", "*/15 * * * *")
	f.Add("@daily", "* * * * *")
	f.Add("bad", "* * * * *")
	f.Add("@évery", "* * * * *")
	f.Add("@ok", "not a cron")

	f.Fuzz(func(t *testing.T, alias, expr string) {
		reg := cron.NewRegistry()
		err := reg.RegisterAlias(alias, expr)
		if err == nil {
			if !reg.SupportsAlias(alias) {
				t.Fatalf("registered alias %q not reported by SupportsAlias", alias)
			}
			if _, err := reg.Parse(alias); err != nil {
				t.Fatalf("registered alias %q failed to parse: %v", alias, err)
			}
		}
	})
}
