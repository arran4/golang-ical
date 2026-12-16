package ics

import (
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
	"time"
)

// WithVTimezoneResolution enables resolving a TZID parameter from the
// calendar's own VTIMEZONE component (RFC 5545 section 3.6.5) when the
// identifier is not otherwise known.
//
// A TZID is still resolved as before first: by any configured TimezoneMapper
// (such as WithWindowsTimezoneMapping), then by time.LoadLocation. Only when
// both fail is the VTIMEZONE with the same TZID converted with
// VTimezone.Location. The lookup happens when a value is interpreted, so a
// VTIMEZONE that follows the components using it is found too, and the stored
// properties are not changed.
//
// Without this option, an unknown TZID resolves to an error, as it always has.
func WithVTimezoneResolution() ParseOption {
	return func(c *Calendar) error {
		c.resolveVTimezones = true
		return nil
	}
}

// vtimezoneMapper returns a TimezoneMapper that tries next first and then,
// for identifiers time.LoadLocation does not know, the calendar's VTIMEZONE
// components.
func (cal *Calendar) vtimezoneMapper(next TimezoneMapper) TimezoneMapper {
	return func(tzid string) *time.Location {
		if next != nil {
			if loc := next(tzid); loc != nil {
				return loc
			}
		}
		if _, err := time.LoadLocation(tzid); err == nil {
			return nil
		}
		return cal.vtimezoneLocation(tzid)
	}
}

// vtimezoneLocation converts the first VTIMEZONE whose TZID equals tzid, or
// returns nil when there is none or it cannot be converted.
func (cal *Calendar) vtimezoneLocation(tzid string) *time.Location {
	for _, c := range cal.Components {
		tz, ok := c.(*VTimezone)
		if !ok {
			continue
		}
		p := tz.GetProperty(ComponentPropertyTzid)
		if p == nil || p.Value != tzid {
			continue
		}
		loc, err := tz.Location()
		if err != nil {
			return nil
		}
		return loc
	}
	return nil
}

// Location converts the VTIMEZONE into a *time.Location named after its TZID.
//
// The current observances decide the result:
//
//   - one open-ended yearly STANDARD rule and one open-ended yearly DAYLIGHT
//     rule become a location that switches between them every year, built
//     from the equivalent POSIX TZ rule (for example BYMONTH=3;BYDAY=-1SU is
//     M3.5.0);
//   - otherwise the offset of the observance that starts last is used as a
//     fixed offset, which covers zones without daylight saving time and zones
//     whose DAYLIGHT rule has ended (UNTIL or COUNT).
//
// The current rules are applied to all dates: earlier observances in the same
// VTIMEZONE, which describe historical changes, are not modelled. Rules that
// have no POSIX TZ equivalent (for example BYSETPOS or a monthly frequency)
// return an error wrapping ErrUnsupportedVTimezone; no offset is guessed.
func (timezone *VTimezone) Location() (*time.Location, error) {
	if timezone == nil {
		return nil, fmt.Errorf("%w: nil VTIMEZONE", ErrUnsupportedVTimezone)
	}
	p := timezone.GetProperty(ComponentPropertyTzid)
	if p == nil || p.Value == "" {
		return nil, fmt.Errorf("%w: missing TZID", ErrUnsupportedVTimezone)
	}
	tzid := p.Value
	var observances []vtimezoneObservance
	for _, sub := range timezone.Components {
		var cb *ComponentBase
		daylight := false
		switch s := sub.(type) {
		case *Standard:
			cb = &s.ComponentBase
		case *Daylight:
			cb = &s.ComponentBase
			daylight = true
		default:
			continue
		}
		o, err := parseVTimezoneObservance(cb, daylight)
		if err != nil {
			return nil, fmt.Errorf("%w: TZID %q: %v", ErrUnsupportedVTimezone, tzid, err)
		}
		observances = append(observances, o)
	}
	if len(observances) == 0 {
		return nil, fmt.Errorf("%w: TZID %q: no STANDARD or DAYLIGHT observance", ErrUnsupportedVTimezone, tzid)
	}

	std := latestOpenObservance(observances, false)
	dst := latestOpenObservance(observances, true)
	if std == nil || dst == nil || std.offsetTo == dst.offsetTo {
		last := lastObservance(observances)
		return time.FixedZone(tzid, last.offsetTo), nil
	}

	startRule, err := dst.posixRule()
	if err != nil {
		return nil, fmt.Errorf("%w: TZID %q: DAYLIGHT: %v", ErrUnsupportedVTimezone, tzid, err)
	}
	endRule, err := std.posixRule()
	if err != nil {
		return nil, fmt.Errorf("%w: TZID %q: STANDARD: %v", ErrUnsupportedVTimezone, tzid, err)
	}
	stdName := std.abbreviation()
	tz := "<" + stdName + ">" + posixOffset(std.offsetTo) +
		"<" + dst.abbreviation() + ">" + posixOffset(dst.offsetTo) +
		"," + startRule + "," + endRule
	loc, err := time.LoadLocationFromTZData(tzid, tzifWithRule(std.offsetTo, stdName, tz))
	if err != nil {
		return nil, fmt.Errorf("%w: TZID %q: %v", ErrUnsupportedVTimezone, tzid, err)
	}
	return loc, nil
}

