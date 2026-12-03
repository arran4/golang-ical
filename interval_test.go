package ics

import (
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
