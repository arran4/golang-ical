package ics

import (
	"fmt"
	"strings"
	"time"
)

// RecurrenceDateValue represents a parsed entry in an RDATE or EXDATE property.
type RecurrenceDateValue interface {
	StartTime(ops ...any) (time.Time, error)
	TemporalStart() TemporalValue
	AllDay() bool
}

// PeriodValue represents an RDATE or EXDATE entry carrying an explicit PERIOD
// end time or duration.
type PeriodValue interface {
	RecurrenceDateValue
	EndTime(ops ...any) (time.Time, error)
}

// ParseStartOnly requests the fast path that parses only the start value of a
// PERIOD and skips parsing or validating the end/duration tail.
type ParseStartOnly bool

// ParseAllDay requests date-only interpretation for values without an explicit
// time component.
type ParseAllDay bool

// StrictRecurrenceDates enables stricter RFC 5545 validation when parsing RDATE
// and EXDATE values (validating declared VALUE types against actual entries,
// rejecting PERIOD values on EXDATE, rejecting DATE starts on PERIODs,
// non-positive periods, empty comma-list items, incompatible DTSTART value
// types, and non-UTC ends for UTC PERIOD starts).
type StrictRecurrenceDates bool

// DateOccurrence represents a standalone civil DATE entry in RDATE or EXDATE.
type DateOccurrence struct {
	Start      CivilDate
	defaultOps []any
}

func (d DateOccurrence) StartTime(ops ...any) (time.Time, error) {
	return d.Start.ResolveTime(mergeTemporalOps(d.defaultOps, ops)...)
}

func (d DateOccurrence) TemporalStart() TemporalValue { return d.Start }

func (d DateOccurrence) AllDay() bool { return true }

// DateTimeOccurrence represents a standalone DATE-TIME entry in RDATE or EXDATE.
type DateTimeOccurrence struct {
	Start      TemporalValue
	defaultOps []any
}

func (d DateTimeOccurrence) StartTime(ops ...any) (time.Time, error) {
	return d.Start.ResolveTime(mergeTemporalOps(d.defaultOps, ops)...)
}

func (d DateTimeOccurrence) TemporalStart() TemporalValue { return d.Start }

func (d DateTimeOccurrence) AllDay() bool { return false }

// ExplicitPeriod represents an RFC 5545 PERIOD defined by explicit start and
// end date-time values (`start/end`).
type ExplicitPeriod struct {
	Start      TemporalValue
	End        TemporalValue
	defaultOps []any
}

func (p ExplicitPeriod) StartTime(ops ...any) (time.Time, error) {
	return p.Start.ResolveTime(mergeTemporalOps(p.defaultOps, ops)...)
}

func (p ExplicitPeriod) TemporalStart() TemporalValue { return p.Start }

func (p ExplicitPeriod) AllDay() bool {
	_, ok := p.Start.(CivilDate)
	return ok
}

func (p ExplicitPeriod) EndTime(ops ...any) (time.Time, error) {
	return p.End.ResolveTime(mergeTemporalOps(p.defaultOps, ops)...)
}

// DurationPeriod represents an RFC 5545 PERIOD defined by a start value and a
// Duration (`start/dur`).
type DurationPeriod struct {
	Start      TemporalValue
	Duration   Duration
	defaultOps []any
}

func (p DurationPeriod) StartTime(ops ...any) (time.Time, error) {
	return p.Start.ResolveTime(mergeTemporalOps(p.defaultOps, ops)...)
}

func (p DurationPeriod) TemporalStart() TemporalValue { return p.Start }

func (p DurationPeriod) AllDay() bool {
	_, ok := p.Start.(CivilDate)
	return ok
}

func (p DurationPeriod) EndTime(ops ...any) (time.Time, error) {
	start, err := p.StartTime(ops...)
	if err != nil {
		return time.Time{}, err
	}
	return p.Duration.AddTo(start), nil
}

func mergeTemporalOps(base, override []any) []any {
	if len(base) == 0 {
		return override
	}
	if len(override) == 0 {
		return base
	}
	out := make([]any, 0, len(base)+len(override))
	out = append(out, base...)
	out = append(out, override...)
	return out
}

type recurrenceDateOptions struct {
	startOnly    bool
	expectAllDay bool
	strict       bool
	temporalOps  []any
}

