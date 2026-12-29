package ics

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEventIntervalAndContains(t *testing.T) {
	start := time.Date(2024, 10, 15, 9, 0, 0, 0, time.UTC)
	end := time.Date(2024, 10, 15, 10, 0, 0, 0, time.UTC)
	iv := EventInterval{Start: start, End: end}
	assert.False(t, iv.Contains(start.Add(-time.Nanosecond)))
	assert.True(t, iv.Contains(start))
	assert.True(t, iv.Contains(end.Add(-time.Nanosecond)))
	assert.False(t, iv.Contains(end))

	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	// Spring-forward DST all-day implicit 1-day interval (2024-03-10 is 23 hours in NY).
	calText := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Test//Test//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:dst-allday\r\n" +
		"DTSTAMP:20240101T000000Z\r\n" +
		"DTSTART;VALUE=DATE:20240310\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	cal, err := ParseCalendarWithOptions(strings.NewReader(calText), WithFallbackLocation(ny))
	require.NoError(t, err)
	ev := cal.Events()[0]

	ivDST, err := ev.Interval()
	require.NoError(t, err)
	assert.True(t, ivDST.AllDay)
	assert.Equal(t, time.Date(2024, 3, 10, 0, 0, 0, 0, ny), ivDST.Start)
	assert.Equal(t, time.Date(2024, 3, 11, 0, 0, 0, 0, ny), ivDST.End)
	assert.Equal(t, 23*time.Hour, ivDST.End.Sub(ivDST.Start))

	// Duplicate DTSTART/DTEND/DURATION rejection.
	for _, tc := range []struct {
		name string
		prop func(*VEvent)
	}{
		{
			name: "duplicate DTSTART",
			prop: func(e *VEvent) {
				e.AddProperty(ComponentPropertyDtStart, "20241015T090000Z")
				e.AddProperty(ComponentPropertyDtStart, "20241015T100000Z")
			},
		},
		{
			name: "duplicate DTEND",
			prop: func(e *VEvent) {
				e.SetStartAt(start)
				e.AddProperty(ComponentPropertyDtEnd, "20241015T100000Z")
				e.AddProperty(ComponentPropertyDtEnd, "20241015T110000Z")
			},
		},
		{
			name: "duplicate DURATION",
			prop: func(e *VEvent) {
				e.SetStartAt(start)
				e.AddProperty(ComponentPropertyDuration, "PT1H")
				e.AddProperty(ComponentPropertyDuration, "PT2H")
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := NewEvent("dup")
			tc.prop(e)
			_, err := e.Interval()
			assert.ErrorIs(t, err, ErrInvalidEventInterval)
		})
	}
}

