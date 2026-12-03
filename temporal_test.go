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
