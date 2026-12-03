package ics

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Frequency string

const (
	FrequencySecondly Frequency = "SECONDLY"
	FrequencyMinutely Frequency = "MINUTELY"
	FrequencyHourly   Frequency = "HOURLY"
	FrequencyDaily    Frequency = "DAILY"
	FrequencyWeekly   Frequency = "WEEKLY"
	FrequencyMonthly  Frequency = "MONTHLY"
	FrequencyYearly   Frequency = "YEARLY"
)

type Weekday string

const (
	WeekdaySunday    Weekday = "SU"
	WeekdayMonday    Weekday = "MO"
	WeekdayTuesday   Weekday = "TU"
	WeekdayWednesday Weekday = "WE"
	WeekdayThursday  Weekday = "TH"
	WeekdayFriday    Weekday = "FR"
	WeekdaySaturday  Weekday = "SA"
)

type rruleKey string

const (
	rruleKeyFreq       rruleKey = "FREQ"
	rruleKeyUntil      rruleKey = "UNTIL"
	rruleKeyCount      rruleKey = "COUNT"
	rruleKeyInterval   rruleKey = "INTERVAL"
	rruleKeyBySecond   rruleKey = "BYSECOND"
	rruleKeyByMinute   rruleKey = "BYMINUTE"
	rruleKeyByHour     rruleKey = "BYHOUR"
	rruleKeyByDay      rruleKey = "BYDAY"
	rruleKeyByMonthDay rruleKey = "BYMONTHDAY"
	rruleKeyByYearDay  rruleKey = "BYYEARDAY"
	rruleKeyByWeekNo   rruleKey = "BYWEEKNO"
	rruleKeyByMonth    rruleKey = "BYMONTH"
	rruleKeyBySetPos   rruleKey = "BYSETPOS"
	rruleKeyWkst       rruleKey = "WKST"
	// RFC 7529 recurrence extensions (recognized as extension boundaries; not yet evaluated).
	rruleKeyRScale rruleKey = "RSCALE"
	rruleKeySkip   rruleKey = "SKIP"
)

func isValidWeekday(w Weekday) bool {
	switch w {
	case WeekdaySunday, WeekdayMonday, WeekdayTuesday,
		WeekdayWednesday, WeekdayThursday, WeekdayFriday, WeekdaySaturday:
		return true
	}
	return false
}

// WeekdayNum represents a weekday with an optional ordinal (e.g., -1SU = last Sunday, 2MO = second Monday).
// OrdWeek of 0 means no ordinal was specified.
type WeekdayNum struct {
	OrdWeek int
	Day     Weekday
}

func (wdn WeekdayNum) String() string {
	if wdn.OrdWeek == 0 {
		return string(wdn.Day)
	}
	return fmt.Sprintf("%d%s", wdn.OrdWeek, wdn.Day)
}

// RecurrenceRule represents a parsed RRULE as defined in RFC 5545 Section 3.3.10.
type RecurrenceRule struct {
	Freq          Frequency
	Until         time.Time // zero value if unset
	UntilDateOnly bool      // true when UNTIL was parsed from a date-only value (no time component)
	Count         int       // 0 if unset
	Interval      int       // defaults to 1
	BySecond      []int
	ByMinute      []int
	ByHour        []int
	ByDay         []WeekdayNum
	ByMonthDay    []int
	ByYearDay     []int
	ByWeekNo      []int
	ByMonth       []int
	BySetPos      []int
	Wkst          Weekday // empty string if unset
}

// ParseRecurrenceRule parses an RRULE value string (without the "RRULE:" prefix)
// into a RecurrenceRule struct.
func ParseRecurrenceRule(s string) (*RecurrenceRule, error) {
	rule, _, err := ParseRecurrenceRuleWithTemporal(s)
	return rule, err
}

// ParseRecurrenceRuleWithTemporal parses an RRULE value string and also
// returns the native TemporalValue (CivilDate, FloatingDateTime, or
// UTCDateTime) of its UNTIL part when present, preserving floating vs UTC
// representation without expanding the RecurrenceRule struct layout.
//
// Recognized but unimplemented RFC 7529 extensions (RSCALE, SKIP) fail with
// ErrUnsupportedRecurrenceRule rather than silently dropping extension state.
func ParseRecurrenceRuleWithTemporal(s string) (*RecurrenceRule, TemporalValue, error) {
	rule := &RecurrenceRule{
		Interval: 1,
	}
	var untilTV TemporalValue

	parts := strings.Split(s, ";")
	for _, part := range parts {
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			return nil, nil, fmt.Errorf("invalid RRULE part: %q", part)
		}
		key, value := upperASCIIToken(kv[0]), kv[1]

		var err error
		switch rruleKey(key) {
		case rruleKeyFreq:
			rule.Freq = Frequency(upperASCIIToken(value))
			if !isValidFrequency(rule.Freq) {
				return nil, nil, fmt.Errorf("invalid FREQ value: %q", value)
			}
		case rruleKeyUntil:
			var dateOnly bool
			var tv TemporalValue
			rule.Until, dateOnly, tv, err = parseRecurrenceTime(value)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid UNTIL value: %w", err)
			}
			rule.UntilDateOnly = dateOnly
			untilTV = tv
		case rruleKeyCount:
			rule.Count, err = strconv.Atoi(value)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid COUNT value: %w", err)
			}
		case rruleKeyInterval:
			rule.Interval, err = strconv.Atoi(value)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid INTERVAL value: %w", err)
			}
		case rruleKeyBySecond:
			rule.BySecond, err = parseIntList(value)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid BYSECOND value: %w", err)
			}
		case rruleKeyByMinute:
			rule.ByMinute, err = parseIntList(value)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid BYMINUTE value: %w", err)
			}
		case rruleKeyByHour:
			rule.ByHour, err = parseIntList(value)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid BYHOUR value: %w", err)
			}
		case rruleKeyByDay:
			rule.ByDay, err = parseWeekdayNumList(upperASCIIToken(value))
			if err != nil {
				return nil, nil, fmt.Errorf("invalid BYDAY value: %w", err)
			}
		case rruleKeyByMonthDay:
			rule.ByMonthDay, err = parseIntList(value)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid BYMONTHDAY value: %w", err)
			}
		case rruleKeyByYearDay:
			rule.ByYearDay, err = parseIntList(value)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid BYYEARDAY value: %w", err)
			}
		case rruleKeyByWeekNo:
			rule.ByWeekNo, err = parseIntList(value)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid BYWEEKNO value: %w", err)
			}
		case rruleKeyByMonth:
			rule.ByMonth, err = parseIntList(value)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid BYMONTH value: %w", err)
			}
		case rruleKeyBySetPos:
			rule.BySetPos, err = parseIntList(value)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid BYSETPOS value: %w", err)
			}
		case rruleKeyWkst:
			rule.Wkst = Weekday(upperASCIIToken(value))
			if !isValidWeekday(rule.Wkst) {
				return nil, nil, fmt.Errorf("invalid WKST value: %q", value)
			}
		case rruleKeyRScale, rruleKeySkip:
			return nil, nil, fmt.Errorf("%w: RFC 7529 rule part %s is not supported", ErrUnsupportedRecurrenceRule, key)
		default:
			// Permissive parsing ignores unrecognized extension keys per RFC 5545 §3.3.10;
			// use CheckRecurrenceRuleSupport or StrictRecurrenceRule to reject unsupported parts.
		}
	}

	if rule.Freq == "" {
		return nil, nil, fmt.Errorf("RRULE missing required FREQ")
	}

	return rule, untilTV, nil
}

