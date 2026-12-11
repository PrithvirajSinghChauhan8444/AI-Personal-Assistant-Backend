package scheduler

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	minEveryInterval = 5 * time.Second
	maxCronSearchHrs = 24 * 366 * 2
)

type cronSpec struct {
	minutes  map[int]bool
	hours    map[int]bool
	days     map[int]bool
	months   map[int]bool
	weekdays map[int]bool
	domWild  bool
	dowWild  bool
}

var monthAliases = map[string]int{
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6,
	"jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
}

var weekdayAliases = map[string]int{
	"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6,
}

var cronMacros = map[string]string{
	"@hourly":   "0 * * * *",
	"@daily":    "0 0 * * *",
	"@midnight": "0 0 * * *",
	"@weekly":   "0 0 * * 0",
	"@monthly":  "0 0 1 * *",
	"@weekdays": "0 9 * * 1-5",
	"@weekends": "0 10 * * 0,6",
}

// ValidateScheduleExpr verifies that a cron, macro, or @every expression is valid.
func ValidateScheduleExpr(expr string) error {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return fmt.Errorf("%w: schedule_expr is empty", ErrInvalidSchedule)
	}
	if _, isEvery, err := parseEveryInterval(trimmed); err != nil {
		return err
	} else if isEvery {
		return nil
	}
	_, err := parseCronSpec(trimmed)
	return err
}

// ResolveLocation loads an IANA timezone or falls back to UTC if empty.
func ResolveLocation(tzName string) (*time.Location, error) {
	clean := strings.TrimSpace(tzName)
	if clean == "" || strings.EqualFold(clean, "UTC") {
		return time.UTC, nil
	}
	if strings.EqualFold(clean, "Local") {
		return time.Local, nil
	}
	loc, err := time.LoadLocation(clean)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid timezone %q: %v", ErrInvalidSchedule, tzName, err)
	}
	return loc, nil
}

// ParseAndNextRun computes the next trigger time strictly after `after` in the given timezone.
func ParseAndNextRun(expr, tzName string, after time.Time) (time.Time, error) {
	loc, err := ResolveLocation(tzName)
	if err != nil {
		return time.Time{}, err
	}

	if interval, isEvery, err := parseEveryInterval(expr); err != nil {
		return time.Time{}, err
	} else if isEvery {
		return after.In(loc).Add(interval).UTC(), nil
	}

	spec, err := parseCronSpec(expr)
	if err != nil {
		return time.Time{}, err
	}

	candidate := after.In(loc).Truncate(time.Minute).Add(time.Minute)
	limit := candidate.Add(maxCronSearchHrs * time.Hour)
	for !candidate.After(limit) {
		if spec.matches(candidate) {
			return candidate.UTC(), nil
		}
		candidate = advanceCandidate(candidate, spec)
	}

	return time.Time{}, fmt.Errorf("%w: no matching occurrence within 2 years for %q", ErrInvalidSchedule, expr)
}

func advanceCandidate(t time.Time, spec cronSpec) time.Time {
	if !spec.months[int(t.Month())] {
		nextMonth := time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
		return nextMonth
	}
	if !spec.matchesDay(t) {
		nextDay := time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
		return nextDay
	}
	if !spec.hours[t.Hour()] {
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, t.Location())
	}
	return t.Add(time.Minute)
}

func parseEveryInterval(expr string) (time.Duration, bool, error) {
	lower := strings.ToLower(strings.TrimSpace(expr))
	if !strings.HasPrefix(lower, "@every") {
		return 0, false, nil
	}
	rest := strings.TrimSpace(strings.TrimPrefix(lower, "@every"))
	if rest == "" {
		return 0, true, fmt.Errorf("%w: @every requires a duration (e.g. '@every 15m')", ErrInvalidSchedule)
	}
	dur, err := time.ParseDuration(rest)
	if err != nil {
		return 0, true, fmt.Errorf("%w: invalid @every duration %q: %v", ErrInvalidSchedule, rest, err)
	}
	if dur < minEveryInterval {
		return 0, true, fmt.Errorf("%w: @every duration must be at least %s", ErrInvalidSchedule, minEveryInterval)
	}
	return dur, true, nil
}

func parseCronSpec(expr string) (cronSpec, error) {
	trimmed := strings.TrimSpace(expr)
	if expanded, ok := cronMacros[strings.ToLower(trimmed)]; ok {
		trimmed = expanded
	}
	fields := strings.Fields(trimmed)
	if len(fields) != 5 {
		return cronSpec{}, fmt.Errorf("%w: expected 5 cron fields or macro, got %q", ErrInvalidSchedule, expr)
	}

	minutes, _, err := parseCronField(fields[0], 0, 59, nil)
	if err != nil {
		return cronSpec{}, fmt.Errorf("%w: minute field: %v", ErrInvalidSchedule, err)
	}
	hours, _, err := parseCronField(fields[1], 0, 23, nil)
	if err != nil {
		return cronSpec{}, fmt.Errorf("%w: hour field: %v", ErrInvalidSchedule, err)
	}
	days, domWild, err := parseCronField(fields[2], 1, 31, nil)
	if err != nil {
		return cronSpec{}, fmt.Errorf("%w: day-of-month field: %v", ErrInvalidSchedule, err)
	}
	months, _, err := parseCronField(fields[3], 1, 12, monthAliases)
	if err != nil {
		return cronSpec{}, fmt.Errorf("%w: month field: %v", ErrInvalidSchedule, err)
	}
	weekdays, dowWild, err := parseCronField(fields[4], 0, 7, weekdayAliases)
	if err != nil {
		return cronSpec{}, fmt.Errorf("%w: weekday field: %v", ErrInvalidSchedule, err)
	}
	if weekdays[7] {
		weekdays[0] = true
		delete(weekdays, 7)
	}

	return cronSpec{
		minutes:  minutes,
		hours:    hours,
		days:     days,
		months:   months,
		weekdays: weekdays,
		domWild:  domWild,
		dowWild:  dowWild,
	}, nil
}

