package cron_test

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	cron "github.com/bowerbird-si/laravel-go-cron"
)

func mustParseTime(t *testing.T, layout, value string, loc *time.Location) time.Time {
	t.Helper()
	ts, err := time.ParseInLocation(layout, value, loc)
	if err != nil {
		t.Fatalf("parse time %q: %v", value, err)
	}
	return ts
}

func mustLoadLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("load location %q: %v", name, err)
	}
	return loc
}

func TestBuiltinAliasesAndMacros(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"@yearly":   "0 0 1 1 *",
		"@annually": "0 0 1 1 *",
		"@monthly":  "0 0 1 * *",
		"@weekly":   "0 0 * * 0",
		"@daily":    "0 0 * * *",
		"@midnight": "0 0 * * *",
		"@hourly":   "0 * * * *",
		"@Weekly":   "0 0 * * 0",
		"@WEEKLY":   "0 0 * * 0",
		"@WeeklY":   "0 0 * * 0",
	}
	for alias, want := range cases {
		expr, err := cron.Parse(alias)
		if err != nil {
			t.Fatalf("Parse(%q) failed: %v", alias, err)
		}
		if got := expr.Expression(); got != want {
			t.Errorf("Parse(%q).Expression() = %q, want %q", alias, got, want)
		}
		if got := expr.String(); got != want {
			t.Errorf("Parse(%q).String() = %q, want %q", alias, got, want)
		}
	}

	defaults := cron.DefaultAliases()
	if len(defaults) != 7 {
		t.Fatalf("DefaultAliases() len = %d, want 7", len(defaults))
	}
	// Mutating returned map must not affect future calls.
	defaults["@custom"] = "* * * * *"
	if _, ok := cron.DefaultAliases()["@custom"]; ok {
		t.Error("mutating DefaultAliases() leaked into package state")
	}
}

func TestParseAndParts(t *testing.T) {
	t.Parallel()

	expr, err := cron.Parse("1 2-4 * 4,5,6 */3")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	wantParts := []string{"1", "2-4", "*", "4,5,6", "*/3"}
	for i, want := range wantParts {
		got, ok := expr.Part(cron.FieldPosition(i))
		if !ok || got != want {
			t.Errorf("Part(%d) = (%q, %v), want (%q, true)", i, got, ok, want)
		}
	}
	if got, ok := expr.Part(cron.FieldPosition(5)); ok || got != "" {
		t.Errorf("Part(5) = (%q, %v), want (\"\", false)", got, ok)
	}
	if got, ok := expr.Part(cron.FieldPosition(-1)); ok || got != "" {
		t.Errorf("Part(-1) = (%q, %v), want (\"\", false)", got, ok)
	}

	parts := expr.Parts()
	if len(parts) != 5 {
		t.Fatalf("Parts() len = %d, want 5", len(parts))
	}
	parts[0] = "MUTATED"
	if got, _ := expr.Part(cron.Minute); got != "1" {
		t.Error("mutating Parts() slice mutated Expression")
	}

	if expr.Expression() != "1 2-4 * 4,5,6 */3" {
		t.Errorf("Expression() = %q", expr.Expression())
	}
}

func TestWhitespaceSeparators(t *testing.T) {
	t.Parallel()

	inputs := []string{
		"*\t*\t*\t*\t*\t",
		"*  *  *  *  *  ",
		"* \t * \t * \t * \t * \t",
		"*\t \t*\t \t*\t \t*\t \t*\t \t",
		"  0\n12\r*\f*\v1-5  ",
	}
	for _, in := range inputs {
		expr, err := cron.Parse(in)
		if err != nil {
			t.Errorf("Parse(%q) unexpected error: %v", in, err)
			continue
		}
		if len(expr.Parts()) != 5 {
			t.Errorf("Parse(%q) parts len = %d", in, len(expr.Parts()))
		}
	}
}

