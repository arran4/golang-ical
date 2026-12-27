package ics

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	maxDurationDays = math.MaxInt64 / int64(24*time.Hour)
	minDurationDays = math.MinInt64 / int64(24*time.Hour)
)

// Duration is a signed RFC 5545 DURATION value keeping calendar days and
// elapsed clock time separate so callers can apply days before clock time
// across daylight saving transitions.
type Duration struct {
	Days  int
	Clock time.Duration
}

// ReplaceEndOption configures SetDurationStrWithOptions and SetDurationValue
// to remove an existing DTEND property when setting DURATION.
type ReplaceEndOption bool

// WithReplaceEnd removes any existing DTEND property when setting DURATION.
func WithReplaceEnd(replace bool) ReplaceEndOption {
	return ReplaceEndOption(replace)
}

// AddTo applies the duration to t in RFC-compatible order (calendar days first,
// then elapsed clock duration).
func (d Duration) AddTo(t time.Time) time.Time {
	// Even AddDate(0, 0, 0) can select the other occurrence of a repeated
	// local time when the clocks go back.
	if d.Days != 0 {
		t = t.AddDate(0, 0, d.Days)
	}
	return t.Add(d.Clock)
}

// Validate checks that Duration does not mix positive and negative signs or
// contain unnegatable minimum integer values.
func (d Duration) Validate() error {
	if (d.Days > 0 && d.Clock < 0) || (d.Days < 0 && d.Clock > 0) {
		return fmt.Errorf("%w: mixed-sign fields Days=%d Clock=%v", ErrInvalidDuration, d.Days, d.Clock)
	}
	if d.Days == math.MinInt || d.Clock == math.MinInt64 {
		return fmt.Errorf("%w: %w", ErrInvalidDuration, ErrDurationOverflow)
	}
	return nil
}

// CheckedTimeDuration projects the structured duration into an elapsed
// time.Duration assuming 24-hour days, returning ErrInvalidDuration for
// mixed-sign components or ErrDurationOverflow if the nominal span exceeds
// time.Duration's range.
func (d Duration) CheckedTimeDuration() (time.Duration, error) {
	if err := d.Validate(); err != nil {
		return 0, err
	}
	td, ovr := projectTimeDuration(d.Days, d.Clock)
	if ovr != 0 {
		return 0, fmt.Errorf("%w: %w", ErrInvalidDuration, ErrDurationOverflow)
	}
	return td, nil
}

// TimeDuration converts the structured duration into a single elapsed time.Duration
// assuming 24-hour days, saturating to math.MaxInt64 / math.MinInt64 on overflow.
// Use CheckedTimeDuration to receive an error on mixed signs or overflow.
func (d Duration) TimeDuration() time.Duration {
	td, _ := projectTimeDuration(d.Days, d.Clock)
	return td
}

func projectTimeDuration(days int, clock time.Duration) (time.Duration, int) {
	const dayNs = int64(24 * time.Hour)
	if int64(days) > maxDurationDays+maxDurationDays+2 {
		return time.Duration(math.MaxInt64), 1
	}
	if int64(days) < minDurationDays-maxDurationDays-2 {
		return time.Duration(math.MinInt64), -1
	}
	totalDays := int64(days) + int64(clock)/dayNs
	remClk := int64(clock) % dayNs
	if totalDays > 0 && remClk < 0 {
		totalDays--
		remClk += dayNs
	} else if totalDays < 0 && remClk > 0 {
		totalDays++
		remClk -= dayNs
	}
	if totalDays > maxDurationDays {
		return time.Duration(math.MaxInt64), 1
	}
	if totalDays < minDurationDays {
		return time.Duration(math.MinInt64), -1
	}
	dayDur := totalDays * dayNs
	if remClk > 0 && dayDur > math.MaxInt64-remClk {
		return time.Duration(math.MaxInt64), 1
	}
	if remClk < 0 && dayDur < math.MinInt64-remClk {
		return time.Duration(math.MinInt64), -1
	}
	return time.Duration(dayDur + remClk), 0
}