func parseRecurrenceDateOptions(ops ...any) (recurrenceDateOptions, error) {
	var cfg recurrenceDateOptions
	for _, op := range ops {
		switch v := op.(type) {
		case ParseStartOnly:
			cfg.startOnly = bool(v)
		case ParseAllDay:
			cfg.expectAllDay = bool(v)
		case StrictRecurrenceDates:
			cfg.strict = bool(v)
		default:
			cfg.temporalOps = append(cfg.temporalOps, op)
		}
	}
	if cfg.strict {
		// Derived strictness is a default: it precedes caller-supplied temporal
		// options so an explicit StrictTemporalOption always wins.
		cfg.temporalOps = append([]any{StrictTemporalOption(true)}, cfg.temporalOps...)
	}
	if _, err := parseTemporalOptions(cfg.temporalOps...); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func parseRecurrenceDateValue(value string, params map[string][]string, ops ...any) (RecurrenceDateValue, error) {
	return parseRecurrenceDateValueForProperty("", ValueDataType(""), false, false, value, params, ops...)
}

func parseRecurrenceDateValueForProperty(
	prop ComponentProperty,
	declaredVT ValueDataType,
	explicitVT bool,
	hasStrictPropMeta bool,
	value string,
	params map[string][]string,
	ops ...any,
) (RecurrenceDateValue, error) {
	cfg, err := parseRecurrenceDateOptions(ops...)
	if err != nil {
		return nil, err
	}

	startRaw, endRaw, hasSlash := strings.Cut(value, "/")
	if cfg.strict && hasStrictPropMeta {
		if prop == ComponentPropertyExdate && (declaredVT == ValueDataTypePeriod || hasSlash) {
			return nil, fmt.Errorf("%w: EXDATE does not permit PERIOD values (%q)", ErrInvalidValueType, value)
		}
		if explicitVT || prop == ComponentPropertyRdate || prop == ComponentPropertyExdate {
			switch declaredVT {
			case ValueDataTypePeriod:
				if !hasSlash {
					return nil, fmt.Errorf("%w: VALUE=PERIOD requires start/end or start/duration, got %q", ErrInvalidValueType, value)
				}
			case ValueDataTypeDate, ValueDataTypeDateTime, "":
				if hasSlash {
					return nil, fmt.Errorf("%w: VALUE=%s does not permit PERIOD entry %q", ErrInvalidValueType, effectiveRecurrenceValueType(declaredVT), value)
				}
			default:
				return nil, fmt.Errorf("%w: unsupported %s VALUE=%s", ErrInvalidValueType, prop, declaredVT)
			}
		}
	}

	if !hasSlash {
		return parseSingleRecurrenceDate(declaredVT, hasStrictPropMeta, strings.TrimSpace(value), params, cfg)
	}

	startStr := strings.TrimSpace(startRaw)
	if startStr == "" {
		return nil, fmt.Errorf("parsing period start %q: %w", startStr, ErrTimeValueNotMatched)
	}
	startTV, err := parseTemporalValue(startStr, params, cfg.expectAllDay, cfg.temporalOps...)
	if err != nil {
		return nil, fmt.Errorf("parsing period start %q: %w", startStr, err)
	}

	if cfg.strict {
		if _, isDate := startTV.(CivilDate); isDate || cfg.expectAllDay {
			return nil, fmt.Errorf("%w: PERIOD start must be DATE-TIME, got %q", ErrInvalidValueType, startStr)
		}
	}

	if cfg.startOnly {
		return wrapRecurrenceOccurrence(startTV, cfg.temporalOps), nil
	}

	endStr := strings.TrimSpace(endRaw)
	if endStr == "" {
		return nil, fmt.Errorf("parsing period end %q: %w", endStr, ErrTimeValueNotMatched)
	}

	if looksLikeDuration(endStr) {
		dur, err := ParseDuration(endStr)
		if err != nil {
			return nil, fmt.Errorf("parsing period end %q: %w", endStr, err)
		}
		if dur.IsNegative() {
			return nil, fmt.Errorf("%w: PERIOD duration cannot be negative: %q", ErrInvalidDuration, endStr)
		}
		if cfg.strict && dur.IsZero() {
			return nil, fmt.Errorf("%w: PERIOD duration must be positive: %q", ErrInvalidDuration, endStr)
		}
		if _, isDate := startTV.(CivilDate); isDate && dur.HasClock() && cfg.strict {
			return nil, fmt.Errorf("%w: DATE PERIOD cannot use clock duration %q", ErrInvalidValueType, endStr)
		}
		return DurationPeriod{
			Start:      startTV,
			Duration:   dur,
			defaultOps: cfg.temporalOps,
		}, nil
	}

	endTV, err := parseTemporalValue(endStr, params, false, cfg.temporalOps...)
	if err != nil {
		return nil, fmt.Errorf("parsing period end %q: %w", endStr, err)
	}

	if cfg.strict {
		if _, startIsUTC := startTV.(UTCDateTime); startIsUTC {
			if _, endIsUTC := endTV.(UTCDateTime); !endIsUTC {
				return nil, fmt.Errorf("%w: UTC PERIOD start requires UTC end", ErrTimeValueMatchedButNotSupported)
			}
		}
		if _, endIsDate := endTV.(CivilDate); endIsDate {
			return nil, fmt.Errorf("%w: PERIOD end must be DATE-TIME, got %q", ErrInvalidValueType, endStr)
		}
	}

	startResolved, err := startTV.ResolveTime(cfg.temporalOps...)
	if err != nil {
		return nil, fmt.Errorf("resolving period start %q: %w", startStr, err)
	}
	endResolved, err := endTV.ResolveTime(cfg.temporalOps...)
	if err != nil {
		return nil, fmt.Errorf("resolving period end %q: %w", endStr, err)
	}
	if endResolved.Before(startResolved) {
		return nil, fmt.Errorf("%w: PERIOD end (%v) precedes start (%v)", ErrInvalidEventInterval, endResolved, startResolved)
	}
	if cfg.strict && !endResolved.After(startResolved) {
		return nil, fmt.Errorf("%w: PERIOD end (%v) must be after start (%v)", ErrInvalidEventInterval, endResolved, startResolved)
	}

	return ExplicitPeriod{
		Start:      startTV,
		End:        endTV,
		defaultOps: cfg.temporalOps,
	}, nil
}

func effectiveRecurrenceValueType(declaredVT ValueDataType) ValueDataType {
	if declaredVT == "" {
		return ValueDataTypeDateTime
	}
	return declaredVT
}

func parseSingleRecurrenceDate(declaredVT ValueDataType, hasStrictPropMeta bool, value string, params map[string][]string, cfg recurrenceDateOptions) (RecurrenceDateValue, error) {
	tv, err := parseTemporalValue(value, params, cfg.expectAllDay, cfg.temporalOps...)
	if err != nil {
		return nil, fmt.Errorf("parsing date-time value %q: %w", value, err)
	}
	if cfg.strict && hasStrictPropMeta {
		switch effectiveRecurrenceValueType(declaredVT) {
		case ValueDataTypeDate:
			if _, ok := tv.(CivilDate); !ok {
				return nil, fmt.Errorf("%w: VALUE=DATE requires YYYYMMDD value, got %q", ErrInvalidValueType, value)
			}
		case ValueDataTypeDateTime:
			if _, ok := tv.(CivilDate); ok {
				return nil, fmt.Errorf("%w: VALUE=DATE-TIME requires YYYYMMDDTHHMMSS[Z] value, got %q", ErrInvalidValueType, value)
			}
		}
	}
	return wrapRecurrenceOccurrence(tv, cfg.temporalOps), nil
}

func wrapRecurrenceOccurrence(tv TemporalValue, temporalOps []any) RecurrenceDateValue {
	if cd, ok := tv.(CivilDate); ok {
		return DateOccurrence{
			Start:      cd,
			defaultOps: temporalOps,
		}
	}
	return DateTimeOccurrence{
		Start:      tv,
		defaultOps: temporalOps,
	}
}

func looksLikeDuration(s string) bool {
	if s == "" {
		return false
	}
	return s[0] == 'P' || s[0] == '+' || s[0] == '-'
}

func extractStartTimes(values []RecurrenceDateValue, ops ...any) ([]time.Time, error) {
	if len(values) == 0 {
		return nil, nil
	}
	times := make([]time.Time, 0, len(values))
	for _, v := range values {
		t, err := v.StartTime(ops...)
		if err != nil {
			return nil, err
		}
		times = append(times, t)
	}
	return times, nil
}