// CheckRecurrenceRuleSupport verifies whether a raw RRULE value uses only RFC 5545
// §3.3.10 rule parts supported by this package's typed RecurrenceRule representation.
// Recognized extensions without runtime support (RFC 7529 RSCALE/SKIP) and unknown
// rule parts fail with ErrUnsupportedRecurrenceRule without mutating input.
func CheckRecurrenceRuleSupport(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return fmt.Errorf("%w: empty RRULE", ErrInvalidRecurrenceRule)
	}
	parts := strings.Split(raw, ";")
	for _, part := range parts {
		if part == "" {
			return fmt.Errorf("%w: empty RRULE segment in %q", ErrInvalidRecurrenceRule, raw)
		}
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 || kv[0] == "" {
			return fmt.Errorf("%w: malformed RRULE segment %q", ErrInvalidRecurrenceRule, part)
		}
		key := upperASCIIToken(kv[0])
		switch rruleKey(key) {
		case rruleKeyFreq, rruleKeyUntil, rruleKeyCount, rruleKeyInterval,
			rruleKeyBySecond, rruleKeyByMinute, rruleKeyByHour, rruleKeyByDay,
			rruleKeyByMonthDay, rruleKeyByYearDay, rruleKeyByWeekNo, rruleKeyByMonth,
			rruleKeyBySetPos, rruleKeyWkst:
		case rruleKeyRScale, rruleKeySkip:
			return fmt.Errorf("%w: RFC 7529 %s extension is not implemented", ErrUnsupportedRecurrenceRule, key)
		default:
			return fmt.Errorf("%w: unrecognized rule part %q", ErrUnsupportedRecurrenceRule, kv[0])
		}
	}
	return nil
}

// StrictRecurrenceRule enables strict grammar, contextual, and support checks in
// recurrence validation helpers, rejecting unsupported RFC 7529/extension rule parts.
type StrictRecurrenceRule bool

// Validate checks RFC 5545 §3.3.10 structural grammar constraints on r without
// mutating r and without assuming any DTSTART or component context.
func (r *RecurrenceRule) Validate() error {
	if r == nil {
		return fmt.Errorf("%w: nil RecurrenceRule", ErrInvalidRecurrenceRule)
	}
	return validateRecurrenceRuleParts(
		r.Freq, !r.Until.IsZero(), r.Count, r.Count != 0, r.Interval, false,
		r.BySecond, r.ByMinute, r.ByHour, r.ByDay,
		r.ByMonthDay, r.ByYearDay, r.ByWeekNo, r.ByMonth, false,
		r.BySetPos, r.Wkst,
	)
}

// ValidateRecurrenceRuleString checks raw RRULE grammar against RFC 5545 §3.3.10
// and RFC 7529 syntax independently of DTSTART context and evaluation support.
func ValidateRecurrenceRuleString(raw string) error {
	_, _, _, err := parseAndValidateRecurrenceRuleString(raw)
	return err
}

