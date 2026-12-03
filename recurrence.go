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
		default:
			// RFC 5545 says implementations SHOULD ignore unrecognized properties.
			// This handles vendor extensions (X-...) and future RFC additions.
		}
	}

	if rule.Freq == "" {
		return nil, nil, fmt.Errorf("RRULE missing required FREQ")
	}

	return rule, untilTV, nil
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

// StringForStart serializes the RecurrenceRule after validating and adapting
// UNTIL to match the DTSTART value form per RFC 5545 §3.3.10 and Erratum 4414:
//   - CivilDate start requires date-only UNTIL (YYYYMMDD)
//   - FloatingDateTime start requires non-date-only UNTIL formatted as floating DATE-TIME (YYYYMMDDTHHMMSS)
//   - UTCDateTime or ZonedDateTime start requires non-date-only UNTIL formatted as UTC DATE-TIME (YYYYMMDDTHHMMSSZ)
func (r *RecurrenceRule) StringForStart(start TemporalValue) (string, error) {
	if r == nil {
		return "", ErrInvalidOpArg
	}
	if start == nil {
		return "", fmt.Errorf("%w: nil DTSTART TemporalValue", ErrInvalidOpArg)
	}
	var untilPart string
	if !r.Until.IsZero() {
		switch start.(type) {
		case CivilDate:
			if !r.UntilDateOnly {
				return "", fmt.Errorf("%w: UNTIL must be date-only when DTSTART is DATE", ErrInvalidValueType)
			}
			untilPart = r.Until.Format(icalDateFormatLocal)
		case FloatingDateTime, *FloatingDateTime:
			if r.UntilDateOnly {
				return "", fmt.Errorf("%w: UNTIL must not be date-only when DTSTART is floating DATE-TIME", ErrInvalidValueType)
			}
			untilPart = r.Until.Format(icalTimestampFormatLocal)
		case UTCDateTime, *UTCDateTime, ZonedDateTime, *ZonedDateTime:
			if r.UntilDateOnly {
				return "", fmt.Errorf("%w: UNTIL must not be date-only when DTSTART is UTC or zoned DATE-TIME", ErrInvalidValueType)
			}
			untilPart = r.Until.UTC().Format(icalTimestampFormatUtc)
		default:
			if start.ValueType() == ValueDataTypeDate {
				if !r.UntilDateOnly {
					return "", fmt.Errorf("%w: UNTIL must be date-only when DTSTART is DATE", ErrInvalidValueType)
				}
				untilPart = r.Until.Format(icalDateFormatLocal)
			} else {
				if r.UntilDateOnly {
					return "", fmt.Errorf("%w: UNTIL must not be date-only when DTSTART is DATE-TIME", ErrInvalidValueType)
				}
				untilPart = r.Until.UTC().Format(icalTimestampFormatUtc)
			}
		}
	}
	return r.formatWithUntil(untilPart), nil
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