func TestValidation(t *testing.T) {
	t.Parallel()

	valid := []string{
		"* * * * *",
		"* * * * 1",
		"00 * * * *",
		"01 * * * *",
		"* 00 * * *",
		"* 01 * * *",
		"2,17,35,47 5-7,11-13 * * *",
		"0 12 * * ?",
		"0 12 ? * *",
		"0 10 LW * *",
		"0 0 L * *",
		"0 0 15W * *",
		"0 0 1W * *",
		"* * * * MON#1",
		"* * * * TUE#2",
		"* * * * WED#3",
		"* * * * THU#4",
		"* * * * FRI#5",
		"* * * * SAT#1",
		"* * * * SUN#3",
		"* * * * MON#1,MON#3",
		"* * * * 5L",
		"* * * * FRIL",
		"* * * * SUN-2",
		"* * * * MON-FRI",
		"* * * * Mon,Wed,Fri",
		"* * * JAN,Feb,mar *",
		"* * * */123 *",
		"0-59/59 10 * * *",
		"0-59/65 10 * * *",
		"41-59/24 5 * * *",
		"@daily",
		"@WEEKLY",
	}
	for _, expr := range valid {
		if !cron.IsValid(expr) {
			t.Errorf("IsValid(%q) = false, want true", expr)
		}
	}

	invalid := []struct {
		expr string
		kind error
	}{
		{"", cron.ErrInvalidExpression},
		{"   ", cron.ErrInvalidExpression},
		{"* * * 1", cron.ErrInvalidExpression},
		{"0 * * * * ? *", cron.ErrInvalidPosition},
		{"0 * * * * *", cron.ErrInvalidPosition},
		{"A 1 2 3 4", cron.ErrInvalidField},
		{"* * * 13 * ", cron.ErrInvalidField},
		{"90 * * * *", cron.ErrInvalidField},
		{"0 24 1 12 0", cron.ErrInvalidField},
		{"0 0 0 * *", cron.ErrInvalidField},
		{"0 0 32 * *", cron.ErrInvalidField},
		{"0 0 * 0 *", cron.ErrInvalidField},
		{"0 0 * * 8", cron.ErrInvalidField},
		{"990 14 * * mon-fri0345345", cron.ErrInvalidField},
		{"0 8 ? * ?", cron.ErrInvalidExpression},
		{"? * * * *", cron.ErrInvalidExpression},
		{"* ? * * *", cron.ErrInvalidExpression},
		{"* * * ? *", cron.ErrInvalidExpression},
		{"1/10 * * * *", cron.ErrInvalidField},
		{"0/5 * * * *", cron.ErrInvalidField},
		{"* 1/10 * * *", cron.ErrInvalidField},
		{"* * * 1/10 *", cron.ErrInvalidField},
		{"*/0 * * * *", cron.ErrInvalidField},
		{"*/05 * * * *", cron.ErrInvalidField},
		{"*-1 * * * *", cron.ErrInvalidField},
		{"1-2-3 * * * *", cron.ErrInvalidField},
		{"-1 * * * *", cron.ErrInvalidField},
		{"* * 5W,L * *", cron.ErrInvalidField},
		{"* * 1. * *", cron.ErrInvalidField},
		{"* * * 1.fix-regexp *", cron.ErrInvalidField},
		{"* * * * mon,", cron.ErrInvalidField},
		{"* * * * mon-", cron.ErrInvalidField},
		{"* * * * */2,", cron.ErrInvalidField},
		{"* * * * -mon", cron.ErrInvalidField},
		{"* * * * ,1", cron.ErrInvalidField},
		{"* * * * *-", cron.ErrInvalidField},
		{"* * * * ,-", cron.ErrInvalidField},
		{"* * * * 1.", cron.ErrInvalidField},
		{"* * * * 3#6", cron.ErrInvalidField},
		{"* * * * 3#0", cron.ErrInvalidField},
		{"* * * * 12#1", cron.ErrInvalidField},
		{"* * * * L", cron.ErrInvalidField},
		{"* * 15WW * *", cron.ErrInvalidField},
		{"* * * * 5LL", cron.ErrInvalidField},
		{"@unknown", cron.ErrInvalidExpression},
	}
	for _, tc := range invalid {
		if cron.IsValid(tc.expr) {
			t.Errorf("IsValid(%q) = true, want false", tc.expr)
		}
		_, err := cron.Parse(tc.expr)
		if !errors.Is(err, tc.kind) {
			t.Errorf("Parse(%q) error = %v, want %v", tc.expr, err, tc.kind)
		}
	}
}

func TestWithPartAndWithMaxIterations(t *testing.T) {
	t.Parallel()

	orig, err := cron.Parse("* * * * *")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	updated, err := orig.WithPart(cron.Hour, "12")
	if err != nil {
		t.Fatalf("WithPart failed: %v", err)
	}
	if orig.Expression() != "* * * * *" {
		t.Errorf("original expression mutated: %q", orig.Expression())
	}
	if updated.Expression() != "* 12 * * *" {
		t.Errorf("updated expression = %q, want %q", updated.Expression(), "* 12 * * *")
	}

	if _, err := orig.WithPart(cron.Hour, "abc"); !errors.Is(err, cron.ErrInvalidField) {
		t.Errorf("WithPart invalid value err = %v, want ErrInvalidField", err)
	}
	if _, err := orig.WithPart(cron.FieldPosition(5), "*"); !errors.Is(err, cron.ErrInvalidPosition) {
		t.Errorf("WithPart invalid pos err = %v, want ErrInvalidPosition", err)
	}

	withQ, err := orig.WithPart(cron.Day, "?")
	if err != nil {
		t.Fatalf("WithPart(Day, ?) failed: %v", err)
	}
	if _, err := withQ.WithPart(cron.Weekday, "?"); !errors.Is(err, cron.ErrInvalidField) {
		t.Errorf("dual '?' via WithPart err = %v, want ErrInvalidField", err)
	}

	higher, err := orig.WithMaxIterations(2000)
	if err != nil {
		t.Fatalf("WithMaxIterations(2000) failed: %v", err)
	}
	if orig.MaxIterations() != cron.DefaultMaxIterations {
		t.Errorf("orig MaxIterations mutated to %d", orig.MaxIterations())
	}
	if higher.MaxIterations() != 2000 {
		t.Errorf("higher MaxIterations = %d, want 2000", higher.MaxIterations())
	}
}