func parseAndValidateRecurrenceRuleString(raw string) (*RecurrenceRule, TemporalValue, bool, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil, false, fmt.Errorf("%w: empty RRULE", ErrInvalidRecurrenceRule)
	}

	rule := &RecurrenceRule{
		Interval: 1,
	}
	var (
		untilTV      TemporalValue
		seenKeys     []string
		hasUntil     bool
		hasCount     bool
		hasInterval  bool
		hasRScale    bool
		hasSkip      bool
		hasMonthLeap bool
	)

	parts := strings.Split(raw, ";")
	for _, part := range parts {
		if part == "" {
			return nil, nil, false, fmt.Errorf("%w: empty RRULE segment in %q", ErrInvalidRecurrenceRule, raw)
		}
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 || kv[0] == "" || kv[1] == "" {
			return nil, nil, false, fmt.Errorf("%w: malformed RRULE segment %q", ErrInvalidRecurrenceRule, part)
		}
		key, value := upperASCIIToken(kv[0]), kv[1]
		for _, prev := range seenKeys {
			if prev == key {
				return nil, nil, false, fmt.Errorf("%w: duplicate rule part %s", ErrInvalidRecurrenceRule, key)
			}
		}
		seenKeys = append(seenKeys, key)

		var err error
		switch rruleKey(key) {
		case rruleKeyFreq:
			rule.Freq = Frequency(upperASCIIToken(value))
			if !isValidFrequency(rule.Freq) {
				return nil, nil, false, fmt.Errorf("%w: invalid FREQ %q", ErrInvalidRecurrenceRule, value)
			}
		case rruleKeyUntil:
			hasUntil = true
			t, dateOnly, tv, err := parseStrictRecurrenceUntil(value)
			if err != nil {
				return nil, nil, false, err
			}
			rule.Until = t
			rule.UntilDateOnly = dateOnly
			untilTV = tv
		case rruleKeyCount:
			hasCount = true
			rule.Count, err = strconv.Atoi(value)
			if err != nil {
				return nil, nil, false, fmt.Errorf("%w: invalid COUNT %q: %v", ErrInvalidRecurrenceRule, value, err)
			}
		case rruleKeyInterval:
			hasInterval = true
			rule.Interval, err = strconv.Atoi(value)
			if err != nil {
				return nil, nil, false, fmt.Errorf("%w: invalid INTERVAL %q: %v", ErrInvalidRecurrenceRule, value, err)
			}
		case rruleKeyBySecond:
			rule.BySecond, err = parseIntList(value)
			if err != nil {
				return nil, nil, false, fmt.Errorf("%w: invalid BYSECOND %q: %v", ErrInvalidRecurrenceRule, value, err)
			}
		case rruleKeyByMinute:
			rule.ByMinute, err = parseIntList(value)
			if err != nil {
				return nil, nil, false, fmt.Errorf("%w: invalid BYMINUTE %q: %v", ErrInvalidRecurrenceRule, value, err)
			}
		case rruleKeyByHour:
			rule.ByHour, err = parseIntList(value)
			if err != nil {
				return nil, nil, false, fmt.Errorf("%w: invalid BYHOUR %q: %v", ErrInvalidRecurrenceRule, value, err)
			}
		case rruleKeyByDay:
			rule.ByDay, err = parseWeekdayNumList(upperASCIIToken(value))
			if err != nil {
				return nil, nil, false, fmt.Errorf("%w: %v", ErrInvalidRecurrenceRule, err)
			}
		case rruleKeyByMonthDay:
			rule.ByMonthDay, err = parseIntList(value)
			if err != nil {
				return nil, nil, false, fmt.Errorf("%w: invalid BYMONTHDAY %q: %v", ErrInvalidRecurrenceRule, value, err)
			}
		case rruleKeyByYearDay:
			rule.ByYearDay, err = parseIntList(value)
			if err != nil {
				return nil, nil, false, fmt.Errorf("%w: invalid BYYEARDAY %q: %v", ErrInvalidRecurrenceRule, value, err)
			}
		case rruleKeyByWeekNo:
			rule.ByWeekNo, err = parseIntList(value)
			if err != nil {
				return nil, nil, false, fmt.Errorf("%w: invalid BYWEEKNO %q: %v", ErrInvalidRecurrenceRule, value, err)
			}
		case rruleKeyByMonth:
			months, leap, err := parseStrictByMonthList(value)
			if err != nil {
				return nil, nil, false, fmt.Errorf("%w: invalid BYMONTH %q: %v", ErrInvalidRecurrenceRule, value, err)
			}
			rule.ByMonth = months
			if leap {
				hasMonthLeap = true
			}
		case rruleKeyBySetPos:
			rule.BySetPos, err = parseIntList(value)
			if err != nil {
				return nil, nil, false, fmt.Errorf("%w: invalid BYSETPOS %q: %v", ErrInvalidRecurrenceRule, value, err)
			}
		case rruleKeyWkst:
			rule.Wkst = Weekday(upperASCIIToken(value))
			if !isValidWeekday(rule.Wkst) {
				return nil, nil, false, fmt.Errorf("%w: invalid WKST %q", ErrInvalidRecurrenceRule, value)
			}
		case rruleKeyRScale:
			if !isValidIANAToken(value) {
				return nil, nil, false, fmt.Errorf("%w: invalid RSCALE %q", ErrInvalidRecurrenceRule, value)
			}
			hasRScale = true
		case rruleKeySkip:
			skipTok := upperASCIIToken(value)
			switch skipTok {
			case "OMIT", "BACKWARD", "FORWARD":
				hasSkip = true
			default:
				return nil, nil, false, fmt.Errorf("%w: invalid SKIP %q", ErrInvalidRecurrenceRule, value)
			}
		default:
			if !isValidIANAToken(kv[0]) {
				return nil, nil, false, fmt.Errorf("%w: invalid extension rule part name %q", ErrInvalidRecurrenceRule, kv[0])
			}
		}
	}

	if hasSkip && !hasRScale {
		return nil, nil, false, fmt.Errorf("%w: RFC 7529 SKIP requires RSCALE", ErrInvalidRecurrenceRule)
	}
	if hasMonthLeap && !hasRScale {
		return nil, nil, false, fmt.Errorf("%w: leap month BYMONTH suffix requires RSCALE", ErrInvalidRecurrenceRule)
	}

	if err := validateRecurrenceRuleParts(
		rule.Freq, hasUntil, rule.Count, hasCount, rule.Interval, hasInterval,
		rule.BySecond, rule.ByMinute, rule.ByHour, rule.ByDay,
		rule.ByMonthDay, rule.ByYearDay, rule.ByWeekNo, rule.ByMonth, hasRScale,
		rule.BySetPos, rule.Wkst,
	); err != nil {
		return nil, nil, hasRScale || hasSkip, err
	}

	return rule, untilTV, hasRScale || hasSkip, nil
}

func validateRecurrenceRuleParts(
	freq Frequency, hasUntil bool, count int, hasCount bool, interval int, hasInterval bool,
	bySecond, byMinute, byHour []int, byDay []WeekdayNum,
	byMonthDay, byYearDay, byWeekNo, byMonth []int, allowNonGregorianMonth bool,
	bySetPos []int, wkst Weekday,
) error {
	if !isValidFrequency(freq) {
		return fmt.Errorf("%w: missing or invalid FREQ %q", ErrInvalidRecurrenceRule, freq)
	}
	if hasUntil && count != 0 {
		return fmt.Errorf("%w: COUNT and UNTIL are mutually exclusive", ErrInvalidRecurrenceRule)
	}
	if hasCount && count <= 0 {
		return fmt.Errorf("%w: COUNT must be positive, got %d", ErrInvalidRecurrenceRule, count)
	}
	if count < 0 {
		return fmt.Errorf("%w: COUNT cannot be negative, got %d", ErrInvalidRecurrenceRule, count)
	}
	if hasInterval && interval <= 0 {
		return fmt.Errorf("%w: INTERVAL must be positive, got %d", ErrInvalidRecurrenceRule, interval)
	}
	if interval < 0 {
		return fmt.Errorf("%w: INTERVAL cannot be negative, got %d", ErrInvalidRecurrenceRule, interval)
	}
	if hasUntil && hasCount {
		return fmt.Errorf("%w: COUNT and UNTIL are mutually exclusive", ErrInvalidRecurrenceRule)
	}

	for _, s := range bySecond {
		if s < 0 || s > 60 {
			return fmt.Errorf("%w: BYSECOND %d out of range 0..60", ErrInvalidRecurrenceRule, s)
		}
	}
	for _, m := range byMinute {
		if m < 0 || m > 59 {
			return fmt.Errorf("%w: BYMINUTE %d out of range 0..59", ErrInvalidRecurrenceRule, m)
		}
	}
	for _, h := range byHour {
		if h < 0 || h > 23 {
			return fmt.Errorf("%w: BYHOUR %d out of range 0..23", ErrInvalidRecurrenceRule, h)
		}
	}
	for _, wd := range byDay {
		if !isValidWeekday(wd.Day) {
			return fmt.Errorf("%w: invalid BYDAY weekday %q", ErrInvalidRecurrenceRule, wd.Day)
		}
		if wd.OrdWeek < -53 || wd.OrdWeek > 53 {
			return fmt.Errorf("%w: BYDAY ordinal %d out of range -53..53", ErrInvalidRecurrenceRule, wd.OrdWeek)
		}
		if wd.OrdWeek != 0 {
			if freq != FrequencyMonthly && freq != FrequencyYearly {
				return fmt.Errorf("%w: ordinal BYDAY %s is not permitted with FREQ=%s", ErrInvalidRecurrenceRule, wd.String(), freq)
			}
			if freq == FrequencyYearly && len(byWeekNo) > 0 {
				return fmt.Errorf("%w: ordinal BYDAY %s is not permitted with FREQ=YEARLY when BYWEEKNO is present", ErrInvalidRecurrenceRule, wd.String())
			}
		}
	}
	for _, md := range byMonthDay {
		if md == 0 || md < -31 || md > 31 {
			return fmt.Errorf("%w: BYMONTHDAY %d out of range -31..-1 or 1..31", ErrInvalidRecurrenceRule, md)
		}
	}
	for _, yd := range byYearDay {
		if yd == 0 || yd < -366 || yd > 366 {
			return fmt.Errorf("%w: BYYEARDAY %d out of range -366..-1 or 1..366", ErrInvalidRecurrenceRule, yd)
		}
	}
	for _, wn := range byWeekNo {
		if wn == 0 || wn < -53 || wn > 53 {
			return fmt.Errorf("%w: BYWEEKNO %d out of range -53..-1 or 1..53", ErrInvalidRecurrenceRule, wn)
		}
	}
	maxMonth := 12
	if allowNonGregorianMonth {
		maxMonth = 13
	}
	for _, mo := range byMonth {
		if mo < 1 || mo > maxMonth {
			return fmt.Errorf("%w: BYMONTH %d out of range 1..%d", ErrInvalidRecurrenceRule, mo, maxMonth)
		}
	}
	for _, sp := range bySetPos {
		if sp == 0 || sp < -366 || sp > 366 {
			return fmt.Errorf("%w: BYSETPOS %d out of range -366..-1 or 1..366", ErrInvalidRecurrenceRule, sp)
		}
	}
	if wkst != "" && !isValidWeekday(wkst) {
		return fmt.Errorf("%w: invalid WKST %q", ErrInvalidRecurrenceRule, wkst)
	}

	if len(byWeekNo) > 0 && freq != FrequencyYearly {
		return fmt.Errorf("%w: BYWEEKNO is only permitted with FREQ=YEARLY", ErrInvalidRecurrenceRule)
	}
	if len(byYearDay) > 0 && (freq == FrequencyDaily || freq == FrequencyWeekly || freq == FrequencyMonthly) {
		return fmt.Errorf("%w: BYYEARDAY is not permitted with FREQ=%s", ErrInvalidRecurrenceRule, freq)
	}
	if len(byMonthDay) > 0 && freq == FrequencyWeekly {
		return fmt.Errorf("%w: BYMONTHDAY is not permitted with FREQ=WEEKLY", ErrInvalidRecurrenceRule)
	}
	if len(bySetPos) > 0 {
		hasOtherByPart := len(bySecond) > 0 || len(byMinute) > 0 || len(byHour) > 0 ||
			len(byDay) > 0 || len(byMonthDay) > 0 || len(byYearDay) > 0 ||
			len(byWeekNo) > 0 || len(byMonth) > 0
		if !hasOtherByPart {
			return fmt.Errorf("%w: BYSETPOS requires at least one other BYxxx rule part", ErrInvalidRecurrenceRule)
		}
	}
	return nil
}