// vtimezoneObservance is the part of a STANDARD or DAYLIGHT sub-component
// needed to build a location.
type vtimezoneObservance struct {
	daylight bool
	// start is the DTSTART wall clock, stored as UTC fields.
	start    time.Time
	offsetTo int
	name     string
	rule     *RecurrenceRule
	// openEnded is true for an RRULE without UNTIL or COUNT.
	openEnded bool
	// last is the last onset of a closed observance.
	last time.Time
}

func parseVTimezoneObservance(cb *ComponentBase, daylight bool) (vtimezoneObservance, error) {
	o := vtimezoneObservance{daylight: daylight}
	dtstart := cb.GetProperty(ComponentPropertyDtStart)
	if dtstart == nil {
		return o, fmt.Errorf("missing DTSTART")
	}
	start, ok := parseObservanceWallClock(dtstart.Value)
	if !ok {
		return o, fmt.Errorf("invalid DTSTART %q", dtstart.Value)
	}
	o.start = start
	o.last = start

	offsetTo := cb.GetProperty(ComponentPropertyTzoffsetto)
	if offsetTo == nil {
		return o, fmt.Errorf("missing TZOFFSETTO")
	}
	secs, ok := parseUTCOffset(offsetTo.Value)
	if !ok {
		return o, fmt.Errorf("invalid TZOFFSETTO %q", offsetTo.Value)
	}
	o.offsetTo = secs

	if name := cb.GetProperty(ComponentPropertyTzname); name != nil {
		o.name = strings.TrimSpace(name.Value)
	}

	rules := cb.GetProperties(ComponentPropertyRrule)
	switch len(rules) {
	case 0:
	case 1:
		rule, err := ParseRecurrenceRule(rules[0].Value)
		if err != nil {
			return o, fmt.Errorf("RRULE: %v", err)
		}
		o.rule = rule
		switch {
		case !rule.Until.IsZero():
			o.last = rule.Until
		case rule.Count > 0:
			if rule.Freq == FrequencyYearly {
				interval := rule.Interval
				if interval < 1 {
					interval = 1
				}
				o.last = start.AddDate((rule.Count-1)*interval, 0, 0)
			}
		default:
			o.openEnded = true
		}
	default:
		return o, fmt.Errorf("more than one RRULE")
	}

	for _, rdate := range cb.GetProperties(ComponentPropertyRdate) {
		for _, v := range strings.Split(rdate.Value, ",") {
			if t, ok := parseObservanceWallClock(v); ok && t.After(o.last) {
				o.last = t
			}
		}
	}
	return o, nil
}