func TestScheduleProviderMatchesUpstream(t *testing.T) {
	t.Parallel()

	const layout = "2006-01-02 15:04:05"
	cases := []struct {
		schedule string
		relative string
		nextRun  string
		isDue    bool
	}{
		{"*/2 */2 * * *", "2015-08-10 21:47:27", "2015-08-10 22:00:00", false},
		{"* * * * *", "2015-08-10 21:50:37", "2015-08-10 21:50:00", true},
		{"* 20,21,22 * * *", "2015-08-10 21:50:00", "2015-08-10 21:50:00", true},
		{"* 20,22 * * *", "2015-08-10 21:50:00", "2015-08-10 22:00:00", false},
		{"7-9 * */9 * *", "2015-08-10 22:02:33", "2015-08-10 22:07:00", false},
		{"1 * * * 7", "2015-08-10 21:47:27", "2015-08-16 00:01:00", false},
		{"47 21 * * *", "2015-08-10 21:47:30", "2015-08-10 21:47:00", true},
		{"* * * * 0", "2011-06-15 23:09:00", "2011-06-19 00:00:00", false},
		{"* * * * 7", "2011-06-15 23:09:00", "2011-06-19 00:00:00", false},
		{"* * * * 1", "2011-06-15 23:09:00", "2011-06-20 00:00:00", false},
		{"0 0 * * MON,SUN", "2011-06-15 23:09:00", "2011-06-19 00:00:00", false},
		{"0 0 * * 1,7", "2011-06-15 23:09:00", "2011-06-19 00:00:00", false},
		{"0 0 * * 0-4", "2011-06-15 23:09:00", "2011-06-16 00:00:00", false},
		{"0 0 * * 7-4", "2011-06-15 23:09:00", "2011-06-16 00:00:00", false},
		{"0 0 * * 4-7", "2011-06-15 23:09:00", "2011-06-16 00:00:00", false},
		{"0 0 * * 7-3", "2011-06-15 23:09:00", "2011-06-19 00:00:00", false},
		{"0 0 * * 3-7", "2011-06-15 23:09:00", "2011-06-16 00:00:00", false},
		{"0 0 * * 3-7", "2011-06-18 23:09:00", "2011-06-19 00:00:00", false},
		{"0 0 * * 2-7", "2011-06-20 23:09:00", "2011-06-21 00:00:00", false},
		{"0 0 * * 2-7", "2011-06-18 23:09:00", "2011-06-19 00:00:00", false},
		{"0 0 * * 4-7", "2011-07-19 00:00:00", "2011-07-21 00:00:00", false},
		{"0-12/4 * * * *", "2011-06-20 12:04:00", "2011-06-20 12:04:00", true},
		{"4-59/2 * * * *", "2011-06-20 12:04:00", "2011-06-20 12:04:00", true},
		{"4-59/2 * * * *", "2011-06-20 12:06:00", "2011-06-20 12:06:00", true},
		{"4-59/3 * * * *", "2011-06-20 12:06:00", "2011-06-20 12:07:00", false},
		{"0 0 1 1 0", "2011-06-15 23:09:00", "2012-01-01 00:00:00", false},
		{"0 0 1 JAN 0", "2011-06-15 23:09:00", "2012-01-01 00:00:00", false},
		{"0 0 1 * 0", "2011-06-15 23:09:00", "2011-06-19 00:00:00", false},
		{"0 0 2W * *", "2011-07-01 00:00:00", "2011-07-01 00:00:00", true},
		{"0 0 1W * *", "2011-05-01 00:00:00", "2011-05-02 00:00:00", false},
		{"0 0 1W * *", "2011-07-01 00:00:00", "2011-07-01 00:00:00", true},
		{"0 0 3W * *", "2011-07-01 00:00:00", "2011-07-04 00:00:00", false},
		{"0 0 16W * *", "2011-07-01 00:00:00", "2011-07-15 00:00:00", false},
		{"0 0 28W * *", "2011-07-01 00:00:00", "2011-07-28 00:00:00", false},
		{"0 0 30W * *", "2011-07-01 00:00:00", "2011-07-29 00:00:00", false},
		{"0 0 31W * *", "2011-07-01 00:00:00", "2011-07-29 00:00:00", false},
		{"* * * * 5L", "2011-07-01 00:00:00", "2011-07-29 00:00:00", false},
		{"* * * * 6L", "2011-07-01 00:00:00", "2011-07-30 00:00:00", false},
		{"* * * * 7L", "2011-07-01 00:00:00", "2011-07-31 00:00:00", false},
		{"* * * * 1L", "2011-07-24 00:00:00", "2011-07-25 00:00:00", false},
		{"* * * 1 5L", "2011-12-25 00:00:00", "2012-01-27 00:00:00", false},
		{"* * * * 5#2", "2011-07-01 00:00:00", "2011-07-08 00:00:00", false},
		{"* * * * 5#1", "2011-07-01 00:00:00", "2011-07-01 00:00:00", true},
		{"* * * * 3#4", "2011-07-01 00:00:00", "2011-07-27 00:00:00", false},
		{"3-59/15 6-12 */15 1 2-5", "2017-01-08 00:00:00", "2017-01-10 06:03:00", false},
		{"* * * * MON-FRI", "2017-01-08 00:00:00", "2017-01-09 00:00:00", false},
		{"* * * * TUE", "2017-01-08 00:00:00", "2017-01-10 00:00:00", false},
		{"0 1 15 JUL mon,Wed,FRi", "2019-11-14 00:00:00", "2020-07-01 01:00:00", false},
		{"0 1 15 jul mon,Wed,FRi", "2019-11-14 00:00:00", "2020-07-01 01:00:00", false},
		{"@Weekly", "2019-11-14 00:00:00", "2019-11-17 00:00:00", false},
		{"@WEEKLY", "2019-11-14 00:00:00", "2019-11-17 00:00:00", false},
		{"@WeeklY", "2019-11-14 00:00:00", "2019-11-17 00:00:00", false},
		{"0 12 * * ?", "2020-08-20 00:00:00", "2020-08-20 12:00:00", false},
		{"0 12 ? * *", "2020-08-20 00:00:00", "2020-08-20 12:00:00", false},
		{"0-59/59 10 * * *", "2021-08-25 10:00:00", "2021-08-25 10:00:00", true},
		{"0-59/59 10 * * *", "2021-08-25 09:00:00", "2021-08-25 10:00:00", false},
		{"0-59/59 10 * * *", "2021-08-25 10:01:00", "2021-08-25 10:59:00", false},
		{"0-59/65 10 * * *", "2021-08-25 10:01:00", "2021-08-25 10:05:00", false},
		{"41-59/24 5 * * *", "2021-08-25 10:00:00", "2021-08-26 05:41:00", false},
		{"0 10 LW * *", "2023-08-31 10:00:00", "2023-08-31 10:00:00", true},
		{"0 10 LW * *", "2023-08-30 10:00:00", "2023-08-31 10:00:00", false},
		{"0 10 LW * *", "2023-09-28 10:00:00", "2023-09-29 10:00:00", false},
	}

	for _, tc := range cases {
		expr, err := cron.Parse(tc.schedule)
		if err != nil {
			t.Fatalf("Parse(%q) failed: %v", tc.schedule, err)
		}
		rel := mustParseTime(t, layout, tc.relative, time.UTC)
		want := mustParseTime(t, layout, tc.nextRun, time.UTC)

		if gotDue := expr.IsDue(rel); gotDue != tc.isDue {
			t.Errorf("schedule %q at %s: IsDue = %v, want %v", tc.schedule, tc.relative, gotDue, tc.isDue)
		}
		gotNext, err := expr.NextRunDate(rel, cron.WithAllowCurrent(true))
		if err != nil {
			t.Errorf("schedule %q at %s: NextRunDate failed: %v", tc.schedule, tc.relative, err)
			continue
		}
		if !gotNext.Equal(want) {
			t.Errorf("schedule %q at %s: NextRunDate = %s, want %s", tc.schedule, tc.relative, gotNext.Format(layout), want.Format(layout))
		}
	}
}

