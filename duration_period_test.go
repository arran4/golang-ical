package ics

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDurationMethodsAndFormatting(t *testing.T) {
	cases := []struct {
		name     string
		dur      Duration
		wantStr  string
		wantNeg  bool
		wantZero bool
		wantClk  bool
		wantTD   time.Duration
	}{
		{
			name:     "zero",
			dur:      Duration{},
			wantStr:  "PT0S",
			wantZero: true,
		},
		{
			name:    "two weeks",
			dur:     Duration{Days: 14},
			wantStr: "P2W",
			wantTD:  14 * 24 * time.Hour,
		},
		{
			name:    "one day",
			dur:     Duration{Days: 1},
			wantStr: "P1D",
			wantTD:  24 * time.Hour,
		},
		{
			name:    "day and hours",
			dur:     Duration{Days: 1, Clock: 2 * time.Hour},
			wantStr: "P1DT2H",
			wantClk: true,
			wantTD:  26 * time.Hour,
		},
		{
			name:    "negative minutes",
			dur:     Duration{Clock: -15 * time.Minute},
			wantStr: "-PT15M",
			wantNeg: true,
			wantClk: true,
			wantTD:  -15 * time.Minute,
		},
		{
			name:    "negative days and hours",
			dur:     Duration{Days: -1, Clock: -3 * time.Hour},
			wantStr: "-P1DT3H",
			wantNeg: true,
			wantClk: true,
			wantTD:  -27 * time.Hour,
		},
		{
			name:    "mixed sign normalized on String",
			dur:     Duration{Days: 1, Clock: -2 * time.Hour},
			wantStr: "PT22H",
			wantClk: true,
			wantTD:  22 * time.Hour,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantStr, tc.dur.String())
			assert.Equal(t, tc.wantNeg, tc.dur.IsNegative())
			assert.Equal(t, tc.wantZero, tc.dur.IsZero())
			assert.Equal(t, tc.wantClk, tc.dur.HasClock())
			assert.Equal(t, tc.wantTD, tc.dur.TimeDuration())

			parsed, err := ParseDuration(tc.wantStr)
			require.NoError(t, err)
			assert.Equal(t, tc.dur.TimeDuration(), parsed.TimeDuration())
		})
	}
}

func TestParseDurationOverflowAndDST(t *testing.T) {
	overflowInputs := []string{
		"PT999999999999999999999999H",
		"PT3000000H",
		"PT180000000M",
		"PT10000000000000S",
		"P9999999999999999999W",
		"P99999999999999999999D",
		"+-P1D",
		"--P1D",
		"P0WT1H",
		"PT0S ",
	}
	for _, in := range overflowInputs {
		t.Run("reject_"+in, func(t *testing.T) {
			_, err := ParseDuration(in)
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrInvalidDuration)
		})
	}

	// DST: America/New_York springs forward 2024-03-10 02:00 -> 03:00.
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	start := time.Date(2024, 3, 9, 1, 30, 0, 0, ny)
	d, err := ParseDuration("P1DT2H")
	require.NoError(t, err)
	end := d.AddTo(start)
	// +1 calendar day -> 2024-03-10 01:30 EST; +2 elapsed hours -> 04:30 EDT.
	want := time.Date(2024, 3, 10, 4, 30, 0, 0, ny)
	assert.True(t, end.Equal(want), "got %v, want %v", end, want)
}

func TestComponentDurationSettersAndGetters(t *testing.T) {
	event := NewEvent("dur-test")

	_, err := event.GetDuration()
	assert.ErrorIs(t, err, ErrPropertyNotFound)

	require.NoError(t, event.SetDurationValue(Duration{Days: 1, Clock: 2 * time.Hour}))
	got, err := event.GetDuration()
	require.NoError(t, err)
	assert.Equal(t, Duration{Days: 1, Clock: 2 * time.Hour}, got)
	assert.Equal(t, "P1DT2H", event.GetProperty(ComponentPropertyDuration).Value)

	// Setting DURATION when DTEND is already present fails without WithReplaceEnd(true) and preserves DTEND.
	event2 := NewEvent("conflict-test")
	event2.SetStartAt(time.Date(2024, 10, 15, 9, 0, 0, 0, time.UTC))
	event2.SetEndAt(time.Date(2024, 10, 15, 10, 0, 0, 0, time.UTC))

	err = event2.SetDurationStr("PT2H")
	assert.ErrorIs(t, err, ErrConflictingDurationAndEnd)
	assert.Nil(t, event2.GetProperty(ComponentPropertyDuration))
	assert.NotNil(t, event2.GetProperty(ComponentPropertyDtEnd))

	err = event2.SetDurationStrWithOptions("PT2H", "bad-option")
	assert.ErrorIs(t, err, ErrInvalidOpArg)
	assert.Nil(t, event2.GetProperty(ComponentPropertyDuration))

	require.NoError(t, event2.SetDurationStrWithOptions("PT2H", WithReplaceEnd(true)))
	assert.Nil(t, event2.GetProperty(ComponentPropertyDtEnd))
	got2, err := event2.GetDuration()
	require.NoError(t, err)
	assert.Equal(t, Duration{Clock: 2 * time.Hour}, got2)

	// Duplicate DURATION properties return an error on GetDuration.
	event2.AddProperty(ComponentPropertyDuration, "PT1H")
	_, err = event2.GetDuration()
	assert.ErrorIs(t, err, ErrInvalidDuration)
}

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
