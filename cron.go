// Provenance: ported from dragonmantank/cron-expression v3.6.1 (commit 4189372ffeff09bf14f731f67a9de90c7b413ebe), MIT License.

package cron

import (
	"fmt"
	"strings"
	"time"
)

// Version is the module version of laravel-go-cron.
const Version = "0.0.0-dev"

// Hard bounds protecting parsing and run-date iteration against pathological or
// untrusted inputs.
const (
	// DefaultMaxIterations matches dragonmantank/cron-expression's default
	// maxIterationCount (1000).
	DefaultMaxIterations = 1000

	// MaxAllowedIterations caps the iteration budget accepted by
	// [WithMaxIterations] and [Expression.WithMaxIterations].
	MaxAllowedIterations = 100_000

	// MaxExpressionLength caps the length in bytes of a raw cron expression
	// passed to [Parse].
	MaxExpressionLength = 1024

	// MaxFieldLength caps the length in bytes of a single cron field passed to
	// [Parse], [ValidateField], or [Expression.WithPart].
	MaxFieldLength = 256

	// MaxListItems caps the number of comma-separated items in a single cron field.
	MaxListItems = 128

	// MaxAliasLength caps the length in bytes of an alias name.
	MaxAliasLength = 64

	// MaxTimezoneLength caps the length in bytes of an IANA timezone name passed
	// to [WithTimezone] or [Expression.IsDueIn].
	MaxTimezoneLength = 128

	// MaxAliases caps the number of custom aliases stored in one [*Registry].
	MaxAliases = 256

	// MaxMultipleRunDates caps the number of run dates returned in a single
	// [Expression.MultipleRunDates], [Expression.NextRunDates], or
	// [Expression.PreviousRunDates] call, as well as the nth skip offset in
	// [WithNth].
	MaxMultipleRunDates = 10_000
)

// ParseOption configures [Parse] and [Registry.Parse].
type ParseOption func(*parseConfig) error

type parseConfig struct {
	maxIterations int
	registry      *Registry
}

// WithMaxIterations sets the maximum number of search iterations used when
// finding a next or previous run date. Valid range is 1..[MaxAllowedIterations].
//
// PHP equivalent: Cron\CronExpression::setMaxIterationCount($maxIterationCount).
func WithMaxIterations(n int) ParseOption {
	return func(cfg *parseConfig) error {
		if n < 1 || n > MaxAllowedIterations {
			return &Error{
				Kind:    ErrInvalidOption,
				Op:      "parse",
				Message: fmt.Sprintf("max iterations %d out of range [1, %d]", n, MaxAllowedIterations),
			}
		}
		cfg.maxIterations = n
		return nil
	}
}

// WithRegistry configures [Parse] to resolve @-macros through r. Passing nil
// uses only the seven built-in aliases.
func WithRegistry(r *Registry) ParseOption {
	return func(cfg *parseConfig) error {
		cfg.registry = r
		return nil
	}
}

// RunOption configures run-date calculations on [*Expression].
type RunOption func(*runConfig) error

type runConfig struct {
	nth          int
	allowCurrent bool
	invert       bool
	loc          *time.Location
	tzName       string
	hasTZ        bool
}

// WithNth skips the first nth matching run dates (0 returns the first match,
// 1 skips the first match and returns the second, and so on). Valid range is
// 0..[MaxMultipleRunDates].
func WithNth(nth int) RunOption {
	return func(cfg *runConfig) error {
		if nth < 0 || nth > MaxMultipleRunDates {
			return &Error{
				Kind:    ErrInvalidOption,
				Op:      "runDate",
				Message: fmt.Sprintf("nth %d out of range [0, %d]", nth, MaxMultipleRunDates),
			}
		}
		cfg.nth = nth
		return nil
	}
}

// WithAllowCurrent includes the reference time itself (after truncating seconds)
// when it satisfies the cron expression.
func WithAllowCurrent(allow bool) RunOption {
	return func(cfg *runConfig) error {
		cfg.allowCurrent = allow
		return nil
	}
}

// WithInvert selects previous run dates instead of next run dates in
// [Expression.MultipleRunDates].
func WithInvert(invert bool) RunOption {
	return func(cfg *runConfig) error {
		cfg.invert = invert
		return nil
	}
}

// WithLocation evaluates the cron expression in loc instead of currentTime's
// location. Passing nil leaves currentTime's location unchanged.
func WithLocation(loc *time.Location) RunOption {
	return func(cfg *runConfig) error {
		if loc != nil {
			cfg.loc = loc
			cfg.tzName = ""
			cfg.hasTZ = true
		}
		return nil
	}
}