// parseObservanceWallClock parses a STANDARD/DAYLIGHT DTSTART or RDATE value,
// which RFC 5545 requires to be a local DATE-TIME.
func parseObservanceWallClock(v string) (time.Time, bool) {
	v = strings.TrimSuffix(strings.TrimSpace(v), "Z")
	for _, layout := range []string{"20060102T150405", "20060102T1504", "20060102"} {
		if t, err := time.ParseInLocation(layout, v, time.UTC); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// parseUTCOffset parses an RFC 5545 UTC-OFFSET value (+hhmm or +hhmmss); a
// colon-separated form is also accepted.
func parseUTCOffset(v string) (int, bool) {
	v = strings.ReplaceAll(strings.TrimSpace(v), ":", "")
	if len(v) != 5 && len(v) != 7 {
		return 0, false
	}
	sign := 1
	switch v[0] {
	case '+':
	case '-':
		sign = -1
	default:
		return 0, false
	}
	parts := []int{0, 0, 0}
	for i := 0; i*2+1 < len(v); i++ {
		hi, lo := v[i*2+1], v[i*2+2]
		if hi < '0' || hi > '9' || lo < '0' || lo > '9' {
			return 0, false
		}
		parts[i] = int(hi-'0')*10 + int(lo-'0')
	}
	if parts[0] > 23 || parts[1] > 59 || parts[2] > 59 {
		return 0, false
	}
	return sign * (parts[0]*3600 + parts[1]*60 + parts[2]), true
}

// latestOpenObservance returns the open-ended observance of the given kind
// with the latest DTSTART, or nil.
func latestOpenObservance(observances []vtimezoneObservance, daylight bool) *vtimezoneObservance {
	var best *vtimezoneObservance
	for i := range observances {
		o := &observances[i]
		if o.daylight != daylight || !o.openEnded {
			continue
		}
		if best == nil || o.start.After(best.start) {
			best = o
		}
	}
	return best
}

// lastObservance returns the observance in effect last: an open-ended one
// before a closed one, then the latest start or last onset.
func lastObservance(observances []vtimezoneObservance) *vtimezoneObservance {
	sorted := make([]*vtimezoneObservance, len(observances))
	for i := range observances {
		sorted[i] = &observances[i]
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.openEnded != b.openEnded {
			return !a.openEnded
		}
		if a.openEnded {
			return a.start.Before(b.start)
		}
		return a.last.Before(b.last)
	})
	return sorted[len(sorted)-1]
}

// abbreviation returns TZNAME when it is safe inside a quoted POSIX TZ name,
// or else the offset written as +hhmm.
func (o *vtimezoneObservance) abbreviation() string {
	if len(o.name) >= 3 && len(o.name) <= 16 {
		ok := true
		for i := 0; i < len(o.name); i++ {
			if !isPosixNameChar(o.name[i]) {
				ok = false
				break
			}
		}
		if ok {
			return o.name
		}
	}
	sign := byte('+')
	secs := o.offsetTo
	if secs < 0 {
		sign = '-'
		secs = -secs
	}
	s := fmt.Sprintf("%c%02d%02d", sign, secs/3600, secs/60%60)
	if secs%60 != 0 {
		s += fmt.Sprintf("%02d", secs%60)
	}
	return s
}

// isPosixNameChar reports whether c may appear in a quoted POSIX TZ name.
func isPosixNameChar(c byte) bool {
	switch {
	case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '+', c == '-':
		return true
	}
	return false
}

// posixOffset writes a UTC offset in POSIX TZ form, where positive means west
// of Greenwich.
func posixOffset(utcOffset int) string {
	secs := -utcOffset
	sign := ""
	if secs < 0 {
		sign = "-"
		secs = -secs
	}
	return fmt.Sprintf("%s%d:%02d:%02d", sign, secs/3600, secs/60%60, secs%60)
}

// posixWeekday returns the POSIX TZ day number (Sunday is 0) of a BYDAY weekday.
func posixWeekday(w Weekday) (int, bool) {
	switch Weekday(upperASCIIToken(string(w))) {
	case WeekdaySunday:
		return 0, true
	case WeekdayMonday:
		return 1, true
	case WeekdayTuesday:
		return 2, true
	case WeekdayWednesday:
		return 3, true
	case WeekdayThursday:
		return 4, true
	case WeekdayFriday:
		return 5, true
	case WeekdaySaturday:
		return 6, true
	}
	return 0, false
}

// daysBeforeMonth holds the day of a non-leap year before each month.
var daysBeforeMonth = [...]int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}