// IsNegative reports whether the duration represents a negative span.
func (d Duration) IsNegative() bool {
	if d.Days < 0 && d.Clock <= 0 {
		return true
	}
	if d.Days == 0 {
		return d.Clock < 0
	}
	if d.Days > 0 && d.Clock >= 0 {
		return false
	}
	td, ovr := projectTimeDuration(d.Days, d.Clock)
	if ovr != 0 {
		return ovr < 0
	}
	return td < 0
}

// IsZero reports whether both Days and Clock are zero.
func (d Duration) IsZero() bool {
	return d.Days == 0 && d.Clock == 0
}

// HasClock reports whether the duration includes a non-zero time-of-day component.
func (d Duration) HasClock() bool {
	return d.Clock != 0
}

// String formats the duration in canonical RFC 5545 §3.3.6 notation.
func (d Duration) String() string {
	if d.IsZero() {
		return "PT0S"
	}

	var b strings.Builder
	days := d.Days
	clock := d.Clock
	if (days > 0 && clock < 0) || (days < 0 && clock > 0) {
		total := d.TimeDuration()
		days = int(total / (24 * time.Hour))
		clock = total % (24 * time.Hour)
	}
	if d.IsNegative() {
		b.WriteByte('-')
		days = -days
		clock = -clock
	}
	b.WriteByte('P')

	if clock == 0 && days > 0 && days%7 == 0 {
		b.WriteString(strconv.Itoa(days / 7))
		b.WriteByte('W')
		return b.String()
	}

	if days != 0 {
		b.WriteString(strconv.Itoa(days))
		b.WriteByte('D')
	}

	if clock != 0 {
		b.WriteByte('T')
		hours := clock / time.Hour
		clock %= time.Hour
		mins := clock / time.Minute
		clock %= time.Minute
		secs := clock / time.Second
		if hours != 0 {
			b.WriteString(strconv.FormatInt(int64(hours), 10))
			b.WriteByte('H')
		}
		if mins != 0 {
			b.WriteString(strconv.FormatInt(int64(mins), 10))
			b.WriteByte('M')
		}
		if secs != 0 || (hours == 0 && mins == 0) {
			b.WriteString(strconv.FormatInt(int64(secs), 10))
			b.WriteByte('S')
		}
	}

	return b.String()
}