func parseStrictRecurrenceUntil(s string) (time.Time, bool, TemporalValue, error) {
	upper := upperASCIIToken(s)
	if len(upper) == 8 {
		t, err := time.ParseInLocation(icalDateFormatLocal, upper, time.UTC)
		if err != nil {
			return time.Time{}, false, nil, fmt.Errorf("%w: invalid UNTIL date %q: %v", ErrInvalidRecurrenceRule, s, err)
		}
		return t, true, CivilDate{Year: t.Year(), Month: t.Month(), Day: t.Day()}, nil
	}
	if len(upper) == 16 && strings.HasSuffix(upper, "Z") {
		t, err := time.ParseInLocation(icalTimestampFormatUtc, upper, time.UTC)
		if err != nil {
			return time.Time{}, false, nil, fmt.Errorf("%w: invalid UNTIL UTC date-time %q: %v", ErrInvalidRecurrenceRule, s, err)
		}
		return t, false, UTCDateTime{Time: t}, nil
	}
	if len(upper) == 15 && upper[8] == 'T' {
		t, err := time.ParseInLocation(icalTimestampFormatLocal, upper, time.UTC)
		if err != nil {
			return time.Time{}, false, nil, fmt.Errorf("%w: invalid UNTIL date-time %q: %v", ErrInvalidRecurrenceRule, s, err)
		}
		return t, false, FloatingDateTime{
			Year: t.Year(), Month: t.Month(), Day: t.Day(),
			Hour: t.Hour(), Minute: t.Minute(), Second: t.Second(),
		}, nil
	}
	return time.Time{}, false, nil, fmt.Errorf("%w: invalid UNTIL value %q", ErrInvalidRecurrenceRule, s)
}

func parseStrictByMonthList(s string) ([]int, bool, error) {
	parts := strings.Split(s, ",")
	result := make([]int, 0, len(parts))
	hasLeap := false
	for _, p := range parts {
		tok := strings.TrimSpace(p)
		if tok == "" {
			return nil, false, fmt.Errorf("empty month value")
		}
		if strings.HasSuffix(tok, "L") || strings.HasSuffix(tok, "l") {
			hasLeap = true
			tok = tok[:len(tok)-1]
		}
		n, err := strconv.Atoi(tok)
		if err != nil {
			return nil, false, err
		}
		result = append(result, n)
	}
	return result, hasLeap, nil
}

// UntilForm identifies the RFC 5545 §3.3.10 representation form expected for
// an RRULE UNTIL value in a given DTSTART and component context.
type UntilForm string

const (
	UntilFormDate             UntilForm = "DATE"
	UntilFormFloatingDateTime UntilForm = "FLOATING-DATE-TIME"
	UntilFormUTCDateTime      UntilForm = "UTC-DATE-TIME"
)

// RecurrenceContext describes the surrounding component type and DTSTART
// temporal value for contextual RRULE validation and UNTIL resolution.
type RecurrenceContext struct {
	ComponentType ComponentType
	DTStart       TemporalValue
}

// UntilResolutionContext provides an UntilResolver with the rule, original
// parsed UNTIL representation, DTSTART context, target UNTIL form, and any
// mismatch Reason.
type UntilResolutionContext struct {
	Rule          *RecurrenceRule
	OriginalUntil TemporalValue
	DTStart       TemporalValue
	ComponentType ComponentType
	ExpectedForm  UntilForm
	Reason        error
}

// UntilResolver resolves or rejects an RRULE UNTIL value relative to its
// DTSTART and component context without mutating stored property text.
type UntilResolver func(ctx UntilResolutionContext, ops ...any) (TemporalValue, error)

// OriginalUntilOption passes the original parsed UNTIL TemporalValue into
// RecurrenceRule.StringForStart so incompatible representations can be detected
// rather than silently reformatted.
type OriginalUntilOption struct {
	Value TemporalValue
}

// WithOriginalUntil supplies the original parsed UNTIL TemporalValue (for
// example from ParseRecurrenceRuleWithTemporal) to StringForStart.
func WithOriginalUntil(v TemporalValue) OriginalUntilOption {
	return OriginalUntilOption{Value: v}
}