func TestDoubleZeroAndWrapAroundLargeSteps(t *testing.T) {
	t.Parallel()

	expr, err := cron.Parse("* * * */123 *")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	base := mustParseTime(t, "2006-01-02 15:04:05", "2014-04-07 00:00:00", time.UTC)
	if !expr.IsDue(base) {
		t.Error("expected */123 month to be due in April (month 4)")
	}
	next, err := expr.NextRunDate(base)
	if err != nil {
		t.Fatalf("NextRunDate failed: %v", err)
	}
	if got := next.Format("2006-01-02 15:04:05"); got != "2014-04-07 00:01:00" {
		t.Errorf("got %s, want 2014-04-07 00:01:00", got)
	}

	may := mustParseTime(t, "2006-01-02 15:04:05", "2014-05-07 00:00:00", time.UTC)
	next, err = expr.NextRunDate(may)
	if err != nil {
		t.Fatalf("NextRunDate failed: %v", err)
	}
	if got := next.Format("2006-01-02 15:04:05"); got != "2015-04-01 00:00:00" {
		t.Errorf("got %s, want 2015-04-01 00:00:00", got)
	}
}

func TestDOMAndDOWSimultaneousAndIssue128(t *testing.T) {
	t.Parallel()

	const layout = "2006-01-02 15:04:05"

	expr, err := cron.Parse("0 0 13 * 3")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	ref := mustParseTime(t, layout, "2021-07-15 00:00:00", time.UTC)
	next, err := expr.NextRunDate(ref)
	if err != nil || next.Format(layout) != "2021-07-21 00:00:00" {
		t.Errorf("NextRunDate = %v (%v), want 2021-07-21 00:00:00", next, err)
	}
	prev, err := expr.PreviousRunDate(ref)
	if err != nil || prev.Format(layout) != "2021-07-14 00:00:00" {
		t.Errorf("PreviousRunDate = %v (%v), want 2021-07-14 00:00:00", prev, err)
	}

	// Issue #35: 30 0 1 * 1
	expr35, err := cron.Parse("30 0 1 * 1")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	runs, err := expr35.MultipleRunDates(5, mustParseTime(t, layout, "2019-10-10 23:20:00", time.UTC), cron.WithAllowCurrent(true))
	if err != nil {
		t.Fatalf("MultipleRunDates failed: %v", err)
	}
	want35 := []string{
		"2019-10-14 00:30:00",
		"2019-10-21 00:30:00",
		"2019-10-28 00:30:00",
		"2019-11-01 00:30:00",
		"2019-11-04 00:30:00",
	}
	if len(runs) != len(want35) {
		t.Fatalf("got %d runs, want %d", len(runs), len(want35))
	}
	for i, w := range want35 {
		if got := runs[i].Format(layout); got != w {
			t.Errorf("run[%d] = %s, want %s", i, got, w)
		}
	}

	// Issue #128: 0 20 L 6,12 ? and 0 20 L 6,12 0-6
	ref128 := mustParseTime(t, layout, "2022-08-20 03:44:02", time.UTC)
	expr128Q, err := cron.Parse("0 20 L 6,12 ?")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if got, err := expr128Q.NextRunDate(ref128); err != nil || got.Format(layout) != "2022-12-31 20:00:00" {
		t.Errorf("got %v (%v), want 2022-12-31 20:00:00", got, err)
	}
	if got, err := expr128Q.NextRunDate(ref128, cron.WithNth(2)); err != nil || got.Format(layout) != "2023-12-31 20:00:00" {
		t.Errorf("got %v (%v), want 2023-12-31 20:00:00", got, err)
	}
	if got, err := expr128Q.PreviousRunDate(ref128); err != nil || got.Format(layout) != "2022-06-30 20:00:00" {
		t.Errorf("got %v (%v), want 2022-06-30 20:00:00", got, err)
	}
	if got, err := expr128Q.PreviousRunDate(ref128, cron.WithNth(1)); err != nil || got.Format(layout) != "2021-12-31 20:00:00" {
		t.Errorf("got %v (%v), want 2021-12-31 20:00:00", got, err)
	}

	expr128All, err := cron.Parse("0 20 L 6,12 0-6")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	for nth, want := range []string{"2022-12-01 20:00:00", "2022-12-02 20:00:00", "2022-12-03 20:00:00"} {
		if got, err := expr128All.NextRunDate(ref128, cron.WithNth(nth)); err != nil || got.Format(layout) != want {
			t.Errorf("nth=%d got %v (%v), want %s", nth, got, err, want)
		}
	}
}