// WithTimezone evaluates the cron expression in the named IANA timezone (loaded
// via [time.LoadLocation]) instead of currentTime's location.
func WithTimezone(name string) RunOption {
	return func(cfg *runConfig) error {
		if err := validateTimezoneName("runDate", name); err != nil {
			return err
		}
		cfg.tzName = name
		cfg.loc = nil
		cfg.hasTZ = true
		return nil
	}
}

func validateTimezoneName(op, name string) error {
	if name == "" {
		return &Error{
			Kind:    ErrInvalidTimezone,
			Op:      op,
			Message: "timezone name must not be empty",
		}
	}
	if len(name) > MaxTimezoneLength {
		snippet := truncateSnippet(name)
		return &Error{
			Kind:    ErrInvalidTimezone,
			Op:      op,
			Value:   snippet,
			Message: fmt.Sprintf("timezone name length %d exceeds %d", len(name), MaxTimezoneLength),
		}
	}
	for i := 0; i < len(name); i++ {
		if name[i] < 0x21 || name[i] > 0x7e {
			snippet := truncateSnippet(name)
			return &Error{
				Kind:    ErrInvalidTimezone,
				Op:      op,
				Value:   snippet,
				Message: fmt.Sprintf("invalid timezone name %q", snippet),
			}
		}
	}
	return nil
}

func (c *runConfig) resolveLocation(currentTime time.Time) (*time.Location, error) {
	if c.hasTZ {
		if c.loc != nil {
			return c.loc, nil
		}
		if err := validateTimezoneName("runDate", c.tzName); err != nil {
			return nil, err
		}
		loc, err := time.LoadLocation(c.tzName)
		if err != nil {
			snippet := truncateSnippet(c.tzName)
			return nil, &Error{
				Kind:    ErrInvalidTimezone,
				Op:      "runDate",
				Value:   snippet,
				Message: fmt.Sprintf("unknown timezone %q", snippet),
				Err:     err,
			}
		}
		return loc, nil
	}
	if loc := currentTime.Location(); loc != nil {
		return loc, nil
	}
	return time.UTC, nil
}

// Expression is an immutable, validated five-field cron expression. It is safe
// for concurrent use by multiple goroutines.
//
// PHP equivalent: Cron\CronExpression.
type Expression struct {
	parts         [5]string
	maxIterations int
}

// Parse parses and validates a five-field cron expression or a registered
// @-macro alias.
//
// PHP equivalent: new Cron\CronExpression($expression).
func Parse(expr string, opts ...ParseOption) (*Expression, error) {
	cfg := parseConfig{
		maxIterations: DefaultMaxIterations,
	}
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		if err := opt(&cfg); err != nil {
			return nil, err
		}
	}

	if len(expr) == 0 || len(expr) > MaxExpressionLength {
		return nil, &Error{
			Kind:    ErrInvalidExpression,
			Op:      "parse",
			Message: fmt.Sprintf("expression length %d out of range [1, %d]", len(expr), MaxExpressionLength),
		}
	}

	resolved := expr
	if mapped, ok := cfg.registry.lookup(expr); ok {
		resolved = mapped
	}

	if len(resolved) > MaxExpressionLength {
		return nil, &Error{
			Kind:    ErrInvalidExpression,
			Op:      "parse",
			Message: fmt.Sprintf("resolved expression length %d exceeds %d", len(resolved), MaxExpressionLength),
		}
	}

	parts, err := parseParts(resolved, expr)
	if err != nil {
		return nil, err
	}

	return &Expression{
		parts:         parts,
		maxIterations: cfg.maxIterations,
	}, nil
}

// IsValid reports whether expr is a valid five-field cron expression or built-in
// @-macro alias.
//
// PHP equivalent: Cron\CronExpression::isValidExpression($expression).
func IsValid(expr string) bool {
	_, err := Parse(expr)
	return err == nil
}

// ValidateField validates a single cron field value for the given position.
//
// PHP equivalent: FieldFactory::getField($position)->validate($value).
func ValidateField(pos FieldPosition, value string) error {
	spec, ok := specForPosition(pos)
	if !ok {
		return &Error{
			Kind:        ErrInvalidPosition,
			Op:          "validate",
			Position:    pos,
			HasPosition: true,
			Message:     fmt.Sprintf("%d is not a valid position", int(pos)+1),
		}
	}
	if !spec.validate(value) {
		snippet := truncateSnippet(value)
		return &Error{
			Kind:        ErrInvalidField,
			Op:          "validate",
			Position:    pos,
			HasPosition: true,
			Value:       snippet,
			Message:     fmt.Sprintf("invalid CRON field value %q at position %d", snippet, int(pos)),
		}
	}
	return nil
}

