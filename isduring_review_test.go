package ics

import (
	"strings"
	"testing"
	"time"
)

// These tests specify the existing public API and RFC 5545 behavior independently
// of the implementation under review. They are intentionally not skipped.
var _ interface {
	GetStartAt() (time.Time, error)
	GetEndAt() (time.Time, error)
	GetAllDayStartAt() (time.Time, error)
	GetAllDayEndAt() (time.Time, error)
	GetLastModifiedAt() (time.Time, error)
	GetDtStampTime() (time.Time, error)
	SetStartAt(time.Time, ...PropertyParameter)
	SetEndAt(time.Time, ...PropertyParameter)
	SetDuration(time.Duration) error
} = (*VEvent)(nil)

var _ interface {
	GetDueAt() (time.Time, error)
	SetDueAt(time.Time, ...PropertyParameter)
	SetDuration(time.Duration) error
} = (*VTodo)(nil)

func TestTimeSetterCompatibility(t *testing.T) {
	// Preserve the established UTC default even for non-UTC time.Time values.
	// RFC 5545 section 3.3.5 distinguishes absolute and floating DATE-TIME.
	for _, loc := range []*time.Location{time.Local, time.FixedZone("ExampleOffset", 10*60*60)} {
		t.Run(loc.String(), func(t *testing.T) {
			at := time.Date(2024, 10, 15, 13, 0, 0, 0, loc)
			want := at.UTC().Format("20060102T150405Z")
			cal := NewCalendar()
			event := cal.AddEvent("compat")
			todo := NewTodo("compat-todo")
			event.SetStartAt(at)
			event.SetEndAt(at.Add(time.Hour))
			todo.SetDueAt(at)
			for _, tc := range []struct {
				name string
				got  string
				want string
			}{
				{"start", event.GetProperty(ComponentPropertyDtStart).Value, want},
				{"end", event.GetProperty(ComponentPropertyDtEnd).Value, at.Add(time.Hour).UTC().Format("20060102T150405Z")},
				{"due", todo.GetProperty(ComponentPropertyDue).Value, want},
			} {
				t.Run(tc.name, func(t *testing.T) {
					if tc.got != tc.want {
						t.Errorf("value = %q, want legacy UTC %q", tc.got, tc.want)
					}
				})
			}
		})
	}
}

func TestUTCOnlyTimestampSetters(t *testing.T) {
	// RFC 5545 sections 3.8.2.1 and 3.8.7.1-3.8.7.3 require UTC.
	at := time.Date(2024, 10, 15, 13, 0, 0, 0, time.FixedZone("ExampleOffset", 10*60*60))
	cal := NewCalendar()
	event := NewEvent("utc")
	baseEvent := NewEvent("base-modified")
	todo := NewTodo("utc-todo")
	event.SetCreatedTime(at)
	event.SetDtStampTime(at)
	event.SetLastModifiedAt(at)
	baseEvent.SetModifiedAt(at)
	todo.SetCompletedAt(at)
	cal.SetLastModified(at)
	want := at.UTC().Format("20060102T150405Z")
	for _, tc := range []struct {
		name string
		text string
	}{
		{"created", event.Serialize(defaultSerializationOptions())},
		{"stamp", event.Serialize(defaultSerializationOptions())},
		{"modified", event.Serialize(defaultSerializationOptions())},
		{"base-modified", baseEvent.Serialize(defaultSerializationOptions())},
		{"completed", todo.Serialize(defaultSerializationOptions())},
		{"calendar-modified", cal.Serialize()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			property := map[string]string{
				"created": "CREATED", "stamp": "DTSTAMP", "modified": "LAST-MODIFIED",
				"completed": "COMPLETED", "calendar-modified": "LAST-MODIFIED",
				"base-modified": "LAST-MODIFIED",
			}[tc.name]
			if !strings.Contains(tc.text, property+":"+want+"\n") {
				t.Errorf("missing UTC-only %s:%s in %q", property, want, tc.text)
			}
		})
	}
}