// posixRule converts the observance's yearly RRULE and DTSTART time into a
// POSIX TZ transition rule such as M3.5.0/2:00:00 or J81/0:00:00.
func (o *vtimezoneObservance) posixRule() (string, error) {
	r := o.rule
	if r == nil || r.Freq != FrequencyYearly || r.Interval > 1 {
		return "", fmt.Errorf("only FREQ=YEARLY rules are supported")
	}
	if len(r.BySecond) > 0 || len(r.ByMinute) > 0 || len(r.ByHour) > 0 ||
		len(r.ByYearDay) > 0 || len(r.ByWeekNo) > 0 || len(r.BySetPos) > 0 {
		return "", fmt.Errorf("unsupported rule parts in %q", r.String())
	}
	month := int(o.start.Month())
	switch len(r.ByMonth) {
	case 0:
	case 1:
		month = r.ByMonth[0]
	default:
		return "", fmt.Errorf("more than one BYMONTH")
	}
	if month < 1 || month > 12 {
		return "", fmt.Errorf("invalid BYMONTH %d", month)
	}
	at := fmt.Sprintf("/%d:%02d:%02d", o.start.Hour(), o.start.Minute(), o.start.Second())

	switch len(r.ByDay) {
	case 0:
		day := o.start.Day()
		switch len(r.ByMonthDay) {
		case 0:
		case 1:
			day = r.ByMonthDay[0]
		default:
			return "", fmt.Errorf("more than one BYMONTHDAY without BYDAY")
		}
		if day < 1 || day > 31 || (month == 2 && day > 28) {
			return "", fmt.Errorf("unsupported day of month %d", day)
		}
		return fmt.Sprintf("J%d%s", daysBeforeMonth[month-1]+day, at), nil
	case 1:
	default:
		return "", fmt.Errorf("more than one BYDAY")
	}

	wd, ok := posixWeekday(r.ByDay[0].Day)
	if !ok {
		return "", fmt.Errorf("invalid BYDAY %q", r.ByDay[0].Day)
	}
	week := 0
	switch n := r.ByDay[0].OrdWeek; {
	case n == -1:
		week = 5
	case n >= 1 && n <= 4:
		week = n
	case n == 0:
		week = weekFromMonthDays(r.ByMonthDay)
	}
	if week == 0 || (r.ByDay[0].OrdWeek != 0 && len(r.ByMonthDay) > 0) {
		return "", fmt.Errorf("unsupported BYDAY/BYMONTHDAY combination in %q", r.String())
	}
	return fmt.Sprintf("M%d.%d.%d%s", month, week, wd, at), nil
}

// weekFromMonthDays maps the older form of an ordinal weekday, BYDAY=SU with
// seven consecutive BYMONTHDAY values, to its POSIX week (1 to 4, or 5 for
// the last week). It returns 0 for any other set.
func weekFromMonthDays(days []int) int {
	if len(days) != 7 {
		return 0
	}
	sorted := append([]int(nil), days...)
	sort.Ints(sorted)
	for i := 1; i < len(sorted); i++ {
		if sorted[i] != sorted[i-1]+1 {
			return 0
		}
	}
	switch sorted[0] {
	case 1, 8, 15, 22:
		return (sorted[0] + 6) / 7
	case -7:
		return 5
	}
	return 0
}

// tzifWithRule builds a TZif version 2 file with no transitions and a single
// standard-time type, whose footer carries the POSIX TZ rule. Go applies the
// footer rule to every instant, which gives the yearly switching.
func tzifWithRule(stdOffset int, stdName, rule string) []byte {
	var b []byte
	for i := 0; i < 2; i++ {
		b = append(b, "TZif2"...)
		b = append(b, make([]byte, 15)...)
		for _, n := range []uint32{0, 0, 0, 0, 1, uint32(len(stdName) + 1)} {
			b = binary.BigEndian.AppendUint32(b, n)
		}
		b = binary.BigEndian.AppendUint32(b, uint32(int32(stdOffset)))
		b = append(b, 0, 0)
		b = append(b, stdName...)
		b = append(b, 0)
	}
	b = append(b, '\n')
	b = append(b, rule...)
	return append(b, '\n')
}