func TestPreviousRunDatesAndTimezones(t *testing.T) {
	t.Parallel()

	const layout = "2006-01-02 15:04:05"

	// Previous run across month boundary (testFixesPhpBugInDateIntervalMonth)
	exprJan, err := cron.Parse("0 0 27 JAN *")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	got, err := exprJan.PreviousRunDate(mustParseTime(t, layout, "2011-08-22 00:00:00", time.UTC))
	if err != nil || got.Format(layout) != "2011-01-27 00:00:00" {
		t.Errorf("got %v (%v), want 2011-01-27 00:00:00", got, err)
	}

	// Issue #29
	exprWeekly, _ := cron.Parse("@weekly")
	got, err = exprWeekly.PreviousRunDate(mustParseTime(t, layout, "2013-03-17 00:00:00", time.UTC))
	if err != nil || got.Format(layout) != "2013-03-10 00:00:00" {
		t.Errorf("got %v (%v), want 2013-03-10 00:00:00", got, err)
	}

	// Timezone override (testRecognisesTimezonesAsPartOfDateTime)
	london := mustLoadLocation(t, "Europe/London")
	expr7, _ := cron.Parse("0 7 * * *")
	dtLondon := mustParseTime(t, layout, "2017-10-17 10:00:00", london)
	prevNY, err := expr7.PreviousRunDate(dtLondon, cron.WithAllowCurrent(true), cron.WithTimezone("America/New_York"))
	if err != nil {
		t.Fatalf("PreviousRunDate failed: %v", err)
	}
	if prevNY.Unix() != 1508151600 || prevNY.Format(time.RFC3339) != "2017-10-16T07:00:00-04:00" || prevNY.Location().String() != "America/New_York" {
		t.Errorf("got %d / %s / %s", prevNY.Unix(), prevNY.Format(time.RFC3339), prevNY.Location())
	}

	// IsDueIn across UTC / Amsterdam / Tokyo
	exprWed15, _ := cron.Parse("0 15 * * 3")
	utc := time.UTC
	ams := mustLoadLocation(t, "Europe/Amsterdam")
	tok := mustLoadLocation(t, "Asia/Tokyo")
	dtUTC := mustParseTime(t, layout, "2014-01-01 15:00:00", utc)
	dtAms := mustParseTime(t, layout, "2014-01-01 15:00:00", ams)
	dtTok := mustParseTime(t, layout, "2014-01-01 15:00:00", tok)

	if due, err := exprWed15.IsDueIn(dtUTC, "UTC"); err != nil || !due {
		t.Errorf("IsDueIn(dtUTC, UTC) = %v, %v", due, err)
	}
	if due, err := exprWed15.IsDueIn(dtUTC, "Europe/Amsterdam"); err != nil || due {
		t.Errorf("IsDueIn(dtUTC, Europe/Amsterdam) = %v, %v", due, err)
	}
	if due, err := exprWed15.IsDueIn(dtAms, "Europe/Amsterdam"); err != nil || !due {
		t.Errorf("IsDueIn(dtAms, Europe/Amsterdam) = %v, %v", due, err)
	}
	if due, err := exprWed15.IsDueIn(dtTok, "Asia/Tokyo"); err != nil || !due {
		t.Errorf("IsDueIn(dtTok, Asia/Tokyo) = %v, %v", due, err)
	}
	if _, err := exprWed15.IsDueIn(dtUTC, "No/Such_Zone"); !errors.Is(err, cron.ErrInvalidTimezone) {
		t.Errorf("unknown timezone err = %v, want ErrInvalidTimezone", err)
	}
}

