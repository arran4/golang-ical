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

type intervalOptions struct {
	baseOnly    bool
	evaluator   RecurrenceEvaluator
	temporalOps []any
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

	candidates := make([]EventInterval, 0, 1+len(rVals))
	candidates = append(candidates, base)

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
		switch p := rv.(type) {
		case PeriodValue:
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
		candidates = append(candidates, EventInterval{
			Start:  occStart,
			End:    occEnd,
			AllDay: rv.AllDay(),
		})
	}

	excludedPeriod, err := buildExclusions(exVals, point)
	if err != nil {
		return false, err
	}

	for _, occ := range candidates {
		if !occ.Contains(point) {
			continue
		}
		excluded, err := isOccurrenceExcluded(occ, excludedPeriod, exVals, point)
		if err != nil {
			return false, err
		}
		if !excluded {
			return true, nil
		}
	}
	return false, nil
}

type excludedTime struct {
	instant   time.Time
	allDay    bool
	date      CivilDate
	hasPeriod bool
	end       time.Time
}

func buildExclusions(exVals []RecurrenceDateValue, _ time.Time) ([]excludedTime, error) {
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
		if pv, ok := ev.(PeriodValue); ok {
			exEnd, err := pv.EndTime()
			if err != nil {
				return nil, err
			}
			item.hasPeriod = true
			item.end = exEnd
		}
		out = append(out, item)
	}
	return out, nil
}

func isOccurrenceExcluded(occ EventInterval, excluded []excludedTime, _ []RecurrenceDateValue, point time.Time) (bool, error) {
	for _, ex := range excluded {
		if occ.Start.Equal(ex.instant) {
			return true, nil
		}
		if occ.AllDay && ex.allDay {
			if occ.Start.Year() == ex.date.Year && occ.Start.Month() == ex.date.Month && occ.Start.Day() == ex.date.Day {
				return true, nil
			}
		}
		if ex.hasPeriod && !point.Before(ex.instant) && point.Before(ex.end) {
			return true, nil
		}
	}
	return false, nil
}
