package ics

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

const lateCalendarPropertyTestPrefix = "BEGIN:VCALENDAR\r\n" +
	"VERSION:2.0\r\n" +
	"PRODID:-//Test//EN\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:event-1\r\n" +
	"DTSTAMP:20261001T000000Z\r\n" +
	"DTSTART:20261201T190000Z\r\n" +
	"END:VEVENT\r\n"

func TestLateCalendarPropertyClassification(t *testing.T) {
	for _, tc := range []struct {
		line, name, value string
	}{
		// RFC 7986 §4 and §5.
		{"UID:calendar-1", "UID", "calendar-1"},
		{"CATEGORIES:Work", "CATEGORIES", "Work"},
		{"IMAGE;VALUE=URI:https://example.com/image.png", "IMAGE", "https://example.com/image.png"},
		{"REFRESH-INTERVAL;VALUE=DURATION:PT1H", "REFRESH-INTERVAL", "PT1H"},
		// RFC 5545 §3.5: property names are case insensitive.
		{"name:Example", "NAME", "Example"},
		{"x-example:yes", "X-EXAMPLE", "yes"},
		{"X-EXAMPLE:yes", "X-EXAMPLE", "yes"},
	} {
		t.Run(tc.line, func(t *testing.T) {
			feed := lateCalendarPropertyTestPrefix + tc.line + "\r\nEND:VCALENDAR\r\n"
			cal, err := ParseCalendar(strings.NewReader(feed))
			require.NoError(t, err)
			require.Len(t, cal.Events(), 1)
			var found *CalendarProperty
			for i := range cal.CalendarProperties {
				if equalASCIIToken(cal.CalendarProperties[i].IANAToken, tc.name) {
					found = &cal.CalendarProperties[i]
					break
				}
			}
			require.NotNil(t, found, "missing calendar property %s", tc.name)
			assert.Equal(t, tc.value, found.Value)
			if tc.name == "REFRESH-INTERVAL" {
				assert.Equal(t, []string{"DURATION"}, found.ICalParameters["VALUE"])
			}
		})
	}
}

func TestLateCalendarPropertyHonoursHandler(t *testing.T) {
	for _, line := range []string{
		"NAME:Example",
		"REFRESH-INTERVAL;VALUE=DURATION:PT1H",
		"X-EXAMPLE:yes",
		"NOTAPROPERTY:1",
	} {
		t.Run(line, func(t *testing.T) {
			feed := lateCalendarPropertyTestPrefix + line + "\r\nEND:VCALENDAR\r\n"
			called := false
			handler := func(c *Calendar, state string, p *BaseProperty) error {
				called = true
				assert.Equal(t, "components", state)
				return DefaultUnknownCalendarPropertyHandler(c, state, p)
			}
			_, err := ParseCalendarWithOptions(strings.NewReader(feed), WithUnknownPropertyHandler(handler))
			require.Error(t, err)
			assert.True(t, called, "expected custom unknown property handler to be called")
		})
	}

	// AcceptUnknownPropertyHandler accepts arbitrary late properties.
	feed := lateCalendarPropertyTestPrefix + "NOTAPROPERTY:1\r\nEND:VCALENDAR\r\n"
	cal, err := ParseCalendarWithOptions(strings.NewReader(feed), WithUnknownPropertyHandler(AcceptUnknownPropertyHandler))
	require.NoError(t, err)
	assert.NotNil(t, cal.GetProperty("NOTAPROPERTY"))
}

