package ics

import (
	_ "embed"
	"errors"
	"strings"
	"testing"
	"time"
)

//go:embed testdata/vtimezone_custom_tzid.ics
var customVTimezoneCalendar string

func parseCustomVTimezoneCalendar(t *testing.T, opts ...any) *Calendar {
	t.Helper()
	cal, err := ParseCalendarWithOptions(strings.NewReader(customVTimezoneCalendar), opts...)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	return cal
}

func fixtureTimezone(t *testing.T, cal *Calendar, tzid string) *VTimezone {
	t.Helper()
	for _, tz := range cal.Timezones() {
		if p := tz.GetProperty(ComponentPropertyTzid); p != nil && p.Value == tzid {
			return tz
		}
	}
	t.Fatalf("fixture has no VTIMEZONE %q", tzid)
	return nil
}

func fixtureEvent(t *testing.T, cal *Calendar, uid string) *VEvent {
	t.Helper()
	for _, e := range cal.Events() {
		if e.Id() == uid {
			return e
		}
	}
	t.Fatalf("fixture has no VEVENT %q", uid)
	return nil
}

// TestVTimezoneLocationMatchesIANA compares each converted VTIMEZONE with the
// IANA zone it describes at every hour of three years, which covers both
// transitions of each year from both sides.
func TestVTimezoneLocationMatchesIANA(t *testing.T) {
	cal := parseCustomVTimezoneCalendar(t)
	tests := []struct {
		tzid string
		iana string
	}{
		{"Custom Berlin", "Europe/Berlin"},
		{"(UTC+10:00) Canberra, Melbourne, Sydney", "Australia/Sydney"},
		{"US-Eastern-Legacy", "America/New_York"},
	}
	for _, tt := range tests {
		t.Run(tt.tzid, func(t *testing.T) {
			want, err := time.LoadLocation(tt.iana)
			if err != nil {
				t.Skipf("IANA zone %s unavailable: %v", tt.iana, err)
			}
			got, err := fixtureTimezone(t, cal, tt.tzid).Location()
			if err != nil {
				t.Fatalf("Location: %v", err)
			}
			if got.String() != tt.tzid {
				t.Errorf("location name = %q; want the TZID %q", got.String(), tt.tzid)
			}
			end := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
			for at := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC); at.Before(end); at = at.Add(time.Hour) {
				_, gotOff := at.In(got).Zone()
				_, wantOff := at.In(want).Zone()
				if gotOff != wantOff {
					t.Fatalf("offset at %s = %d; want %d (as %s)", at.Format(time.RFC3339), gotOff, wantOff, tt.iana)
				}
			}
		})
	}
}

func TestVTimezoneLocationWallClockAcrossTransition(t *testing.T) {
	loc, err := fixtureTimezone(t, parseCustomVTimezoneCalendar(t), "Custom Berlin").Location()
	if err != nil {
		t.Fatalf("Location: %v", err)
	}
	// 2026-03-29 02:00 local is skipped; 01:59 is still +01:00 and 03:00 is +02:00.
	before := time.Date(2026, 3, 29, 1, 59, 0, 0, loc)
	after := time.Date(2026, 3, 29, 3, 0, 0, 0, loc)
	if got := before.UTC(); !got.Equal(time.Date(2026, 3, 29, 0, 59, 0, 0, time.UTC)) {
		t.Errorf("01:59 local = %v UTC; want 00:59", got)
	}
	if got := after.UTC(); !got.Equal(time.Date(2026, 3, 29, 1, 0, 0, 0, time.UTC)) {
		t.Errorf("03:00 local = %v UTC; want 01:00", got)
	}
	if name, _ := after.Zone(); name != "+0200" {
		t.Errorf("abbreviation without TZNAME = %q; want +0200", name)
	}
}

func TestVTimezoneLocationFixedOffsets(t *testing.T) {
	cal := parseCustomVTimezoneCalendar(t)
	tests := []struct {
		tzid   string
		offset int
	}{
		{"Custom Tokyo", 9 * 3600},
		{"Custom Late", -(3*3600 + 30*60)},
		// DAYLIGHT ended in 2011; the latest STANDARD (2014, by RDATE) applies.
		{"Custom Moscow", 3 * 3600},
	}
	for _, tt := range tests {
		t.Run(tt.tzid, func(t *testing.T) {
			loc, err := fixtureTimezone(t, cal, tt.tzid).Location()
			if err != nil {
				t.Fatalf("Location: %v", err)
			}
			for _, at := range []time.Time{
				time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC),
				time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC),
			} {
				if _, off := at.In(loc).Zone(); off != tt.offset {
					t.Errorf("offset at %s = %d; want %d", at.Format(time.RFC3339), off, tt.offset)
				}
			}
		})
	}
}

