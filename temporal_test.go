package ics

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTemporalFallbackPrecedenceAndOptions(t *testing.T) {
	calLoc := time.FixedZone("cal-fallback", 2*3600)
	compLoc := time.FixedZone("comp-fallback", 4*3600)
	callLoc := time.FixedZone("call-fallback", -6*3600)
	explicitLoc := time.FixedZone("Example/Explicit", 9*3600)

	mapper := TimezoneMapper(func(id string) *time.Location {
		if id == "Example/Explicit" {
			return explicitLoc
		}
		return nil
	})

	feed := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\n" +
		"BEGIN:VEVENT\r\nUID:1\r\n" +
		"DTSTART:20240601T090000\r\n" +
		"DTEND;TZID=Example/Explicit:20240601T100000\r\n" +
		"DTSTAMP:20240601T000000Z\r\n" +
		"END:VEVENT\r\nEND:VCALENDAR\r\n"

	cal, err := ParseCalendarWithOptions(strings.NewReader(feed), WithFallbackLocation(calLoc), WithTimezoneMapper(mapper))
	require.NoError(t, err)
	ev := cal.Events()[0]

	// 1. Calendar fallback applies to floating DTSTART.
	got, err := ev.GetStartAt()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 6, 1, 9, 0, 0, 0, calLoc), got)

	// 2. Component fallback overrides calendar fallback.
	require.NoError(t, ev.SetFallbackLocation(compLoc))
	got, err = ev.GetStartAt()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 6, 1, 9, 0, 0, 0, compLoc), got)

	// 3. Per-call fallback overrides component and calendar fallback.
	got, err = ev.GetStartAtWithOptions(callLoc)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 6, 1, 9, 0, 0, 0, callLoc), got)

	got, err = ev.GetStartAtWithOptions(WithFallbackLocation(callLoc))
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 6, 1, 9, 0, 0, 0, callLoc), got)

	// 4. Explicit TZID overrides all fallbacks.
	end, err := ev.GetEndAtWithOptions(callLoc)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 6, 1, 10, 0, 0, 0, explicitLoc), end)

	// 5. Explicit UTC overrides all fallbacks.
	stamp, err := ev.GetDtStampTimeWithOptions(callLoc)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC), stamp)

	// 6. Interpreting does not mutate stored property.
	assert.Equal(t, "20240601T090000", ev.GetProperty(ComponentPropertyDtStart).Value)
	assert.Empty(t, ev.GetProperty(ComponentPropertyDtStart).ICalParameters)
}

func TestTemporalNilFallbackValidation(t *testing.T) {
	ev := NewEvent("nil-check")
	ev.SetStartAtFloating(time.Date(2024, 6, 1, 9, 0, 0, 0, time.UTC))

	var typedNil *time.Location
	for _, opt := range []any{
		typedNil,
		WithFallbackLocation(nil),
		nil,
	} {
		_, err := ev.GetStartAtWithOptions(opt)
		require.Error(t, err)
		assert.True(t, errors.Is(err, ErrInvalidOpArg))
	}

	_, err := ParseCalendarWithOptions(strings.NewReader("BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"), typedNil)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidOpArg))

	_, err = NewCalendarWithOptions(WithFallbackLocation(nil))
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidOpArg))

	cal := NewCalendar()
	err = cal.SetFallbackLocation(nil)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidOpArg))

	err = ev.SetFallbackLocation(nil)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidOpArg))
}

func TestTemporalValueTypesAndSetters(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	ev := NewEvent("temporal-types")
	ev.SetAllDayStartAt(time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))
	tv, err := ev.GetTemporalProperty(ComponentPropertyDtStart)
	require.NoError(t, err)
	cd, ok := tv.(CivilDate)
	require.True(t, ok)
	assert.Equal(t, CivilDate{Year: 2024, Month: time.June, Day: 1}, cd)
	assert.Equal(t, "20240601", cd.String())
	assert.Equal(t, CivilDate{Year: 2024, Month: time.June, Day: 2}, cd.AddDays(1))

	ev.SetStartAtFloating(time.Date(2024, 6, 1, 9, 30, 0, 0, time.UTC))
	tv, err = ev.GetTemporalProperty(ComponentPropertyDtStart)
	require.NoError(t, err)
	fdt, ok := tv.(FloatingDateTime)
	require.True(t, ok)
	assert.Equal(t, "20240601T093000", fdt.String())
	zdt := fdt.InLocation("America/New_York", ny)
	resolved, err := zdt.ResolveTime()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, 6, 1, 9, 30, 0, 0, ny), resolved)

	ev.SetEndAtInLocation(time.Date(2024, 6, 1, 14, 30, 0, 0, time.UTC), ny)
	tv, err = ev.GetTemporalProperty(ComponentPropertyDtEnd)
	require.NoError(t, err)
	parsedZ, ok := tv.(ZonedDateTime)
	require.True(t, ok)
	assert.Equal(t, "America/New_York", parsedZ.TZID)
	assert.Equal(t, 10, parsedZ.Hour) // 14:30 UTC == 10:30 EDT

	// SetTemporalProperty round-trips CivilDate cleanly.
	require.NoError(t, ev.SetTemporalProperty(ComponentPropertyDtStart, CivilDate{Year: 2024, Month: time.July, Day: 4}))
	p := ev.GetProperty(ComponentPropertyDtStart)
	require.NotNil(t, p)
	assert.Equal(t, "20240704", p.Value)
	assert.Equal(t, ValueDataTypeDate, p.GetValueType())
}