func parseParts(value, original string) ([5]string, error) {
	var parts [5]string
	split := splitASCIIWhitespace(value)

	if len(split) < 5 {
		snippet := truncateSnippet(original)
		return parts, &Error{
			Kind:    ErrInvalidExpression,
			Op:      "parse",
			Value:   snippet,
			Message: fmt.Sprintf("%q is not a valid CRON expression", snippet),
		}
	}

	// Reject '?' in minute (0), hour (1), or month (3), or in both day (2) and weekday (4).
	if split[0] == "?" || split[1] == "?" || split[3] == "?" || (split[2] == "?" && split[4] == "?") {
		snippet := truncateSnippet(original)
		return parts, &Error{
			Kind:    ErrInvalidExpression,
			Op:      "parse",
			Value:   snippet,
			Message: fmt.Sprintf("%q is not a valid CRON expression", snippet),
		}
	}

	// Validate each field in order; position 5+ triggers ErrInvalidPosition like PHP.
	for i, p := range split {
		pos := FieldPosition(i)
		if err := ValidateField(pos, p); err != nil {
			return parts, err
		}
		parts[i] = p
	}

	return parts, nil
}

// splitASCIIWhitespace matches PCRE `/\s/` without `/u`: space, \t, \n, \v, \f, \r.
func splitASCIIWhitespace(s string) []string {
	var parts []string
	i := 0
	for i < len(s) {
		for i < len(s) && isASCIIWhitespace(s[i]) {
			i++
		}
		start := i
		for i < len(s) && !isASCIIWhitespace(s[i]) {
			i++
		}
		if start < i {
			parts = append(parts, s[start:i])
			// Stop scanning past 6 tokens; anything > 5 fields is invalid anyway.
			if len(parts) > 5 {
				break
			}
		}
	}
	return parts
}

func isASCIIWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' || b == '\v'
}

// Expression returns the canonical space-separated five-field cron expression.
//
// PHP equivalent: Cron\CronExpression::getExpression().
func (e *Expression) Expression() string {
	return strings.Join(e.parts[:], " ")
}

// String returns the canonical space-separated five-field cron expression.
//
// PHP equivalent: Cron\CronExpression::__toString().
func (e *Expression) String() string {
	return e.Expression()
}

// Part returns the field expression at pos and true, or ("", false) if pos is
// outside Minute..Weekday (0..4).
//
// PHP equivalent: Cron\CronExpression::getExpression($part).
func (e *Expression) Part(pos FieldPosition) (string, bool) {
	if !pos.valid() {
		return "", false
	}
	return e.parts[pos], true
}

// Parts returns a fresh five-element slice containing the expression's parts in
// order: minute, hour, day, month, weekday.
//
// PHP equivalent: Cron\CronExpression::getParts().
func (e *Expression) Parts() []string {
	out := make([]string, 5)
	copy(out, e.parts[:])
	return out
}

// MaxIterations returns the expression's configured iteration budget.
func (e *Expression) MaxIterations() int {
	return e.maxIterations
}

// WithPart returns a new [*Expression] with the field at pos replaced by value.
// The original expression is not modified. It validates value against pos,
// enforces the question-mark exclusivity rule between Day and Weekday, and
// ensures the resulting canonical expression stays within [MaxExpressionLength].
//
// PHP equivalent: Cron\CronExpression::setPart($position, $value).
func (e *Expression) WithPart(pos FieldPosition, value string) (*Expression, error) {
	if err := ValidateField(pos, value); err != nil {
		return nil, err
	}
	next := e.parts
	next[pos] = value
	if next[Day] == "?" && next[Weekday] == "?" {
		return nil, &Error{
			Kind:        ErrInvalidField,
			Op:          "withPart",
			Position:    pos,
			HasPosition: true,
			Value:       value,
			Message:     "cannot set '?' on both day-of-month and day-of-week",
		}
	}
	totalLen := len(next[0]) + len(next[1]) + len(next[2]) + len(next[3]) + len(next[4]) + 4
	if totalLen > MaxExpressionLength {
		return nil, &Error{
			Kind:        ErrInvalidExpression,
			Op:          "withPart",
			Position:    pos,
			HasPosition: true,
			Message:     fmt.Sprintf("resulting expression length %d exceeds %d", totalLen, MaxExpressionLength),
		}
	}
	return &Expression{
		parts:         next,
		maxIterations: e.maxIterations,
	}, nil
}

