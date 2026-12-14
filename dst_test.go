package cron_test

import (
	"testing"
	"time"

	cron "github.com/bowerbird-si/laravel-go-cron"
)

func mustExactTime(t *testing.T, s string, loc *time.Location) time.Time {
	t.Helper()
	ts, err := time.Parse("2006-01-02 15:04-07:00", s)
	if err != nil {
		t.Fatalf("parse exact time %q: %v", s, err)
	}
	inLoc := ts.In(loc)
	if got := inLoc.Format("2006-01-02 15:04-07:00"); got != s {
		t.Fatalf("exact time mismatch: parsed %q -> %q in %s", s, got, loc)
	}
	return inLoc
}

func assertExactTime(t *testing.T, label string, got, want time.Time) {
	t.Helper()
	if !got.Equal(want) || got.Format("2006-01-02 15:04-07:00") != want.Format("2006-01-02 15:04-07:00") {
		t.Errorf("%s: got %s (unix=%d), want %s (unix=%d)",
			label,
			got.Format("2006-01-02 15:04-07:00"), got.Unix(),
			want.Format("2006-01-02 15:04-07:00"), want.Unix(),
		)
	}
}

func TestDSTIssue111And112(t *testing.T) {
	t.Parallel()

	// Issue #111: Europe/London spring-forward on 2021-03-28 (01:00 skipped -> 02:00+01:00)
	london := mustLoadLocation(t, "Europe/London")
	expr111, _ := cron.Parse("0 1 * * 0")
	want111 := mustExactTime(t, "2021-03-28 02:00+01:00", london)

	cur1 := mustParseTime(t, "2006-01-02 15:04:05", "2021-03-28 14:55:03", london)
	got1, err := expr111.PreviousRunDate(cur1, cron.WithTimezone("Europe/London"))
	if err != nil {
		t.Fatalf("issue 111 prev 1 failed: %v", err)
	}
	assertExactTime(t, "issue 111 prev 1", got1, want111)

	cur2 := mustExactTime(t, "2021-04-21 00:00+01:00", london)
	got2, err := expr111.PreviousRunDate(cur2, cron.WithNth(3), cron.WithAllowCurrent(true), cron.WithTimezone("Europe/London"))
	if err != nil {
		t.Fatalf("issue 111 prev 2 failed: %v", err)
	}
	assertExactTime(t, "issue 111 prev 2", got2, want111)

	// Issue #112: America/Winnipeg spring-forward on 2021-03-14 (02:00 skipped -> 03:00-05:00)
	winnipeg := mustLoadLocation(t, "America/Winnipeg")
	expr112, _ := cron.Parse("15 2 * * 0")
	got112, err := expr112.NextRunDate(mustExactTime(t, "2021-03-08 08:15-06:00", winnipeg))
	if err != nil {
		t.Fatalf("issue 112 next failed: %v", err)
	}
	assertExactTime(t, "issue 112 next", got112, mustExactTime(t, "2021-03-14 03:15-05:00", winnipeg))
}

