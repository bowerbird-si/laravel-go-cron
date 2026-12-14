package cron_test

import (
	"errors"
	"testing"
	"time"

	cron "github.com/bowerbird-si/laravel-go-cron"
)

func TestCookbookScopedAliases(t *testing.T) {
	t.Parallel()

	reg := cron.NewRegistry()
	if err := reg.RegisterAlias("@billing_close", "0 18 LW * *"); err != nil {
		t.Fatalf("RegisterAlias failed: %v", err)
	}

	expr, err := reg.Parse("@billing_close")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	next, err := expr.NextRunDate(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("NextRunDate failed: %v", err)
	}
	if got := next.Format(time.RFC3339); got != "2026-02-27T18:00:00Z" {
		t.Errorf("got %s, want 2026-02-27T18:00:00Z", got)
	}
}

func TestCookbookDSTSpringForwardPreview(t *testing.T) {
	t.Parallel()

	expr, err := cron.Parse("0 1 * * 0")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	loc, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatalf("LoadLocation failed: %v", err)
	}

	start := time.Date(2021, 3, 20, 0, 0, 0, 0, loc)
	runs, err := expr.NextRunDates(3, start)
	if err != nil {
		t.Fatalf("NextRunDates failed: %v", err)
	}
	want := []string{
		"2021-03-21T01:00:00Z",
		"2021-03-28T02:00:00+01:00",
		"2021-04-04T01:00:00+01:00",
	}
	if len(runs) != len(want) {
		t.Fatalf("got %d runs, want %d", len(runs), len(want))
	}
	for i, w := range want {
		if got := runs[i].Format(time.RFC3339); got != w {
			t.Errorf("run[%d] = %s, want %s", i, got, w)
		}
	}
}

func TestGettingStartedErrorInspection(t *testing.T) {
	t.Parallel()

	_, err := cron.Parse("0 24 * * *")
	if !errors.Is(err, cron.ErrInvalidField) {
		t.Fatalf("err = %v, want ErrInvalidField", err)
	}
	var ce *cron.Error
	if !errors.As(err, &ce) || !ce.HasPosition || ce.Position != cron.Hour {
		t.Errorf("expected structured Error at Hour, got %+v", ce)
	}
}