func (c cronSpec) matches(t time.Time) bool {
	if !c.months[int(t.Month())] || !c.hours[t.Hour()] || !c.minutes[t.Minute()] {
		return false
	}
	return c.matchesDay(t)
}

func (c cronSpec) matchesDay(t time.Time) bool {
	domMatch := c.days[t.Day()]
	dowMatch := c.weekdays[int(t.Weekday())]
	if c.domWild && c.dowWild {
		return true
	}
	if c.domWild {
		return dowMatch
	}
	if c.dowWild {
		return domMatch
	}
	return domMatch || dowMatch
}

func parseCronField(field string, minVal, maxVal int, aliases map[string]int) (map[int]bool, bool, error) {
	result := make(map[int]bool)
	isWildcard := strings.TrimSpace(field) == "*"
	for _, part := range strings.Split(field, ",") {
		if err := expandCronPart(strings.TrimSpace(part), minVal, maxVal, aliases, result); err != nil {
			return nil, false, err
		}
	}
	if len(result) == 0 {
		return nil, false, fmt.Errorf("empty field %q", field)
	}
	return result, isWildcard, nil
}

func expandCronPart(part string, minVal, maxVal int, aliases map[string]int, out map[int]bool) error {
	if part == "" {
		return fmt.Errorf("empty token")
	}
	rangePart, step := part, 1
	if strings.Contains(part, "/") {
		halves := strings.Split(part, "/")
		if len(halves) != 2 {
			return fmt.Errorf("invalid step expression %q", part)
		}
		parsedStep, err := strconv.Atoi(strings.TrimSpace(halves[1]))
		if err != nil || parsedStep <= 0 {
			return fmt.Errorf("invalid step value in %q", part)
		}
		rangePart = strings.TrimSpace(halves[0])
		step = parsedStep
	}

	start, end, err := parseCronRange(rangePart, minVal, maxVal, aliases)
	if err != nil {
		return err
	}
	for val := start; val <= end; val += step {
		out[val] = true
	}
	return nil
}

func parseCronRange(expr string, minVal, maxVal int, aliases map[string]int) (int, int, error) {
	if expr == "*" {
		return minVal, maxVal, nil
	}
	if strings.Contains(expr, "-") {
		bounds := strings.Split(expr, "-")
		if len(bounds) != 2 {
			return 0, 0, fmt.Errorf("invalid range %q", expr)
		}
		start, err := parseCronAtom(bounds[0], minVal, maxVal, aliases)
		if err != nil {
			return 0, 0, err
		}
		end, err := parseCronAtom(bounds[1], minVal, maxVal, aliases)
		if err != nil {
			return 0, 0, err
		}
		if start > end {
			return 0, 0, fmt.Errorf("range start %d exceeds end %d", start, end)
		}
		return start, end, nil
	}
	single, err := parseCronAtom(expr, minVal, maxVal, aliases)
	if err != nil {
		return 0, 0, err
	}
	return single, single, nil
}

func parseCronAtom(token string, minVal, maxVal int, aliases map[string]int) (int, error) {
	clean := strings.ToLower(strings.TrimSpace(token))
	if aliases != nil {
		if val, ok := aliases[clean]; ok {
			return val, nil
		}
	}
	val, err := strconv.Atoi(clean)
	if err != nil {
		return 0, fmt.Errorf("invalid value %q", token)
	}
	if val < minVal || val > maxVal {
		return 0, fmt.Errorf("value %d out of bounds [%d,%d]", val, minVal, maxVal)
	}
	return val, nil
}

// ParseClockMinutes parses "HH:MM" (24-hour) into minutes since midnight [0, 1439].
func ParseClockMinutes(hhmm string) (int, error) {
	clean := strings.TrimSpace(hhmm)
	parts := strings.Split(clean, ":")
	if len(parts) != 2 {
		return 0, fmt.Errorf("%w: invalid clock time %q (expected HH:MM)", ErrInvalidSchedule, hhmm)
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, fmt.Errorf("%w: invalid hour in %q", ErrInvalidSchedule, hhmm)
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, fmt.Errorf("%w: invalid minute in %q", ErrInvalidSchedule, hhmm)
	}
	return hour*60 + minute, nil
}

// IsWithinClockWindow checks whether `now` falls inside [startHHMM, endHHMM), supporting overnight windows.
func IsWithinClockWindow(now time.Time, startHHMM, endHHMM string) (bool, error) {
	startMin, err := ParseClockMinutes(startHHMM)
	if err != nil {
		return false, err
	}
	endMin, err := ParseClockMinutes(endHHMM)
	if err != nil {
		return false, err
	}
	currentMin := now.Hour()*60 + now.Minute()
	if startMin == endMin {
		return true, nil
	}
	if startMin < endMin {
		return currentMin >= startMin && currentMin < endMin, nil
	}
	return currentMin >= startMin || currentMin < endMin, nil
}

// NextClockWindowEnd returns the next timestamp at which an active [startHHMM, endHHMM) window ends.
func NextClockWindowEnd(now time.Time, startHHMM, endHHMM string) (time.Time, error) {
	endMin, err := ParseClockMinutes(endHHMM)
	if err != nil {
		return time.Time{}, err
	}
	endHour, endMinute := endMin/60, endMin%60
	candidate := time.Date(now.Year(), now.Month(), now.Day(), endHour, endMinute, 0, 0, now.Location())
	if !candidate.After(now) {
		candidate = candidate.Add(24 * time.Hour)
	}
	return candidate, nil
}
