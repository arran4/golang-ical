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