// WithMaxIterations returns a new [*Expression] with the given iteration limit
// in the range 1..[MaxAllowedIterations]. The original expression is not
// modified.
//
// PHP equivalent: Cron\CronExpression::setMaxIterationCount($maxIterationCount).
func (e *Expression) WithMaxIterations(n int) (*Expression, error) {
	if n < 1 || n > MaxAllowedIterations {
		return nil, &Error{
			Kind:    ErrInvalidOption,
			Op:      "withMaxIterations",
			Message: fmt.Sprintf("max iterations %d out of range [1, %d]", n, MaxAllowedIterations),
		}
	}
	return &Expression{
		parts:         e.parts,
		maxIterations: n,
	}, nil
}

// IsDue reports whether the cron expression is due at currentTime (ignoring
// seconds and subseconds) in currentTime's timezone. Evaluates directly in O(1)
// time without searching future dates.
//
// PHP equivalent: Cron\CronExpression::isDue($currentTime).
func (e *Expression) IsDue(currentTime time.Time) bool {
	loc := currentTime.Location()
	if loc == nil {
		loc = time.UTC
	}
	truncated := truncateToMinuteInLocation(currentTime, loc)

	if e.parts[Month] != "*" && !monthSpec.isSatisfiedBy(truncated, e.parts[Month], false) {
		return false
	}

	domPart := e.parts[Day]
	dowPart := e.parts[Weekday]
	switch {
	case domPart != "*" && dowPart != "*":
		switch {
		case domPart == "?":
			if !weekdaySpec.isSatisfiedBy(truncated, dowPart, false) {
				return false
			}
		case dowPart == "?":
			if !daySpec.isSatisfiedBy(truncated, domPart, false) {
				return false
			}
		default:
			if !daySpec.isSatisfiedBy(truncated, domPart, false) && !weekdaySpec.isSatisfiedBy(truncated, dowPart, false) {
				return false
			}
		}
	case domPart != "*":
		if !daySpec.isSatisfiedBy(truncated, domPart, false) {
			return false
		}
	case dowPart != "*":
		if !weekdaySpec.isSatisfiedBy(truncated, dowPart, false) {
			return false
		}
	}

	if e.parts[Hour] != "*" && !hourSpec.isSatisfiedBy(truncated, e.parts[Hour], false) {
		return false
	}
	if e.parts[Minute] != "*" && !minuteSpec.isSatisfiedBy(truncated, e.parts[Minute], false) {
		return false
	}
	return true
}

// IsDueIn reports whether the cron expression is due at currentTime evaluated in
// the named IANA timezone.
//
// PHP equivalent: Cron\CronExpression::isDue($currentTime, $timeZone).
func (e *Expression) IsDueIn(currentTime time.Time, timezone string) (bool, error) {
	if err := validateTimezoneName("isDue", timezone); err != nil {
		return false, err
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		snippet := truncateSnippet(timezone)
		return false, &Error{
			Kind:    ErrInvalidTimezone,
			Op:      "isDue",
			Value:   snippet,
			Message: fmt.Sprintf("unknown timezone %q", snippet),
			Err:     err,
		}
	}
	return e.IsDue(currentTime.In(loc)), nil
}

// NextRunDate calculates the next run date relative to currentTime.
//
// PHP equivalent: Cron\CronExpression::getNextRunDate($currentTime, $nth, $allowCurrentDate, $timeZone).
func (e *Expression) NextRunDate(currentTime time.Time, opts ...RunOption) (time.Time, error) {
	cfg, loc, err := resolveRunConfig(currentTime, opts)
	if err != nil {
		return time.Time{}, err
	}
	return e.runDate(currentTime, cfg.nth, false, cfg.allowCurrent, loc)
}

// PreviousRunDate calculates the previous run date relative to currentTime.
//
// PHP equivalent: Cron\CronExpression::getPreviousRunDate($currentTime, $nth, $allowCurrentDate, $timeZone).
func (e *Expression) PreviousRunDate(currentTime time.Time, opts ...RunOption) (time.Time, error) {
	cfg, loc, err := resolveRunConfig(currentTime, opts)
	if err != nil {
		return time.Time{}, err
	}
	return e.runDate(currentTime, cfg.nth, true, cfg.allowCurrent, loc)
}

