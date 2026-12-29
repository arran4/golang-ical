package ics

import (
	"fmt"
	"time"
)

// FallbackLocationOption configures the fallback *time.Location used to
// interpret floating DATE-TIME and civil DATE values when no explicit UTC ("Z")
// or TZID timezone is present.
type FallbackLocationOption struct {
	location *time.Location
}

// WithFallbackLocation returns an option configuring the fallback *time.Location
// for calendar parsing, component parsing, or per-call temporal interpretation.
// Passing a nil location causes option evaluation to return ErrInvalidOpArg.
func WithFallbackLocation(loc *time.Location) FallbackLocationOption {
	return FallbackLocationOption{location: loc}
}

// StrictTemporalOption enables stricter RFC 5545 temporal validation during
// typed temporal interpretation (for example, rejecting TZID on UTC or DATE
// values and rejecting non-standard UTC DATE forms like "20240101Z").
type StrictTemporalOption bool

// WithStrictTemporal enables strict RFC 5545 temporal validation.
func WithStrictTemporal() StrictTemporalOption {
	return StrictTemporalOption(true)
}

type inheritedFallbackLocation struct {
	location *time.Location
}

type inheritedTimezoneMapper struct {
	mapper TimezoneMapper
}

// TemporalValue represents a parsed iCalendar DATE or DATE-TIME value in its
// native RFC 5545 semantic form without mutating the underlying property.
type TemporalValue interface {
	// ResolveTime projects the temporal value into a Go time.Time according to
	// optional fallback location and timezone mapper arguments.
	ResolveTime(ops ...any) (time.Time, error)
	// ValueType returns ValueDataTypeDate or ValueDataTypeDateTime.
	ValueType() ValueDataType
	// String formats the temporal value in canonical RFC 5545 wire notation.
	String() string
}

// TimeValueParser allows callers to customize temporal value interpretation.
type TimeValueParser func(value string, params map[string][]string, ops ...any) (TemporalValue, error)

// CivilDate represents an RFC 5545 §3.3.4 DATE value (YYYYMMDD) without a
// time-of-day or inherent timezone.
type CivilDate struct {
	Year  int
	Month time.Month
	Day   int
}

// ValueType returns ValueDataTypeDate.
func (d CivilDate) ValueType() ValueDataType { return ValueDataTypeDate }

// String formats CivilDate as YYYYMMDD.
func (d CivilDate) String() string {
	return fmt.Sprintf("%04d%02d%02d", d.Year, d.Month, d.Day)
}

