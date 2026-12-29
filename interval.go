package ics

import (
	"fmt"
	"time"
)

// EventInterval represents a half-open [Start, End) occurrence interval of a VEVENT.
type EventInterval struct {
	Start  time.Time
	End    time.Time
	AllDay bool
}

// Contains reports whether point falls inside the half-open [Start, End) interval.
func (i EventInterval) Contains(point time.Time) bool {
	return !point.Before(i.Start) && point.Before(i.End)
}

// BaseOccurrenceOnly instructs VEvent.IsDuring to evaluate only the base
// DTSTART/DTEND/DURATION interval and ignore RRULE, EXRULE, RDATE, and EXDATE
// properties.
type BaseOccurrenceOnly bool

// RecurrenceEvaluator evaluates whether point falls within an expanded
// recurring event when RRULE or EXRULE properties are present.
//
// Precedence in VEvent.IsDuring:
//  1. BaseOccurrenceOnly(true) skips RRULE/EXRULE and evaluates only the base interval.
//  2. When RRULE or EXRULE is present and RecurrenceEvaluator is provided, the
//     callback is invoked with callback-safe options (evaluator options stripped
//     to prevent accidental self-recursion).
//  3. Without RecurrenceEvaluator, RRULE/EXRULE events return ErrRecurrenceEvaluationUnsupported.
type RecurrenceEvaluator func(event *VEvent, point time.Time, ops ...any) (bool, error)

// OccurrenceConflictResolver maps competing or conflicting interval
// representations sharing the same original occurrence identity into an
// effective scheduled EventInterval.
//
// Changing the returned Start or End modifies only the effective scheduled
// interval, while preserving the occurrence's original recurrence identity for
// EXDATE exclusion matching. Returned intervals must be positive and non-zero
// (End after Start), or IsDuring returns ErrInvalidEventInterval.
type OccurrenceConflictResolver func(existing, incoming EventInterval) (EventInterval, error)

type intervalOptions struct {
	baseOnly              bool
	strictRecurrenceDates bool
	evaluator             RecurrenceEvaluator
	conflictResolver      OccurrenceConflictResolver
	temporalOps           []any
}

