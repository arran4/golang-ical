package ics

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRFCRoundTripComprehensive(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	rawICS := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//RoundTrip//EN\r\n" +
		"CALSCALE:GREGORIAN\r\n" +
		"METHOD:PUBLISH\r\n" +
		"BEGIN:VTIMEZONE\r\n" +
		"TZID:America/New_York\r\n" +
		"BEGIN:DAYLIGHT\r\n" +
		"TZOFFSETFROM:-0500\r\n" +
		"TZOFFSETTO:-0400\r\n" +
		"TZNAME:EDT\r\n" +
		"DTSTART:19700308T020000\r\n" +
		"END:DAYLIGHT\r\n" +
		"END:VTIMEZONE\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:rt-1@example.com\r\n" +
		"DTSTAMP:20250101T000000Z\r\n" +
		"DTSTART;TZID=America/New_York:20250601T090000\r\n" +
		"DURATION:PT1H30M\r\n" +
		"SUMMARY:Quarterly Review\\; Teams\\, Planning & Dates 📅🎉\r\n" +
		"CATEGORIES:Work\\, Internal,Planning\r\n" +
		"ORGANIZER;CN=\"O^'Brien, Pat^nLead ^^1\":mailto:pat@example.com\r\n" +
		"RDATE;value=period:20250602T090000Z/PT2H\r\n" +
		"EXDATE:20250603T090000Z\r\n" +
		"ATTACH;FMTTYPE=text/plain;ENCODING=BASE64;value=binary:SGVsbG8=\r\n" +
		"END:VEVENT\r\n" +
		"X-WR-CALNAME:Shared Team Calendar\r\n" +
		"END:VCALENDAR\r\n"

	cal, err := ParseCalendarWithOptions(
		strings.NewReader(rawICS),
		WithRFC6868Parameters(true),
		WithFallbackLocation(ny),
	)
	require.NoError(t, err)

	// Post-component calendar property preserved (#168/#140).
	var foundCalName bool
	for _, cp := range cal.CalendarProperties {
		if cp.IANAToken == "X-WR-CALNAME" && cp.Value == "Shared Team Calendar" {
			foundCalName = true
		}
	}
	assert.True(t, foundCalName, "post-component X-WR-CALNAME must be parsed")

	// Serialize with RFC 6868 + CRLF + standards sanitization.
	serialized := cal.Serialize(WithStandardsSerialization())

	// Parse back again.
	cal2, err := ParseCalendarWithOptions(
		strings.NewReader(serialized),
		WithRFC6868Parameters(true),
		WithFallbackLocation(ny),
	)
	require.NoError(t, err)
	require.Len(t, cal2.Events(), 1)
	ev2 := cal2.Events()[0]

	assert.Equal(t, "Quarterly Review; Teams, Planning & Dates 📅🎉", ev2.GetProperty(ComponentPropertySummary).Value)
	assert.Equal(t, "Work\\, Internal,Planning", ev2.GetProperty(ComponentPropertyCategories).Value)
	assert.Equal(t, []string{"O\"Brien, Pat\nLead ^1"}, ev2.GetProperty(ComponentPropertyOrganizer).ICalParameters["CN"])
	assert.Equal(t, ValueDataTypeBinary, ev2.GetProperty(ComponentPropertyAttach).GetValueType())

	start2, err := ev2.GetStartAt()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 6, 1, 9, 0, 0, 0, ny), start2)

	dur2, err := ev2.GetDuration()
	require.NoError(t, err)
	assert.Equal(t, Duration{Clock: 90 * time.Minute}, dur2)

	rdates, err := ev2.GetRDateValues()
	require.NoError(t, err)
	require.Len(t, rdates, 1)
	dp, ok := rdates[0].(DurationPeriod)
	require.True(t, ok)
	end2, err := dp.EndTime()
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 6, 2, 11, 0, 0, 0, time.UTC), end2)
}