// PreserveUntil returns the original UNTIL representation verbatim without
// converting mismatched representations.
func PreserveUntil(ctx UntilResolutionContext, _ ...any) (TemporalValue, error) {
	if ctx.OriginalUntil == nil {
		return nil, fmt.Errorf("%w: %w: missing UNTIL temporal value", ErrInvalidRecurrenceRule, ErrInvalidValueType)
	}
	return ctx.OriginalUntil, nil
}

// RejectMismatchedUntil accepts UNTIL values that already match ExpectedForm
// and rejects inconsistent representations with ctx.Reason.
func RejectMismatchedUntil(ctx UntilResolutionContext, _ ...any) (TemporalValue, error) {
	if ctx.Reason != nil {
		return nil, ctx.Reason
	}
	if ctx.OriginalUntil == nil {
		return nil, fmt.Errorf("%w: %w: missing UNTIL temporal value", ErrInvalidRecurrenceRule, ErrInvalidValueType)
	}
	return ctx.OriginalUntil, nil
}

// ConvertUnambiguousUntil performs only timezone-unambiguous conversions (such
// as ZonedDateTime -> UTCDateTime) and rejects ambiguous conversions (such as
// FloatingDateTime -> UTCDateTime or DATE <-> DATE-TIME).
func ConvertUnambiguousUntil(ctx UntilResolutionContext, ops ...any) (TemporalValue, error) {
	if ctx.Reason == nil {
		if ctx.OriginalUntil == nil {
			return nil, fmt.Errorf("%w: %w: missing UNTIL temporal value", ErrInvalidRecurrenceRule, ErrInvalidValueType)
		}
		return ctx.OriginalUntil, nil
	}
	if ctx.ExpectedForm == UntilFormUTCDateTime {
		if z, ok := asZonedDateTime(ctx.OriginalUntil); ok {
			t, err := z.ResolveTime(ops...)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", ErrInvalidRecurrenceRule, err)
			}
			return UTCDateTime{Time: t.UTC()}, nil
		}
	}
	return nil, ctx.Reason
}

// ResolveUntilInStartLocation interprets a floating UNTIL DATE-TIME using
// DTSTART's own location (ZonedDateTime TZID or UTC) when UTC UNTIL is required.
// It rejects STANDARD/DAYLIGHT observances (whose local DTSTART carries no
// timezone) and DATE <-> DATE-TIME mismatches.
func ResolveUntilInStartLocation(ctx UntilResolutionContext, ops ...any) (TemporalValue, error) {
	if ctx.Reason == nil {
		return ctx.OriginalUntil, nil
	}
	if ctx.ComponentType == ComponentStandard || ctx.ComponentType == ComponentDaylight {
		return nil, ctx.Reason
	}
	if ctx.ExpectedForm == UntilFormUTCDateTime {
		if z, ok := asZonedDateTime(ctx.OriginalUntil); ok {
			t, err := z.ResolveTime(ops...)
			if err != nil {
				return nil, err
			}
			return UTCDateTime{Time: t.UTC()}, nil
		}
		if f, ok := asFloatingDateTime(ctx.OriginalUntil); ok {
			switch s := ctx.DTStart.(type) {
			case ZonedDateTime:
				zt := f.InLocation(s.TZID, s.Location)
				t, err := zt.ResolveTime(ops...)
				if err != nil {
					return nil, err
				}
				return UTCDateTime{Time: t.UTC()}, nil
			case *ZonedDateTime:
				if s != nil {
					zt := f.InLocation(s.TZID, s.Location)
					t, err := zt.ResolveTime(ops...)
					if err != nil {
						return nil, err
					}
					return UTCDateTime{Time: t.UTC()}, nil
				}
			case UTCDateTime, *UTCDateTime:
				t, err := f.ResolveTime(append(append([]any(nil), ops...), WithFallbackLocation(time.UTC))...)
				if err != nil {
					return nil, err
				}
				return UTCDateTime{Time: t.UTC()}, nil
			}
		}
	}
	return nil, ctx.Reason
}

// ResolveUntilInLocation returns an UntilResolver that interprets floating UNTIL
// values in loc when UTC UNTIL is required, or projects UTC/Zoned UNTIL values
// into loc when floating UNTIL is expected. DATE <-> DATE-TIME mismatches remain rejected.
func ResolveUntilInLocation(loc *time.Location) UntilResolver {
	return func(ctx UntilResolutionContext, ops ...any) (TemporalValue, error) {
		if loc == nil {
			return nil, fmt.Errorf("%w: ResolveUntilInLocation requires non-nil *time.Location", ErrInvalidOpArg)
		}
		if ctx.Reason == nil {
			return ctx.OriginalUntil, nil
		}
		if _, isDate := ctx.OriginalUntil.(CivilDate); isDate || ctx.ExpectedForm == UntilFormDate {
			return nil, ctx.Reason
		}
		switch ctx.ExpectedForm {
		case UntilFormUTCDateTime:
			switch v := ctx.OriginalUntil.(type) {
			case FloatingDateTime:
				t := resolveLocalWallClock(v.Year, v.Month, v.Day, v.Hour, v.Minute, v.Second, loc)
				return UTCDateTime{Time: t.UTC()}, nil
			case *FloatingDateTime:
				if v != nil {
					t := resolveLocalWallClock(v.Year, v.Month, v.Day, v.Hour, v.Minute, v.Second, loc)
					return UTCDateTime{Time: t.UTC()}, nil
				}
			case ZonedDateTime, *ZonedDateTime:
				t, err := ctx.OriginalUntil.ResolveTime(ops...)
				if err != nil {
					return nil, err
				}
				return UTCDateTime{Time: t.UTC()}, nil
			}
		case UntilFormFloatingDateTime:
			switch ctx.OriginalUntil.(type) {
			case UTCDateTime, *UTCDateTime, ZonedDateTime, *ZonedDateTime:
				t, err := ctx.OriginalUntil.ResolveTime(ops...)
				if err != nil {
					return nil, err
				}
				local := t.In(loc)
				return FloatingDateTime{
					Year:   local.Year(),
					Month:  local.Month(),
					Day:    local.Day(),
					Hour:   local.Hour(),
					Minute: local.Minute(),
					Second: local.Second(),
				}, nil
			}
		}
		return nil, ctx.Reason
	}
}