// ParseDuration parses a single RFC 5545 §3.3.6 DURATION value.
// It rejects non-ASCII digits, out-of-order units, weeks combined with other
// units, trailing junk, empty input, and values overflowing int/time.Duration.
func ParseDuration(value string) (Duration, error) {
	if value == "" {
		return Duration{}, fmt.Errorf("%w: %w", ErrInvalidDuration, ErrorInvalidICalDurationMissingDesignator)
	}

	neg := false
	switch value[0] {
	case '+':
		value = value[1:]
	case '-':
		neg = true
		value = value[1:]
	}
	if value == "" || value[0] != 'P' {
		return Duration{}, fmt.Errorf("%w: %w", ErrInvalidDuration, ErrorInvalidICalDurationMissingDesignator)
	}
	value = value[1:]
	if value == "" {
		return Duration{}, fmt.Errorf("%w: %w", ErrInvalidDuration, ErrorInvalidICalDurationMissingDesignator)
	}

	var days int
	var clock int64
	inTime := false
	haveValue := false
	seenWeek := false
	seenDay := false
	lastTimeRank := 0
	maxInt := int64(math.MaxInt)

	for len(value) > 0 {
		if value[0] == 'T' {
			if inTime {
				return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationDuplicateTimeDesignator, value)
			}
			if seenWeek {
				return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationWeeksOnlyComponent, value)
			}
			inTime = true
			value = value[1:]
			if value == "" {
				return Duration{}, fmt.Errorf("%w: %w", ErrInvalidDuration, ErrorInvalidICalDurationMissingTimeComponent)
			}
			continue
		}

		i := 0
		for i < len(value) && value[i] >= '0' && value[i] <= '9' {
			i++
		}
		if i == 0 {
			return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationExpectedDigits, value)
		}
		if i == len(value) {
			return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationMissingUnit, value)
		}

		var num int64
		for _, ch := range value[:i] {
			digit := int64(ch - '0')
			if num > (math.MaxInt64-digit)/10 {
				return Duration{}, fmt.Errorf("%w: value %q overflows duration range", ErrInvalidDuration, value[:i])
			}
			num = num*10 + digit
		}

		unit := value[i]
		value = value[i+1:]
		haveValue = true

		switch {
		case !inTime && unit == 'W':
			if seenWeek || seenDay {
				return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationWeeksOnlyDateComponent, value)
			}
			if len(value) != 0 {
				return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationWeeksOnlyComponent, value)
			}
			if num > maxInt/7 {
				return Duration{}, fmt.Errorf("%w: weeks overflow duration range", ErrInvalidDuration)
			}
			seenWeek = true
			days += int(num * 7)
		case !inTime && unit == 'D':
			if seenWeek {
				return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationWeeksOnlyDateComponent, value)
			}
			if seenDay {
				return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationDuplicateDayDesignator, value)
			}
			if num > maxInt || int64(days) > maxInt-num {
				return Duration{}, fmt.Errorf("%w: days overflow duration range", ErrInvalidDuration)
			}
			seenDay = true
			days += int(num)
		case inTime && unit == 'H':
			if lastTimeRank >= 1 {
				return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationDuplicateOrOutOfOrderHoursComponent, value)
			}
			var err error
			clock, err = addDurationUnit(clock, num, time.Hour)
			if err != nil {
				return Duration{}, err
			}
			lastTimeRank = 1
		case inTime && unit == 'M':
			if lastTimeRank >= 2 {
				return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationDuplicateOrOutOfOrderMinutesComponent, value)
			}
			var err error
			clock, err = addDurationUnit(clock, num, time.Minute)
			if err != nil {
				return Duration{}, err
			}
			lastTimeRank = 2
		case inTime && unit == 'S':
			if lastTimeRank >= 3 {
				return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationDuplicateOrOutOfOrderSecondsComponent, value)
			}
			var err error
			clock, err = addDurationUnit(clock, num, time.Second)
			if err != nil {
				return Duration{}, err
			}
			lastTimeRank = 3
		case !inTime:
			switch unit {
			case 'H':
				return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationHoursRequireTimeSection, string(unit))
			case 'M':
				return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationMinutesRequireTimeSection, string(unit))
			case 'S':
				return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationSecondsRequireTimeSection, string(unit))
			default:
				return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationUnknownUnit, string(unit))
			}
		default:
			return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationUnknownUnit, string(unit))
		}

		if !inTime && seenWeek && len(value) != 0 {
			return Duration{}, fmt.Errorf("%w: %w: %q", ErrInvalidDuration, ErrorInvalidICalDurationWeeksOnlyComponent, value)
		}
	}

	if !haveValue {
		return Duration{}, fmt.Errorf("%w: %w", ErrInvalidDuration, ErrorInvalidICalDurationMissingValue)
	}
	if inTime && lastTimeRank == 0 {
		return Duration{}, fmt.Errorf("%w: %w", ErrInvalidDuration, ErrorInvalidICalDurationMissingTimeComponent)
	}

	if neg {
		days = -days
		clock = -clock
	}
	return Duration{Days: days, Clock: time.Duration(clock)}, nil
}

func addDurationUnit(acc, count int64, unit time.Duration) (int64, error) {
	u := int64(unit)
	if count > math.MaxInt64/u {
		return 0, fmt.Errorf("%w: component overflows time.Duration", ErrInvalidDuration)
	}
	delta := count * u
	if acc > math.MaxInt64-delta {
		return 0, fmt.Errorf("%w: total duration overflows time.Duration", ErrInvalidDuration)
	}
	return acc + delta, nil
}

