package ics

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPeriodOptionPropagationAndValidation(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	require.NoError(t, err)
	customLoc := time.FixedZone("Custom+0530", 5*3600+1800)

	calText := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Test//Test//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:period-opts\r\n" +
		"DTSTAMP:20240101T000000Z\r\n" +
		"DTSTART:20240101T090000\r\n" +
		"RDATE;VALUE=PERIOD:20240102T090000/20240102T110000\r\n" +
		"RDATE;VALUE=PERIOD;TZID=Custom/Zone:20240103T090000/PT2H\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	mapper := TimezoneMapper(func(id string) *time.Location {
		if id == "Custom/Zone" {
			return customLoc
		}
		return nil
	})

	cal, err := ParseCalendarWithOptions(
		strings.NewReader(calText),
		WithFallbackLocation(ny),
		WithTimezoneMapper(mapper),
	)
	require.NoError(t, err)

	event := cal.Events()[0]
	vals, err := event.GetRDateValues()
	require.NoError(t, err)
	require.Len(t, vals, 2)

	p1, ok := vals[0].(ExplicitPeriod)
	require.True(t, ok)
	s1, err := p1.StartTime()
	require.NoError(t, err)
	e1, err := p1.EndTime()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 1, 2, 9, 0, 0, 0, ny), s1)
	assert.Equal(t, time.Date(2024, 1, 2, 11, 0, 0, 0, ny), e1)

	// Per-call override shifts floating StartTime/EndTime to Tokyo.
	s1Tokyo, err := p1.StartTime(tokyo)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 1, 2, 9, 0, 0, 0, tokyo), s1Tokyo)

	p2, ok := vals[1].(DurationPeriod)
	require.True(t, ok)
	s2, err := p2.StartTime()
	require.NoError(t, err)
	e2, err := p2.EndTime()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 1, 3, 9, 0, 0, 0, customLoc), s2)
	assert.Equal(t, time.Date(2024, 1, 3, 11, 0, 0, 0, customLoc), e2)

	// Validation of invalid periods & StrictRecurrenceDates.
	t.Run("reversed explicit period rejected", func(t *testing.T) {
		ev := NewEvent("rev")
		ev.AddRdate("20240102T110000Z/20240102T090000Z")
		_, err := ev.GetRDateValues()
		assert.ErrorIs(t, err, ErrInvalidEventInterval)
	})

	t.Run("negative duration period rejected", func(t *testing.T) {
		ev := NewEvent("neg")
		ev.AddRdate("20240102T110000Z/-PT1H")
		_, err := ev.GetRDateValues()
		assert.ErrorIs(t, err, ErrInvalidDuration)
	})

	t.Run("strict recurrence date checks", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			val   string
			param []PropertyParameter
		}{
			{"zero duration", "20240102T110000Z/PT0S", nil},
			{"equal end", "20240102T110000Z/20240102T110000Z", nil},
			{"date period", "20240102/P1D", []PropertyParameter{WithValue("DATE")}},
			{"utc start local end", "20240102T110000Z/20240102T120000", nil},
			{"trailing comma", "20240102T110000Z,", nil},
		} {
			t.Run(tc.name, func(t *testing.T) {
				ev := NewEvent("strict")
				ev.AddRdate(tc.val, tc.param...)
				_, err := ev.GetRDateValues(StrictRecurrenceDates(true))
				require.Error(t, err)
			})
		}
	})

	t.Run("Duration validation overflow and non-mutation on SetDurationValue", func(t *testing.T) {
		mixed := Duration{Days: 1, Clock: -time.Hour}
		assert.ErrorIs(t, mixed.Validate(), ErrInvalidDuration)
		_, err := mixed.CheckedTimeDuration()
		assert.ErrorIs(t, err, ErrInvalidDuration)
		assert.Equal(t, 23*time.Hour, mixed.TimeDuration())
		assert.False(t, mixed.IsNegative())

		mixedNeg := Duration{Days: -1, Clock: time.Hour}
		assert.True(t, mixedNeg.IsNegative())
		assert.Equal(t, -23*time.Hour, mixedNeg.TimeDuration())

		huge := Duration{Days: 200000}
		_, err = huge.CheckedTimeDuration()
		assert.ErrorIs(t, err, ErrDurationOverflow)
		assert.Equal(t, time.Duration(1<<63-1), huge.TimeDuration())

		hugeNeg := Duration{Days: -200000}
		_, err = hugeNeg.CheckedTimeDuration()
		assert.ErrorIs(t, err, ErrDurationOverflow)
		assert.Equal(t, time.Duration(-1<<63), hugeNeg.TimeDuration())

		ev := NewEvent("dur-immut")
		require.NoError(t, ev.SetDurationValue(Duration{Clock: 30 * time.Minute}))
		err = ev.SetDurationValue(mixed)
		assert.ErrorIs(t, err, ErrInvalidDuration)
		assert.Equal(t, "PT30M", ev.GetProperty(ComponentPropertyDuration).Value)
	})

	t.Run("strengthened StrictRecurrenceDates VALUE and DTSTART compatibility", func(t *testing.T) {
		cases := []struct {
			name string
			ics  string
		}{
			{
				name: "RDATE VALUE=DATE-TIME containing PERIOD",
				ics:  "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//T//EN\r\nBEGIN:VEVENT\r\nUID:s1\r\nDTSTART:20261201T090000Z\r\nRDATE;VALUE=DATE-TIME:20261201T090000Z/PT1H\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n",
			},
			{
				name: "EXDATE VALUE=PERIOD",
				ics:  "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//T//EN\r\nBEGIN:VEVENT\r\nUID:s2\r\nDTSTART:20261201T090000Z\r\nEXDATE;VALUE=PERIOD:20261201T090000Z/PT1H\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n",
			},
			{
				name: "EXDATE default value with slash period",
				ics:  "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//T//EN\r\nBEGIN:VEVENT\r\nUID:s3\r\nDTSTART:20261201T090000Z\r\nEXDATE:20261201T090000Z/PT1H\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n",
			},
			{
				name: "RDATE VALUE=PERIOD without slash",
				ics:  "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//T//EN\r\nBEGIN:VEVENT\r\nUID:s4\r\nDTSTART:20261201T090000Z\r\nRDATE;VALUE=PERIOD:20261201T090000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n",
			},
			{
				name: "RDATE VALUE=DATE incompatible with DATE-TIME DTSTART",
				ics:  "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//T//EN\r\nBEGIN:VEVENT\r\nUID:s5\r\nDTSTART:20261201T090000Z\r\nRDATE;VALUE=DATE:20261202\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				cal, err := ParseCalendar(strings.NewReader(tc.ics))
				require.NoError(t, err)
				ev := cal.Events()[0]

				_, rErr := ev.GetRDateValues(StrictRecurrenceDates(true))
				_, eErr := ev.GetExDateValues(StrictRecurrenceDates(true))
				assert.True(t, rErr != nil || eErr != nil, "expected strict error, got rErr=%v eErr=%v", rErr, eErr)

				// StrictRecurrenceDates propagates through IsDuring.
				_, durErr := ev.IsDuring(time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC), StrictRecurrenceDates(true))
				assert.ErrorIs(t, durErr, ErrInvalidValueType)

				// Historical permissive start-only recovery (#136) still succeeds cleanly without strict flag.
				_, rPerm := ev.GetRDates()
				_, ePerm := ev.GetExDates()
				assert.NoError(t, rPerm)
				assert.NoError(t, ePerm)
			})
		}

		// Valid RDATE;VALUE=PERIOD succeeds cleanly under StrictRecurrenceDates(true).
		evOK := NewEvent("strict-ok")
		evOK.SetStartAt(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
		evOK.AddRdate("20261202T090000Z/PT1H", WithValue("PERIOD"))
		vals, err := evOK.GetRDateValues(StrictRecurrenceDates(true))
		require.NoError(t, err)
		require.Len(t, vals, 1)
		ok, err := evOK.IsDuring(time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC), StrictRecurrenceDates(true))
		require.NoError(t, err)
		assert.True(t, ok)
	})
}

