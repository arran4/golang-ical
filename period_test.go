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
}
