// Provenance: ported from dragonmantank/cron-expression v3.6.1 (commit 4189372ffeff09bf14f731f67a9de90c7b413ebe), MIT License.

package cron

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// FieldPosition identifies one of the five fields in a standard cron expression.
//
// PHP equivalent: Cron\CronExpression::MINUTE, HOUR, DAY, MONTH, WEEKDAY.
type FieldPosition int

const (
	// Minute is position 0 (0-59).
	Minute FieldPosition = 0
	// Hour is position 1 (0-23).
	Hour FieldPosition = 1
	// Day is position 2, day of month (1-31, ?, L, W, LW).
	Day FieldPosition = 2
	// Month is position 3 (1-12 or JAN-DEC).
	Month FieldPosition = 3
	// Weekday is position 4, day of week (0-7 or MON-SUN, ?, L, #).
	Weekday FieldPosition = 4
)

// String returns the human-readable name of the field position.
func (p FieldPosition) String() string {
	switch p {
	case Minute:
		return "minute"
	case Hour:
		return "hour"
	case Day:
		return "day"
	case Month:
		return "month"
	case Weekday:
		return "weekday"
	default:
		return "unknown"
	}
}

func (p FieldPosition) valid() bool {
	return p >= Minute && p <= Weekday
}

type fieldSpec struct {
	pos        FieldPosition
	rangeStart int
	rangeEnd   int
	literals   map[string]int
}

var (
	minuteSpec = fieldSpec{
		pos:        Minute,
		rangeStart: 0,
		rangeEnd:   59,
	}
	hourSpec = fieldSpec{
		pos:        Hour,
		rangeStart: 0,
		rangeEnd:   23,
	}
	daySpec = fieldSpec{
		pos:        Day,
		rangeStart: 1,
		rangeEnd:   31,
	}
	monthSpec = fieldSpec{
		pos:        Month,
		rangeStart: 1,
		rangeEnd:   12,
		literals: map[string]int{
			"JAN": 1, "FEB": 2, "MAR": 3, "APR": 4,
			"MAY": 5, "JUN": 6, "JUL": 7, "AUG": 8,
			"SEP": 9, "OCT": 10, "NOV": 11, "DEC": 12,
		},
	}
	weekdaySpec = fieldSpec{
		pos:        Weekday,
		rangeStart: 0,
		rangeEnd:   7,
		literals: map[string]int{
			"MON": 1, "TUE": 2, "WED": 3, "THU": 4,
			"FRI": 5, "SAT": 6, "SUN": 7,
		},
	}
)

func specForPosition(pos FieldPosition) (fieldSpec, bool) {
	switch pos {
	case Minute:
		return minuteSpec, true
	case Hour:
		return hourSpec, true
	case Day:
		return daySpec, true
	case Month:
		return monthSpec, true
	case Weekday:
		return weekdaySpec, true
	default:
		return fieldSpec{}, false
	}
}

func (s fieldSpec) fullRangeLen() int {
	return s.rangeEnd - s.rangeStart + 1
}

func (s fieldSpec) fullRangeAt(idx int) int {
	return s.rangeStart + idx
}

func (s fieldSpec) convertLiteral(value string) string {
	if len(s.literals) == 0 {
		return value
	}
	if n, ok := s.literals[strings.ToUpper(value)]; ok {
		return strconv.Itoa(n)
	}
	return value
}

// validateField validates a raw cron field value for the given position without
// unbounded recursion and enforces [MaxListItems] and [MaxFieldLength].
func (s fieldSpec) validate(value string) bool {
	if len(value) == 0 || len(value) > MaxFieldLength {
		return false
	}

	// Day-of-month forbids combining lists with W or L (DayOfMonthField::validate).
	if s.pos == Day && strings.ContainsRune(value, ',') &&
		(strings.ContainsRune(value, 'W') || strings.ContainsRune(value, 'L')) {
		return false
	}

	if strings.ContainsRune(value, ',') {
		items := strings.Split(value, ",")
		if len(items) > MaxListItems {
			return false
		}
		for _, item := range items {
			if !s.validateItem(item) {
				return false
			}
		}
		return true
	}

	return s.validateItem(value)
}