func TestDateSetterRFC5545(t *testing.T) {
	// RFC 5545 sections 3.2.19, 3.3.4, 3.8.2.3 and 3.8.2.4:
	// DATE is a calendar date, not a timezone-qualified timestamp.
	for _, loc := range []*time.Location{time.UTC, time.Local, time.FixedZone("ExampleOffset", 10*60*60)} {
		t.Run(loc.String(), func(t *testing.T) {
			at := time.Date(2024, 10, 15, 12, 0, 0, 0, loc)
			event := NewEvent("date")
			todo := NewTodo("date-todo")
			event.SetAllDayStartAt(at)
			event.SetAllDayEndAt(at.AddDate(0, 0, 1))
			todo.SetAllDayDueAt(at)
			for _, tc := range []struct {
				name string
				prop *IANAProperty
				want string
			}{
				{"start", event.GetProperty(ComponentPropertyDtStart), "20241015"},
				{"end", event.GetProperty(ComponentPropertyDtEnd), "20241016"},
				{"due", todo.GetProperty(ComponentPropertyDue), "20241015"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					if tc.prop == nil {
						t.Fatal("missing property")
					}
					if tc.prop.Value != tc.want {
						t.Errorf("DATE value = %q, want %q", tc.prop.Value, tc.want)
					}
					if v := tc.prop.ICalParameters["VALUE"]; len(v) != 1 || v[0] != "DATE" {
						t.Errorf("VALUE = %v, want DATE", v)
					}
					if _, ok := tc.prop.ICalParameters["TZID"]; ok {
						t.Error("DATE must not have TZID")
					}
				})
			}
		})
	}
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
		{"PT0S", Duration{Positive: true}},
		{"PT2H", Duration{Positive: true, Duration: 2 * time.Hour}},
		{"+P1DT2H", Duration{Positive: true, Days: 1, Duration: 2 * time.Hour}},
		{"-PT15M", Duration{Positive: false, Duration: 15 * time.Minute}},
		{"P2W", Duration{Positive: true, Days: 14}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := ParseDuration(tc.input)
			if err != nil || got == nil || *got != tc.want {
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

func reviewEvent(t *testing.T, properties string, ops ...any) *VEvent {
	t.Helper()
	input := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:review\r\nBEGIN:VEVENT\r\nUID:review\r\nDTSTAMP:20241001T000000Z\r\n" +
		properties + "END:VEVENT\r\nEND:VCALENDAR\r\n"
	cal, err := ParseCalendarWithOptions(strings.NewReader(input), ops...)
	if err != nil {
		t.Fatal(err)
	}
	if len(cal.Events()) != 1 {
		t.Fatal("expected one event")
	}
	return cal.Events()[0]
}

func TestIsDuringRFC5545Boundaries(t *testing.T) {
	// RFC 5545 section 3.6.1: DTSTART inclusive, DTEND exclusive.
	start := time.Date(2024, 10, 15, 9, 0, 0, 0, time.UTC)
	end := start.Add(8 * time.Hour)
	for _, properties := range []string{
		"DTSTART:20241015T090000Z\r\nDTEND:20241015T170000Z\r\n",
		"DTSTART:20241015T090000Z\r\nDURATION:PT8H\r\n",
	} {
		event := reviewEvent(t, properties)
		for _, tc := range []struct {
			name  string
			point time.Time
			want  bool
		}{
			{"before", start.Add(-time.Nanosecond), false},
			{"start", start, true},
			{"last-instant", end.Add(-time.Nanosecond), true},
			{"end", end, false},
			{"after", end.Add(time.Nanosecond), false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got, err := event.IsDuring(tc.point)
				if err != nil || got != tc.want {
					t.Errorf("IsDuring(%v) = %v, %v; want %v", tc.point, got, err, tc.want)
				}
			})
		}
	}
}

func TestIsDuringDateEventsRFC5545(t *testing.T) {
	// RFC 5545 section 3.6.1: a DATE DTSTART alone implies one day;
	// an explicit DATE DTEND is exclusive, including across DST.
	start := time.Date(2024, 10, 15, 0, 0, 0, 0, time.Local)
	end := start.AddDate(0, 0, 1)
	for _, tc := range []struct {
		name  string
		props string
	}{
		{"explicit", "DTSTART;VALUE=DATE:20241015\r\nDTEND;VALUE=DATE:20241016\r\n"},
		{"implicit", "DTSTART;VALUE=DATE:20241015\r\n"},
		{"duration", "DTSTART;VALUE=DATE:20241015\r\nDURATION:P1D\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			event := reviewEvent(t, tc.props)
			for _, p := range []struct {
				name  string
				point time.Time
				want  bool
			}{
				{"before", start.Add(-time.Nanosecond), false},
				{"midnight", start, true},
				{"last-instant", end.Add(-time.Nanosecond), true},
				{"next-midnight", end, false},
			} {
				t.Run(p.name, func(t *testing.T) {
					got, err := event.IsDuring(p.point)
					if err != nil || got != p.want {
						t.Errorf("IsDuring(%v) = %v, %v; want %v", p.point, got, err, p.want)
					}
				})
			}
		})
	}
}