// AddDays returns a new CivilDate offset by the given number of calendar days.
func (d CivilDate) AddDays(days int) CivilDate {
	t := time.Date(d.Year, d.Month, d.Day+days, 0, 0, 0, 0, time.UTC)
	return CivilDate{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

// ResolveTime projects the civil date to its first instant (midnight, unless a
// time zone transition skips it) in the resolved fallback
// location (per-call fallback -> component fallback -> calendar fallback -> time.Local).
func (d CivilDate) ResolveTime(ops ...any) (time.Time, error) {
	cfg, err := parseTemporalOptions(ops...)
	if err != nil {
		return time.Time{}, err
	}
	return startOfDay(d.Year, d.Month, d.Day, cfg.effectiveFallback()), nil
}

// FloatingDateTime represents an RFC 5545 §3.3.5 Form #1 floating DATE-TIME
// (YYYYMMDDTHHMMSS) with no UTC indicator and no TZID parameter.
type FloatingDateTime struct {
	Year   int
	Month  time.Month
	Day    int
	Hour   int
	Minute int
	Second int
}

// ValueType returns ValueDataTypeDateTime.
func (f FloatingDateTime) ValueType() ValueDataType { return ValueDataTypeDateTime }

// String formats FloatingDateTime as YYYYMMDDTHHMMSS.
func (f FloatingDateTime) String() string {
	return fmt.Sprintf("%04d%02d%02dT%02d%02d%02d", f.Year, f.Month, f.Day, f.Hour, f.Minute, f.Second)
}

// ResolveTime projects the floating wall-clock date/time into the resolved
// fallback location (per-call fallback -> component fallback -> calendar fallback -> time.Local)
// using RFC 5545 §3.3.5 DST gap and fold rules.
func (f FloatingDateTime) ResolveTime(ops ...any) (time.Time, error) {
	cfg, err := parseTemporalOptions(ops...)
	if err != nil {
		return time.Time{}, err
	}
	return resolveLocalWallClock(f.Year, f.Month, f.Day, f.Hour, f.Minute, f.Second, cfg.effectiveFallback()), nil
}

// InLocation associates this floating wall-clock time with an explicit TZID and location.
func (f FloatingDateTime) InLocation(tzid string, loc *time.Location) ZonedDateTime {
	if tzid == "" && loc != nil {
		tzid = loc.String()
	}
	return ZonedDateTime{
		Year: f.Year, Month: f.Month, Day: f.Day,
		Hour: f.Hour, Minute: f.Minute, Second: f.Second,
		TZID: tzid, Location: loc,
	}
}

// ToUTC converts this floating wall-clock time to an explicit UTCDateTime using loc
// (defaulting to time.UTC if loc is nil).
func (f FloatingDateTime) ToUTC(loc *time.Location) UTCDateTime {
	if loc == nil {
		loc = time.UTC
	}
	t := time.Date(f.Year, f.Month, f.Day, f.Hour, f.Minute, f.Second, 0, loc).UTC()
	return UTCDateTime{Time: t}
}

// UTCDateTime represents an RFC 5545 §3.3.5 Form #2 absolute UTC DATE-TIME.
type UTCDateTime struct {
	Time time.Time
}

// ValueType returns ValueDataTypeDateTime.
func (u UTCDateTime) ValueType() ValueDataType { return ValueDataTypeDateTime }

// String formats UTCDateTime in canonical UTC notation (YYYYMMDDTHHMMSSZ).
func (u UTCDateTime) String() string {
	return u.Time.UTC().Format(icalTimestampFormatUtc)
}

// ResolveTime returns the UTC instant regardless of fallback location options.
func (u UTCDateTime) ResolveTime(ops ...any) (time.Time, error) {
	if _, err := parseTemporalOptions(ops...); err != nil {
		return time.Time{}, err
	}
	return u.Time.UTC(), nil
}

// ZonedDateTime represents an RFC 5545 §3.3.5 Form #3 local DATE-TIME with an
// explicit TZID reference.
type ZonedDateTime struct {
	Year     int
	Month    time.Month
	Day      int
	Hour     int
	Minute   int
	Second   int
	TZID     string
	Location *time.Location
}

// ValueType returns ValueDataTypeDateTime.
func (z ZonedDateTime) ValueType() ValueDataType { return ValueDataTypeDateTime }

// String formats ZonedDateTime in local wall-clock notation (YYYYMMDDTHHMMSS).
func (z ZonedDateTime) String() string {
	return fmt.Sprintf("%04d%02d%02dT%02d%02d%02d", z.Year, z.Month, z.Day, z.Hour, z.Minute, z.Second)
}

// ResolveTime resolves the wall-clock time in z.Location or by resolving z.TZID
// through the configured timezone mappers and time.LoadLocation. An unresolved
// TZID always returns an error and never falls back to floating locations.
func (z ZonedDateTime) ResolveTime(ops ...any) (time.Time, error) {
	cfg, err := parseTemporalOptions(ops...)
	if err != nil {
		return time.Time{}, err
	}
	loc := z.Location
	if loc == nil {
		loc, err = cfg.resolveTZID(z.TZID)
		if err != nil {
			return time.Time{}, err
		}
	}
	return resolveLocalWallClock(z.Year, z.Month, z.Day, z.Hour, z.Minute, z.Second, loc), nil
}

// resolveLocalWallClock resolves wall-clock time in loc following RFC 5545 §3.3.5:
//   - On a fall-back fold (repeated local time), it returns the first occurrence
//     (earliest UTC instant).
//   - On a spring-forward gap (non-existent local time), it interprets the wall
//     clock using the UTC offset active immediately before the transition.
func resolveLocalWallClock(year int, month time.Month, day, hour, minute, second int, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	t := time.Date(year, month, day, hour, minute, second, 0, loc)

	// Spring-forward gap: Go's time.Date shifts backward into the pre-transition offset.
	if t.Year() != year || t.Month() != month || t.Day() != day ||
		t.Hour() != hour || t.Minute() != minute || t.Second() != second {
		_, preOffset := t.Zone()
		return time.Date(year, month, day, hour, minute, second, 0, time.FixedZone("", preOffset)).In(loc)
	}

	// Fall-back fold: check whether an earlier UTC instant maps to the exact same wall clock.
	before := t.Add(-24 * time.Hour)
	_, beforeOffset := before.Zone()
	_, curOffset := t.Zone()
	if beforeOffset > curOffset {
		earlier := t.Add(-time.Duration(beforeOffset-curOffset) * time.Second)
		if earlier.Year() == year && earlier.Month() == month && earlier.Day() == day &&
			earlier.Hour() == hour && earlier.Minute() == minute && earlier.Second() == second {
			return earlier
		}
	}

	return t
}

// parseDateInLocation returns the first instant of a YYYYMMDD date in loc.
func parseDateInLocation(date string, loc *time.Location) (time.Time, error) {
	t, err := time.ParseInLocation(icalDateFormatLocal, date, time.UTC)
	if err != nil {
		return time.Time{}, err
	}
	return startOfDay(t.Year(), t.Month(), t.Day(), loc), nil
}

// startOfDay returns midnight of a date in loc, or the first instant after the
// transition if clocks skip midnight that day.
func startOfDay(year int, month time.Month, day int, loc *time.Location) time.Time {
	// Normalize values such as 31 April first.
	year, month, day = time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Date()
	t := time.Date(year, month, day, 0, 0, 0, 0, loc)
	if t.Day() == day && (t.Hour() != 0 || t.Minute() != 0 || t.Second() != 0) {
		// time.Date already moved a skipped midnight forward into the day.
		return t
	}
	return resolveLocalWallClock(year, month, day, 0, 0, 0, loc)
}

type temporalOptions struct {
	explicitFallback  *time.Location
	inheritedFallback *time.Location
	mappers           []TimezoneMapper
	inheritedMapper   TimezoneMapper
	strict            bool
	customParser      TimeValueParser
}

func (o temporalOptions) effectiveFallback() *time.Location {
	if o.explicitFallback != nil {
		return o.explicitFallback
	}
	if o.inheritedFallback != nil {
		return o.inheritedFallback
	}
	return time.Local
}

func (o temporalOptions) allMappers() []any {
	total := len(o.mappers)
	if o.inheritedMapper != nil {
		total++
	}
	if total == 0 {
		return nil
	}
	out := make([]any, 0, total)
	for _, m := range o.mappers {
		out = append(out, m)
	}
	if o.inheritedMapper != nil {
		out = append(out, o.inheritedMapper)
	}
	return out
}

func (o temporalOptions) resolveTZID(tzid string) (*time.Location, error) {
	return resolveTimezone(tzid, o.allMappers()...)
}

func parseTemporalOptions(ops ...any) (temporalOptions, error) {
	var cfg temporalOptions
	for i, op := range ops {
		switch v := op.(type) {
		case nil:
			return cfg, fmt.Errorf("%w: %w %d: %T", ErrInvalidOpArg, ErrorUnsupportedOptionalArgument, i, op)
		case FallbackLocationOption:
			if v.location == nil {
				return cfg, fmt.Errorf("%w: %w %d: nil *time.Location", ErrInvalidOpArg, ErrorUnsupportedOptionalArgument, i)
			}
			cfg.explicitFallback = v.location
		case *time.Location:
			if v == nil {
				return cfg, fmt.Errorf("%w: %w %d: nil *time.Location", ErrInvalidOpArg, ErrorUnsupportedOptionalArgument, i)
			}
			cfg.explicitFallback = v
		case time.Location:
			loc := v
			cfg.explicitFallback = &loc
		case inheritedFallbackLocation:
			if v.location != nil {
				cfg.inheritedFallback = v.location
			}
		case TimezoneMapper:
			if v == nil {
				return cfg, fmt.Errorf("%w: %w %d: nil TimezoneMapper", ErrInvalidOpArg, ErrorUnsupportedOptionalArgument, i)
			}
			cfg.mappers = append(cfg.mappers, v)
		case func(string) *time.Location:
			if v == nil {
				return cfg, fmt.Errorf("%w: %w %d: nil TimezoneMapper", ErrInvalidOpArg, ErrorUnsupportedOptionalArgument, i)
			}
			cfg.mappers = append(cfg.mappers, TimezoneMapper(v))
		case inheritedTimezoneMapper:
			if v.mapper != nil {
				cfg.inheritedMapper = v.mapper
			}
		case StrictTemporalOption:
			cfg.strict = bool(v)
		case TimeValueParser:
			cfg.customParser = v
		case func(string, map[string][]string, ...any) (TemporalValue, error):
			cfg.customParser = TimeValueParser(v)
		default:
			return cfg, fmt.Errorf("%w: %w %d: %T", ErrInvalidOpArg, ErrorUnsupportedOptionalArgument, i, op)
		}
	}
	return cfg, nil
}

// ParseTemporalValue interprets prop into a typed TemporalValue (CivilDate,
// FloatingDateTime, UTCDateTime, or ZonedDateTime) without mutating prop.
func ParseTemporalValue(prop *BaseProperty, ops ...any) (TemporalValue, error) {
	if prop == nil {
		return nil, ErrPropertyNotFound
	}
	expectAllDay := prop.GetValueType() == ValueDataTypeDate
	return parseTemporalValue(prop.Value, prop.ICalParameters, expectAllDay, ops...)
}

func parseTemporalValue(timeVal string, params map[string][]string, expectAllDay bool, ops ...any) (TemporalValue, error) {
	cfg, err := parseTemporalOptions(ops...)
	if err != nil {
		return nil, err
	}
	if cfg.customParser != nil {
		return cfg.customParser(timeVal, params, ops...)
	}

	matched := timeStampVariations.FindStringSubmatch(timeVal)
	if matched == nil {
		return nil, fmt.Errorf("%w, got '%s'", ErrTimeValueNotMatched, timeVal)
	}
	dateStr := matched[1]
	tOrZGrp := matched[2]
	timeStr := matched[3]
	zGrp := matched[4]
	grp1len := len(dateStr)
	grp3len := len(timeStr)

	tzId, tzIdOk, tzLookupErr := lookupParameterValues(params, ParameterTzid, AmbiguityPreferCanonical, nil)
	if tzLookupErr != nil {
		return nil, ErrExpectedOneTZID
	}
	var tzidStr string
	var propLoc *time.Location
	if tzIdOk {
		if len(tzId) != 1 || tzId[0] == "" {
			return nil, ErrExpectedOneTZID
		}
		tzidStr = tzId[0]
		propLoc, err = cfg.resolveTZID(tzidStr)
		if err != nil {
			return nil, err
		}
	}

	if cfg.strict {
		if (tOrZGrp == "Z" || zGrp == "Z") && tzIdOk {
			return nil, fmt.Errorf("%w: TZID must not be combined with UTC time", ErrTimeValueMatchedButNotSupported)
		}
		if expectAllDay && (grp3len > 0 || tOrZGrp == "Z" || zGrp == "Z" || tzIdOk) {
			return nil, fmt.Errorf("%w, got '%s'", ErrTimeValueMatchedButUnsupportedAllDayTimeStamp, timeVal)
		}
	}

	switch {
	case grp1len > 0 && grp3len > 0 && tOrZGrp == "T" && zGrp == "Z":
		t, err := time.ParseInLocation(icalTimestampFormatUtc, timeVal, time.UTC)
		if err != nil {
			return nil, err
		}
		return UTCDateTime{Time: t}, nil
	case grp1len > 0 && grp3len > 0 && tOrZGrp == "T" && zGrp == "":
		t, err := time.ParseInLocation(icalTimestampFormatLocal, timeVal, time.UTC)
		if err != nil {
			return nil, err
		}
		if propLoc != nil {
			return ZonedDateTime{
				Year: t.Year(), Month: t.Month(), Day: t.Day(),
				Hour: t.Hour(), Minute: t.Minute(), Second: t.Second(),
				TZID: tzidStr, Location: propLoc,
			}, nil
		}
		return FloatingDateTime{
			Year: t.Year(), Month: t.Month(), Day: t.Day(),
			Hour: t.Hour(), Minute: t.Minute(), Second: t.Second(),
		}, nil
	case grp1len > 0 && grp3len == 0 && (tOrZGrp == "Z" || zGrp == "Z"):
		t, err := time.ParseInLocation(icalDateFormatUtc, dateStr+"Z", time.UTC)
		if err != nil {
			return nil, err
		}
		return UTCDateTime{Time: t}, nil
	case grp1len > 0 && grp3len == 0 && tOrZGrp == "" && zGrp == "":
		t, err := time.ParseInLocation(icalDateFormatLocal, dateStr, time.UTC)
		if err != nil {
			return nil, err
		}
		return CivilDate{Year: t.Year(), Month: t.Month(), Day: t.Day()}, nil
	default:
		return nil, fmt.Errorf("%w, got '%s'", ErrTimeValueMatchedButNotSupported, timeVal)
	}
}

// parseTimeValue parses a single iCal time value string with the given parameters
// into a Go time.Time. Precedence:
//  1. Explicit UTC ("Z")
//  2. Explicit TZID resolved via mappers and time.LoadLocation
//  3. Explicit per-call fallback location
//  4. Component fallback location
//  5. Calendar fallback location
//  6. Historical time.Local default
func parseTimeValue(timeVal string, params map[string][]string, expectAllDay bool, ops ...any) (time.Time, error) {
	cfg, err := parseTemporalOptions(ops...)
	if err != nil {
		return time.Time{}, err
	}
	if cfg.customParser != nil {
		tv, err := cfg.customParser(timeVal, params, ops...)
		if err != nil {
			return time.Time{}, err
		}
		return tv.ResolveTime(ops...)
	}

	matched := timeStampVariations.FindStringSubmatch(timeVal)
	if matched == nil {
		return time.Time{}, fmt.Errorf("%w, got '%s'", ErrTimeValueNotMatched, timeVal)
	}
	tOrZGrp := matched[2]
	zGrp := matched[4]
	grp1len := len(matched[1])
	grp3len := len(matched[3])

	tzId, tzIdOk, tzLookupErr := lookupParameterValues(params, ParameterTzid, AmbiguityPreferCanonical, nil)
	if tzLookupErr != nil {
		return time.Time{}, ErrExpectedOneTZID
	}
	var propLoc *time.Location
	if tzIdOk {
		if len(tzId) != 1 || tzId[0] == "" {
			return time.Time{}, ErrExpectedOneTZID
		}
		var tzErr error
		propLoc, tzErr = cfg.resolveTZID(tzId[0])
		if tzErr != nil {
			return time.Time{}, tzErr
		}
	}
	dateStr := matched[1]

	if cfg.strict {
		if (tOrZGrp == "Z" || zGrp == "Z") && tzIdOk {
			return time.Time{}, fmt.Errorf("%w: TZID must not be combined with UTC time", ErrTimeValueMatchedButNotSupported)
		}
	}

	fallback := cfg.effectiveFallback()

	if expectAllDay {
		if grp1len > 0 {
			if tOrZGrp == "Z" || zGrp == "Z" {
				if cfg.strict {
					return time.Time{}, fmt.Errorf("%w, got '%s'", ErrTimeValueMatchedButUnsupportedAllDayTimeStamp, timeVal)
				}
				return time.ParseInLocation(icalDateFormatUtc, dateStr+"Z", time.UTC)
			}
			if propLoc == nil {
				return parseDateInLocation(dateStr, fallback)
			}
			return parseDateInLocation(dateStr, propLoc)
		}
		return time.Time{}, fmt.Errorf("%w, got '%s'", ErrTimeValueMatchedButUnsupportedAllDayTimeStamp, timeVal)
	}

	switch {
	case grp1len > 0 && grp3len > 0 && tOrZGrp == "T" && zGrp == "Z":
		return time.ParseInLocation(icalTimestampFormatUtc, timeVal, time.UTC)
	case grp1len > 0 && grp3len > 0 && tOrZGrp == "T" && zGrp == "":
		loc := fallback
		if propLoc != nil {
			loc = propLoc
		}
		parsed, err := time.ParseInLocation(icalTimestampFormatLocal, timeVal, time.UTC)
		if err != nil {
			return time.Time{}, err
		}
		return resolveLocalWallClock(parsed.Year(), parsed.Month(), parsed.Day(), parsed.Hour(), parsed.Minute(), parsed.Second(), loc), nil
	case grp1len > 0 && grp3len == 0 && tOrZGrp == "Z" && zGrp == "":
		if cfg.strict {
			return time.Time{}, fmt.Errorf("%w, got '%s'", ErrTimeValueMatchedButNotSupported, timeVal)
		}
		return time.ParseInLocation(icalDateFormatUtc, dateStr+"Z", time.UTC)
	case grp1len > 0 && grp3len == 0 && tOrZGrp == "" && zGrp == "":
		if propLoc == nil {
			return parseDateInLocation(dateStr, fallback)
		}
		return parseDateInLocation(dateStr, propLoc)
	}

	return time.Time{}, fmt.Errorf("%w, got '%s'", ErrTimeValueMatchedButNotSupported, timeVal)
}