// ResolveRecurrenceUntil validates or converts originalUntil against ctx using
// optional UntilResolver and temporal options. When no UntilResolver is passed,
// incompatible representations fail with RejectMismatchedUntil rather than
// silently rewriting local clock digits as UTC.
func ResolveRecurrenceUntil(rule *RecurrenceRule, originalUntil TemporalValue, ctx RecurrenceContext, ops ...any) (TemporalValue, error) {
	if originalUntil == nil {
		return nil, fmt.Errorf("%w: %w: nil UNTIL value", ErrInvalidRecurrenceRule, ErrInvalidValueType)
	}
	if err := validateComponentEligibleForRecurrence(ctx.ComponentType); err != nil {
		return nil, err
	}
	if ctx.DTStart == nil {
		return nil, fmt.Errorf("%w: nil DTSTART TemporalValue", ErrInvalidOpArg)
	}

	var (
		resolver    UntilResolver
		temporalOps []any
	)
	for i, op := range ops {
		switch v := op.(type) {
		case UntilResolver:
			resolver = v
		case func(UntilResolutionContext, ...any) (TemporalValue, error):
			resolver = UntilResolver(v)
		case nil:
			return nil, fmt.Errorf("%w: nil option at index %d", ErrInvalidOpArg, i)
		default:
			temporalOps = append(temporalOps, op)
		}
	}
	if _, err := parseTemporalOptions(temporalOps...); err != nil {
		return nil, err
	}

	expectedForm, startErr := expectedUntilForm(ctx)
	if startErr != nil {
		return nil, startErr
	}

	reason := matchUntilRepresentation(originalUntil, expectedForm, ctx.ComponentType)
	resCtx := UntilResolutionContext{
		Rule:          rule,
		OriginalUntil: originalUntil,
		DTStart:       ctx.DTStart,
		ComponentType: ctx.ComponentType,
		ExpectedForm:  expectedForm,
		Reason:        reason,
	}
	if resolver == nil {
		resolver = RejectMismatchedUntil
	}
	return resolver(resCtx, temporalOps...)
}

func validateComponentEligibleForRecurrence(ct ComponentType) error {
	switch ct {
	case "", ComponentVEvent, ComponentVTodo, ComponentVJournal, ComponentStandard, ComponentDaylight:
		return nil
	default:
		return fmt.Errorf("%w: RRULE is not permitted in %s components", ErrInvalidRecurrenceRule, ct)
	}
}

func expectedUntilForm(ctx RecurrenceContext) (UntilForm, error) {
	if ctx.ComponentType == ComponentStandard || ctx.ComponentType == ComponentDaylight {
		if _, isFloating := asFloatingDateTime(ctx.DTStart); !isFloating {
			return "", fmt.Errorf("%w: %w: %s DTSTART must be local floating DATE-TIME", ErrInvalidRecurrenceRule, ErrInvalidValueType, ctx.ComponentType)
		}
		return UntilFormUTCDateTime, nil
	}
	switch ctx.DTStart.(type) {
	case CivilDate:
		return UntilFormDate, nil
	case FloatingDateTime, *FloatingDateTime:
		return UntilFormFloatingDateTime, nil
	case UTCDateTime, *UTCDateTime, ZonedDateTime, *ZonedDateTime:
		return UntilFormUTCDateTime, nil
	default:
		if ctx.DTStart.ValueType() == ValueDataTypeDate {
			return UntilFormDate, nil
		}
		return UntilFormUTCDateTime, nil
	}
}

func matchUntilRepresentation(until TemporalValue, expected UntilForm, ct ComponentType) error {
	switch expected {
	case UntilFormDate:
		if _, ok := until.(CivilDate); ok {
			return nil
		}
		return fmt.Errorf("%w: %w: UNTIL must be DATE when DTSTART is DATE", ErrInvalidRecurrenceRule, ErrInvalidValueType)
	case UntilFormFloatingDateTime:
		if _, ok := asFloatingDateTime(until); ok {
			return nil
		}
		return fmt.Errorf("%w: %w: UNTIL must be floating DATE-TIME when DTSTART is floating DATE-TIME", ErrInvalidRecurrenceRule, ErrInvalidValueType)
	case UntilFormUTCDateTime:
		if _, ok := asUTCDateTime(until); ok {
			return nil
		}
		if ct == ComponentStandard || ct == ComponentDaylight {
			return fmt.Errorf("%w: %w: %s observances require UTC UNTIL per RFC 5545 §3.6.5", ErrInvalidRecurrenceRule, ErrInvalidValueType, ct)
		}
		return fmt.Errorf("%w: %w: UNTIL must be UTC DATE-TIME when DTSTART has UTC or TZID", ErrInvalidRecurrenceRule, ErrInvalidValueType)
	default:
		return fmt.Errorf("%w: unsupported target UNTIL form %q", ErrInvalidValueType, expected)
	}
}

func asFloatingDateTime(v TemporalValue) (FloatingDateTime, bool) {
	switch tv := v.(type) {
	case FloatingDateTime:
		return tv, true
	case *FloatingDateTime:
		if tv != nil {
			return *tv, true
		}
	}
	return FloatingDateTime{}, false
}

func asUTCDateTime(v TemporalValue) (UTCDateTime, bool) {
	switch tv := v.(type) {
	case UTCDateTime:
		return tv, true
	case *UTCDateTime:
		if tv != nil {
			return *tv, true
		}
	}
	return UTCDateTime{}, false
}

func asZonedDateTime(v TemporalValue) (ZonedDateTime, bool) {
	switch tv := v.(type) {
	case ZonedDateTime:
		return tv, true
	case *ZonedDateTime:
		if tv != nil {
			return *tv, true
		}
	}
	return ZonedDateTime{}, false
}

// ValidateRecurrenceRuleContext validates raw RRULE grammar together with
// its associated DTSTART and component context. Pass StrictRecurrenceRule(true)
// to also reject unsupported extensions (such as RFC 7529 RSCALE/SKIP or
// unrecognized extension parts).
func ValidateRecurrenceRuleContext(raw string, ctx RecurrenceContext, ops ...any) error {
	if err := validateComponentEligibleForRecurrence(ctx.ComponentType); err != nil {
		return err
	}

	var (
		strict      bool
		resolverOps []any
	)
	for i, op := range ops {
		switch v := op.(type) {
		case StrictRecurrenceRule:
			strict = bool(v)
		case nil:
			return fmt.Errorf("%w: nil option at index %d", ErrInvalidOpArg, i)
		default:
			resolverOps = append(resolverOps, op)
		}
	}

	if strict {
		if err := CheckRecurrenceRuleSupport(raw); err != nil {
			return err
		}
	}

	rule, untilTV, _, err := parseAndValidateRecurrenceRuleString(raw)
	if err != nil {
		return err
	}

	if ctx.DTStart == nil {
		return fmt.Errorf("%w: missing DTSTART context", ErrInvalidRecurrenceRule)
	}

	if ctx.ComponentType == ComponentStandard || ctx.ComponentType == ComponentDaylight {
		if _, isFloating := asFloatingDateTime(ctx.DTStart); !isFloating {
			return fmt.Errorf("%w: %w: %s DTSTART must be local floating DATE-TIME", ErrInvalidRecurrenceRule, ErrInvalidValueType, ctx.ComponentType)
		}
	}

	if ctx.DTStart.ValueType() == ValueDataTypeDate {
		if rule.Freq == FrequencySecondly || rule.Freq == FrequencyMinutely || rule.Freq == FrequencyHourly {
			return fmt.Errorf("%w: sub-daily FREQ=%s cannot be used with DATE DTSTART", ErrInvalidRecurrenceRule, rule.Freq)
		}
		if len(rule.BySecond) > 0 || len(rule.ByMinute) > 0 || len(rule.ByHour) > 0 {
			return fmt.Errorf("%w: BYSECOND/BYMINUTE/BYHOUR cannot be used with DATE DTSTART", ErrInvalidRecurrenceRule)
		}
	}

	if untilTV != nil {
		if _, err := ResolveRecurrenceUntil(rule, untilTV, ctx, resolverOps...); err != nil {
			return err
		}
	}
	return nil
}

