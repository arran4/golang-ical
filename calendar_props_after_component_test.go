package ics

import (
	"strings"
	"testing"
)

// Feeds that put calendar-level properties after VTIMEZONE (seen from
// spreefolk.de with REFRESH-INTERVAL, X-PUBLISHED-TTL and X-MS-OLK-*) must
// still parse, and the properties must be kept on the calendar.
func TestParseCalendarAcceptsCalendarPropsAfterComponent(t *testing.T) {
	const feed = "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Test//EN\r\n" +
		"BEGIN:VTIMEZONE\r\n" +
		"TZID:Europe/Berlin\r\n" +
		"BEGIN:STANDARD\r\n" +
		"DTSTART:19701025T030000\r\n" +
		"TZOFFSETFROM:+0200\r\n" +
		"TZOFFSETTO:+0100\r\n" +
		"END:STANDARD\r\n" +
		"END:VTIMEZONE\r\n" +
		"REFRESH-INTERVAL;VALUE=DURATION:PT1H\r\n" +
		"X-PUBLISHED-TTL:PT1H\r\n" +
		"X-MS-OLK-FORCEINSPECTOROPEN:TRUE\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:late-props-1\r\n" +
		"DTSTAMP:20261001T000000Z\r\n" +
		"DTSTART:20261201T190000Z\r\n" +
		"DTEND:20261201T230000Z\r\n" +
		"SUMMARY:Late props\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	cal, err := ParseCalendar(strings.NewReader(feed))
	if err != nil {
		t.Fatalf("ParseCalendar: %v", err)
	}
	if n := len(cal.Events()); n != 1 {
		t.Fatalf("got %d events, want 1", n)
	}
	names := map[string]bool{}
	for _, p := range cal.CalendarProperties {
		names[p.IANAToken] = true
	}
	for _, want := range []string{"REFRESH-INTERVAL", "X-PUBLISHED-TTL", "X-MS-OLK-FORCEINSPECTOROPEN"} {
		if !names[want] {
			t.Errorf("calendar property %s not kept; have %v", want, names)
		}
	}
}

// Unknown non-X properties after a component are still rejected, as before.
func TestParseCalendarStillRejectsUnknownPropAfterComponent(t *testing.T) {
	const feed = "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:x\r\n" +
		"END:VEVENT\r\n" +
		"NOTAPROPERTY:1\r\n" +
		"END:VCALENDAR\r\n"
	if _, err := ParseCalendar(strings.NewReader(feed)); err == nil {
		t.Fatal("expected an error for an unknown non-X property after a component")
	}
}