func TestIsDuringImplicitTimedEnd(t *testing.T) {
	// RFC 5545 section 3.6.1: a DATE-TIME DTSTART with no end or
	// duration ends at its start. The default half-open interval is empty.
	event := reviewEvent(t, "DTSTART:20241015T090000Z\r\n")
	start := time.Date(2024, 10, 15, 9, 0, 0, 0, time.UTC)
	for _, p := range []time.Time{start.Add(-time.Nanosecond), start, start.Add(time.Nanosecond)} {
		if got, err := event.IsDuring(p); err != nil || got {
			t.Errorf("IsDuring(%v) = %v, %v; want false, nil", p, got, err)
		}
	}
}

func TestIsDuringInvalidEventIntervals(t *testing.T) {
	// RFC 5545 sections 3.6.1, 3.8.2.2 and 3.8.2.5.
	// Parsing may remain permissive, but interpreting an invalid interval
	// must not silently authorize a time or report a valid empty interval.
	for _, tc := range []struct {
		name  string
		props string
	}{
		{"end-and-duration", "DTSTART:20241015T090000Z\r\nDTEND:20241015T170000Z\r\nDURATION:PT1H\r\n"},
		{"end-without-start", "DTEND:20241015T170000Z\r\nDURATION:PT1H\r\n"},
		{"reversed", "DTSTART:20241015T170000Z\r\nDTEND:20241015T090000Z\r\n"},
		{"equal-explicit", "DTSTART:20241015T090000Z\r\nDTEND:20241015T090000Z\r\n"},
		{"mixed-types", "DTSTART;VALUE=DATE:20241015\r\nDTEND:20241015T170000Z\r\n"},
		{"negative", "DTSTART:20241015T090000Z\r\nDURATION:-PT1H\r\n"},
		{"zero-duration", "DTSTART:20241015T090000Z\r\nDURATION:PT0S\r\n"},
		{"multiple-durations", "DTSTART:20241015T090000Z\r\nDURATION:PT1H,PT2H\r\n"},
		{"date-hour-duration", "DTSTART;VALUE=DATE:20241015\r\nDURATION:PT1H\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			event := reviewEvent(t, tc.props)
			point := time.Date(2024, 10, 15, 9, 30, 0, 0, time.UTC)
			if got, err := event.IsDuring(point); err == nil || got {
				t.Errorf("IsDuring = %v, %v; want false and an error", got, err)
			}
		})
	}
}

func TestIsDuringDurationAcrossDST(t *testing.T) {
	// RFC 5545 section 3.3.6: apply days before hours.
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	event := reviewEvent(t, "DTSTART;TZID=America/New_York:20240309T013000\r\nDURATION:P1DT2H\r\n")
	// The correct end is 04:30 EDT, not 03:30 EDT.
	for _, tc := range []struct {
		point time.Time
		want  bool
	}{
		{time.Date(2024, 3, 10, 4, 0, 0, 0, loc), true},
		{time.Date(2024, 3, 10, 4, 30, 0, 0, loc), false},
	} {
		got, err := event.IsDuring(tc.point)
		if err != nil || got != tc.want {
			t.Errorf("IsDuring(%v) = %v, %v; want %v", tc.point, got, err, tc.want)
		}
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

func TestIsDuringRecurrenceNotSilentlyIgnored(t *testing.T) {
	// RFC 5545 section 3.8.5 defines the recurrence set. Until recurrence
	// evaluation is implemented, an explicit unsupported error is acceptable.
	// A successful result must not silently ignore inclusions or exclusions.
	for _, tc := range []struct {
		name  string
		props string
		point time.Time
		want  bool
	}{
		{"rule", "RRULE:FREQ=DAILY;COUNT=2\r\n", time.Date(2024, 10, 16, 9, 30, 0, 0, time.UTC), true},
		{"rdate", "RDATE:20241016T090000Z\r\n", time.Date(2024, 10, 16, 9, 30, 0, 0, time.UTC), true},
		{"exdate", "EXDATE:20241015T090000Z\r\n", time.Date(2024, 10, 15, 9, 30, 0, 0, time.UTC), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			event := reviewEvent(t, "DTSTART:20241015T090000Z\r\nDTEND:20241015T100000Z\r\n"+tc.props)
			got, err := event.IsDuring(tc.point)
			if (err != nil && got) || (err == nil && got != tc.want) {
				t.Errorf("IsDuring = %v, %v; want %v or false with an explicit error", got, err, tc.want)
			}
		})
	}
}