// ValidateComponentRecurrence validates all RRULE and EXRULE properties on comp
// in its component and DTSTART context without mutating comp.
func ValidateComponentRecurrence(comp Component, ops ...any) error {
	if comp == nil {
		return fmt.Errorf("%w: nil component", ErrInvalidOpArg)
	}
	var compType ComponentType
	var cb *ComponentBase
	switch c := comp.(type) {
	case *VEvent:
		compType, cb = ComponentVEvent, &c.ComponentBase
	case *VTodo:
		compType, cb = ComponentVTodo, &c.ComponentBase
	case *VJournal:
		compType, cb = ComponentVJournal, &c.ComponentBase
	case *Standard:
		compType, cb = ComponentStandard, &c.ComponentBase
	case *Daylight:
		compType, cb = ComponentDaylight, &c.ComponentBase
	case *VBusy:
		compType, cb = ComponentVFreeBusy, &c.ComponentBase
	case *VAlarm:
		compType, cb = ComponentVAlarm, &c.ComponentBase
	case *VTimezone:
		compType, cb = ComponentVTimezone, &c.ComponentBase
	case *GeneralComponent:
		compType, cb = ComponentType(c.Token), &c.ComponentBase
	default:
		return fmt.Errorf("%w: unsupported component %T", ErrInvalidOpArg, comp)
	}

	var (
		hasRules bool
		rules    []*IANAProperty
	)
	for _, prop := range []ComponentProperty{ComponentPropertyRrule, ComponentPropertyExrule} {
		ps := cb.GetProperties(prop)
		if len(ps) > 0 {
			hasRules = true
			rules = append(rules, ps...)
		}
	}
	if !hasRules {
		return nil
	}
	if err := validateComponentEligibleForRecurrence(compType); err != nil {
		return err
	}

	var temporalOps []any
	for _, op := range ops {
		switch op.(type) {
		case StrictRecurrenceRule, UntilResolver, func(UntilResolutionContext, ...any) (TemporalValue, error):
		default:
			temporalOps = append(temporalOps, op)
		}
	}

	var dtStart TemporalValue
	startProp := cb.GetProperty(ComponentPropertyDtStart)
	if startProp != nil {
		var err error
		dtStart, err = cb.GetTemporalProperty(ComponentPropertyDtStart, temporalOps...)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidRecurrenceRule, err)
		}
	}
	ctx := RecurrenceContext{
		ComponentType: compType,
		DTStart:       dtStart,
	}
	for _, r := range rules {
		if err := ValidateRecurrenceRuleContext(r.Value, ctx, ops...); err != nil {
			return err
		}
	}
	return nil
}

// String serializes the RecurrenceRule back to RRULE value format (without "RRULE:" prefix).
func (r *RecurrenceRule) String() string {
	var untilPart string
	if !r.Until.IsZero() {
		if r.UntilDateOnly {
			untilPart = r.Until.Format(icalDateFormatLocal)
		} else {
			untilPart = r.Until.UTC().Format(icalTimestampFormatUtc)
		}
	}
	return r.formatWithUntil(untilPart)
}

// StringForStart serializes the RecurrenceRule after validating and resolving
// UNTIL against start (and optional RecurrenceContext / ComponentType /
// WithOriginalUntil / UntilResolver options) per RFC 5545 §3.3.10, §3.6.5,
// and Erratum 4414.
//
// When WithOriginalUntil is supplied with an inconsistent UNTIL representation
// (such as a floating UNTIL paired with a TZID DTSTART or STANDARD/DAYLIGHT
// observance), StringForStart rejects the mismatch by default unless an
// explicit UntilResolver (e.g. PreserveUntil, ResolveUntilInStartLocation,
// ResolveUntilInLocation) is passed.
func (r *RecurrenceRule) StringForStart(start TemporalValue, ops ...any) (string, error) {
	if r == nil {
		return "", ErrInvalidOpArg
	}
	if start == nil {
		return "", fmt.Errorf("%w: nil DTSTART TemporalValue", ErrInvalidOpArg)
	}

	var (
		compType    ComponentType
		origUntil   TemporalValue
		hasOrigOpt  bool
		hasResolver bool
		resolveOps  []any
	)
	for i, op := range ops {
		switch v := op.(type) {
		case ComponentType:
			compType = v
		case RecurrenceContext:
			if v.ComponentType != "" {
				compType = v.ComponentType
			}
			if v.DTStart != nil {
				start = v.DTStart
			}
		case OriginalUntilOption:
			origUntil = v.Value
			hasOrigOpt = true
		case UntilResolver, func(UntilResolutionContext, ...any) (TemporalValue, error):
			hasResolver = true
			resolveOps = append(resolveOps, op)
		case nil:
			return "", fmt.Errorf("%w: nil option at index %d", ErrInvalidOpArg, i)
		default:
			resolveOps = append(resolveOps, op)
		}
	}

	if err := validateComponentEligibleForRecurrence(compType); err != nil {
		return "", err
	}

	ctx := RecurrenceContext{
		ComponentType: compType,
		DTStart:       start,
	}

	if hasOrigOpt {
		if origUntil == nil && r.Until.IsZero() {
			return r.formatWithUntil(""), nil
		}
		resolved, err := ResolveRecurrenceUntil(r, origUntil, ctx, resolveOps...)
		if err != nil {
			return "", err
		}
		return r.formatWithUntil(resolved.String()), nil
	}

	if !r.Until.IsZero() {
		expected, err := expectedUntilForm(ctx)
		if err != nil {
			return "", err
		}

		// Synthesize representative TemporalValue from RecurrenceRule fields when
		// the caller did not supply WithOriginalUntil. Note that non-date-only
		// RecurrenceRule.Until represents an instant matching UTC/TZID unless start
		// is FloatingDateTime.
		var synthesized TemporalValue
		switch {
		case r.UntilDateOnly:
			synthesized = CivilDate{Year: r.Until.Year(), Month: r.Until.Month(), Day: r.Until.Day()}
		case expected == UntilFormFloatingDateTime && !hasResolver:
			synthesized = FloatingDateTime{
				Year: r.Until.Year(), Month: r.Until.Month(), Day: r.Until.Day(),
				Hour: r.Until.Hour(), Minute: r.Until.Minute(), Second: r.Until.Second(),
			}
		case r.Until.Location() == time.UTC:
			synthesized = UTCDateTime{Time: r.Until}
		default:
			if hasResolver {
				synthesized = ZonedDateTime{
					Year: r.Until.Year(), Month: r.Until.Month(), Day: r.Until.Day(),
					Hour: r.Until.Hour(), Minute: r.Until.Minute(), Second: r.Until.Second(),
					TZID: r.Until.Location().String(), Location: r.Until.Location(),
				}
			} else {
				synthesized = UTCDateTime{Time: r.Until.UTC()}
			}
		}

		if hasResolver {
			resolved, err := ResolveRecurrenceUntil(r, synthesized, ctx, resolveOps...)
			if err != nil {
				return "", err
			}
			return r.formatWithUntil(resolved.String()), nil
		}

		if reason := matchUntilRepresentation(synthesized, expected, compType); reason != nil {
			return "", reason
		}
		return r.formatWithUntil(synthesized.String()), nil
	}
	return r.formatWithUntil(""), nil
}