func TestVTimezoneLocationErrors(t *testing.T) {
	cal := parseCustomVTimezoneCalendar(t)
	if _, err := fixtureTimezone(t, cal, "Custom Unsupported").Location(); !errors.Is(err, ErrUnsupportedVTimezone) {
		t.Errorf("BYSETPOS rule: err = %v; want ErrUnsupportedVTimezone", err)
	}

	noTZID := &VTimezone{}
	noTZID.AddStandard().SetProperty(ComponentPropertyTzoffsetto, "+0100")
	if _, err := noTZID.Location(); !errors.Is(err, ErrUnsupportedVTimezone) {
		t.Errorf("missing TZID: err = %v; want ErrUnsupportedVTimezone", err)
	}

	empty := NewTimezone("Empty")
	if _, err := empty.Location(); !errors.Is(err, ErrUnsupportedVTimezone) {
		t.Errorf("no observances: err = %v; want ErrUnsupportedVTimezone", err)
	}

	missingOffset := NewTimezone("Missing offset")
	missingOffset.AddStandard().SetProperty(ComponentPropertyDtStart, "19700101T000000")
	if _, err := missingOffset.Location(); !errors.Is(err, ErrUnsupportedVTimezone) {
		t.Errorf("missing TZOFFSETTO: err = %v; want ErrUnsupportedVTimezone", err)
	}

	var nilTZ *VTimezone
	if _, err := nilTZ.Location(); !errors.Is(err, ErrUnsupportedVTimezone) {
		t.Errorf("nil VTIMEZONE: err = %v; want ErrUnsupportedVTimezone", err)
	}
}

// TestVTimezoneLocationBuiltWithSetters checks the README's way of writing a
// VTIMEZONE converts back to the zone it describes.
func TestVTimezoneLocationBuiltWithSetters(t *testing.T) {
	tz := NewTimezone("My New York")
	std := tz.AddStandard()
	std.SetProperty(ComponentPropertyTzoffsetfrom, "-0400")
	std.SetProperty(ComponentPropertyTzoffsetto, "-0500")
	std.SetProperty(ComponentPropertyDtStart, "20071104T020000")
	std.AddRrule("FREQ=YEARLY;BYMONTH=11;BYDAY=1SU")
	dst := tz.AddDaylight()
	dst.SetProperty(ComponentPropertyTzoffsetfrom, "-0500")
	dst.SetProperty(ComponentPropertyTzoffsetto, "-0400")
	dst.SetProperty(ComponentPropertyDtStart, "20070311T020000")
	dst.AddRrule("FREQ=YEARLY;BYMONTH=3;BYDAY=2SU")

	loc, err := tz.Location()
	if err != nil {
		t.Fatalf("Location: %v", err)
	}
	got := time.Date(2026, 6, 11, 9, 0, 0, 0, loc).UTC()
	if want := time.Date(2026, 6, 11, 13, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("09:00 in June = %v; want %v", got, want)
	}
	got = time.Date(2026, 12, 11, 9, 0, 0, 0, loc).UTC()
	if want := time.Date(2026, 12, 11, 14, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("09:00 in December = %v; want %v", got, want)
	}
}

func TestWithVTimezoneResolutionOffByDefault(t *testing.T) {
	cal := parseCustomVTimezoneCalendar(t)
	if _, err := fixtureEvent(t, cal, "berlin-summer@example.com").GetStartAt(); err == nil {
		t.Fatal("custom TZID resolved without WithVTimezoneResolution; the default must not change")
	}
}