func TestDSTHalfHourLordHowe(t *testing.T) {
	t.Parallel()

	// Issue #222: Australia/Lord_Howe moves forward 30 min on 2026-10-04 (02:00+10:30 -> 02:30+11:00)
	lh := mustLoadLocation(t, "Australia/Lord_Howe")
	expr30, _ := cron.Parse("30 2 * * *")

	got, err := expr30.PreviousRunDate(mustExactTime(t, "2026-10-04 01:59+10:30", lh), cron.WithAllowCurrent(true))
	if err != nil {
		t.Fatalf("Lord_Howe prev before gap failed: %v", err)
	}
	assertExactTime(t, "Lord_Howe prev before gap", got, mustExactTime(t, "2026-10-03 02:30+10:30", lh))

	wantAfter := mustExactTime(t, "2026-10-04 02:30+11:00", lh)
	for _, s := range []string{"2026-10-04 02:31+11:00", "2026-10-04 03:00+11:00", "2026-10-04 23:00+11:00", "2026-10-05 02:29+11:00"} {
		got, err := expr30.PreviousRunDate(mustExactTime(t, s, lh), cron.WithAllowCurrent(true))
		if err != nil {
			t.Fatalf("Lord_Howe prev %s failed: %v", s, err)
		}
		assertExactTime(t, "Lord_Howe prev "+s, got, wantAfter)
	}

	expr0, _ := cron.Parse("0 2 * * *")
	got, err = expr0.PreviousRunDate(mustExactTime(t, "2026-10-04 03:00+11:00", lh), cron.WithAllowCurrent(true))
	if err != nil {
		t.Fatalf("Lord_Howe 0 2 prev failed: %v", err)
	}
	assertExactTime(t, "Lord_Howe 0 2 prev", got, mustExactTime(t, "2026-10-03 02:00+10:30", lh))

	// Half-hour offset change next run dates (spring forward + fall back)
	nextCases := []struct {
		expr    string
		current string
		want    string
	}{
		{"15 1 * * *", "2026-10-04 01:18+10:30", "2026-10-05 01:15+11:00"},
		{"0 * * * *", "2026-10-04 01:04+10:30", "2026-10-04 03:00+11:00"},
		{"0,30 1,2 * * *", "2026-10-04 01:32+10:30", "2026-10-04 02:30+11:00"},
		{"15 1 * * *", "2026-04-05 01:20+11:00", "2026-04-06 01:15+10:30"},
		{"0 * * * *", "2026-04-05 01:06+11:00", "2026-04-05 02:00+10:30"},
		{"0,30 1,2 * * *", "2026-04-05 01:34+11:00", "2026-04-05 01:30+10:30"},
	}
	for _, tc := range nextCases {
		e, _ := cron.Parse(tc.expr)
		got, err := e.NextRunDate(mustExactTime(t, tc.current, lh))
		if err != nil {
			t.Fatalf("Lord_Howe next %q from %s failed: %v", tc.expr, tc.current, err)
		}
		assertExactTime(t, "Lord_Howe next "+tc.expr+" "+tc.current, got, mustExactTime(t, tc.want, lh))
	}
}

func TestDSTLondonSpringForwardNextAndPrev(t *testing.T) {
	t.Parallel()

	london := mustLoadLocation(t, "Europe/London")
	expr, _ := cron.Parse("0 1 * * 0")

	nextCases := []struct {
		cur   string
		allow bool
		want  string
	}{
		{"2021-03-21 00:00+00:00", false, "2021-03-21 01:00+00:00"},
		{"2021-03-21 02:00+00:00", false, "2021-03-28 02:00+01:00"},
		{"2021-03-28 00:00+00:00", false, "2021-03-28 02:00+01:00"},
		{"2021-03-28 02:00+01:00", true, "2021-03-28 02:00+01:00"},
		{"2021-03-28 02:00+01:00", false, "2021-04-04 01:00+01:00"},
		{"2021-03-28 02:05+01:00", false, "2021-04-04 01:00+01:00"},
	}
	for _, tc := range nextCases {
		got, err := expr.NextRunDate(mustExactTime(t, tc.cur, london), cron.WithAllowCurrent(tc.allow))
		if err != nil {
			t.Fatalf("London next %s failed: %v", tc.cur, err)
		}
		assertExactTime(t, "London next "+tc.cur, got, mustExactTime(t, tc.want, london))
	}

	prevCases := []struct {
		cur   string
		allow bool
		want  string
	}{
		{"2021-04-04 02:00+01:00", false, "2021-04-04 01:00+01:00"},
		{"2021-04-04 00:00+01:00", false, "2021-03-28 02:00+01:00"},
		{"2021-03-28 03:00+01:00", false, "2021-03-28 02:00+01:00"},
		{"2021-03-28 02:00+01:00", false, "2021-03-21 01:00+00:00"},
		{"2021-03-28 03:00+01:00", true, "2021-03-28 02:00+01:00"},
		{"2021-03-28 00:00+00:00", false, "2021-03-21 01:00+00:00"},
	}
	for _, tc := range prevCases {
		got, err := expr.PreviousRunDate(mustExactTime(t, tc.cur, london), cron.WithAllowCurrent(tc.allow))
		if err != nil {
			t.Fatalf("London prev %s failed: %v", tc.cur, err)
		}
		assertExactTime(t, "London prev "+tc.cur, got, mustExactTime(t, tc.want, london))
	}
}

