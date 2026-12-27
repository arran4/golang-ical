package ics

import (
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

func TestDurationAddToRepeatedHour(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)

	// Both 00:30 UTC and 01:30 UTC are 02:30 in Berlin on this date.
	for _, hour := range []int{0, 1} {
		start := time.Date(2025, 10, 26, hour, 30, 0, 0, time.UTC).In(berlin)
		for _, clock := range []time.Duration{-time.Minute, 0, 30 * time.Minute} {
			end := Duration{Clock: clock}.AddTo(start)
			assert.Equal(t, clock, end.Sub(start), "start %v", start)
		}
	}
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

func TestDurationParserRFC5545(t *testing.T) {
	// RFC 5545 section 3.3.6: a single duration must consume all input.
	// Reject malformed grammar and values outside the representation's range.
	for _, input := range []string{
		"", "P", "PT", "P2", "P2H", "PT1", "PT1Hjunk", "--P1D",
		"+-P1D", "P1W2D", "PT1H2H", "PT1M2H", "P1DT", "PT1H,PT2H",
		"PT1H,", "PT 1H", "PT\u0661H", "PT999999999999999999999999H",
	} {
		t.Run(input, func(t *testing.T) {
			if got, err := ParseDuration(input); err == nil {
				t.Errorf("ParseDuration(%q) = %+v, want error", input, got)
			}
		})
	}
	for _, tc := range []struct {
		input string
		want  Duration
	}{
		{"PT0S", Duration{}},
		{"PT2H", Duration{Clock: 2 * time.Hour}},
		{"+P1DT2H", Duration{Days: 1, Clock: 2 * time.Hour}},
		{"-PT15M", Duration{Clock: -15 * time.Minute}},
		{"P2W", Duration{Days: 14}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := ParseDuration(tc.input)
			if err != nil || got != tc.want {
				t.Errorf("ParseDuration(%q) = %+v, %v; want %+v", tc.input, got, err, tc.want)
			}
		})
	}
}

func TestSetDurationStrRejectsInvalidInput(t *testing.T) {
	// RFC 5545 sections 3.3.6 and 3.8.2.5: DURATION is a single value.
	event := NewEvent("duration")
	if err := event.SetDurationStr("PT1H"); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{"P2H", "PT1H,PT2H", "P", "PT1Hjunk"} {
		t.Run(input, func(t *testing.T) {
			if err := event.SetDurationStr(input); err == nil {
				t.Errorf("SetDurationStr(%q) should reject invalid input", input)
			}
			if got := event.GetProperty(ComponentPropertyDuration).Value; got != "PT1H" {
				t.Errorf("invalid input changed duration to %q", got)
			}
		})
	}
}

func TestSetDurationPreservesTimezoneMapper(t *testing.T) {
	// Compatibility: the existing getter and duration setter must both
	// honor the calendar's configured timezone mapper.
	loc := time.FixedZone("Mapped", 2*60*60)
	mapper := TimezoneMapper(func(id string) *time.Location {
		if id == "Example/Custom" {
			return loc
		}
		return nil
	})
	event := reviewEvent(t, "DTSTART;TZID=Example/Custom:20241015T090000\r\n", WithTimezoneMapper(mapper))
	start, err := event.GetStartAt()
	if err != nil {
		t.Fatal(err)
	}
	if err := event.SetDuration(time.Hour); err != nil {
		t.Fatal(err)
	}
	end, err := event.GetEndAt()
	if err != nil || !end.Equal(start.Add(time.Hour)) {
		t.Errorf("GetEndAt = %v, %v; want %v", end, err, start.Add(time.Hour))
	}
}