func TestWithVTimezoneResolution(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skipf("Europe/Berlin unavailable: %v", err)
	}
	tests := []struct {
		uid  string
		want time.Time
	}{
		{"berlin-summer@example.com", time.Date(2026, 7, 4, 18, 0, 0, 0, time.UTC)},
		{"berlin-winter@example.com", time.Date(2026, 1, 10, 19, 0, 0, 0, time.UTC)},
		{"sydney@example.com", time.Date(2026, 1, 9, 22, 0, 0, 0, time.UTC)},
		{"eastern@example.com", time.Date(2026, 6, 11, 13, 0, 0, 0, time.UTC)},
		{"tokyo@example.com", time.Date(2026, 7, 4, 11, 0, 0, 0, time.UTC)},
		{"moscow@example.com", time.Date(2026, 7, 4, 17, 0, 0, 0, time.UTC)},
		{"late@example.com", time.Date(2026, 7, 4, 23, 30, 0, 0, time.UTC)},
		// The IANA name wins over the conflicting +0500 VTIMEZONE.
		{"iana@example.com", time.Date(2026, 7, 4, 20, 0, 0, 0, berlin).UTC()},
	}
	optionSets := map[string][]any{
		"alone":                {WithVTimezoneResolution()},
		"windows mapper first": {WithWindowsTimezoneMapping(), WithVTimezoneResolution()},
		"windows mapper last":  {WithVTimezoneResolution(), WithWindowsTimezoneMapping()},
	}
	for name, opts := range optionSets {
		t.Run(name, func(t *testing.T) {
			cal := parseCustomVTimezoneCalendar(t, opts...)
			for _, tt := range tests {
				got, err := fixtureEvent(t, cal, tt.uid).GetStartAt()
				if err != nil {
					t.Errorf("%s: %v", tt.uid, err)
					continue
				}
				if !got.Equal(tt.want) {
					t.Errorf("%s: start = %v; want %v", tt.uid, got.UTC(), tt.want)
				}
			}
			if got, _ := fixtureEvent(t, cal, "iana@example.com").GetStartAt(); got.Location().String() != "Europe/Berlin" {
				t.Errorf("IANA TZID resolved to %q; want Europe/Berlin", got.Location())
			}
			for _, uid := range []string{"unsupported@example.com", "undefined@example.com"} {
				if _, err := fixtureEvent(t, cal, uid).GetStartAt(); err == nil {
					t.Errorf("%s: resolved; want the unknown time zone error", uid)
				}
			}
		})
	}
}

func TestWithVTimezoneResolutionWindowsName(t *testing.T) {
	// A Windows name is mapped to IANA when the Windows mapper is enabled,
	// even if the calendar also carries a VTIMEZONE for it.
	body := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//T//EN\r\n" +
		"BEGIN:VTIMEZONE\r\nTZID:W. Europe Standard Time\r\nBEGIN:STANDARD\r\nDTSTART:16010101T000000\r\nTZOFFSETFROM:+0100\r\nTZOFFSETTO:+0100\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n" +
		"BEGIN:VEVENT\r\nUID:w@example.com\r\nDTSTAMP:20260101T000000Z\r\nDTSTART;TZID=W. Europe Standard Time:20260704T200000\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

	cal, err := ParseCalendarWithOptions(strings.NewReader(body), WithVTimezoneResolution(), WithWindowsTimezoneMapping())
	if err != nil {
		t.Fatal(err)
	}
	got, err := cal.Events()[0].GetStartAt()
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 7, 4, 18, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("with Windows mapper: start = %v; want %v (Europe/Berlin summer time)", got.UTC(), want)
	}

	cal, err = ParseCalendarWithOptions(strings.NewReader(body), WithVTimezoneResolution())
	if err != nil {
		t.Fatal(err)
	}
	got, err = cal.Events()[0].GetStartAt()
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 7, 4, 19, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("VTIMEZONE only: start = %v; want %v (fixed +01:00)", got.UTC(), want)
	}
}