func TestUnknownComponentPropertyFallbackAndStrictness(t *testing.T) {
	input := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Test//EN\r\n" +
		"BEGIN:VTIMEZONE\r\n" +
		"TZID:America/New_York\r\n" +
		"TZURL:https://example.com/tz\r\n" +
		"BEGIN:STANDARD\r\n" +
		"DTSTART:19701101T020000\r\n" +
		"TZOFFSETFROM:-0400\r\n" +
		"TZOFFSETTO:-0500\r\n" +
		"TZNAME:EST\r\n" +
		"END:STANDARD\r\n" +
		"END:VTIMEZONE\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:ev-1\r\n" +
		"summary:Case Insensitive Known\r\n" +
		"X-EXT:ok\r\n" +
		"BEGIN:VALARM\r\n" +
		"ACTION:DISPLAY\r\n" +
		"TRIGGER:-PT15M\r\n" +
		"REPEAT:2\r\n" +
		"DESCRIPTION:Reminder\r\n" +
		"X-ALARM-EXT:yes\r\n" +
		"END:VALARM\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	t.Run("recognized properties bypass unknown component property handler", func(t *testing.T) {
		var seen []string
		cal, err := ParseCalendarWithOptions(strings.NewReader(input),
			WithUnknownComponentPropertyHandler(func(cb *ComponentBase, cl *BaseProperty) error {
				seen = append(seen, cl.IANAToken)
				return DefaultUnknownComponentPropertyHandler(cb, cl)
			}),
		)
		require.NoError(t, err)
		assert.Equal(t, []string{"X-EXT", "X-ALARM-EXT"}, seen)
		require.Len(t, cal.Timezones(), 1)
		require.Len(t, cal.Events(), 1)
	})

	t.Run("strict handler accepts recognized and X- properties including nested", func(t *testing.T) {
		cal, err := ParseCalendarWithOptions(strings.NewReader(input),
			WithUnknownComponentPropertyHandler(StrictUnknownComponentPropertyHandler),
		)
		require.NoError(t, err)
		assert.Len(t, cal.Events(), 1)
	})

	t.Run("strict handler rejects non-X unknown component property with line info", func(t *testing.T) {
		bad := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:1\r\nUNKNOWN-PROP:abc\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		_, err := ParseCalendarWithOptions(strings.NewReader(bad),
			WithUnknownComponentPropertyHandler(StrictUnknownComponentPropertyHandler),
		)
		require.Error(t, err)
		assert.True(t, errors.Is(err, ErrUnknownComponentProperty))
		var mal *MalformedError
		require.ErrorAs(t, err, &mal)
		assert.True(t, mal.HasLine)
		assert.Equal(t, 5, mal.Line)
	})

	t.Run("skip and repair component property handlers", func(t *testing.T) {
		bad := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:1\r\nDROPME:1\r\nREPAIRME:raw\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		cal, err := ParseCalendarWithOptions(strings.NewReader(bad),
			WithUnknownComponentPropertyHandler(func(cb *ComponentBase, cl *BaseProperty) error {
				if cl.IANAToken == "DROPME" {
					return ErrPropertySkipped
				}
				if cl.IANAToken == "REPAIRME" {
					cp := *cl
					cp.Value = "repaired"
					return DefaultUnknownComponentPropertyHandler(cb, &cp)
				}
				return DefaultUnknownComponentPropertyHandler(cb, cl)
			}),
		)
		require.NoError(t, err)
		ev := cal.Events()[0]
		assert.Nil(t, ev.GetProperty("DROPME"))
		repaired := ev.GetProperty("REPAIRME")
		require.NotNil(t, repaired)
		assert.Equal(t, "repaired", repaired.Value)
	})

	t.Run("skip unknown component preserves stream alignment", func(t *testing.T) {
		feed := "BEGIN:VCALENDAR\r\n" +
			"VERSION:2.0\r\n" +
			"BEGIN:X-CUSTOM\r\n" +
			"FOO:bar\r\n" +
			"BEGIN:NESTED\r\n" +
			"A:1\r\n" +
			"END:NESTED\r\n" +
			"END:X-CUSTOM\r\n" +
			"BEGIN:VEVENT\r\n" +
			"UID:after-skip\r\n" +
			"END:VEVENT\r\n" +
			"END:VCALENDAR\r\n"

		for name, h := range map[string]UnknownComponentHandler{
			"SkipUnknownComponentHandler": SkipUnknownComponentHandler,
			"ErrPropertySkipped": func(_ *CalendarStream, _ *BaseProperty, _ ...any) (Component, error) {
				return nil, ErrPropertySkipped
			},
		} {
			t.Run(name, func(t *testing.T) {
				cal, err := ParseCalendarWithOptions(strings.NewReader(feed), WithUnknownComponentHandler(h))
				require.NoError(t, err)
				require.Len(t, cal.Components, 1)
				require.Len(t, cal.Events(), 1)
				assert.Equal(t, "after-skip", cal.Events()[0].Id())
			})
		}
	})

	t.Run("direct ParseComponentWithOptions propagates handlers", func(t *testing.T) {
		cs := NewCalendarStream(strings.NewReader("UID:1\r\nFOO:bar\r\nEND:VEVENT\r\n"))
		_, err := ParseComponentWithOptions(cs, &BaseProperty{IANAToken: "BEGIN", Value: "VEVENT"},
			WithUnknownComponentPropertyHandler(StrictUnknownComponentPropertyHandler), // should reject invalid ParseOption? No, test raw UnknownComponentPropertyHandler
		)
		require.Error(t, err)

		cs2 := NewCalendarStream(strings.NewReader("UID:1\r\nFOO:bar\r\nEND:VEVENT\r\n"))
		_, err = ParseComponentWithOptions(cs2, &BaseProperty{IANAToken: "BEGIN", Value: "VEVENT"},
			UnknownComponentPropertyHandler(StrictUnknownComponentPropertyHandler),
		)
		require.Error(t, err)
		assert.True(t, errors.Is(err, ErrUnknownComponentProperty))
	})
}