func TestMultipleRunDatesAndMaxIterations(t *testing.T) {
	t.Parallel()

	const layout = "2006-01-02 15:04:05"

	expr, err := cron.Parse("0 0 12 1 *", cron.WithMaxIterations(2000))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	runs, err := expr.NextRunDates(9, mustParseTime(t, layout, "2015-04-28 00:00:00", time.UTC), cron.WithAllowCurrent(true))
	if err != nil {
		t.Fatalf("NextRunDates failed: %v", err)
	}
	if len(runs) != 9 {
		t.Fatalf("got %d runs, want 9", len(runs))
	}
	for i, wantYear := range []int{2016, 2017, 2018, 2019, 2020, 2021, 2022, 2023, 2024} {
		if runs[i].Year() != wantYear || runs[i].Month() != time.January || runs[i].Day() != 12 {
			t.Errorf("run[%d] = %s, want %d-01-12", i, runs[i].Format(layout), wantYear)
		}
	}

	// Impossible date (Feb 30) returns ErrImpossibleExpression on NextRunDate
	// and empty slice on MultipleRunDates (matching PHP).
	impossible, err := cron.Parse("0 0 30 2 *")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if _, err := impossible.NextRunDate(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); !errors.Is(err, cron.ErrImpossibleExpression) {
		t.Errorf("Feb 30 NextRunDate err = %v, want ErrImpossibleExpression", err)
	}
	if impossible.IsDue(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Error("Feb 30 IsDue = true, want false")
	}
	empty, err := impossible.MultipleRunDates(3, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || len(empty) != 0 {
		t.Errorf("Feb 30 MultipleRunDates = %v (%v), want empty slice", empty, err)
	}
}

func TestRegistryAliases(t *testing.T) {
	t.Parallel()

	reg := cron.NewRegistry()
	if err := reg.RegisterAlias("@every", "* * * * *"); err != nil {
		t.Fatalf("RegisterAlias failed: %v", err)
	}
	if len(reg.Aliases()) != 8 {
		t.Errorf("Aliases len = %d, want 8", len(reg.Aliases()))
	}
	if !reg.SupportsAlias("@EVERY") {
		t.Error("SupportsAlias(@EVERY) = false, want true")
	}
	expr, err := reg.Parse("@every")
	if err != nil {
		t.Fatalf("reg.Parse(@every) failed: %v", err)
	}
	if expr.Expression() != "* * * * *" {
		t.Errorf("Expression = %q, want %q", expr.Expression(), "* * * * *")
	}

	// Duplicate case-insensitive fails
	if err := reg.RegisterAlias("@EvErY", "0 0 * * *"); !errors.Is(err, cron.ErrAliasExists) {
		t.Errorf("duplicate alias err = %v, want ErrAliasExists", err)
	}
	// Built-in duplicate fails
	if err := reg.RegisterAlias("@DAILY", "* * * * *"); !errors.Is(err, cron.ErrAliasExists) {
		t.Errorf("builtin duplicate err = %v, want ErrAliasExists", err)
	}
	// Invalid expression fails
	if err := reg.RegisterAlias("@badexpr", "foobar"); !errors.Is(err, cron.ErrInvalidExpression) {
		t.Errorf("bad expr alias err = %v, want ErrInvalidExpression", err)
	}
	// Invalid names fail
	for _, bad := range []string{"every", "@évery", "@", "@foo-bar", "@foo bar", "@a\n"} {
		if err := reg.RegisterAlias(bad, "* * * * *"); !errors.Is(err, cron.ErrInvalidAlias) {
			t.Errorf("RegisterAlias(%q) err = %v, want ErrInvalidAlias", bad, err)
		}
	}
	// Unregister built-in fails
	if _, err := reg.UnregisterAlias("@daily"); !errors.Is(err, cron.ErrBuiltinAlias) {
		t.Errorf("UnregisterAlias(@daily) err = %v, want ErrBuiltinAlias", err)
	}
	// Unregister custom succeeds once, then returns false
	removed, err := reg.UnregisterAlias("@EVERY")
	if err != nil || !removed {
		t.Errorf("UnregisterAlias(@EVERY) = (%v, %v), want (true, nil)", removed, err)
	}
	removed, err = reg.UnregisterAlias("@every")
	if err != nil || removed {
		t.Errorf("second UnregisterAlias(@every) = (%v, %v), want (false, nil)", removed, err)
	}
	if reg.SupportsAlias("@every") {
		t.Error("SupportsAlias(@every) still true after unregister")
	}
}

func TestBoundsAndConcurrencySafety(t *testing.T) {
	t.Parallel()

	// Oversized expression
	huge := strings.Repeat("1,", cron.MaxExpressionLength) + "1 * * * *"
	if _, err := cron.Parse(huge); !errors.Is(err, cron.ErrInvalidExpression) {
		t.Errorf("oversized expression err = %v, want ErrInvalidExpression", err)
	}

	// Oversized single field (within MaxExpressionLength but > MaxFieldLength)
	longField := strings.Repeat("10,", 90) + "10" // 272 bytes, 91 items <= MaxListItems
	if _, err := cron.Parse(longField + " * * * *"); !errors.Is(err, cron.ErrInvalidField) {
		t.Errorf("oversized single field err = %v, want ErrInvalidField", err)
	}

	// Too many list items within MaxExpressionLength
	manyItems := strings.Repeat("1,", cron.MaxListItems) + "1 * * * *"
	if _, err := cron.Parse(manyItems); !errors.Is(err, cron.ErrInvalidField) {
		t.Errorf("too many list items err = %v, want ErrInvalidField", err)
	}

	// Iteration bounds
	for _, bad := range []int{-1, 0, cron.MaxAllowedIterations + 1} {
		if _, err := cron.Parse("* * * * *", cron.WithMaxIterations(bad)); !errors.Is(err, cron.ErrInvalidOption) {
			t.Errorf("WithMaxIterations(%d) err = %v, want ErrInvalidOption", bad, err)
		}
	}

	expr, _ := cron.Parse("*/5 * * * *")
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)

	// Nth bounds
	for _, bad := range []int{-1, cron.MaxMultipleRunDates + 1} {
		if _, err := expr.NextRunDate(now, cron.WithNth(bad)); !errors.Is(err, cron.ErrInvalidOption) {
			t.Errorf("WithNth(%d) err = %v, want ErrInvalidOption", bad, err)
		}
	}

	// Total bounds
	for _, bad := range []int{-1, cron.MaxMultipleRunDates + 1} {
		if _, err := expr.MultipleRunDates(bad, now); !errors.Is(err, cron.ErrInvalidOption) {
			t.Errorf("MultipleRunDates(%d) err = %v, want ErrInvalidOption", bad, err)
		}
	}

	// Alias count bound
	reg := cron.NewRegistry()
	for i := range cron.MaxAliases {
		name := "@a" + strings.Repeat("0", 4) + string(rune('a'+(i%26))) + "_" + string(rune('0'+(i/26)%10)) + string(rune('0'+(i/260)%10))
		if err := reg.RegisterAlias(name, "* * * * *"); err != nil {
			t.Fatalf("RegisterAlias %d (%s) failed: %v", i, name, err)
		}
	}
	if err := reg.RegisterAlias("@overflow_alias", "* * * * *"); !errors.Is(err, cron.ErrAliasLimit) {
		t.Errorf("alias overflow err = %v, want ErrAliasLimit", err)
	}

	// Concurrent reads/writes on Registry and concurrent NextRunDate on Expression
	var wg sync.WaitGroup
	concReg := cron.NewRegistry()
	for g := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := range 50 {
				if _, err := expr.NextRunDate(now.Add(time.Duration(j) * time.Minute)); err != nil {
					t.Errorf("concurrent NextRunDate failed: %v", err)
				}
				_ = concReg.SupportsAlias("@daily")
				_ = concReg.Aliases()
				if id == 0 && j == 10 {
					_ = concReg.RegisterAlias("@conc", "0 * * * *")
				}
			}
		}(g)
	}
	wg.Wait()
}