func (s fieldSpec) validateItem(value string) bool {
	if len(value) == 0 {
		return false
	}

	switch s.pos {
	case Day:
		if value == "?" || value == "L" || value == "LW" {
			return true
		}
		if strings.HasSuffix(value, "W") {
			prefix := strings.TrimSuffix(value, "W")
			if prefix == "" || strings.ContainsAny(prefix, ",W") {
				return false
			}
			// Only a single valid day number (1-31) or L (handled above) is valid before W.
			return s.validateSingleNumber(prefix)
		}
	case Weekday:
		if value == "?" {
			return true
		}
		if strings.ContainsRune(value, '#') {
			if strings.Count(value, "#") != 1 {
				return false
			}
			dowPart, nthPart, _ := strings.Cut(value, "#")
			dowPart = s.convertLiteral(dowPart)
			nth, ok := parseUnsignedInt(nthPart)
			if !ok || nth < 1 || nth > 5 {
				return false
			}
			return s.validateSingleNumber(dowPart)
		}
		if strings.HasSuffix(value, "L") {
			prefix := strings.TrimSuffix(value, "L")
			if prefix == "" || strings.ContainsAny(prefix, ",L#") {
				return false
			}
			prefix = s.convertLiteral(prefix)
			return s.validateSingleNumber(prefix)
		}
	}

	return s.validateBasic(value)
}

func (s fieldSpec) validateBasic(value string) bool {
	value = s.convertLiteral(value)
	if value == "*" {
		return true
	}

	if strings.ContainsRune(value, '/') {
		if strings.Count(value, "/") != 1 {
			return false
		}
		rangePart, stepPart, _ := strings.Cut(value, "/")
		if rangePart == "" || stepPart == "" {
			return false
		}
		// PHP AbstractField::validate rejects plain numeric ranges before '/'.
		// For example, "0/5" and "1/10" are invalid.
		if isDigitsOnly(s.convertLiteral(rangePart)) {
			return false
		}
		if !s.validateRangeOrWildcard(rangePart) {
			return false
		}
		// PHP uses filter_var($step, FILTER_VALIDATE_INT) which rejects 0,
		// leading zeros like "05", and non-integers; we also require step >= 1.
		return isValidStep(stepPart)
	}

	if strings.ContainsRune(value, '-') {
		return s.validateRange(value)
	}

	return s.validateSingleNumber(value)
}

func (s fieldSpec) validateRangeOrWildcard(value string) bool {
	if value == "*" {
		return true
	}
	if strings.ContainsRune(value, '-') {
		return s.validateRange(value)
	}
	return false
}

func (s fieldSpec) validateRange(value string) bool {
	if strings.Count(value, "-") != 1 {
		return false
	}
	startStr, endStr, _ := strings.Cut(value, "-")
	startStr = s.convertLiteral(startStr)
	endStr = s.convertLiteral(endStr)
	if startStr == "*" || endStr == "*" {
		return false
	}
	return s.validateSingleNumber(startStr) && s.validateSingleNumber(endStr)
}

func (s fieldSpec) validateSingleNumber(value string) bool {
	n, ok := parseUnsignedInt(value)
	if !ok {
		return false
	}
	return n >= s.rangeStart && n <= s.rangeEnd
}