func parseIntervalOptions(ops ...any) (intervalOptions, error) {
	var cfg intervalOptions
	for _, op := range ops {
		switch v := op.(type) {
		case BaseOccurrenceOnly:
			cfg.baseOnly = bool(v)
		case StrictRecurrenceDates:
			cfg.strictRecurrenceDates = bool(v)
		case RecurrenceEvaluator:
			cfg.evaluator = v
		case func(*VEvent, time.Time, ...any) (bool, error):
			cfg.evaluator = RecurrenceEvaluator(v)
		case OccurrenceConflictResolver:
			cfg.conflictResolver = v
		case func(EventInterval, EventInterval) (EventInterval, error):
			cfg.conflictResolver = OccurrenceConflictResolver(v)
		default:
			cfg.temporalOps = append(cfg.temporalOps, op)
		}
	}
	if cfg.strictRecurrenceDates {
		// Derived from the final StrictRecurrenceDates policy; placed before
		// caller-supplied temporal options so explicit ones take precedence.
		cfg.temporalOps = append([]any{StrictTemporalOption(true)}, cfg.temporalOps...)
	}
	if _, err := parseTemporalOptions(cfg.temporalOps...); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func stripEvaluatorOptions(ops []any) []any {
	if len(ops) == 0 {
		return nil
	}
	out := make([]any, 0, len(ops))
	for _, op := range ops {
		switch op.(type) {
		case RecurrenceEvaluator, func(*VEvent, time.Time, ...any) (bool, error):
			continue
		default:
			out = append(out, op)
		}
	}
	return out
}

// Interval resolves the base DTSTART/DTEND/DURATION interval of event using
// RFC 5545 §3.6.1 half-open [Start, End) semantics.
func (event *VEvent) Interval(ops ...any) (EventInterval, error) {
	if event == nil {
		return EventInterval{}, ErrStartAndEndDateNotDefined
	}
	cfg, err := parseIntervalOptions(ops...)
	if err != nil {
		return EventInterval{}, err
	}
	interval, _, _, _, _, err := event.resolveBaseInterval(cfg.temporalOps...)
	return interval, err
}

func (event *VEvent) resolveBaseInterval(ops ...any) (EventInterval, TemporalValue, *Duration, bool, int, error) {
	merged := event.temporalOptions(ops...)
	if _, err := parseTemporalOptions(merged...); err != nil {
		return EventInterval{}, nil, nil, false, 0, err
	}

	starts := event.GetProperties(ComponentPropertyDtStart)
	ends := event.GetProperties(ComponentPropertyDtEnd)
	durations := event.GetProperties(ComponentPropertyDuration)

	if len(starts) == 0 {
		return EventInterval{}, nil, nil, false, 0, fmt.Errorf("%w: missing DTSTART", ErrStartAndEndDateNotDefined)
	}
	if len(starts) > 1 {
		return EventInterval{}, nil, nil, false, 0, fmt.Errorf("%w: duplicate DTSTART", ErrInvalidEventInterval)
	}
	if len(ends) > 1 {
		return EventInterval{}, nil, nil, false, 0, fmt.Errorf("%w: duplicate DTEND", ErrInvalidEventInterval)
	}
	if len(durations) > 1 {
		return EventInterval{}, nil, nil, false, 0, fmt.Errorf("%w: duplicate DURATION", ErrInvalidEventInterval)
	}
	if len(ends) == 1 && len(durations) == 1 {
		return EventInterval{}, nil, nil, false, 0, fmt.Errorf("%w: %w", ErrInvalidEventInterval, ErrConflictingDurationAndEnd)
	}

	startProp := starts[0]
	startTV, err := parseTemporalValue(startProp.Value, startProp.ICalParameters, startProp.GetValueType() == ValueDataTypeDate, merged...)
	if err != nil {
		return EventInterval{}, nil, nil, false, 0, err
	}
	startCD, startIsDate := startTV.(CivilDate)
	start, err := startTV.ResolveTime(merged...)
	if err != nil {
		return EventInterval{}, nil, nil, false, 0, err
	}

	if len(ends) == 1 {
		endProp := ends[0]
		endTV, err := parseTemporalValue(endProp.Value, endProp.ICalParameters, endProp.GetValueType() == ValueDataTypeDate, merged...)
		if err != nil {
			return EventInterval{}, nil, nil, false, 0, err
		}
		endCD, endIsDate := endTV.(CivilDate)
		if startIsDate != endIsDate {
			return EventInterval{}, nil, nil, false, 0, fmt.Errorf("%w: DTSTART and DTEND must use the same value type", ErrInvalidEventInterval)
		}
		end, err := endTV.ResolveTime(merged...)
		if err != nil {
			return EventInterval{}, nil, nil, false, 0, err
		}
		if !end.After(start) {
			return EventInterval{}, nil, nil, false, 0, fmt.Errorf("%w: DTEND (%v) must be after DTSTART (%v)", ErrInvalidEventInterval, end, start)
		}
		allDayDays := 0
		if startIsDate {
			sUTC := time.Date(startCD.Year, startCD.Month, startCD.Day, 0, 0, 0, 0, time.UTC)
			eUTC := time.Date(endCD.Year, endCD.Month, endCD.Day, 0, 0, 0, 0, time.UTC)
			allDayDays = int(eUTC.Sub(sUTC) / (24 * time.Hour))
		}
		return EventInterval{Start: start, End: end, AllDay: startIsDate}, startTV, nil, true, allDayDays, nil
	}

	if len(durations) == 1 {
		dur, err := ParseDuration(durations[0].Value)
		if err != nil {
			return EventInterval{}, nil, nil, false, 0, fmt.Errorf("%w: %w", ErrInvalidEventInterval, err)
		}
		if dur.IsNegative() || dur.IsZero() {
			return EventInterval{}, nil, nil, false, 0, fmt.Errorf("%w: VEVENT DURATION must be positive", ErrInvalidEventInterval)
		}
		if startIsDate && dur.HasClock() {
			return EventInterval{}, nil, nil, false, 0, fmt.Errorf("%w: DATE DTSTART cannot use DURATION with time components", ErrInvalidEventInterval)
		}
		end := dur.AddTo(start)
		if startIsDate {
			end, err = startCD.AddDays(dur.Days).ResolveTime(merged...)
			if err != nil {
				return EventInterval{}, nil, nil, false, 0, err
			}
		}
		if !end.After(start) {
			return EventInterval{}, nil, nil, false, 0, fmt.Errorf("%w: computed end (%v) must be after DTSTART (%v)", ErrInvalidEventInterval, end, start)
		}
		return EventInterval{Start: start, End: end, AllDay: startIsDate}, startTV, &dur, false, 0, nil
	}

	if startIsDate {
		endDate := startCD.AddDays(1)
		end, err := endDate.ResolveTime(merged...)
		if err != nil {
			return EventInterval{}, nil, nil, false, 0, err
		}
		return EventInterval{Start: start, End: end, AllDay: true}, startTV, nil, false, 1, nil
	}

	return EventInterval{Start: start, End: start, AllDay: false}, startTV, nil, false, 0, nil
}

// IsDuring reports whether point falls inside the event's active occurrence
// interval(s) using half-open [Start, End) RFC 5545 semantics.
//
// Scope and limitations:
//   - Evaluates the base interval (or BaseOccurrenceOnly(true)) and explicit
//     RDATE/EXDATE entries on this single VEvent without mutating stored
//     properties.
//   - Does not expand RRULE or legacy EXRULE rules directly: provide a
//     RecurrenceEvaluator callback, or BaseOccurrenceOnly(true) to inspect only
//     the base DTSTART interval.
//   - Does not perform calendar-wide detached-instance overrides (UID +
//     RECURRENCE-ID, cancellations, RANGE=THISANDFUTURE) or custom VTIMEZONE
//     rule expansion across components.
func (event *VEvent) IsDuring(point time.Time, ops ...any) (bool, error) {
	if event == nil {
		return false, ErrStartAndEndDateNotDefined
	}
	cfg, err := parseIntervalOptions(ops...)
	if err != nil {
		return false, err
	}

	if cfg.baseOnly {
		base, _, _, _, _, err := event.resolveBaseInterval(cfg.temporalOps...)
		if err != nil {
			return false, err
		}
		return base.Contains(point), nil
	}

	rrules := event.GetProperties(ComponentPropertyRrule)
	exrules := event.GetProperties(ComponentPropertyExrule)
	if len(rrules) > 0 || len(exrules) > 0 {
		// Validate base interval before delegating or reporting unsupported recurrence.
		if _, _, _, _, _, err := event.resolveBaseInterval(cfg.temporalOps...); err != nil {
			return false, err
		}
		if cfg.evaluator != nil {
			return cfg.evaluator(event, point, stripEvaluatorOptions(ops)...)
		}
		for _, rp := range rrules {
			if err := CheckRecurrenceRuleSupport(rp.Value); err != nil {
				return false, fmt.Errorf("%w: %w", ErrRecurrenceEvaluationUnsupported, err)
			}
		}
		for _, ep := range exrules {
			if err := CheckRecurrenceRuleSupport(ep.Value); err != nil {
				return false, fmt.Errorf("%w: %w", ErrRecurrenceEvaluationUnsupported, err)
			}
		}
		return false, fmt.Errorf("%w: RRULE/EXRULE present on event", ErrRecurrenceEvaluationUnsupported)
	}

	occurrences, err := event.resolveEffectiveOccurrences(cfg)
	if err != nil {
		return false, err
	}
	for _, occ := range occurrences {
		if occ.interval.Contains(point) {
			return true, nil
		}
	}
	return false, nil
}

type resolvedOccurrence struct {
	identity       occurrenceIdentity
	interval       EventInterval
	explicitPeriod bool
}

type occurrenceDomain uint8

const (
	occurrenceDomainDate occurrenceDomain = iota + 1
	occurrenceDomainFloatingDateTime
	occurrenceDomainAbsoluteDateTime
)

type occurrenceIdentity struct {
	domain   occurrenceDomain
	original TemporalValue
	date     CivilDate
	instant  time.Time
}

func newOccurrenceIdentity(tv TemporalValue, resolved time.Time) occurrenceIdentity {
	id := occurrenceIdentity{
		original: tv,
		instant:  resolved.UTC(),
	}
	switch v := tv.(type) {
	case CivilDate:
		id.domain = occurrenceDomainDate
		id.date = v
	case FloatingDateTime:
		id.domain = occurrenceDomainFloatingDateTime
	case *FloatingDateTime:
		id.domain = occurrenceDomainFloatingDateTime
	default:
		if tv != nil && tv.ValueType() == ValueDataTypeDate {
			id.domain = occurrenceDomainDate
			id.date = CivilDate{Year: resolved.Year(), Month: resolved.Month(), Day: resolved.Day()}
		} else {
			id.domain = occurrenceDomainAbsoluteDateTime
		}
	}
	return id
}

func (a occurrenceIdentity) equal(b occurrenceIdentity) bool {
	if a.domain != b.domain {
		return false
	}
	if a.domain == occurrenceDomainDate {
		return a.date == b.date
	}
	return a.instant.Equal(b.instant)
}

func (event *VEvent) resolveEffectiveOccurrences(cfg intervalOptions) ([]resolvedOccurrence, error) {
	base, startTV, baseDur, hasExplicitEnd, baseAllDayDays, err := event.resolveBaseInterval(cfg.temporalOps...)
	if err != nil {
		return nil, err
	}

	dateOps := cfg.temporalOps
	if cfg.strictRecurrenceDates {
		dateOps = append(append([]any(nil), cfg.temporalOps...), StrictRecurrenceDates(true))
	}

	exVals, err := event.GetExDateValues(dateOps...)
	if err != nil {
		return nil, err
	}

	rVals, err := event.GetRDateValues(dateOps...)
	if err != nil {
		return nil, err
	}

	// Exclusions are matched against original occurrence identity before any
	// declaration conflicts are reconciled: an excluded occurrence never needs
	// conflict resolution. Conflicting source declarations remain stored as-is.
	excludedSet, err := buildExclusions(exVals)
	if err != nil {
		return nil, err
	}

	candidates := make([]resolvedOccurrence, 0, 1+len(rVals))
	candidates = append(candidates, resolvedOccurrence{
		identity: newOccurrenceIdentity(startTV, base.Start),
		interval: base,
	})

	var baseClockDuration time.Duration
	if hasExplicitEnd {
		baseClockDuration = base.End.Sub(base.Start)
	}

	resolvedTemporalOps := event.temporalOptions(cfg.temporalOps...)
	for _, rv := range rVals {
		occStart, err := rv.StartTime()
		if err != nil {
			return nil, err
		}
		var occEnd time.Time
		isPeriod := false
		switch p := rv.(type) {
		case PeriodValue:
			isPeriod = true
			occEnd, err = p.EndTime()
			if err != nil {
				return nil, err
			}
			if !occEnd.After(occStart) {
				return nil, fmt.Errorf("%w: RDATE period end (%v) must be after start (%v)", ErrInvalidEventInterval, occEnd, occStart)
			}
		default:
			// addDays works on the date where possible, so that a day without
			// midnight does not move the end.
			addDays := func(days int) (time.Time, error) {
				if cd, ok := rv.TemporalStart().(CivilDate); ok {
					return cd.AddDays(days).ResolveTime(resolvedTemporalOps...)
				}
				return occStart.AddDate(0, 0, days), nil
			}
			switch {
			case baseDur != nil:
				if rv.AllDay() && baseDur.HasClock() {
					return nil, fmt.Errorf("%w: DATE RDATE cannot use DURATION with time components", ErrInvalidEventInterval)
				}
				if rv.AllDay() {
					occEnd, err = addDays(baseDur.Days)
				} else {
					occEnd = baseDur.AddTo(occStart)
				}
			case hasExplicitEnd:
				if base.AllDay && rv.AllDay() {
					occEnd, err = addDays(baseAllDayDays)
				} else {
					occEnd = occStart.Add(baseClockDuration)
				}
			case rv.AllDay():
				occEnd, err = addDays(1)
			default:
				occEnd = occStart
			}
			if err != nil {
				return nil, err
			}
		}

		incoming := resolvedOccurrence{
			identity: newOccurrenceIdentity(rv.TemporalStart(), occStart),
			interval: EventInterval{
				Start:  occStart,
				End:    occEnd,
				AllDay: rv.AllDay(),
			},
			explicitPeriod: isPeriod,
		}

		if isOccurrenceExcluded(incoming.identity, excludedSet) {
			continue
		}

		mergedIdx := -1
		for i := range candidates {
			if candidates[i].identity.equal(incoming.identity) {
				mergedIdx = i
				break
			}
		}
		if mergedIdx < 0 {
			candidates = append(candidates, incoming)
			continue
		}

		existing := &candidates[mergedIdx]
		switch {
		case incoming.explicitPeriod && !existing.explicitPeriod:
			*existing = resolvedOccurrence{
				identity:       existing.identity,
				interval:       incoming.interval,
				explicitPeriod: true,
			}
		case !incoming.explicitPeriod:
			// Duplicate non-PERIOD start collapses cleanly; explicit PERIOD
			// takes precedence over inherited event duration (RFC 5545 §3.8.5.3).
		case equalEventInterval(existing.interval, incoming.interval):
			// Identical duplicate explicit PERIOD collapses cleanly.
		default:
			if cfg.conflictResolver != nil {
				resolved, err := cfg.conflictResolver(existing.interval, incoming.interval)
				if err != nil {
					return nil, err
				}
				if resolved.Start.IsZero() || resolved.End.IsZero() || !resolved.End.After(resolved.Start) {
					return nil, fmt.Errorf("%w: OccurrenceConflictResolver returned invalid interval [%v, %v)", ErrInvalidEventInterval, resolved.Start, resolved.End)
				}
				existing.interval = resolved
			} else {
				return nil, fmt.Errorf("%w: conflicting explicit PERIOD durations for occurrence %v (%v vs %v)", ErrInvalidEventInterval, existing.identity.original, existing.interval.End, incoming.interval.End)
			}
		}
	}

	active := make([]resolvedOccurrence, 0, len(candidates))
	for _, occ := range candidates {
		if isOccurrenceExcluded(occ.identity, excludedSet) {
			continue
		}
		active = append(active, occ)
	}
	return active, nil
}

// equalEventInterval compares complete effective intervals, not only their ends.
func equalEventInterval(a, b EventInterval) bool {
	return a.Start.Equal(b.Start) && a.End.Equal(b.End) && a.AllDay == b.AllDay
}

func buildExclusions(exVals []RecurrenceDateValue) ([]occurrenceIdentity, error) {
	if len(exVals) == 0 {
		return nil, nil
	}
	out := make([]occurrenceIdentity, 0, len(exVals))
	for _, ev := range exVals {
		exStart, err := ev.StartTime()
		if err != nil {
			return nil, err
		}
		out = append(out, newOccurrenceIdentity(ev.TemporalStart(), exStart))
	}
	return out, nil
}

func isOccurrenceExcluded(id occurrenceIdentity, excluded []occurrenceIdentity) bool {
	for _, ex := range excluded {
		if id.equal(ex) {
			return true
		}
	}
	return false
}