func TestDOMAndDOWUnionNthDeduplicationAndFoldOrdering(t *testing.T) {
	t.Parallel()

	// 2026-01-01 is both day 1 AND Thursday (4). WithAllowCurrent(true) must
	// not return 2026-01-01 twice for nth=0 and nth=1.
	expr, err := cron.Parse("0 0 1 * 4")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	n0, err := expr.NextRunDate(start, cron.WithAllowCurrent(true), cron.WithNth(0))
	if err != nil || n0.Format(time.RFC3339) != "2026-01-01T00:00:00Z" {
		t.Errorf("nth=0 = %v (%v), want 2026-01-01T00:00:00Z", n0, err)
	}
	n1, err := expr.NextRunDate(start, cron.WithAllowCurrent(true), cron.WithNth(1))
	if err != nil || n1.Format(time.RFC3339) != "2026-01-08T00:00:00Z" {
		t.Errorf("nth=1 = %v (%v), want 2026-01-08T00:00:00Z", n1, err)
	}

	// London fall-back on 2020-10-25 (Sunday): 25th AND Sunday both match every 15 min.
	// Increasing nth must strictly advance by chronological UTC instant across the fold.
	london := mustLoadLocation(t, "Europe/London")
	fallExpr, err := cron.Parse("*/15 * 25 * 0")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	foldStart := mustExactTime(t, "2020-10-25 00:45+01:00", london)
	var prev time.Time
	for nth := range 10 {
		got, err := fallExpr.NextRunDate(foldStart, cron.WithNth(nth))
		if err != nil {
			t.Fatalf("nth=%d failed: %v", nth, err)
		}
		if !prev.IsZero() && !got.After(prev) {
			t.Errorf("nth=%d (%s, unix=%d) did not advance past nth=%d (%s, unix=%d)",
				nth, got.Format(time.RFC3339), got.Unix(), nth-1, prev.Format(time.RFC3339), prev.Unix())
		}
		prev = got
	}
}

func TestAliasToAliasStoresCanonicalExpression(t *testing.T) {
	t.Parallel()

	reg := cron.NewRegistry()
	if err := reg.RegisterAlias("@close", "@daily"); err != nil {
		t.Fatalf("RegisterAlias(@close, @daily) failed: %v", err)
	}
	if got := reg.Aliases()["@close"]; got != "0 0 * * *" {
		t.Errorf("Aliases[@close] = %q, want %q", got, "0 0 * * *")
	}
	parsed, err := reg.Parse("@close")
	if err != nil {
		t.Fatalf("Parse(@close) failed: %v", err)
	}
	if parsed.Expression() != "0 0 * * *" {
		t.Errorf("Expression() = %q, want %q", parsed.Expression(), "0 0 * * *")
	}

	// Custom-to-custom chain remains parseable even after the source alias is unregistered.
	if err := reg.RegisterAlias("@second", "@close"); err != nil {
		t.Fatalf("RegisterAlias(@second, @close) failed: %v", err)
	}
	if removed, err := reg.UnregisterAlias("@close"); err != nil || !removed {
		t.Fatalf("UnregisterAlias(@close) = (%v, %v)", removed, err)
	}
	if parsed2, err := reg.Parse("@second"); err != nil || parsed2.Expression() != "0 0 * * *" {
		t.Errorf("Parse(@second) = (%v, %v), want 0 0 * * *", parsed2, err)
	}
}