func TestIsDuringRecurrenceLevels2And3(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	t.Run("level 2 rdate periods and exdate", func(t *testing.T) {
		e := NewEvent("rdate-periods")
		e.SetStartAt(time.Date(2024, 10, 15, 9, 0, 0, 0, time.UTC))
		e.SetEndAt(time.Date(2024, 10, 15, 10, 0, 0, 0, time.UTC))
		// Base excluded; RDATE single inherits 1h; RDATE PERIOD overrides with PT3H and explicit end.
		e.AddExdate("20241015T090000Z")
		e.AddRdate("20241016T090000Z,20241017T090000Z/PT3H,20241018T140000Z/20241018T163000Z")

		// Base excluded
		ok, err := e.IsDuring(time.Date(2024, 10, 15, 9, 30, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.False(t, ok)

		// RDATE single inherits 1h
		ok, err = e.IsDuring(time.Date(2024, 10, 16, 9, 30, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.True(t, ok)
		ok, err = e.IsDuring(time.Date(2024, 10, 16, 10, 0, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.False(t, ok)

		// RDATE DurationPeriod uses PT3H (09:00..12:00)
		ok, err = e.IsDuring(time.Date(2024, 10, 17, 11, 30, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.True(t, ok)
		ok, err = e.IsDuring(time.Date(2024, 10, 17, 12, 0, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.False(t, ok)

		// RDATE ExplicitPeriod uses 14:00..16:30
		ok, err = e.IsDuring(time.Date(2024, 10, 18, 16, 0, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.True(t, ok)
		ok, err = e.IsDuring(time.Date(2024, 10, 18, 16, 30, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("level 2 all-day event with rdate across DST", func(t *testing.T) {
		e := NewEvent("allday-dst")
		e.SetProperty(ComponentPropertyDtStart, "20240309", WithValue("DATE"))
		e.SetProperty(ComponentPropertyDtEnd, "20240310", WithValue("DATE"))
		e.AddRdate("20240310", WithValue("DATE"))

		// 2024-03-10 23:30 EDT is still within the 2024-03-10 all-day occurrence (ends 2024-03-11 00:00 EDT).
		ok, err := e.IsDuring(time.Date(2024, 3, 10, 23, 30, 0, 0, ny), ny)
		require.NoError(t, err)
		assert.True(t, ok)

		ok, err = e.IsDuring(time.Date(2024, 3, 11, 0, 0, 0, 0, ny), ny)
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("level 3 BaseOccurrenceOnly and RecurrenceEvaluator", func(t *testing.T) {
		e := NewEvent("rrule-ev")
		e.SetStartAt(time.Date(2024, 10, 15, 9, 0, 0, 0, time.UTC))
		e.SetEndAt(time.Date(2024, 10, 15, 10, 0, 0, 0, time.UTC))
		e.AddRrule("FREQ=DAILY;COUNT=3")

		_, err := e.IsDuring(time.Date(2024, 10, 16, 9, 30, 0, 0, time.UTC))
		assert.ErrorIs(t, err, ErrRecurrenceEvaluationUnsupported)

		// BaseOccurrenceOnly evaluates only base interval.
		ok, err := e.IsDuring(time.Date(2024, 10, 15, 9, 30, 0, 0, time.UTC), BaseOccurrenceOnly(true))
		require.NoError(t, err)
		assert.True(t, ok)

		ok, err = e.IsDuring(time.Date(2024, 10, 16, 9, 30, 0, 0, time.UTC), BaseOccurrenceOnly(true))
		require.NoError(t, err)
		assert.False(t, ok)

		// Custom RecurrenceEvaluator receives the event and point.
		eval := RecurrenceEvaluator(func(ev *VEvent, pt time.Time, ops ...any) (bool, error) {
			return pt.Equal(time.Date(2024, 10, 17, 9, 30, 0, 0, time.UTC)), nil
		})
		ok, err = e.IsDuring(time.Date(2024, 10, 17, 9, 30, 0, 0, time.UTC), eval)
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("effective recurrence identity deduplication and EXDATE identity", func(t *testing.T) {
		start := time.Date(2025, 5, 1, 9, 0, 0, 0, time.UTC)

		// Base occurrence + RDATE PERIOD at exact same start overrides inherited duration cleanly.
		e := NewEvent("dedup-period")
		e.SetStartAt(start)
		require.NoError(t, e.SetDuration(1*time.Hour))
		e.AddRdate("20250501T090000Z/PT3H", WithValue("PERIOD"))

		ok, err := e.IsDuring(start.Add(2 * time.Hour))
		require.NoError(t, err)
		assert.True(t, ok, "explicit PERIOD should extend occurrence at same start to 3h")

		// Contradictory explicit PERIODs at the same start error by default, and resolve with OccurrenceConflictResolver.
		eConflict := NewEvent("conflict-periods")
		eConflict.SetStartAt(start)
		require.NoError(t, eConflict.SetDuration(1*time.Hour))
		eConflict.AddRdate("20250502T090000Z/PT1H,20250502T090000Z/PT2H", WithValue("PERIOD"))

		_, err = eConflict.IsDuring(time.Date(2025, 5, 2, 10, 30, 0, 0, time.UTC))
		assert.ErrorIs(t, err, ErrInvalidEventInterval)

		pickLonger := OccurrenceConflictResolver(func(existing, incoming EventInterval) (EventInterval, error) {
			if incoming.End.After(existing.End) {
				return incoming, nil
			}
			return existing, nil
		})
		ok, err = eConflict.IsDuring(time.Date(2025, 5, 2, 10, 30, 0, 0, time.UTC), pickLonger)
		require.NoError(t, err)
		assert.True(t, ok)

		// EXDATE excludes matching occurrence start without suppressing an unrelated overlapping occurrence.
		eOverlap := NewEvent("exdate-overlap")
		eOverlap.SetStartAt(start) // 09:00..11:00
		require.NoError(t, eOverlap.SetDuration(2*time.Hour))
		eOverlap.AddRdate("20250501T100000Z") // 10:00..12:00 (different start!)
		eOverlap.AddExdate("20250501T090000Z")

		// Excluded 09:30 should be false, overlapping 10:30 from RDATE remains true.
		ok, err = eOverlap.IsDuring(time.Date(2025, 5, 1, 9, 30, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.False(t, ok)

		ok, err = eOverlap.IsDuring(time.Date(2025, 5, 1, 10, 30, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.True(t, ok)

		// Verify Interval/IsDuring did not mutate stored DTSTART/RDATE/EXDATE property values.
		assert.Equal(t, "20250501T090000Z", eOverlap.GetProperty(ComponentPropertyDtStart).Value)
		assert.Equal(t, "20250501T100000Z", eOverlap.GetProperty(ComponentPropertyRdate).Value)
		assert.Equal(t, "20250501T090000Z", eOverlap.GetProperty(ComponentPropertyExdate).Value)
	})
}

func reviewEvent(t *testing.T, properties string, ops ...any) *VEvent {
	t.Helper()
	input := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:review\r\nBEGIN:VEVENT\r\nUID:review\r\nDTSTAMP:20241001T000000Z\r\n" +
		properties + "END:VEVENT\r\nEND:VCALENDAR\r\n"
	cal, err := ParseCalendarWithOptions(strings.NewReader(input), ops...)
	if err != nil {
		t.Fatal(err)
	}
	if len(cal.Events()) != 1 {
		t.Fatal("expected one event")
	}
	return cal.Events()[0]
}

func TestIsDuringRFC5545Boundaries(t *testing.T) {
	// RFC 5545 section 3.6.1: DTSTART inclusive, DTEND exclusive.
	start := time.Date(2024, 10, 15, 9, 0, 0, 0, time.UTC)
	end := start.Add(8 * time.Hour)
	for _, properties := range []string{
		"DTSTART:20241015T090000Z\r\nDTEND:20241015T170000Z\r\n",
		"DTSTART:20241015T090000Z\r\nDURATION:PT8H\r\n",
	} {
		event := reviewEvent(t, properties)
		for _, tc := range []struct {
			name  string
			point time.Time
			want  bool
		}{
			{"before", start.Add(-time.Nanosecond), false},
			{"start", start, true},
			{"last-instant", end.Add(-time.Nanosecond), true},
			{"end", end, false},
			{"after", end.Add(time.Nanosecond), false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got, err := event.IsDuring(tc.point)
				if err != nil || got != tc.want {
					t.Errorf("IsDuring(%v) = %v, %v; want %v", tc.point, got, err, tc.want)
				}
			})
		}
	}
}

func TestIsDuringDateEventsRFC5545(t *testing.T) {
	// RFC 5545 section 3.6.1: a DATE DTSTART alone implies one day;
	// an explicit DATE DTEND is exclusive, including across DST.
	start := time.Date(2024, 10, 15, 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 0, 1)
	for _, tc := range []struct {
		name  string
		props string
	}{
		{"explicit", "DTSTART;VALUE=DATE:20241015\r\nDTEND;VALUE=DATE:20241016\r\n"},
		{"implicit", "DTSTART;VALUE=DATE:20241015\r\n"},
		{"duration", "DTSTART;VALUE=DATE:20241015\r\nDURATION:P1D\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			event := reviewEvent(t, tc.props)
			for _, p := range []struct {
				name  string
				point time.Time
				want  bool
			}{
				{"before", start.Add(-time.Nanosecond), false},
				{"midnight", start, true},
				{"last-instant", end.Add(-time.Nanosecond), true},
				{"next-midnight", end, false},
			} {
				t.Run(p.name, func(t *testing.T) {
					got, err := event.IsDuring(p.point)
					if err != nil || got != p.want {
						t.Errorf("IsDuring(%v) = %v, %v; want %v", p.point, got, err, p.want)
					}
				})
			}
		})
	}
}

func TestIsDuringImplicitTimedEnd(t *testing.T) {
	// RFC 5545 section 3.6.1: a DATE-TIME DTSTART with no end or
	// duration ends at its start. The default half-open interval is empty.
	event := reviewEvent(t, "DTSTART:20241015T090000Z\r\n")
	start := time.Date(2024, 10, 15, 9, 0, 0, 0, time.UTC)
	for _, p := range []time.Time{start.Add(-time.Nanosecond), start, start.Add(time.Nanosecond)} {
		if got, err := event.IsDuring(p); err != nil || got {
			t.Errorf("IsDuring(%v) = %v, %v; want false, nil", p, got, err)
		}
	}
}

func TestIsDuringInvalidEventIntervals(t *testing.T) {
	// RFC 5545 sections 3.6.1, 3.8.2.2 and 3.8.2.5.
	// Parsing may remain permissive, but interpreting an invalid interval
	// must not silently authorize a time or report a valid empty interval.
	for _, tc := range []struct {
		name  string
		props string
	}{
		{"end-and-duration", "DTSTART:20241015T090000Z\r\nDTEND:20241015T170000Z\r\nDURATION:PT1H\r\n"},
		{"end-without-start", "DTEND:20241015T170000Z\r\nDURATION:PT1H\r\n"},
		{"reversed", "DTSTART:20241015T170000Z\r\nDTEND:20241015T090000Z\r\n"},
		{"equal-explicit", "DTSTART:20241015T090000Z\r\nDTEND:20241015T090000Z\r\n"},
		{"mixed-types", "DTSTART;VALUE=DATE:20241015\r\nDTEND:20241015T170000Z\r\n"},
		{"negative", "DTSTART:20241015T090000Z\r\nDURATION:-PT1H\r\n"},
		{"zero-duration", "DTSTART:20241015T090000Z\r\nDURATION:PT0S\r\n"},
		{"multiple-durations", "DTSTART:20241015T090000Z\r\nDURATION:PT1H,PT2H\r\n"},
		{"date-hour-duration", "DTSTART;VALUE=DATE:20241015\r\nDURATION:PT1H\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			event := reviewEvent(t, tc.props)
			point := time.Date(2024, 10, 15, 9, 30, 0, 0, time.UTC)
			if got, err := event.IsDuring(point); err == nil || got {
				t.Errorf("IsDuring = %v, %v; want false and an error", got, err)
			}
		})
	}
}

func TestIsDuringDurationAcrossDST(t *testing.T) {
	// RFC 5545 section 3.3.6: apply days before hours.
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	event := reviewEvent(t, "DTSTART;TZID=America/New_York:20240309T013000\r\nDURATION:P1DT2H\r\n")
	// The correct end is 04:30 EDT, not 03:30 EDT.
	for _, tc := range []struct {
		point time.Time
		want  bool
	}{
		{time.Date(2024, 3, 10, 4, 0, 0, 0, loc), true},
		{time.Date(2024, 3, 10, 4, 30, 0, 0, loc), false},
	} {
		got, err := event.IsDuring(tc.point)
		if err != nil || got != tc.want {
			t.Errorf("IsDuring(%v) = %v, %v; want %v", tc.point, got, err, tc.want)
		}
	}
}

func TestIsDuringRecurrenceNotSilentlyIgnored(t *testing.T) {
	// RFC 5545 section 3.8.5 defines the recurrence set. Until recurrence
	// evaluation is implemented, an explicit unsupported error is acceptable.
	// A successful result must not silently ignore inclusions or exclusions.
	for _, tc := range []struct {
		name  string
		props string
		point time.Time
		want  bool
	}{
		{"rule", "RRULE:FREQ=DAILY;COUNT=2\r\n", time.Date(2024, 10, 16, 9, 30, 0, 0, time.UTC), true},
		{"rdate", "RDATE:20241016T090000Z\r\n", time.Date(2024, 10, 16, 9, 30, 0, 0, time.UTC), true},
		{"exdate", "EXDATE:20241015T090000Z\r\n", time.Date(2024, 10, 15, 9, 30, 0, 0, time.UTC), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			event := reviewEvent(t, "DTSTART:20241015T090000Z\r\nDTEND:20241015T100000Z\r\n"+tc.props)
			got, err := event.IsDuring(tc.point)
			if (err != nil && got) || (err == nil && got != tc.want) {
				t.Errorf("IsDuring = %v, %v; want %v or false with an explicit error", got, err, tc.want)
			}
		})
	}
}

func TestIsDuringOccurrenceIdentityAndConflictMapping(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	t.Run("identity matches across different timezones representing the same UTC instant", func(t *testing.T) {
		ev := NewEvent("tz-match")
		ev.SetProperty(ComponentPropertyDtStart, "20250601T090000", WithTZID("America/New_York")) // 13:00Z
		require.NoError(t, ev.SetDuration(1*time.Hour))
		// 14:00 Europe/London in BST (+01:00) == 13:00Z -> excludes NY 09:00!
		ev.AddExdate("20250601T140000", WithTZID("Europe/London"))
		// 15:00Z via RDATE -> included
		ev.AddRdate("20250601T150000Z")

		ok, err := ev.IsDuring(time.Date(2025, 6, 1, 13, 30, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.False(t, ok)

		ok, err = ev.IsDuring(time.Date(2025, 6, 1, 15, 30, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("floating identity resolved consistently under fallback and isolated from zoned UTC instant", func(t *testing.T) {
		// Floating DTSTART (09:00) + floating EXDATE (09:00) under NY fallback -> matches and excludes.
		evFloat := NewEvent("float-ex")
		evFloat.SetProperty(ComponentPropertyDtStart, "20250601T090000")
		require.NoError(t, evFloat.SetDurationStr("PT1H"))
		evFloat.AddExdate("20250601T090000")
		ok, err := evFloat.IsDuring(time.Date(2025, 6, 1, 9, 30, 0, 0, ny), ny)
		require.NoError(t, err)
		assert.False(t, ok)

		// Floating DTSTART (09:00, resolved in NY to 13:00Z) MUST NOT be merged/excluded by explicit UTC EXDATE 13:00Z
		// because incompatible temporal domains (floating vs explicit UTC/TZID) should not silently conflate.
		evMixedDomain := NewEvent("float-vs-utc")
		evMixedDomain.SetProperty(ComponentPropertyDtStart, "20250601T090000")
		require.NoError(t, evMixedDomain.SetDurationStr("PT1H"))
		evMixedDomain.AddExdate("20250601T130000Z")
		ok, err = evMixedDomain.IsDuring(time.Date(2025, 6, 1, 9, 30, 0, 0, ny), ny)
		require.NoError(t, err)
		assert.True(t, ok)

		// Civil DATE DTSTART (2025-06-01) MUST NOT be excluded by UTC midnight EXDATE even when resolved with UTC fallback.
		evDate := NewEvent("date-vs-datetime")
		evDate.SetProperty(ComponentPropertyDtStart, "20250601", WithValue("DATE"))
		evDate.AddExdate("20250601T000000Z")
		ok, err = evDate.IsDuring(time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC), time.UTC)
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("identity respects DST gaps and folds", func(t *testing.T) {
		// Fall-back 2025-11-02 01:30 America/New_York resolves to first EDT occurrence (05:30Z).
		ev := NewEvent("dst-fold")
		ev.SetProperty(ComponentPropertyDtStart, "20251102T013000", WithTZID("America/New_York"))
		require.NoError(t, ev.SetDuration(30*time.Minute))
		// Matching 05:30Z EXDATE excludes the fold start.
		ev.AddExdate("20251102T053000Z")
		ok, err := ev.IsDuring(time.Date(2025, 11, 2, 5, 45, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.False(t, ok)

		// Spring-forward gap 2025-03-09 02:30 America/New_York resolves via pre-transition offset (07:30Z).
		evGap := NewEvent("dst-gap-id")
		evGap.SetProperty(ComponentPropertyDtStart, "20250309T023000", WithTZID("America/New_York"))
		require.NoError(t, evGap.SetDurationStr("PT30M"))
		evGap.AddExdate("20250309T073000Z")
		ok, err = evGap.IsDuring(time.Date(2025, 3, 9, 7, 45, 0, 0, time.UTC))
		require.NoError(t, err)
		assert.False(t, ok)

		// Verify occurrenceIdentity retains original TemporalValue separately from UTC instant.
		z := ZonedDateTime{Year: 2025, Month: 6, Day: 1, Hour: 9, TZID: "America/New_York", Location: ny}
		zRes, err := z.ResolveTime()
		require.NoError(t, err)
		id := newOccurrenceIdentity(z, zRes)
		assert.Equal(t, z, id.original)
		assert.Equal(t, time.UTC, id.instant.Location())
	})

	t.Run("OccurrenceConflictResolver maps starts ends durations validates invariants and keeps original identity", func(t *testing.T) {
		start := time.Date(2025, 7, 1, 9, 0, 0, 0, time.UTC)

		// Custom start/end correction: shifts conflicting 09:00 occurrence to [10:00, 12:00).
		evShift := NewEvent("shift-conflict")
		evShift.SetStartAt(start)
		require.NoError(t, evShift.SetDuration(1*time.Hour))
		evShift.AddRdate("20250701T090000Z/PT1H,20250701T090000Z/PT3H", WithValue("PERIOD"))

		shiftResolver := OccurrenceConflictResolver(func(existing, incoming EventInterval) (EventInterval, error) {
			return EventInterval{
				Start: start.Add(1 * time.Hour),
				End:   start.Add(3 * time.Hour),
			}, nil
		})
		ok, err := evShift.IsDuring(start.Add(30*time.Minute), shiftResolver)
		require.NoError(t, err)
		assert.False(t, ok, "shifted start 10:00 should exclude 09:30")
		ok, err = evShift.IsDuring(start.Add(90*time.Minute), shiftResolver)
		require.NoError(t, err)
		assert.True(t, ok, "shifted interval [10:00, 12:00) includes 10:30")

		// Excluding by original start (09:00Z) STILL excludes the shifted [10:00, 12:00) occurrence,
		// whereas EXDATE at the shifted start (10:00Z) does NOT target the original 09:00Z identity.
		evShiftExShifted := NewEvent("shift-ex-shifted")
		evShiftExShifted.SetStartAt(start)
		evShiftExShifted.AddRdate("20250701T090000Z/PT1H,20250701T090000Z/PT3H", WithValue("PERIOD"))
		evShiftExShifted.AddExdate("20250701T100000Z")
		ok, err = evShiftExShifted.IsDuring(start.Add(90*time.Minute), shiftResolver)
		require.NoError(t, err)
		assert.True(t, ok)

		evShiftExOrig := NewEvent("shift-ex-orig")
		evShiftExOrig.SetStartAt(start)
		evShiftExOrig.AddRdate("20250701T090000Z/PT1H,20250701T090000Z/PT3H", WithValue("PERIOD"))
		evShiftExOrig.AddExdate("20250701T090000Z")
		ok, err = evShiftExOrig.IsDuring(start.Add(90*time.Minute), shiftResolver)
		require.NoError(t, err)
		assert.False(t, ok)

		// Invalid resolver result (End <= Start or zero time) fails with ErrInvalidEventInterval.
		badResolver := OccurrenceConflictResolver(func(existing, incoming EventInterval) (EventInterval, error) {
			return EventInterval{Start: start, End: start}, nil
		})
		_, err = evShift.IsDuring(start, badResolver)
		assert.ErrorIs(t, err, ErrInvalidEventInterval)

		// Source properties remain unmutated.
		assert.Equal(t, "20250701T090000Z/PT1H,20250701T090000Z/PT3H", evShift.GetProperty(ComponentPropertyRdate).Value)
	})
}

func TestRecurrenceEvaluatorSafeguardsAndPrecedence(t *testing.T) {
	start := time.Date(2025, 8, 1, 9, 0, 0, 0, time.UTC)

	t.Run("callback delegating back to IsDuring does not self-recurse", func(t *testing.T) {
		ev := NewEvent("reentry")
		ev.SetStartAt(start)
		require.NoError(t, ev.SetDuration(1*time.Hour))
		ev.AddRrule("FREQ=DAILY;COUNT=3")

		calls := 0
		eval := RecurrenceEvaluator(func(e *VEvent, pt time.Time, ops ...any) (bool, error) {
			calls++
			// Calling IsDuring with forwarded ops hits ErrRecurrenceEvaluationUnsupported rather than looping!
			_, innerErr := e.IsDuring(pt, ops...)
			assert.ErrorIs(t, innerErr, ErrRecurrenceEvaluationUnsupported)
			// Calling with BaseOccurrenceOnly(true) cleanly evaluates base occurrence.
			return e.IsDuring(pt, append(ops, BaseOccurrenceOnly(true))...)
		})

		ok, err := ev.IsDuring(start.Add(30*time.Minute), eval)
		require.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, 1, calls)
	})

	t.Run("precedence error propagation and RSCALE reporting", func(t *testing.T) {
		ev := NewEvent("rscale-eval")
		ev.SetStartAt(start)
		require.NoError(t, ev.SetDuration(1*time.Hour))
		ev.AddRrule("RSCALE=CHINESE;SKIP=FORWARD;FREQ=MONTHLY;BYMONTHDAY=31")

		// Without evaluator, reports both ErrRecurrenceEvaluationUnsupported and ErrUnsupportedRecurrenceRule.
		_, err := ev.IsDuring(start.Add(15 * time.Minute))
		assert.ErrorIs(t, err, ErrRecurrenceEvaluationUnsupported)
		assert.ErrorIs(t, err, ErrUnsupportedRecurrenceRule)

		// BaseOccurrenceOnly takes precedence over evaluator.
		evalBoom := RecurrenceEvaluator(func(*VEvent, time.Time, ...any) (bool, error) {
			return false, errors.New("should not run when BaseOccurrenceOnly is true")
		})
		ok, err := ev.IsDuring(start.Add(15*time.Minute), BaseOccurrenceOnly(true), evalBoom)
		require.NoError(t, err)
		assert.True(t, ok)

		// Callback errors propagate intact.
		wantErr := errors.New("custom evaluator error")
		_, err = ev.IsDuring(start, RecurrenceEvaluator(func(*VEvent, time.Time, ...any) (bool, error) {
			return false, wantErr
		}))
		assert.ErrorIs(t, err, wantErr)
	})
}

// TestFutureCalendarRecurrenceSpecification documents calendar-level recurrence
// semantics (detached RECURRENCE-ID overrides, cancellations, THISANDFUTURE,
// excluded DTSTART anchor, custom VTIMEZONE expansion) left out of PR #170.
func TestFutureCalendarRecurrenceSpecification(t *testing.T) {
	t.Run("detached instance reschedule cancellation RANGE=THISANDFUTURE and excluded DTSTART", func(t *testing.T) {
		calICS := "BEGIN:VCALENDAR\r\n" +
			"VERSION:2.0\r\n" +
			"PRODID:-//Spec//EN\r\n" +
			"BEGIN:VEVENT\r\n" +
			"UID:series-1\r\n" +
			"DTSTART:20250901T090000Z\r\n" +
			"DURATION:PT1H\r\n" +
			"RRULE:FREQ=DAILY;COUNT=5\r\n" +
			"EXDATE:20250901T090000Z\r\n" +
			"END:VEVENT\r\n" +
			"BEGIN:VEVENT\r\n" +
			"UID:series-1\r\n" +
			"RECURRENCE-ID:20250902T090000Z\r\n" +
			"DTSTART:20250902T110000Z\r\n" +
			"DURATION:PT2H\r\n" +
			"END:VEVENT\r\n" +
			"BEGIN:VEVENT\r\n" +
			"UID:series-1\r\n" +
			"RECURRENCE-ID;RANGE=THISANDFUTURE:20250904T090000Z\r\n" +
			"DTSTART:20250904T100000Z\r\n" +
			"DURATION:PT1H\r\n" +
			"END:VEVENT\r\n" +
			"BEGIN:VEVENT\r\n" +
			"UID:series-1\r\n" +
			"RECURRENCE-ID:20250903T090000Z\r\n" +
			"STATUS:CANCELLED\r\n" +
			"END:VEVENT\r\n" +
			"END:VCALENDAR\r\n"
		_ = calICS
		// Expected calendar-level occurrences across UID=series-1:
		//   - 2025-09-01 excluded by EXDATE while still anchoring RRULE generation
		//   - 2025-09-02 rescheduled from 09:00..10:00Z to 11:00..13:00Z (identified by original 09:00Z)
		//   - 2025-09-03 cancelled by detached STATUS:CANCELLED component
		//   - 2025-09-04 and 2025-09-05 shifted to 10:00..11:00Z via RANGE=THISANDFUTURE
		// Needs calendar-level recurrence expansion coordinator matching UID + RECURRENCE-ID.
		t.Skip("Calendar-wide detached RECURRENCE-ID and RANGE=THISANDFUTURE expansion not yet implemented in PR #170")
	})

	t.Run("custom VTIMEZONE observance expansion", func(t *testing.T) {
		calICS := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Spec//EN\r\nBEGIN:VTIMEZONE\r\nTZID:X-Custom-DST\r\nBEGIN:STANDARD\r\nDTSTART:20201101T020000\r\nTZOFFSETFROM:-0400\r\nTZOFFSETTO:-0500\r\nRRULE:FREQ=YEARLY;BYMONTH=11;BYDAY=1SU\r\nEND:STANDARD\r\nBEGIN:DAYLIGHT\r\nDTSTART:20200308T020000\r\nTZOFFSETFROM:-0500\r\nTZOFFSETTO:-0400\r\nRRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=2SU\r\nEND:DAYLIGHT\r\nEND:VTIMEZONE\r\nEND:VCALENDAR\r\n"
		_ = calICS
		// At 2020-03-08 07:00:00Z, the offset changes from -05:00 to -04:00.
		// At 2020-11-01 06:00:00Z, the offset changes from -04:00 to -05:00.
		// Check the old offset one second before each instant and the new offset at it.
		// Needs VTIMEZONE STANDARD/DAYLIGHT RRULE evaluation to build synthetic *time.Location rules.
		t.Skip("Custom VTIMEZONE rule-based location synthesis not yet implemented in PR #170")
	})
}

func TestEffectiveOccurrenceExclusionPrecedesPeriodConflicts(t *testing.T) {
	cal, err := ParseCalendar(strings.NewReader("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\n" +
		"UID:excluded-periods\r\nDTSTART:20261202T090000Z\r\n" +
		"RDATE;VALUE=PERIOD:20261202T090000Z/PT1H\r\n" +
		"RDATE;VALUE=PERIOD:20261202T090000Z/PT2H\r\n" +
		"EXDATE:20261202T090000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"))
	require.NoError(t, err)
	event := cal.Events()[0]
	before := cal.Serialize()
	point := time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)

	during, err := event.IsDuring(point)
	require.NoError(t, err)
	assert.False(t, during)

	during, err = event.IsDuring(point, OccurrenceConflictResolver(func(_, _ EventInterval) (EventInterval, error) {
		t.Fatal("resolver called for an excluded occurrence")
		return EventInterval{}, nil
	}))
	require.NoError(t, err)
	assert.False(t, during)
	assert.Equal(t, before, cal.Serialize())

	event.SetProperty(ComponentPropertyRdate, "20261202T090000Z/PTbogus")
	_, err = event.IsDuring(point)
	assert.ErrorIs(t, err, ErrInvalidDuration)
}

func TestEffectiveOccurrenceReconcilesMultipleMovedPeriods(t *testing.T) {
	cal, err := ParseCalendar(strings.NewReader("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\n" +
		"UID:moved-periods\r\nDTSTART:20261202T090000Z\r\n" +
		"RDATE;VALUE=PERIOD:20261202T090000Z/PT1H,20261202T090000Z/PT2H,20261202T090000Z/PT3H\r\n" +
		"END:VEVENT\r\nEND:VCALENDAR\r\n"))
	require.NoError(t, err)
	event := cal.Events()[0]
	start := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	firstMove := EventInterval{Start: start.Add(time.Hour), End: start.Add(3 * time.Hour)}
	finalMove := EventInterval{Start: start.Add(4 * time.Hour), End: start.Add(6 * time.Hour)}
	calls := 0
	resolver := OccurrenceConflictResolver(func(existing, incoming EventInterval) (EventInterval, error) {
		calls++
		switch calls {
		case 1:
			assert.Equal(t, EventInterval{Start: start, End: start.Add(time.Hour)}, existing)
			assert.Equal(t, EventInterval{Start: start, End: start.Add(2 * time.Hour)}, incoming)
			return firstMove, nil
		case 2:
			assert.Equal(t, firstMove, existing)
			assert.Equal(t, EventInterval{Start: start, End: firstMove.End}, incoming)
			return finalMove, nil
		default:
			t.Fatal("unexpected conflict callback")
			return EventInterval{}, nil
		}
	})
	point := finalMove.Start.Add(time.Minute)

	check := func(wantDuring bool, wantCalls int) {
		t.Helper()
		before := cal.Serialize()
		calls = 0
		during, err := event.IsDuring(point, resolver)
		require.NoError(t, err)
		assert.Equal(t, wantDuring, during)
		assert.Equal(t, wantCalls, calls)
		assert.Equal(t, before, cal.Serialize())
	}
	check(true, 2)
	event.SetProperty(ComponentPropertyExdate, "20261202T130000Z")
	check(true, 2)
	event.SetProperty(ComponentPropertyExdate, "20261202T090000Z")
	check(false, 0)
}

func TestIntervalStrictRecurrenceDateOptionPrecedence(t *testing.T) {
	fallback := time.FixedZone("fallback", 2*3600)
	mapped := time.FixedZone("mapped", 3*3600)
	mapper := TimezoneMapper(func(id string) *time.Location {
		if id == "Test/Zone" {
			return mapped
		}
		return nil
	})
	cal, err := ParseCalendarWithOptions(strings.NewReader("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\n"+
		"UID:interval-strict\r\nDTSTART;TZID=Test/Zone:20261202T090000Z\r\nDURATION:PT1H\r\n"+
		"RDATE:20261203T090000\r\nRDATE;TZID=Test/Zone:20261204T090000\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"),
		WithFallbackLocation(fallback), WithTimezoneMapper(mapper))
	require.NoError(t, err)
	event := cal.Events()[0]
	base := time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		ops  []any
		err  error
	}{
		{"final false", []any{StrictRecurrenceDates(true), StrictRecurrenceDates(false)}, nil},
		{"final true", []any{StrictRecurrenceDates(false), StrictRecurrenceDates(true)}, ErrTimeValueMatchedButNotSupported},
		{"explicit false", []any{StrictTemporalOption(false), StrictRecurrenceDates(true)}, nil},
		{"explicit true", []any{StrictTemporalOption(true), StrictRecurrenceDates(true), StrictRecurrenceDates(false)}, ErrTimeValueMatchedButNotSupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := event.Interval(tc.ops...)
			assert.ErrorIs(t, err, tc.err)
			during, err := event.IsDuring(base, tc.ops...)
			assert.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.err == nil, during)
		})
	}

	ops := []any{StrictTemporalOption(false), StrictRecurrenceDates(true)}
	assertDuring := func(day int, loc *time.Location, ops ...any) {
		t.Helper()
		during, err := event.IsDuring(time.Date(2026, 12, day, 9, 30, 0, 0, loc), ops...)
		require.NoError(t, err)
		assert.True(t, during)
	}
	assertDuring(3, fallback, ops...)
	assertDuring(4, mapped, ops...)
	overrideMapper := TimezoneMapper(func(string) *time.Location { return time.UTC })
	assertDuring(3, time.UTC, append(ops, WithFallbackLocation(time.UTC))...)
	assertDuring(4, time.UTC, append(ops, overrideMapper)...)

	event.SetProperty(ComponentPropertyRdate, "20261203T090000/PT1H")
	_, err = event.IsDuring(base, ops...)
	assert.ErrorIs(t, err, ErrInvalidValueType)
}

func TestAllDayIntervalsNextToDayWithoutMidnight(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	require.NoError(t, err)
	at := func(day, hour, minute int) time.Time { return time.Date(2024, 9, day, hour, minute, 0, 0, loc) }

	date := WithValue("DATE")
	for name, setLength := range map[string]func(*VEvent, string){
		"DTEND":    func(e *VEvent, end string) { e.SetProperty(ComponentPropertyDtEnd, end, date) },
		"DURATION": func(e *VEvent, _ string) { require.NoError(t, e.SetDurationStr("P1D")) },
		"default":  func(*VEvent, string) {},
	} {
		t.Run(name, func(t *testing.T) {
			// 7 September ends at 24:00, when 8 September starts at 01:00.
			before := NewEvent("before")
			before.SetProperty(ComponentPropertyDtStart, "20240907", date)
			setLength(before, "20240908")
			// 8 September ends at midnight, although it starts at 01:00.
			on := NewEvent("on")
			on.SetProperty(ComponentPropertyDtStart, "20240908", date)
			setLength(on, "20240909")
			// The same two days as additional dates.
			extra := NewEvent("extra")
			extra.SetProperty(ComponentPropertyDtStart, "20240901", date)
			setLength(extra, "20240902")

			for _, rdate := range []bool{false, true} {
				beforeEvent, onEvent := before, on
				if rdate {
					extra.SetProperty(ComponentPropertyRdate, "20240907", date)
					beforeEvent = extra
				}
				for point, want := range map[time.Time]bool{at(7, 23, 30): true, at(8, 1, 0): false} {
					got, err := beforeEvent.IsDuring(point, loc)
					require.NoError(t, err)
					assert.Equal(t, want, got, "7 September at %v, rdate %v", point, rdate)
				}
				if rdate {
					extra.SetProperty(ComponentPropertyRdate, "20240908", date)
					onEvent = extra
				}
				for point, want := range map[time.Time]bool{at(7, 23, 30): false, at(8, 1, 0): true, at(8, 23, 30): true, at(9, 0, 0): false} {
					got, err := onEvent.IsDuring(point, loc)
					require.NoError(t, err)
					assert.Equal(t, want, got, "8 September at %v, rdate %v", point, rdate)
				}
			}
		})
	}
}