func isDigitsOnly(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func parseUnsignedInt(s string) (int, bool) {
	if !isDigitsOnly(s) || len(s) > 10 {
		return 0, false
	}
	// Parse within signed 32-bit range so 32-bit (386) and 64-bit architectures
	// accept identical numeric and step bounds (0..2147483647).
	n, err := strconv.ParseInt(s, 10, 32)
	if err != nil || n < 0 {
		return 0, false
	}
	return int(n), true
}

func isValidStep(s string) bool {
	if !isDigitsOnly(s) || len(s) > 10 {
		return false
	}
	// Match PHP filter_var(FILTER_VALIDATE_INT): no leading zeros ("0" or "05").
	if s[0] == '0' {
		return false
	}
	// Use 32-bit bound so step validation is identical on 32-bit and 64-bit targets.
	n, err := strconv.ParseInt(s, 10, 32)
	if err != nil || n <= 0 {
		return false
	}
	return true
}

// isSatisfied evaluates a single non-list numeric/range/step expression against dateValue.
func (s fieldSpec) isSatisfied(dateValue int, value string) bool {
	if strings.ContainsRune(value, '/') {
		return s.isInIncrementsOfRanges(dateValue, value)
	}
	if strings.ContainsRune(value, '-') {
		return s.isInRange(dateValue, value)
	}
	if value == "*" {
		return true
	}
	n, ok := parseUnsignedInt(s.convertLiteral(value))
	if !ok {
		return false
	}
	return dateValue == n
}

func (s fieldSpec) isInRange(dateValue int, value string) bool {
	startStr, endStr, ok := strings.Cut(value, "-")
	if !ok {
		return false
	}
	startStr = s.convertLiteral(strings.TrimSpace(startStr))
	endStr = s.convertLiteral(strings.TrimSpace(endStr))
	start, ok1 := parseUnsignedInt(startStr)
	end, ok2 := parseUnsignedInt(endStr)
	if !ok1 || !ok2 {
		return false
	}
	return dateValue >= start && dateValue <= end
}

func (s fieldSpec) isInIncrementsOfRanges(dateValue int, value string) bool {
	rangePart, stepPart, ok := strings.Cut(value, "/")
	if !ok {
		return false
	}
	rangePart = strings.TrimSpace(rangePart)
	stepPart = strings.TrimSpace(stepPart)
	step, ok := parseUnsignedInt(stepPart)
	if !ok || step <= 0 {
		return false
	}

	var rangeStart, rangeEnd int
	if rangePart == "*" {
		rangeStart = s.rangeStart
		rangeEnd = s.rangeEnd
	} else {
		startStr, endStr, hasDash := strings.Cut(rangePart, "-")
		startStr = s.convertLiteral(strings.TrimSpace(startStr))
		var ok1 bool
		rangeStart, ok1 = parseUnsignedInt(startStr)
		if !ok1 {
			return false
		}
		if hasDash {
			endStr = s.convertLiteral(strings.TrimSpace(endStr))
			var ok2 bool
			rangeEnd, ok2 = parseUnsignedInt(endStr)
			if !ok2 {
				return false
			}
		} else {
			rangeEnd = rangeStart
		}
	}

	if rangeStart < s.rangeStart || rangeStart > s.rangeEnd || rangeStart > rangeEnd {
		return false
	}
	if rangeEnd < s.rangeStart || rangeEnd > s.rangeEnd {
		return false
	}

	// Preserve PHP's wrap-around semantics for steps > rangeEnd (issue #6 / #89).
	if step > s.rangeEnd {
		wrapped := s.fullRangeAt(step % s.fullRangeLen())
		return dateValue == wrapped
	}
	if step > (rangeEnd - rangeStart) {
		return dateValue == rangeStart
	}
	if dateValue < rangeStart || dateValue > rangeEnd {
		return false
	}
	return (dateValue-rangeStart)%step == 0
}

// expandRange expands a field expression (single, list, range, or step) into sorted
// integer values for increment/decrement jumping in MinutesField and HoursField.
func (s fieldSpec) expandRange(expr string) []int {
	parts := strings.Split(expr, ",")
	values := make([]int, 0, len(parts)*4)

	for _, raw := range parts {
		part := s.convertLiteral(strings.TrimSpace(raw))
		if part == "" {
			continue
		}

		if strings.ContainsRune(part, '/') {
			rangePart, stepPart, _ := strings.Cut(part, "/")
			rangePart = strings.TrimSpace(rangePart)
			stepPart = strings.TrimSpace(stepPart)
			step, ok := parseUnsignedInt(stepPart)
			if !ok || step <= 0 {
				continue
			}

			var offset, to int
			if rangePart == "*" {
				offset = s.rangeStart
				to = s.rangeEnd
			} else {
				startStr, endStr, hasDash := strings.Cut(rangePart, "-")
				startStr = s.convertLiteral(strings.TrimSpace(startStr))
				var ok1 bool
				offset, ok1 = parseUnsignedInt(startStr)
				if !ok1 {
					continue
				}
				if hasDash {
					endStr = s.convertLiteral(strings.TrimSpace(endStr))
					var ok2 bool
					to, ok2 = parseUnsignedInt(endStr)
					if !ok2 {
						continue
					}
				} else {
					to = s.rangeEnd
				}
			}

			// Match PHP AbstractField::getRangeForExpression:
			// steps >= rangeEnd wrap around using fullRange[step % count(fullRange)].
			if step >= s.rangeEnd {
				values = append(values, s.fullRangeAt(step%s.fullRangeLen()))
			} else {
				for v := offset; v <= to; v += step {
					values = append(values, v)
				}
			}
			continue
		}

		if strings.ContainsRune(part, '-') {
			startStr, endStr, _ := strings.Cut(part, "-")
			startStr = s.convertLiteral(strings.TrimSpace(startStr))
			endStr = s.convertLiteral(strings.TrimSpace(endStr))
			start, ok1 := parseUnsignedInt(startStr)
			end, ok2 := parseUnsignedInt(endStr)
			if !ok1 || !ok2 {
				continue
			}
			for v := start; v <= end; v++ {
				values = append(values, v)
			}
			continue
		}

		if part == "*" {
			for v := s.rangeStart; v <= s.rangeEnd; v++ {
				values = append(values, v)
			}
			continue
		}

		if n, ok := parseUnsignedInt(part); ok {
			values = append(values, n)
		}
	}

	slices.Sort(values)
	return slices.Compact(values)
}

func (s fieldSpec) isSatisfiedBy(t time.Time, part string, invert bool) bool {
	if !strings.ContainsRune(part, ',') {
		return s.isItemSatisfiedBy(t, part, invert)
	}
	for item := range strings.SplitSeq(part, ",") {
		if s.isItemSatisfiedBy(t, strings.TrimSpace(item), invert) {
			return true
		}
	}
	return false
}

func (s fieldSpec) isItemSatisfiedBy(t time.Time, value string, invert bool) bool {
	switch s.pos {
	case Minute:
		if value == "?" {
			return true
		}
		return s.isSatisfied(t.Minute(), value)

	case Hour:
		return s.isHourSatisfiedBy(t, value, invert)

	case Day:
		return s.isDaySatisfiedBy(t, value)

	case Month:
		if value == "?" {
			return true
		}
		return s.isSatisfied(int(t.Month()), s.convertLiteral(value))

	case Weekday:
		return s.isWeekdaySatisfiedBy(t, value)
	}
	return false
}

// isHourSatisfiedBy reproduces HoursField::isSatisfiedBy including DST spring-forward
// and fall-back boundary matching.
func (s fieldSpec) isHourSatisfiedBy(t time.Time, value string, invert bool) bool {
	checkValue := t.Hour()
	if s.isSatisfied(checkValue, value) {
		return true
	}

	// Check if t sits within 1 hour after a DST transition (HoursField::getPastTransition).
	start, _ := t.ZoneBounds()
	if !start.IsZero() && start.Unix() > t.Unix()-3600 {
		_, lastOffset := t.Add(-time.Hour).Zone()
		_, nextOffset := t.Add(time.Hour).Zone()
		offsetChange := nextOffset - lastOffset
		if offsetChange >= 3600 {
			return s.isSatisfied(checkValue-1, value)
		}
		if !invert && offsetChange <= -3600 {
			return s.isSatisfied(checkValue+1, value)
		}
	}

	return false
}

func (s fieldSpec) isDaySatisfiedBy(t time.Time, value string) bool {
	if value == "?" {
		return true
	}

	lastDay := daysInMonth(t.Year(), t.Month())
	if value == "L" {
		return t.Day() == lastDay
	}

	if value == "LW" {
		nearest := nearestWeekday(t.Year(), t.Month(), lastDay)
		return t.Day() == nearest
	}

	if prefix, ok := strings.CutSuffix(value, "W"); ok {
		targetDay, ok := parseUnsignedInt(prefix)
		if !ok || targetDay < 1 || targetDay > 31 {
			return false
		}
		// Match nearest weekday in the current month without crossing month bounds.
		// If targetDay exceeds the month's length (e.g. 31W in a 30-day month),
		// clamp to the month's last day to avoid rolling into next month.
		if targetDay > lastDay {
			return false
		}
		nearest := nearestWeekday(t.Year(), t.Month(), targetDay)
		return t.Day() == nearest
	}

	return s.isSatisfied(t.Day(), value)
}

func nearestWeekday(year int, month time.Month, targetDay int) int {
	lastDay := daysInMonth(year, month)
	if targetDay > lastDay {
		targetDay = lastDay
	}
	wd := time.Date(year, month, targetDay, 0, 0, 0, 0, time.UTC).Weekday()
	switch wd {
	case time.Saturday:
		if targetDay == 1 {
			return 3
		}
		return targetDay - 1
	case time.Sunday:
		if targetDay == lastDay {
			return targetDay - 2
		}
		return targetDay + 1
	default:
		return targetDay
	}
}

func (s fieldSpec) isWeekdaySatisfiedBy(t time.Time, value string) bool {
	if value == "?" {
		return true
	}

	value = s.convertLiteral(value)

	// Last specific weekday of the month (e.g. 5L, FRIL, 7L).
	if prefix, ok := strings.CutSuffix(value, "L"); ok && prefix != "" {
		w, ok := parseUnsignedInt(s.convertLiteral(prefix))
		if !ok || w < 0 || w > 7 {
			return false
		}
		targetW := w % 7 // 0 = Sunday .. 6 = Saturday
		lastDay := daysInMonth(t.Year(), t.Month())
		remaining := lastDay - t.Day()
		return int(t.Weekday()) == targetW && remaining < 7
	}

	// Nth weekday of the month (e.g. 5#2, MON#1, SUN#3).
	if strings.ContainsRune(value, '#') {
		dowStr, nthStr, ok := strings.Cut(value, "#")
		if !ok {
			return false
		}
		nth, ok := parseUnsignedInt(nthStr)
		if !ok || nth < 1 || nth > 5 {
			return false
		}
		dowStr = s.convertLiteral(dowStr)
		dow, ok := parseUnsignedInt(dowStr)
		if !ok || dow < 0 || dow > 7 {
			return false
		}
		if dow == 0 {
			dow = 7
		}
		isoWeekday := isoWeekdayOf(t.Weekday())
		if isoWeekday != dow {
			return false
		}
		return ((t.Day()-1)/7)+1 == nth
	}

	// Normalize 7-x -> 0-x and x-0 -> x-7 in ranges (DayOfWeekField::isSatisfiedBy).
	if strings.ContainsRune(value, '-') {
		startStr, endStr, _ := strings.Cut(value, "-")
		startStr = s.convertLiteral(strings.TrimSpace(startStr))
		endStr = s.convertLiteral(strings.TrimSpace(endStr))
		// Handle optional /step suffix on the end side.
		var stepSuffix string
		if baseEnd, stepPart, hasStep := strings.Cut(endStr, "/"); hasStep {
			endStr = baseEnd
			stepSuffix = "/" + stepPart
		}
		if startStr == "7" {
			startStr = "0"
		} else if endStr == "0" {
			endStr = "7"
		}
		value = startStr + "-" + endStr + stepSuffix
	}

	// Choose ISO (1-7, Sun=7) if '7' appears in value; otherwise 0-6 (Sun=0).
	var fieldValue int
	if strings.ContainsRune(value, '7') {
		fieldValue = isoWeekdayOf(t.Weekday())
	} else {
		fieldValue = int(t.Weekday())
	}

	return s.isSatisfied(fieldValue, value)
}

func isoWeekdayOf(w time.Weekday) int {
	if w == time.Sunday {
		return 7
	}
	return int(w)
}

func daysInMonth(year int, month time.Month) int {
	// Day 0 of month+1 is the last day of month.
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// setWallTime constructs (year, month, day, hour, minute) in loc with PHP-compatible
// spring-forward gap resolution: when (hour, minute) falls inside a nonexistent
// DST gap, Go's time.Date resolves it backward into the pre-transition offset,
// whereas PHP's DateTime::setTime rolls forward past the gap by the offset delta.
func setWallTime(year int, month time.Month, day, hour, minute int, loc *time.Location) time.Time {
	cal := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	y, m, d := cal.Year(), cal.Month(), cal.Day()
	res := time.Date(y, m, d, hour, minute, 0, 0, loc)
	if res.Year() != y || res.Month() != m || res.Day() != d || res.Hour() != hour || res.Minute() != minute {
		_, end := res.ZoneBounds()
		if !end.IsZero() {
			_, preOff := res.Zone()
			_, postOff := end.Zone()
			if delta := postOff - preOff; delta > 0 {
				res = res.Add(time.Duration(delta) * time.Second)
			}
		}
	}
	return res
}

// increment advances (or retreats when invert is true) t to the next candidate
// instant for this field, faithfully matching dragonmantank/cron-expression's
// DST-safe stepping behavior. Precomputed expandedHours / expandedMinutes avoid
// repeated parsing inside tight search loops.
func (s fieldSpec) increment(t time.Time, invert bool, part string, preExpanded []int) time.Time {
	switch s.pos {
	case Month:
		if !invert {
			return setWallTime(t.Year(), t.Month()+1, 1, 0, 0, t.Location())
		}
		return setWallTime(t.Year(), t.Month(), 0, 23, 59, t.Location())

	case Day, Weekday:
		if !invert {
			return setWallTime(t.Year(), t.Month(), t.Day()+1, 0, 0, t.Location())
		}
		return setWallTime(t.Year(), t.Month(), t.Day()-1, 23, 59, t.Location())

	case Hour:
		return s.incrementHour(t, invert, part, preExpanded)

	case Minute:
		return s.incrementMinute(t, invert, part, preExpanded)
	}
	return t
}

func setTimeHour(t time.Time, invert bool, originalUnix int64) time.Time {
	targetMin := 0
	if invert {
		targetMin = 59
	}
	// Preserve t's DST fold when staying within the same local hour (matching PHP 8.1+ DateTime::setTime).
	candidate := t.Add(time.Duration(targetMin-t.Minute()) * time.Minute)
	if candidate.Hour() == t.Hour() && candidate.Minute() == targetMin && candidate.Day() == t.Day() {
		t = candidate
	} else {
		t = setWallTime(t.Year(), t.Month(), t.Day(), t.Hour(), targetMin, t.Location())
	}
	actualUnix := t.Unix()
	if !invert && actualUnix <= originalUnix {
		t = t.Add(time.Hour)
	} else if invert && actualUnix >= originalUnix {
		t = t.Add(-time.Hour)
	}
	return t
}

func (s fieldSpec) incrementHour(t time.Time, invert bool, part string, hours []int) time.Time {
	originalUnix := t.Unix()

	if part == "" || part == "*" {
		if invert {
			t = t.Add(-time.Hour)
		} else {
			t = t.Add(time.Hour)
		}
		return setTimeHour(t, invert, originalUnix)
	}

	if hours == nil {
		hours = s.expandRange(part)
	}
	if len(hours) == 0 {
		if invert {
			t = t.Add(-time.Hour)
		} else {
			t = t.Add(time.Hour)
		}
		return setTimeHour(t, invert, originalUnix)
	}

	currentHour := t.Hour()
	position := 0
	if invert {
		position = len(hours) - 1
	}
	if len(hours) > 1 {
		for i := 0; i < len(hours)-1; i++ {
			if (!invert && currentHour >= hours[i] && currentHour < hours[i+1]) ||
				(invert && currentHour > hours[i] && currentHour <= hours[i+1]) {
				if invert {
					position = i
				} else {
					position = i + 1
				}
				break
			}
		}
	}

	target := hours[position]
	originalHour := t.Hour()
	originalDST := t.IsDST()
	originalDay := t.Day()
	_, previousOffset := t.Zone()

	if !invert {
		if originalHour >= target {
			distance := 24 - originalHour
			t = t.Add(time.Duration(distance) * time.Hour)

			actualDay := t.Day()
			actualHour := t.Hour()
			if actualDay != originalDay+1 && actualHour != 0 {
				_, curOffset := t.Zone()
				offsetChange := previousOffset - curOffset
				t = t.Add(time.Duration(offsetChange) * time.Second)
			}
			originalHour = t.Hour()
		}
		distance := target - originalHour
		t = t.Add(time.Duration(distance) * time.Hour)
	} else {
		if originalHour <= target {
			distance := originalHour + 1
			t = t.Add(-time.Duration(distance) * time.Hour)

			actualDay := t.Day()
			actualHour := t.Hour()
			if actualDay != originalDay-1 && actualHour != 23 {
				_, curOffset := t.Zone()
				offsetChange := previousOffset - curOffset
				t = t.Add(time.Duration(offsetChange) * time.Second)
			}
			originalHour = t.Hour()
		}
		distance := originalHour - target
		t = t.Add(-time.Duration(distance) * time.Hour)
	}

	actualDST := t.IsDST()
	if !originalDST && actualDST {
		t = t.Add(-time.Hour)
	}

	t = setTimeHour(t, invert, originalUnix)

	actualHour := t.Hour()
	if invert && (actualHour == target-1 || (actualHour == 23 && target == 0)) {
		t = t.Add(time.Hour)
		// Sub-hour DST offsets (e.g. Australia/Lord_Howe) can overshoot target hour.
		if t.Hour() != target {
			t = setWallTime(t.Year(), t.Month(), t.Day(), target, 59, t.Location())
		}
	}

	return t
}

func (s fieldSpec) incrementMinute(t time.Time, invert bool, part string, minutes []int) time.Time {
	if part == "" || part == "*" {
		if invert {
			return t.Add(-time.Minute)
		}
		return t.Add(time.Minute)
	}

	if minutes == nil {
		minutes = s.expandRange(part)
	}
	if len(minutes) == 0 {
		if invert {
			return t.Add(-time.Minute)
		}
		return t.Add(time.Minute)
	}

	currentMinute := t.Minute()
	position := 0
	if invert {
		position = len(minutes) - 1
	}
	if len(minutes) > 1 {
		for i := 0; i < len(minutes)-1; i++ {
			if (!invert && currentMinute >= minutes[i] && currentMinute < minutes[i+1]) ||
				(invert && currentMinute > minutes[i] && currentMinute <= minutes[i+1]) {
				if invert {
					position = i
				} else {
					position = i + 1
				}
				break
			}
		}
	}

	target := minutes[position]
	originalMinute := t.Minute()

	if !invert {
		if originalMinute >= target {
			distance := 60 - originalMinute
			t = t.Add(time.Duration(distance) * time.Minute)
			originalMinute = t.Minute()

			// Sub-hour DST offsets (e.g. Australia/Lord_Howe) can skip past target.
			if originalMinute > target {
				return t
			}
		}
		distance := target - originalMinute
		return t.Add(time.Duration(distance) * time.Minute)
	}

	if originalMinute <= target {
		distance := originalMinute + 1
		t = t.Add(-time.Duration(distance) * time.Minute)
		originalMinute = t.Minute()
	}
	distance := originalMinute - target
	return t.Add(-time.Duration(distance) * time.Minute)
}