func TestBoundedErrorTruncationAndWithPartLengthRoundTrip(t *testing.T) {
	t.Parallel()

	huge := strings.Repeat("a", 1<<20) // 1 MiB
	err := cron.ValidateField(cron.Minute, huge)
	if !errors.Is(err, cron.ErrInvalidField) {
		t.Fatalf("ValidateField huge err = %v, want ErrInvalidField", err)
	}
	if len(err.Error()) > 256 {
		t.Errorf("ValidateField error message not truncated: len=%d", len(err.Error()))
	}

	reg := cron.NewRegistry()
	if reg.SupportsAlias("@" + huge) {
		t.Error("SupportsAlias(huge) = true, want false")
	}
	if removed, err := reg.UnregisterAlias("@" + huge); err != nil || removed {
		t.Errorf("UnregisterAlias(huge) = (%v, %v), want (false, nil)", removed, err)
	}
	if err := reg.RegisterAlias("@"+huge, "* * * * *"); !errors.Is(err, cron.ErrInvalidAlias) || len(err.Error()) > 256 {
		t.Errorf("RegisterAlias(huge) err = %v (len=%d)", err, len(err.Error()))
	}

	// Oversized timezone names are rejected before time.LoadLocation with truncated errors.
	every, _ := cron.Parse("* * * * *")
	ref := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	if _, err := every.IsDueIn(ref, huge); !errors.Is(err, cron.ErrInvalidTimezone) || len(err.Error()) > 256 {
		t.Errorf("IsDueIn(huge tz) err = %v (len=%d)", err, len(err.Error()))
	}
	if _, err := every.NextRunDate(ref, cron.WithTimezone(huge)); !errors.Is(err, cron.ErrInvalidTimezone) || len(err.Error()) > 256 {
		t.Errorf("NextRunDate(huge tz) err = %v (len=%d)", err, len(err.Error()))
	}

	// Unicode Kelvin sign U+212A ('K') must NOT fold into ASCII 'k' during alias lookup.
	kelvinAlias := "@wee\u212aly"
	if reg.SupportsAlias(kelvinAlias) {
		t.Error("SupportsAlias(@wee\\u212aly) = true, want false")
	}
	if _, err := cron.Parse(kelvinAlias); !errors.Is(err, cron.ErrInvalidExpression) {
		t.Errorf("Parse(@wee\\u212aly) err = %v, want ErrInvalidExpression", err)
	}
	if err := reg.RegisterAlias("@kcustom", "* * * * *"); err != nil {
		t.Fatalf("RegisterAlias(@kcustom) failed: %v", err)
	}
	if _, err := reg.Parse("@\u212acustom"); !errors.Is(err, cron.ErrInvalidExpression) {
		t.Errorf("reg.Parse(@\\u212acustom) err = %v, want ErrInvalidExpression", err)
	}

	// Build a valid 1,023-byte expression (<= MaxExpressionLength), then verify WithPart
	// refuses to produce an expression that exceeds MaxExpressionLength.
	field255 := strings.Repeat("1,", 127) + "1" // 255 bytes, 128 items (valid for minute, hour, day, month)
	field253 := strings.Repeat("1,", 126) + "1" // 253 bytes, 127 items
	nearMaxExpr := field255 + " " + field255 + " " + field255 + " " + field253 + " *"
	parsed, err := cron.Parse(nearMaxExpr)
	if err != nil {
		t.Fatalf("Parse(nearMaxExpr len=%d) failed: %v", len(nearMaxExpr), err)
	}
	if _, err := parsed.WithPart(cron.Weekday, field255); !errors.Is(err, cron.ErrInvalidExpression) {
		t.Errorf("WithPart exceeding MaxExpressionLength err = %v, want ErrInvalidExpression", err)
	}
}

func TestStepBoundsAndDocumentedEdgeCases(t *testing.T) {
	t.Parallel()

	// Architecture-independent 32-bit step bounds
	if !cron.IsValid("*/2147483647 * * * *") {
		t.Error("expected */2147483647 to be valid")
	}
	if cron.IsValid("*/3000000000 * * * *") {
		t.Error("expected */3000000000 (> MaxInt32) to be rejected on all architectures")
	}
	if cron.IsValid("*/+2 * * * *") {
		t.Error("expected signed step */+2 to be rejected")
	}
	// Malformed DOW suffix with valid minute (distinct from 990-minute fixture)
	if cron.IsValid("0 14 * * mon-fri0345345") {
		t.Error("expected malformed DOW suffix mon-fri0345345 to be rejected")
	}

	// Short-month 31W skips February instead of rolling into March
	expr31W, err := cron.Parse("0 0 31W * *")
	if err != nil {
		t.Fatalf("Parse(0 0 31W * *) failed: %v", err)
	}
	next31W, err := expr31W.NextRunDate(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || next31W.Format(time.RFC3339) != "2026-03-31T00:00:00Z" {
		t.Errorf("31W from Feb 1, 2026 = %v (%v), want 2026-03-31T00:00:00Z", next31W, err)
	}

	// SUN-2 evaluates Sunday through Tuesday (0-2)
	exprSun2, err := cron.Parse("0 0 * * SUN-2")
	if err != nil {
		t.Fatalf("Parse(0 0 * * SUN-2) failed: %v", err)
	}
	nextSun2, err := exprSun2.NextRunDate(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || nextSun2.Format(time.RFC3339) != "2026-02-02T00:00:00Z" {
		t.Errorf("SUN-2 from Feb 1, 2026 = %v (%v), want 2026-02-02T00:00:00Z", nextSun2, err)
	}
}