func TestDSTMultipleRunDatesMatrix(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		expr     string
		tz       string
		fwdStart string
		bwdStart string
		expected []string
	}{
		{
			name:     "fixed hour before turnover point",
			expr:     "0 1 * * 0",
			tz:       "Europe/London",
			fwdStart: "2021-03-13 00:00+00:00",
			bwdStart: "2021-04-12 00:00+01:00",
			expected: []string{
				"2021-03-14 01:00+00:00",
				"2021-03-21 01:00+00:00",
				"2021-03-28 02:00+01:00",
				"2021-04-04 01:00+01:00",
				"2021-04-11 01:00+01:00",
			},
		},
		{
			name:     "fixed hour while DST starting (#154)",
			expr:     "30 07 * * *",
			tz:       "America/New_York",
			fwdStart: "2023-03-10 08:00-05:00",
			bwdStart: "2023-03-13 08:00-04:00",
			expected: []string{
				"2023-03-11 07:30-05:00",
				"2023-03-12 07:30-04:00",
				"2023-03-13 07:30-04:00",
			},
		},
		{
			name:     "fixed hour while DST starting (#202)",
			expr:     "0 10 * * *",
			tz:       "America/Chicago",
			fwdStart: "2025-03-08 09:00-06:00",
			bwdStart: "2025-03-10 11:00-05:00",
			expected: []string{
				"2025-03-08 10:00-06:00",
				"2025-03-09 10:00-05:00",
				"2025-03-10 10:00-05:00",
			},
		},
		{
			name:     "fixed hour while DST ending",
			expr:     "0 10 * * *",
			tz:       "America/Chicago",
			fwdStart: "2025-11-01 09:00-05:00",
			bwdStart: "2025-11-03 11:00-06:00",
			expected: []string{
				"2025-11-01 10:00-05:00",
				"2025-11-02 10:00-06:00",
				"2025-11-03 10:00-06:00",
			},
		},
		{
			name:     "every hour while DST starting",
			expr:     "30 */1 * * *",
			tz:       "America/Chicago",
			fwdStart: "2025-03-09 00:00-06:00",
			bwdStart: "2025-03-09 05:00-05:00",
			expected: []string{
				"2025-03-09 00:30-06:00",
				"2025-03-09 01:30-06:00",
				"2025-03-09 03:30-05:00",
				"2025-03-09 04:30-05:00",
			},
		},
		{
			name:     "every hour while DST ending",
			expr:     "30 */1 * * *",
			tz:       "America/Chicago",
			fwdStart: "2025-11-02 00:00-05:00",
			bwdStart: "2025-11-02 03:00-06:00",
			expected: []string{
				"2025-11-02 00:30-05:00",
				"2025-11-02 01:30-05:00",
				"2025-11-02 01:30-06:00",
				"2025-11-02 02:30-06:00",
			},
		},
		{
			name:     "fixed time inside DST transition hour",
			expr:     "30 2 * * *",
			tz:       "America/Chicago",
			fwdStart: "2025-03-08 01:30-06:00",
			bwdStart: "2025-03-10 11:00-05:00",
			expected: []string{
				"2025-03-08 02:30-06:00",
				"2025-03-09 03:30-05:00",
				"2025-03-10 02:30-05:00",
			},
		},
		{
			name:     "every other hour London spring forward",
			expr:     "0 */2 * * *",
			tz:       "Europe/London",
			fwdStart: "2021-03-27 22:00+00:00",
			bwdStart: "2021-03-28 06:00+01:00",
			expected: []string{
				"2021-03-27 22:00+00:00",
				"2021-03-28 00:00+00:00",
				"2021-03-28 02:00+01:00",
				"2021-03-28 04:00+01:00",
				"2021-03-28 06:00+01:00",
			},
		},
		{
			name:     "odd hours London spring forward",
			expr:     "0 1-23/2 * * *",
			tz:       "Europe/London",
			fwdStart: "2021-03-27 23:00+00:00",
			bwdStart: "2021-03-28 07:00+01:00",
			expected: []string{
				"2021-03-27 23:00+00:00",
				"2021-03-28 02:00+01:00",
				"2021-03-28 03:00+01:00",
				"2021-03-28 05:00+01:00",
				"2021-03-28 07:00+01:00",
			},
		},
		{
			name:     "midnight fall-back America/Asuncion",
			expr:     "@hourly",
			tz:       "America/Asuncion",
			fwdStart: "2021-03-27 22:00-03:00",
			bwdStart: "2021-03-28 01:00-04:00",
			expected: []string{
				"2021-03-27 22:00-03:00",
				"2021-03-27 23:00-03:00",
				"2021-03-27 23:00-04:00",
				"2021-03-28 00:00-04:00",
				"2021-03-28 01:00-04:00",
			},
		},
		{
			name:     "midnight spring-forward America/Asuncion",
			expr:     "@hourly",
			tz:       "America/Asuncion",
			fwdStart: "2020-10-03 22:00-04:00",
			bwdStart: "2020-10-04 03:00-03:00",
			expected: []string{
				"2020-10-03 22:00-04:00",
				"2020-10-03 23:00-04:00",
				"2020-10-04 01:00-03:00",
				"2020-10-04 02:00-03:00",
				"2020-10-04 03:00-03:00",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			loc := mustLoadLocation(t, tc.tz)
			expr, err := cron.Parse(tc.expr)
			if err != nil {
				t.Fatalf("Parse(%q) failed: %v", tc.expr, err)
			}

			fwd, err := expr.NextRunDates(len(tc.expected), mustExactTime(t, tc.fwdStart, loc), cron.WithAllowCurrent(true))
			if err != nil {
				t.Fatalf("NextRunDates failed: %v", err)
			}
			if len(fwd) != len(tc.expected) {
				t.Fatalf("fwd len = %d, want %d", len(fwd), len(tc.expected))
			}
			for i, w := range tc.expected {
				assertExactTime(t, "fwd["+w+"]", fwd[i], mustExactTime(t, w, loc))
			}

			bwd, err := expr.PreviousRunDates(len(tc.expected), mustExactTime(t, tc.bwdStart, loc), cron.WithAllowCurrent(true))
			if err != nil {
				t.Fatalf("PreviousRunDates failed: %v", err)
			}
			if len(bwd) != len(tc.expected) {
				t.Fatalf("bwd len = %d, want %d", len(bwd), len(tc.expected))
			}
			for i := range tc.expected {
				want := tc.expected[len(tc.expected)-1-i]
				assertExactTime(t, "bwd["+want+"]", bwd[i], mustExactTime(t, want, loc))
			}
		})
	}
}