func (r *RecurrenceRule) formatWithUntil(untilPart string) string {
	var parts []string

	parts = append(parts, "FREQ="+string(r.Freq))

	if untilPart != "" {
		parts = append(parts, "UNTIL="+untilPart)
	}
	if r.Count != 0 {
		parts = append(parts, "COUNT="+strconv.Itoa(r.Count))
	}
	if r.Interval != 0 && r.Interval != 1 {
		parts = append(parts, "INTERVAL="+strconv.Itoa(r.Interval))
	}
	if len(r.BySecond) > 0 {
		parts = append(parts, "BYSECOND="+intListString(r.BySecond))
	}
	if len(r.ByMinute) > 0 {
		parts = append(parts, "BYMINUTE="+intListString(r.ByMinute))
	}
	if len(r.ByHour) > 0 {
		parts = append(parts, "BYHOUR="+intListString(r.ByHour))
	}
	if len(r.ByDay) > 0 {
		strs := make([]string, len(r.ByDay))
		for i, wd := range r.ByDay {
			strs[i] = wd.String()
		}
		parts = append(parts, "BYDAY="+strings.Join(strs, ","))
	}
	if len(r.ByMonthDay) > 0 {
		parts = append(parts, "BYMONTHDAY="+intListString(r.ByMonthDay))
	}
	if len(r.ByYearDay) > 0 {
		parts = append(parts, "BYYEARDAY="+intListString(r.ByYearDay))
	}
	if len(r.ByWeekNo) > 0 {
		parts = append(parts, "BYWEEKNO="+intListString(r.ByWeekNo))
	}
	if len(r.ByMonth) > 0 {
		parts = append(parts, "BYMONTH="+intListString(r.ByMonth))
	}
	if len(r.BySetPos) > 0 {
		parts = append(parts, "BYSETPOS="+intListString(r.BySetPos))
	}
	if r.Wkst != "" {
		parts = append(parts, "WKST="+string(r.Wkst))
	}

	return strings.Join(parts, ";")
}

func isValidFrequency(f Frequency) bool {
	switch f {
	case FrequencySecondly, FrequencyMinutely, FrequencyHourly,
		FrequencyDaily, FrequencyWeekly, FrequencyMonthly, FrequencyYearly:
		return true
	}
	return false
}

func parseRecurrenceTime(s string) (t time.Time, dateOnly bool, tv TemporalValue, err error) {
	s = upperASCIIToken(s)
	// Try datetime with UTC (20060102T150405Z)
	if parsed, err := time.ParseInLocation(icalTimestampFormatUtc, s, time.UTC); err == nil {
		return parsed, false, UTCDateTime{Time: parsed}, nil
	}
	// Try date only with UTC (20060102Z)
	if parsed, err := time.ParseInLocation(icalDateFormatUtc, s, time.UTC); err == nil {
		return parsed, true, CivilDate{Year: parsed.Year(), Month: parsed.Month(), Day: parsed.Day()}, nil
	}
	// Try date only without timezone (20060102)
	if parsed, err := time.ParseInLocation(icalDateFormatLocal, s, time.UTC); err == nil {
		return parsed, true, CivilDate{Year: parsed.Year(), Month: parsed.Month(), Day: parsed.Day()}, nil
	}
	// Try floating datetime without UTC (20060102T150405)
	if parsed, err := time.ParseInLocation(icalTimestampFormatLocal, s, time.UTC); err == nil {
		return parsed, false, FloatingDateTime{
			Year: parsed.Year(), Month: parsed.Month(), Day: parsed.Day(),
			Hour: parsed.Hour(), Minute: parsed.Minute(), Second: parsed.Second(),
		}, nil
	}
	return time.Time{}, false, nil, fmt.Errorf("cannot parse time %q", s)
}

func parseIntList(s string) ([]int, error) {
	parts := strings.Split(s, ",")
	result := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return nil, err
		}
		result = append(result, n)
	}
	return result, nil
}

func parseWeekdayNumList(s string) ([]WeekdayNum, error) {
	parts := strings.Split(s, ",")
	result := make([]WeekdayNum, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		wdn, err := parseWeekdayNum(p)
		if err != nil {
			return nil, err
		}
		result = append(result, wdn)
	}
	return result, nil
}

func parseWeekdayNum(s string) (WeekdayNum, error) {
	if len(s) < 2 {
		return WeekdayNum{}, fmt.Errorf("invalid BYDAY value: %q", s)
	}

	day := Weekday(s[len(s)-2:])
	if !isValidWeekday(day) {
		return WeekdayNum{}, fmt.Errorf("invalid weekday: %q", s)
	}

	ordStr := s[:len(s)-2]
	if ordStr == "" {
		return WeekdayNum{Day: day}, nil
	}

	ord, err := strconv.Atoi(ordStr)
	if err != nil {
		return WeekdayNum{}, fmt.Errorf("invalid ordinal in BYDAY value %q: %w", s, err)
	}

	// RFC 5545 Section 3.3.10: weekdaynum = [[plus / minus] ordwk] weekday
	// with ordwk = 1*2DIGIT ;1 to 53. The ordinal must therefore be a non-zero
	// value in the range -53..-1 or 1..53. A zero ordinal is not representable
	// by the grammar and is also indistinguishable from "no ordinal" here
	// (OrdWeek == 0), so reject it explicitly.
	if ord == 0 || ord < -53 || ord > 53 {
		return WeekdayNum{}, fmt.Errorf("ordinal out of range in BYDAY value %q: must be non-zero and between -53 and 53", s)
	}

	return WeekdayNum{OrdWeek: ord, Day: day}, nil
}

func intListString(nums []int) string {
	strs := make([]string, len(nums))
	for i, n := range nums {
		strs[i] = strconv.Itoa(n)
	}
	return strings.Join(strs, ",")
}