func TestStrictTemporalRejectsNonStandardCombinations(t *testing.T) {
	ev := NewEvent("strict-temporal")
	ev.SetProperty(ComponentPropertyDtStart, "20240601T090000Z", WithTZID("America/New_York"))
	_, err := ev.GetStartAtWithOptions(WithStrictTemporal())
	require.Error(t, err)

	ev.SetProperty(ComponentPropertyDtStart, "20240601Z")
	_, err = ev.GetStartAtWithOptions(WithStrictTemporal())
	require.Error(t, err)

	ev.SetProperty(ComponentPropertyDtStart, "20240601", WithValue("DATE"), WithTZID("America/New_York"))
	_, err = ev.GetTemporalProperty(ComponentPropertyDtStart, WithStrictTemporal())
	require.Error(t, err)
}

func TestVTimezoneAddDaylight(t *testing.T) {
	cal := NewCalendar()
	tz := cal.AddTimezone("America/New_York")
	std := tz.AddStandard()
	std.SetProperty(ComponentPropertyTzoffsetfrom, "-0400")
	std.SetProperty(ComponentPropertyTzoffsetto, "-0500")
	std.SetProperty(ComponentPropertyDtStart, "20071104T020000")

	dst := tz.AddDaylight()
	dst.SetProperty(ComponentPropertyTzoffsetfrom, "-0500")
	dst.SetProperty(ComponentPropertyTzoffsetto, "-0400")
	dst.SetProperty(ComponentPropertyDtStart, "20070311T020000")

	s := cal.Serialize(WithNewLineWindows)
	assert.Contains(t, s, "BEGIN:STANDARD\r\n")
	assert.Contains(t, s, "BEGIN:DAYLIGHT\r\n")
}

type customRFC8601Temporal struct {
	when time.Time
}

func (c customRFC8601Temporal) ValueType() ValueDataType { return ValueDataTypeDateTime }
func (c customRFC8601Temporal) String() string           { return c.when.UTC().Format(time.RFC3339) }
func (c customRFC8601Temporal) ResolveTime(...any) (time.Time, error) {
	return c.when, nil
}

func TestDSTWallClockResolutionAndSetTemporalValidation(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	// Spring-forward gap: 2025-03-09 02:30 in America/New_York does not exist.
	// RFC 5545 §3.3.5 resolves using the UTC offset active before the transition (EST = -05:00 -> 07:30Z).
	ev := NewEvent("dst-gap")
	ev.SetProperty(ComponentPropertyDtStart, "20250309T023000", WithTZID("America/New_York"))
	gotGap, err := ev.GetStartAt()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 3, 9, 7, 30, 0, 0, time.UTC), gotGap.UTC())

	// Fall-back fold: 2025-11-02 01:30 occurs twice; RFC 5545 §3.3.5 selects the first occurrence (EDT = -04:00 -> 05:30Z).
	ev.SetProperty(ComponentPropertyDtStart, "20251102T013000", WithTZID("America/New_York"))
	gotFold, err := ev.GetStartAt()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 11, 2, 5, 30, 0, 0, time.UTC), gotFold.UTC())

	// Contradictory VALUE/TZID parameters fail without mutating existing property.
	ev.SetStartAt(time.Date(2025, 6, 1, 9, 0, 0, 0, ny))
	origVal := ev.GetProperty(ComponentPropertyDtStart).Value
	err = ev.SetTemporalProperty(ComponentPropertyDtStart, CivilDate{Year: 2025, Month: 6, Day: 1}, WithTZID("America/New_York"))
	require.Error(t, err)
	assert.Equal(t, origVal, ev.GetProperty(ComponentPropertyDtStart).Value)

	err = ev.SetTemporalProperty(ComponentPropertyDtStart, ZonedDateTime{
		Year: 2025, Month: 6, Day: 1, Hour: 9, TZID: "America/New_York", Location: ny,
	}, WithValue("DATE"))
	require.Error(t, err)
	assert.Equal(t, origVal, ev.GetProperty(ComponentPropertyDtStart).Value)

	// Custom TimeValueParser & custom TemporalValue integration.
	ev.SetProperty(ComponentPropertyDtStart, "custom-2025-07-04")
	parser := TimeValueParser(func(raw string, params map[string][]string, ops ...any) (TemporalValue, error) {
		if raw == "custom-2025-07-04" {
			return customRFC8601Temporal{when: time.Date(2025, 7, 4, 12, 0, 0, 0, time.UTC)}, nil
		}
		return nil, errors.New("unexpected")
	})
	tv, err := ev.GetTemporalProperty(ComponentPropertyDtStart, parser)
	require.NoError(t, err)
	resolved, err := tv.ResolveTime()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 7, 4, 12, 0, 0, 0, time.UTC), resolved)
}