// TestWithVTimezoneResolutionRoundTrip checks that resolving does not change
// the stored text and that a serialized calendar resolves the same way again.
func TestWithVTimezoneResolutionRoundTrip(t *testing.T) {
	plain := parseCustomVTimezoneCalendar(t).Serialize()
	cal := parseCustomVTimezoneCalendar(t, WithVTimezoneResolution())
	starts := map[string]time.Time{}
	for _, e := range cal.Events() {
		if s, err := e.GetStartAt(); err == nil {
			starts[e.Id()] = s
		}
	}
	if len(starts) != 8 {
		t.Fatalf("resolved %d events; want 8", len(starts))
	}
	out := cal.Serialize()
	if out != plain {
		t.Fatalf("serialization changed by resolving values:\n%s\nwant:\n%s", out, plain)
	}

	again, err := ParseCalendarWithOptions(strings.NewReader(out), WithVTimezoneResolution())
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	for _, e := range again.Events() {
		want, ok := starts[e.Id()]
		if !ok {
			continue
		}
		got, err := e.GetStartAt()
		if err != nil || !got.Equal(want) {
			t.Errorf("%s after round trip: %v, %v; want %v", e.Id(), got, err, want)
		}
	}

	// Writing a resolved time back keeps the custom TZID.
	summer := starts["berlin-summer@example.com"]
	e := NewEvent("copy@example.com")
	e.SetStartAtInLocation(summer, summer.Location())
	p := e.GetProperty(ComponentPropertyDtStart)
	if got := p.ICalParameters[string(ParameterTzid)]; len(got) != 1 || got[0] != "Custom Berlin" || p.Value != "20260704T200000" {
		t.Errorf("DTSTART written as %v %q; want TZID=Custom Berlin:20260704T200000", got, p.Value)
	}
}

func TestPosixRuleForms(t *testing.T) {
	start := time.Date(1970, 1, 1, 2, 30, 0, 0, time.UTC)
	tests := []struct {
		rrule string
		want  string
	}{
		{"FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU", "M3.5.0/2:30:00"},
		{"FREQ=YEARLY;BYMONTH=11;BYDAY=1SU", "M11.1.0/2:30:00"},
		{"FREQ=YEARLY;BYMONTH=4;BYDAY=4FR", "M4.4.5/2:30:00"},
		{"FREQ=YEARLY;BYMONTH=3;BYDAY=SU;BYMONTHDAY=8,9,10,11,12,13,14", "M3.2.0/2:30:00"},
		{"FREQ=YEARLY;BYMONTH=10;BYDAY=SU;BYMONTHDAY=-7,-6,-5,-4,-3,-2,-1", "M10.5.0/2:30:00"},
		{"FREQ=YEARLY;BYMONTH=3;BYMONTHDAY=22", "J81/2:30:00"},
		{"FREQ=YEARLY", "J1/2:30:00"},
	}
	for _, tt := range tests {
		rule, err := ParseRecurrenceRule(tt.rrule)
		if err != nil {
			t.Fatalf("%s: %v", tt.rrule, err)
		}
		o := vtimezoneObservance{start: start, rule: rule}
		got, err := o.posixRule()
		if err != nil || got != tt.want {
			t.Errorf("%s = %q, %v; want %q", tt.rrule, got, err, tt.want)
		}
	}
	for _, bad := range []string{
		"FREQ=MONTHLY;BYDAY=-1SU",
		"FREQ=YEARLY;INTERVAL=2;BYMONTH=3;BYDAY=-1SU",
		"FREQ=YEARLY;BYMONTH=3,4;BYDAY=-1SU",
		"FREQ=YEARLY;BYMONTH=3;BYDAY=-2SU",
		"FREQ=YEARLY;BYMONTH=3;BYDAY=SU",
		"FREQ=YEARLY;BYMONTH=3;BYDAY=SU;BYMONTHDAY=9,10,11,12,13,14,15",
		"FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29",
		"FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU;BYHOUR=2",
	} {
		rule, err := ParseRecurrenceRule(bad)
		if err != nil {
			continue
		}
		o := vtimezoneObservance{start: start, rule: rule}
		if got, err := o.posixRule(); err == nil {
			t.Errorf("%s = %q; want an error", bad, got)
		}
	}
}

func TestParseUTCOffset(t *testing.T) {
	tests := map[string]int{
		"+0100": 3600, "-0500": -18000, "+0530": 19800, "+013015": 5415, "-03:30": -12600,
	}
	for in, want := range tests {
		if got, ok := parseUTCOffset(in); !ok || got != want {
			t.Errorf("parseUTCOffset(%q) = %d, %v; want %d", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "0100", "+1", "+2500", "+0160", "+01a0"} {
		if _, ok := parseUTCOffset(bad); ok {
			t.Errorf("parseUTCOffset(%q) succeeded; want failure", bad)
		}
	}
}
