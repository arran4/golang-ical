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
type RecurrenceEvaluator func(event *VEvent, point time.Time, ops ...any) (bool, error)

// OccurrenceConflictResolver resolves contradictory explicit PERIOD durations
// for RDATE entries sharing the same start identity.
type OccurrenceConflictResolver func(existing, incoming EventInterval) (EventInterval, error)

type intervalOptions struct {
	baseOnly         bool
	evaluator        RecurrenceEvaluator
	conflictResolver OccurrenceConflictResolver
	temporalOps      []any
}

func parseIntervalOptions(ops ...any) (intervalOptions, error) {
	var cfg intervalOptions
	for _, op := range ops {
		switch v := op.(type) {
		case BaseOccurrenceOnly:
			cfg.baseOnly = bool(v)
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
	if _, err := parseTemporalOptions(cfg.temporalOps...); err != nil {
		return cfg, err
	}
	return cfg, nil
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
	interval, _, _, _, err := event.resolveBaseInterval(cfg.temporalOps...)
	return interval, err
}

func (event *VEvent) resolveBaseInterval(ops ...any) (EventInterval, *Duration, bool, int, error) {
	merged := event.temporalOptions(ops...)
	if _, err := parseTemporalOptions(merged...); err != nil {
		return EventInterval{}, nil, false, 0, err
	}

	starts := event.GetProperties(ComponentPropertyDtStart)
	ends := event.GetProperties(ComponentPropertyDtEnd)
	durations := event.GetProperties(ComponentPropertyDuration)

	if len(starts) == 0 {
		return EventInterval{}, nil, false, 0, fmt.Errorf("%w: missing DTSTART", ErrStartAndEndDateNotDefined)
	}
	if len(starts) > 1 {
		return EventInterval{}, nil, false, 0, fmt.Errorf("%w: duplicate DTSTART", ErrInvalidEventInterval)
	}
	if len(ends) > 1 {
		return EventInterval{}, nil, false, 0, fmt.Errorf("%w: duplicate DTEND", ErrInvalidEventInterval)
	}
	if len(durations) > 1 {
		return EventInterval{}, nil, false, 0, fmt.Errorf("%w: duplicate DURATION", ErrInvalidEventInterval)
	}
	if len(ends) == 1 && len(durations) == 1 {
		return EventInterval{}, nil, false, 0, fmt.Errorf("%w: %w", ErrInvalidEventInterval, ErrConflictingDurationAndEnd)
	}

	startProp := starts[0]
	startTV, err := parseTemporalValue(startProp.Value, startProp.ICalParameters, startProp.GetValueType() == ValueDataTypeDate, merged...)
	if err != nil {
		return EventInterval{}, nil, false, 0, err
	}
	startCD, startIsDate := startTV.(CivilDate)
	start, err := startTV.ResolveTime(merged...)
	if err != nil {
		return EventInterval{}, nil, false, 0, err
	}

	if len(ends) == 1 {
		endProp := ends[0]
		endTV, err := parseTemporalValue(endProp.Value, endProp.ICalParameters, endProp.GetValueType() == ValueDataTypeDate, merged...)
		if err != nil {
			return EventInterval{}, nil, false, 0, err
		}
		endCD, endIsDate := endTV.(CivilDate)
		if startIsDate != endIsDate {
			return EventInterval{}, nil, false, 0, fmt.Errorf("%w: DTSTART and DTEND must use the same value type", ErrInvalidEventInterval)
		}
		end, err := endTV.ResolveTime(merged...)
		if err != nil {
			return EventInterval{}, nil, false, 0, err
		}
		if !end.After(start) {
			return EventInterval{}, nil, false, 0, fmt.Errorf("%w: DTEND (%v) must be after DTSTART (%v)", ErrInvalidEventInterval, end, start)
		}
		allDayDays := 0
		if startIsDate {
			sUTC := time.Date(startCD.Year, startCD.Month, startCD.Day, 0, 0, 0, 0, time.UTC)
			eUTC := time.Date(endCD.Year, endCD.Month, endCD.Day, 0, 0, 0, 0, time.UTC)
			allDayDays = int(eUTC.Sub(sUTC) / (24 * time.Hour))
		}
		return EventInterval{Start: start, End: end, AllDay: startIsDate}, nil, true, allDayDays, nil
	}

	if len(durations) == 1 {
		dur, err := ParseDuration(durations[0].Value)
		if err != nil {
			return EventInterval{}, nil, false, 0, fmt.Errorf("%w: %w", ErrInvalidEventInterval, err)
		}
		if dur.IsNegative() || dur.IsZero() {
			return EventInterval{}, nil, false, 0, fmt.Errorf("%w: VEVENT DURATION must be positive", ErrInvalidEventInterval)
		}
		if startIsDate && dur.HasClock() {
			return EventInterval{}, nil, false, 0, fmt.Errorf("%w: DATE DTSTART cannot use DURATION with time components", ErrInvalidEventInterval)
		}
		end := dur.AddTo(start)
		if !end.After(start) {
			return EventInterval{}, nil, false, 0, fmt.Errorf("%w: computed end (%v) must be after DTSTART (%v)", ErrInvalidEventInterval, end, start)
		}
		return EventInterval{Start: start, End: end, AllDay: startIsDate}, &dur, false, 0, nil
	}

	if startIsDate {
		endDate := startCD.AddDays(1)
		end, err := endDate.ResolveTime(merged...)
		if err != nil {
			return EventInterval{}, nil, false, 0, err
		}
		return EventInterval{Start: start, End: end, AllDay: true}, nil, false, 1, nil
	}

	return EventInterval{Start: start, End: start, AllDay: false}, nil, false, 0, nil
}

// IsDuring reports whether point falls inside the event's active occurrence
// interval(s) using half-open [Start, End) RFC 5545 semantics.
func (event *VEvent) IsDuring(point time.Time, ops ...any) (bool, error) {
	if event == nil {
		return false, ErrStartAndEndDateNotDefined
	}
	cfg, err := parseIntervalOptions(ops...)
	if err != nil {
		return false, err
	}

	base, baseDur, hasExplicitEnd, baseAllDayDays, err := event.resolveBaseInterval(cfg.temporalOps...)
	if err != nil {
		return false, err
	}

	if cfg.baseOnly {
		return base.Contains(point), nil
	}

	if len(event.GetProperties(ComponentPropertyRrule)) > 0 || len(event.GetProperties(ComponentPropertyExrule)) > 0 {
		if cfg.evaluator != nil {
			return cfg.evaluator(event, point, ops...)
		}
		return false, fmt.Errorf("%w: RRULE/EXRULE present on event", ErrRecurrenceEvaluationUnsupported)
	}

	exVals, err := event.GetExDateValues(cfg.temporalOps...)
	if err != nil {
		return false, err
	}

	rVals, err := event.GetRDateValues(cfg.temporalOps...)
	if err != nil {
		return false, err
	}

	type resolvedOccurrence struct {
		interval       EventInterval
		explicitPeriod bool
		hasDate        bool
		date           CivilDate
	}

	candidates := make([]resolvedOccurrence, 0, 1+len(rVals))
	baseCand := resolvedOccurrence{interval: base}
	if base.AllDay {
		if startProp := event.GetProperty(ComponentPropertyDtStart); startProp != nil {
			if tv, err := ParseTemporalValue(&startProp.BaseProperty, event.temporalOptions(cfg.temporalOps...)...); err == nil {
				if cd, ok := tv.(CivilDate); ok {
					baseCand.hasDate = true
					baseCand.date = cd
				}
			}
		}
	}
	candidates = append(candidates, baseCand)

	var baseClockDuration time.Duration
	if hasExplicitEnd {
		baseClockDuration = base.End.Sub(base.Start)
	}

	for _, rv := range rVals {
		occStart, err := rv.StartTime()
		if err != nil {
			return false, err
		}
		var occEnd time.Time
		isPeriod := false
		switch p := rv.(type) {
		case PeriodValue:
			isPeriod = true
			occEnd, err = p.EndTime()
			if err != nil {
				return false, err
			}
			if !occEnd.After(occStart) {
				return false, fmt.Errorf("%w: RDATE period end (%v) must be after start (%v)", ErrInvalidEventInterval, occEnd, occStart)
			}
		default:
			switch {
			case baseDur != nil:
				if rv.AllDay() && baseDur.HasClock() {
					return false, fmt.Errorf("%w: DATE RDATE cannot use DURATION with time components", ErrInvalidEventInterval)
				}
				occEnd = baseDur.AddTo(occStart)
			case hasExplicitEnd:
				if base.AllDay && rv.AllDay() {
					occEnd = occStart.AddDate(0, 0, baseAllDayDays)
				} else {
					occEnd = occStart.Add(baseClockDuration)
				}
			case rv.AllDay():
				if cd, ok := rv.TemporalStart().(CivilDate); ok {
					occEnd, err = cd.AddDays(1).ResolveTime(event.temporalOptions(cfg.temporalOps...)...)
					if err != nil {
						return false, err
					}
				} else {
					occEnd = occStart.AddDate(0, 0, 1)
				}
			default:
				occEnd = occStart
			}
		}

		incoming := resolvedOccurrence{
			interval: EventInterval{
				Start:  occStart,
				End:    occEnd,
				AllDay: rv.AllDay(),
			},
			explicitPeriod: isPeriod,
		}
		if cd, ok := rv.TemporalStart().(CivilDate); ok && rv.AllDay() {
			incoming.hasDate = true
			incoming.date = cd
		}

		mergedIdx := -1
		for i := range candidates {
			if sameOccurrenceIdentity(candidates[i].interval, candidates[i].hasDate, candidates[i].date, incoming.interval, incoming.hasDate, incoming.date) {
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
			*existing = incoming
		case !incoming.explicitPeriod:
			// Duplicate non-PERIOD start collapses silently; existing explicit PERIOD
			// takes precedence over inherited event duration (RFC 5545 §3.8.5.3).
		case existing.interval.End.Equal(incoming.interval.End) && existing.interval.AllDay == incoming.interval.AllDay:
			// Identical duplicate explicit PERIOD collapses cleanly.
		default:
			if cfg.conflictResolver != nil {
				resolved, err := cfg.conflictResolver(existing.interval, incoming.interval)
				if err != nil {
					return false, err
				}
				existing.interval = resolved
			} else {
				return false, fmt.Errorf("%w: conflicting explicit PERIOD durations starting at %v (%v vs %v)", ErrInvalidEventInterval, incoming.interval.Start, existing.interval.End, incoming.interval.End)
			}
		}
	}

	excludedSet, err := buildExclusions(exVals)
	if err != nil {
		return false, err
	}

	for _, occ := range candidates {
		if isOccurrenceExcluded(occ.interval, occ.hasDate, occ.date, excludedSet) {
			continue
		}
		if occ.interval.Contains(point) {
			return true, nil
		}
	}
	return false, nil
}

func sameOccurrenceIdentity(a EventInterval, aHasDate bool, aDate CivilDate, b EventInterval, bHasDate bool, bDate CivilDate) bool {
	if aHasDate && bHasDate {
		return aDate == bDate
	}
	return a.Start.Equal(b.Start)
}

type excludedTime struct {
	instant time.Time
	allDay  bool
	date    CivilDate
}

func buildExclusions(exVals []RecurrenceDateValue) ([]excludedTime, error) {
	if len(exVals) == 0 {
		return nil, nil
	}
	out := make([]excludedTime, 0, len(exVals))
	for _, ev := range exVals {
		exStart, err := ev.StartTime()
		if err != nil {
			return nil, err
		}
		item := excludedTime{
			instant: exStart,
			allDay:  ev.AllDay(),
		}
		if cd, ok := ev.TemporalStart().(CivilDate); ok {
			item.date = cd
		}
		out = append(out, item)
	}
	return out, nil
}

func isOccurrenceExcluded(occ EventInterval, hasDate bool, occDate CivilDate, excluded []excludedTime) bool {
	for _, ex := range excluded {
		if hasDate && ex.allDay {
			if occDate == ex.date {
				return true
			}
			continue
		}
		if occ.Start.Equal(ex.instant) {
			return true
		}
		if occ.AllDay && ex.allDay && occ.Start.Year() == ex.date.Year && occ.Start.Month() == ex.date.Month && occ.Start.Day() == ex.date.Day {
			return true
		}
	}
	return false
}