func TestBerlinAndIssue131And152(t *testing.T) {
	t.Parallel()

	berlin := mustLoadLocation(t, "Europe/Berlin")
	e1, _ := cron.Parse("0 0 1 * *")
	got, err := e1.NextRunDate(mustParseTime(t, "2006-01-02 15:04:05", "2022-10-30 00:00:00", berlin))
	if err != nil {
		t.Fatalf("Berlin next failed: %v", err)
	}
	if got.Format("2006-01-02 15:04:05") != "2022-11-01 00:00:00" {
		t.Errorf("Berlin next = %s, want 2022-11-01 00:00:00", got.Format("2006-01-02 15:04:05"))
	}

	e2, _ := cron.Parse("* * * * 2")
	ref := mustParseTime(t, "2006-01-02 15:04:05", "2020-10-23 15:31:45", berlin)
	next2, err := e2.NextRunDate(ref)
	if err != nil || next2.Format("2006-01-02 15:04:05") != "2020-10-27 00:00:00" {
		t.Errorf("issue 131 next = %v (%v), want 2020-10-27 00:00:00", next2, err)
	}
	prev2, err := e2.PreviousRunDate(ref)
	if err != nil || prev2.Format("2006-01-02 15:04:05") != "2020-10-20 23:59:00" {
		t.Errorf("issue 131 prev = %v (%v), want 2020-10-20 23:59:00", prev2, err)
	}

	// Issue #152: next run date should reset minutes to 00 when hour advances
	london := mustLoadLocation(t, "Europe/London")
	e152, _ := cron.Parse("* 19 * * *")
	next152, err := e152.NextRunDate(mustParseTime(t, "2006-01-02 15:04:05", "2021-05-31 18:15:00", london))
	if err != nil || next152.Minute() != 0 {
		t.Errorf("issue 152 minute = %d (%v), want 0", next152.Minute(), err)
	}
}