// MultipleRunDates calculates up to total run dates relative to currentTime.
// Use [WithInvert](true) to retrieve previous dates, [WithAllowCurrent](true) to
// include currentTime if it matches, and [WithLocation] or [WithTimezone] to
// override the timezone.
//
// Matching PHP's getMultipleRunDates, if no further match can be found within
// the iteration limit mid-sequence, the dates collected so far are returned
// without error. Invalid arguments (such as total < 0 or total > [MaxMultipleRunDates]
// or an unknown timezone) return an error immediately.
//
// PHP equivalent: Cron\CronExpression::getMultipleRunDates($total, $currentTime, $invert, $allowCurrentDate, $timeZone).
func (e *Expression) MultipleRunDates(total int, currentTime time.Time, opts ...RunOption) ([]time.Time, error) {
	if total < 0 || total > MaxMultipleRunDates {
		return nil, &Error{
			Kind:    ErrInvalidOption,
			Op:      "multipleRunDates",
			Message: fmt.Sprintf("total %d out of range [0, %d]", total, MaxMultipleRunDates),
		}
	}
	cfg, loc, err := resolveRunConfig(currentTime, opts)
	if err != nil {
		return nil, err
	}
	return e.multipleRunDates(total, currentTime, cfg.invert, cfg.allowCurrent, loc), nil
}

// NextRunDates is a convenience wrapper around [Expression.MultipleRunDates]
// that always searches forward.
func (e *Expression) NextRunDates(total int, currentTime time.Time, opts ...RunOption) ([]time.Time, error) {
	withForward := make([]RunOption, 0, len(opts)+1)
	withForward = append(withForward, opts...)
	withForward = append(withForward, WithInvert(false))
	return e.MultipleRunDates(total, currentTime, withForward...)
}

// PreviousRunDates is a convenience wrapper around [Expression.MultipleRunDates]
// that always searches backward.
func (e *Expression) PreviousRunDates(total int, currentTime time.Time, opts ...RunOption) ([]time.Time, error) {
	withBackward := make([]RunOption, 0, len(opts)+1)
	withBackward = append(withBackward, opts...)
	withBackward = append(withBackward, WithInvert(true))
	return e.MultipleRunDates(total, currentTime, withBackward...)
}

func resolveRunConfig(currentTime time.Time, opts []RunOption) (runConfig, *time.Location, error) {
	var cfg runConfig
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		if err := opt(&cfg); err != nil {
			return cfg, nil, err
		}
	}
	loc, err := cfg.resolveLocation(currentTime)
	if err != nil {
		return cfg, nil, err
	}
	return cfg, loc, nil
}

func (e *Expression) multipleRunDates(total int, currentTime time.Time, invert, allowCurrent bool, loc *time.Location) []time.Time {
	if total == 0 {
		return []time.Time{}
	}
	cur := currentTime.In(loc)
	matches := make([]time.Time, 0, total)
	allow := allowCurrent
	for range total {
		result, err := e.runDate(cur, 0, invert, allow, loc)
		if err != nil {
			break
		}
		allow = false
		cur = result
		matches = append(matches, result)
	}
	return matches
}

// truncateToMinuteInLocation drops seconds and subseconds from t in loc while
// preserving the exact DST offset side during fall-back overlaps.
func truncateToMinuteInLocation(t time.Time, loc *time.Location) time.Time {
	inLoc := t.In(loc)
	return inLoc.Add(-time.Duration(inLoc.Second())*time.Second - time.Duration(inLoc.Nanosecond()))
}

var evalOrder = [5]FieldPosition{Month, Day, Weekday, Hour, Minute}