// ParseDurations parses a comma-separated list of RFC 5545 DURATION values
// from the property value.
func (bp *BaseProperty) ParseDurations() ([]Duration, error) {
	if bp == nil {
		return nil, ErrPropertyNotFound
	}
	return ParseDurations(bp.Value)
}

// ParseDurations parses a comma-separated list of RFC 5545 DURATION values.
func ParseDurations(value string) ([]Duration, error) {
	if value == "" {
		return nil, fmt.Errorf("%w: %w", ErrInvalidDuration, ErrorInvalidICalDurationMissingValue)
	}
	parts := strings.Split(value, ",")
	out := make([]Duration, 0, len(parts))
	for _, part := range parts {
		d, err := ParseDuration(strings.TrimSpace(part))
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// ParseDurationAsTimeDuration parses an RFC 5545 DURATION value and flattens it
// into a Go time.Duration assuming 24-hour days, returning ErrDurationOverflow
// if the duration exceeds time.Duration range.
func ParseDurationAsTimeDuration(value string) (time.Duration, error) {
	parsed, err := ParseDuration(value)
	if err != nil {
		return 0, err
	}
	return parsed.CheckedTimeDuration()
}

// SetDurationStr validates and stores a raw RFC 5545 DURATION property without
// mutating the component on validation error or DTEND conflict.
func (cb *ComponentBase) SetDurationStr(duration string) error {
	return cb.SetDurationStrWithOptions(duration)
}

// SetDurationStrWithOptions validates and stores a raw DURATION property with
// optional PropertyParameter or WithReplaceEnd(true) arguments.
func (cb *ComponentBase) SetDurationStrWithOptions(duration string, ops ...any) error {
	if _, err := ParseDuration(duration); err != nil {
		return err
	}
	return cb.setValidatedDurationStr(duration, ops...)
}

// SetDurationValue validates and stores a structured Duration in the DURATION
// property using canonical RFC 5545 notation without mutating the component on
// error.
func (cb *ComponentBase) SetDurationValue(d Duration, ops ...any) error {
	if err := d.Validate(); err != nil {
		return err
	}
	return cb.setValidatedDurationStr(d.String(), ops...)
}

func (cb *ComponentBase) setValidatedDurationStr(encoded string, ops ...any) error {
	var replaceEnd bool
	var params []PropertyParameter
	for i, op := range ops {
		switch v := op.(type) {
		case nil:
			return fmt.Errorf("%w: %w %d: %T", ErrInvalidOpArg, ErrorUnsupportedOptionalArgument, i, op)
		case ReplaceEndOption:
			replaceEnd = bool(v)
		case PropertyParameter:
			params = append(params, v)
		default:
			return fmt.Errorf("%w: %w %d: %T", ErrInvalidOpArg, ErrorUnsupportedOptionalArgument, i, op)
		}
	}

	if cb.GetProperty(ComponentPropertyDtEnd) != nil {
		if !replaceEnd {
			return ErrConflictingDurationAndEnd
		}
		cb.RemoveProperty(ComponentPropertyDtEnd)
	}

	cb.SetProperty(ComponentPropertyDuration, encoded, params...)
	return nil
}

// GetDuration reads and parses the component's DURATION property.
func (cb *ComponentBase) GetDuration() (Duration, error) {
	props := cb.GetProperties(ComponentPropertyDuration)
	if len(props) == 0 {
		return Duration{}, fmt.Errorf("%w: %s", ErrPropertyNotFound, ComponentPropertyDuration)
	}
	if len(props) > 1 {
		return Duration{}, fmt.Errorf("%w: multiple DURATION properties", ErrInvalidDuration)
	}
	return ParseDuration(props[0].Value)
}