func TestRecurrenceDateStrictOptionPrecedence(t *testing.T) {
	fallback := time.FixedZone("fallback", 2*3600)
	mapped := time.FixedZone("mapped", 3*3600)
	mapper := TimezoneMapper(func(id string) *time.Location {
		if id == "Test/Zone" {
			return mapped
		}
		return nil
	})
	cal, err := ParseCalendarWithOptions(strings.NewReader("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\n"+
		"UID:period-strict\r\nDTSTART:20261202T090000\r\n"+
		"RDATE;VALUE=PERIOD:20261203T090000/PT1H\r\n"+
		"RDATE;VALUE=PERIOD;TZID=Test/Zone:20261204T090000/PT1H\r\n"+
		"RDATE;VALUE=PERIOD;TZID=Test/Zone:20261205T090000Z/PT1H\r\n"+
		"END:VEVENT\r\nEND:VCALENDAR\r\n"), WithFallbackLocation(fallback), WithTimezoneMapper(mapper))
	require.NoError(t, err)
	event := cal.Events()[0]
	for _, tc := range []struct {
		name string
		ops  []any
		err  error
	}{
		{"final false", []any{StrictRecurrenceDates(true), StrictRecurrenceDates(false)}, nil},
		{"final true", []any{StrictRecurrenceDates(false), StrictRecurrenceDates(true)}, ErrTimeValueMatchedButNotSupported},
		{"explicit false before", []any{StrictTemporalOption(false), StrictRecurrenceDates(true)}, nil},
		{"explicit false after", []any{StrictRecurrenceDates(true), StrictTemporalOption(false)}, nil},
		{"explicit true", []any{StrictTemporalOption(true), StrictRecurrenceDates(true), StrictRecurrenceDates(false)}, ErrTimeValueMatchedButNotSupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			vals, err := event.GetRDateValues(tc.ops...)
			require.ErrorIs(t, err, tc.err)
			if tc.err != nil {
				return
			}
			require.Len(t, vals, 3)
			for i, loc := range []*time.Location{fallback, mapped, time.UTC} {
				start, err := vals[i].StartTime()
				require.NoError(t, err)
				assert.Equal(t, time.Date(2026, 12, i+3, 9, 0, 0, 0, loc), start)
			}
		})
	}

	ops := []any{StrictTemporalOption(false), StrictRecurrenceDates(true)}
	overrideMapper := TimezoneMapper(func(string) *time.Location { return time.UTC })
	vals, err := event.GetRDateValues(append(ops, WithFallbackLocation(time.UTC), overrideMapper)...)
	require.NoError(t, err)
	for i, v := range vals {
		start, err := v.StartTime()
		require.NoError(t, err)
		assert.Equal(t, time.Date(2026, 12, i+3, 9, 0, 0, 0, time.UTC), start)
	}

	event.SetProperty(ComponentPropertyExdate, "20261203T090000/PT1H")
	_, err = event.GetExDateValues(ops...)
	assert.ErrorIs(t, err, ErrInvalidValueType)
	_, err = event.GetExDateValues(append(ops, StrictRecurrenceDates(false))...)
	assert.NoError(t, err)
}