func (e *Expression) runDate(currentTime time.Time, nth int, invert, allowCurrent bool, loc *time.Location) (time.Time, error) {
	currentDate := truncateToMinuteInLocation(currentTime, loc)

	// When both day-of-month and day-of-week are non-wildcard, evaluate DOM and DOW
	// branches with OR semantics, deduplicating overlapping instants and ordering
	// chronologically by UTC instant (so nth never double-counts overlaps or reverses
	// DST fall-back folds).
	domPart := e.parts[Day]
	dowPart := e.parts[Weekday]
	if domPart != "*" && dowPart != "*" {
		if domPart == "?" {
			dowExpr := &Expression{
				parts:         [5]string{e.parts[Minute], e.parts[Hour], "*", e.parts[Month], dowPart},
				maxIterations: e.maxIterations,
			}
			return dowExpr.runDate(currentDate, nth, invert, allowCurrent, loc)
		}
		if dowPart == "?" {
			domExpr := &Expression{
				parts:         [5]string{e.parts[Minute], e.parts[Hour], domPart, e.parts[Month], "*"},
				maxIterations: e.maxIterations,
			}
			return domExpr.runDate(currentDate, nth, invert, allowCurrent, loc)
		}

		domExpr := &Expression{
			parts:         [5]string{e.parts[Minute], e.parts[Hour], domPart, e.parts[Month], "*"},
			maxIterations: e.maxIterations,
		}
		dowExpr := &Expression{
			parts:         [5]string{e.parts[Minute], e.parts[Hour], "*", e.parts[Month], dowPart},
			maxIterations: e.maxIterations,
		}

		var (
			domCand, dowCand time.Time
			domOK, dowOK     bool
			domDone, dowDone bool
			domCur           = currentDate
			dowCur           = currentDate
			domAllow         = allowCurrent
			dowAllow         = allowCurrent
		)

		fetchDOM := func() {
			if domOK || domDone {
				return
			}
			t, err := domExpr.runDate(domCur, 0, invert, domAllow, loc)
			if err != nil {
				domDone = true
				return
			}
			domCand = t
			domCur = t
			domAllow = false
			domOK = true
		}
		fetchDOW := func() {
			if dowOK || dowDone {
				return
			}
			t, err := dowExpr.runDate(dowCur, 0, invert, dowAllow, loc)
			if err != nil {
				dowDone = true
				return
			}
			dowCand = t
			dowCur = t
			dowAllow = false
			dowOK = true
		}

		var chosen time.Time
		for step := 0; step <= nth; step++ {
			fetchDOM()
			fetchDOW()
			if !domOK && !dowOK {
				return time.Time{}, &Error{
					Kind:    ErrImpossibleExpression,
					Op:      "runDate",
					Value:   truncateSnippet(e.Expression()),
					Message: "impossible CRON expression",
				}
			}
			switch {
			case domOK && !dowOK:
				chosen = domCand
				domOK = false
			case !domOK && dowOK:
				chosen = dowCand
				dowOK = false
			case domCand.Equal(dowCand):
				// Deduplicate overlapping DOM and DOW matches.
				chosen = domCand
				domOK = false
				dowOK = false
			case (!invert && domCand.Before(dowCand)) || (invert && domCand.After(dowCand)):
				chosen = domCand
				domOK = false
			default:
				chosen = dowCand
				dowOK = false
			}
		}
		return chosen, nil
	}

	// Build active (non-wildcard) field list in evaluation order and pre-expand
	// hour/minute lists once so search iterations do zero per-step parsing.
	type activeField struct {
		spec        fieldSpec
		part        string
		preExpanded []int
	}
	active := make([]activeField, 0, 5)
	var expandedMinutes []int
	for _, pos := range evalOrder {
		part := e.parts[pos]
		if part == "*" {
			continue
		}
		spec, _ := specForPosition(pos)
		var expanded []int
		if pos == Hour || pos == Minute {
			expanded = spec.expandRange(part)
			if pos == Minute {
				expandedMinutes = expanded
			}
		}
		active = append(active, activeField{spec: spec, part: part, preExpanded: expanded})
	}

	minutePart := e.parts[Minute]
	if minutePart == "*" {
		minutePart = ""
	}

	nextRun := currentDate
	remainingSkip := nth

	for range e.maxIterations {
		matchedAll := true
		for _, af := range active {
			if !af.spec.isSatisfiedBy(nextRun, af.part, invert) {
				nextRun = af.spec.increment(nextRun, invert, af.part, af.preExpanded)
				matchedAll = false
				break
			}
		}
		if !matchedAll {
			continue
		}

		if (!allowCurrent && nextRun.Equal(currentDate)) || remainingSkip > 0 {
			if allowCurrent || !nextRun.Equal(currentDate) {
				remainingSkip--
			}
			nextRun = minuteSpec.increment(nextRun, invert, minutePart, expandedMinutes)
			continue
		}

		return nextRun, nil
	}

	return time.Time{}, &Error{
		Kind:    ErrImpossibleExpression,
		Op:      "runDate",
		Value:   truncateSnippet(e.Expression()),
		Message: "impossible CRON expression",
	}
}
