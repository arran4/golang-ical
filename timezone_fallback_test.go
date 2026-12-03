package ics

import (
	"strings"
	"testing"
	"time"
)

// These method signatures were public before #107. A variadic replacement
// still allows ordinary calls but changes method values and interface satisfaction.
// Use runtime assertions so all regression tests can run on the unfixed branch.
func TestTimezoneFallbackLegacyGetterSignatures(t *testing.T) {
	type timeGetters interface {
		GetStartAt() (time.Time, error)
		GetEndAt() (time.Time, error)
		GetAllDayStartAt() (time.Time, error)
		GetLastModifiedAt() (time.Time, error)
		GetDtStampTime() (time.Time, error)
	}
	if _, ok := any(&ComponentBase{}).(timeGetters); !ok {
		t.Error("ComponentBase no longer implements the pre-#107 time getter interface")
	}
	if _, ok := any(&VEvent{}).(interface {
		GetAllDayEndAt() (time.Time, error)
		GetAllDayDueAt() (time.Time, error)
	}); !ok {
		t.Error("VEvent no longer implements its pre-#107 all-day getter interface")
	}
	if _, ok := any(&VTodo{}).(interface {
		GetDueAt() (time.Time, error)
	}); !ok {
		t.Error("VTodo no longer implements its pre-#107 due getter interface")
	}
}

const fallbackRegressionCalendar = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//fallback regression//EN\r\n" +
	"BEGIN:VTIMEZONE\r\nTZID:Example/Custom\r\nBEGIN:STANDARD\r\nDTSTART:19700101T000000\r\nTZOFFSETFROM:+0300\r\nTZOFFSETTO:+0300\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n" +
	"BEGIN:VEVENT\r\nUID:floating\r\nDTSTAMP:20240101T000000Z\r\n" +
	"DTSTART:20240115T090000\r\nDTEND:20240115T100000\r\n" +
	"RRULE:FREQ=DAILY;COUNT=4\r\nRDATE:20240116T090000,20240117T090000\r\nEXDATE:20240118T090000\r\n" +
	"END:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:floating\r\nDTSTAMP:20240101T000000Z\r\n" +
	"RECURRENCE-ID:20240115T090000\r\nDTSTART:20240115T110000\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:explicit\r\nDTSTAMP:20240101T000000Z\r\n" +
	"DTSTART;TZID=Example/Custom:20240115T090000\r\nDTEND:20240115T120000Z\r\n" +
	"RDATE;TZID=Example/Custom:20240116T090000\r\nEXDATE;TZID=Example/Custom:20240117T090000\r\n" +
	"END:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:all-day\r\nDTSTAMP:20240101T000000Z\r\n" +
	"DTSTART;VALUE=DATE:20240115\r\nDTEND;VALUE=DATE:20240116\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func checkFallbackRegressionTime(t *testing.T, label string, got time.Time, err error, want time.Time) {
	t.Helper()
	if err != nil {
		t.Errorf("%s: %v", label, err)
		return
	}
	if !got.Equal(want) || got.Location() != want.Location() {
		t.Errorf("%s = %v (%v); want %v (%v)", label, got, got.Location(), want, want.Location())
	}
}

func TestTimezoneFallbackHistoricalDefault(t *testing.T) {
	// Historical library behaviour (not an RFC requirement): project floating
	// DATE-TIME and DATE values into the process-local location by default.
	cal, err := ParseCalendar(strings.NewReader(fallbackRegressionCalendar))
	if err != nil {
		t.Fatal(err)
	}
	events := cal.Events()
	if len(events) != 4 {
		t.Fatalf("got %d events, want 4", len(events))
	}
	got, err := events[0].GetStartAt()
	checkFallbackRegressionTime(t, "default DTSTART", got, err, time.Date(2024, 1, 15, 9, 0, 0, 0, time.Local))
	got, err = events[3].GetAllDayStartAt()
	checkFallbackRegressionTime(t, "default DATE", got, err, time.Date(2024, 1, 15, 0, 0, 0, 0, time.Local))
}

func TestTimezoneFallbackCalendarScope(t *testing.T) {
	// RFC 5545 §§3.3.4, 3.3.5, 3.2.19: floating times have no fixed zone,
	// DATE values are civil dates, and explicit UTC/TZID retain their meaning.
	// The proposed raw location option follows the existing options API's
	// support for raw TimezoneMapper values. It intentionally fails until #99
	// is implemented. A named WithFallbackLocation helper may wrap this option.
	explicit := time.FixedZone("Example/Custom", 3*3600)
	mapper := TimezoneMapper(func(id string) *time.Location {
		if id == explicit.String() {
			return explicit
		}
		return nil
	})
	for _, fallback := range []*time.Location{
		time.FixedZone("user-east", 10*3600),
		time.FixedZone("user-west", -5*3600),
	} {
		t.Run(fallback.String(), func(t *testing.T) {
			cal, err := ParseCalendarWithOptions(strings.NewReader(fallbackRegressionCalendar), fallback, WithTimezoneMapper(mapper))
			if err != nil {
				t.Fatal(err)
			}
			events := cal.Events()
			if len(events) != 4 {
				t.Fatalf("got %d events, want 4", len(events))
			}
			got, err := events[0].GetStartAt()
			checkFallbackRegressionTime(t, "floating DTSTART", got, err, time.Date(2024, 1, 15, 9, 0, 0, 0, fallback))
			got, err = events[0].GetEndAt()
			checkFallbackRegressionTime(t, "floating DTEND", got, err, time.Date(2024, 1, 15, 10, 0, 0, 0, fallback))
			got, err = events[1].GetRecurrenceID()
			checkFallbackRegressionTime(t, "RECURRENCE-ID (RFC 5545 §3.8.4.4)", got, err, time.Date(2024, 1, 15, 9, 0, 0, 0, fallback))
			got, err = events[2].GetStartAt()
			checkFallbackRegressionTime(t, "explicit TZID", got, err, time.Date(2024, 1, 15, 9, 0, 0, 0, explicit))
			got, err = events[2].GetEndAt()
			checkFallbackRegressionTime(t, "explicit UTC", got, err, time.Date(2024, 1, 15, 12, 0, 0, 0, time.UTC))
			got, err = events[3].GetAllDayStartAt()
			checkFallbackRegressionTime(t, "DATE start", got, err, time.Date(2024, 1, 15, 0, 0, 0, 0, fallback))
			got, err = events[3].GetAllDayEndAt()
			checkFallbackRegressionTime(t, "DATE end", got, err, time.Date(2024, 1, 16, 0, 0, 0, 0, fallback))

			// RFC 5545 §§3.8.5.1, 3.8.5.2: recurrence exceptions and
			// inclusions must use the same floating-time interpretation.
			for _, tt := range []struct {
				label string
				read  func() ([]time.Time, error)
				loc   *time.Location
				days  []int
			}{
				{"floating RDATE", events[0].GetRDates, fallback, []int{16, 17}},
				{"floating EXDATE", events[0].GetExDates, fallback, []int{18}},
				{"mapped RDATE", events[2].GetRDates, explicit, []int{16}},
				{"mapped EXDATE", events[2].GetExDates, explicit, []int{17}},
			} {
				t.Run(tt.label, func(t *testing.T) {
					times, err := tt.read()
					if err != nil {
						t.Fatal(err)
					}
					if len(times) != len(tt.days) {
						t.Fatalf("got %d times, want %d", len(times), len(tt.days))
					}
					for i, day := range tt.days {
						checkFallbackRegressionTime(t, tt.label, times[i], nil, time.Date(2024, 1, day, 9, 0, 0, 0, tt.loc))
					}
				})
			}
			// Created and attached events should inherit the calendar policy.
			created := cal.AddEvent("created")
			attached := NewEvent("attached")
			cal.AddVEvent(attached)
			for _, event := range []*VEvent{created, attached} {
				event.SetProperty(ComponentPropertyDtStart, "20240115T090000")
				got, err := event.GetStartAt()
				checkFallbackRegressionTime(t, "added event", got, err, time.Date(2024, 1, 15, 9, 0, 0, 0, fallback))
			}
		})
	}
	// Configuring calendars must not modify process-wide interpretation.
	t.Run("unchanged default", TestTimezoneFallbackHistoricalDefault)
}

func TestTimezoneFallbackUnknownExplicitTZID(t *testing.T) {
	// RFC 5545 §3.2.19: an explicit TZID is a reference, not a floating time.
	// Preserve the historical resolution error rather than silently guessing.
	event := NewEvent("unknown")
	event.SetProperty(ComponentPropertyDtStart, "20240115T090000", WithTZID("Example/NonexistentTimezone"))
	if got, err := event.GetStartAt(); err == nil {
		t.Errorf("unknown explicit TZID unexpectedly resolved to %v", got)
	}
}

func TestTimezoneFallbackNilPerCallDoesNotPanic(t *testing.T) {
	// Regression for #107: a typed nil *time.Location must never reach
	// time.ParseInLocation. If the variadic getter is removed in favour of
	// the original signature, this particular unsafe API is no longer present.
	event := NewEvent("nil-location")
	event.SetProperty(ComponentPropertyDtStart, "20240115T090000")
	if getter, ok := any(event).(interface {
		GetStartAt(...any) (time.Time, error)
	}); ok {
		var loc *time.Location
		defer func() {
			if recovered := recover(); recovered != nil {
				t.Errorf("nil fallback caused panic: %v", recovered)
			}
		}()
		if _, err := getter.GetStartAt(loc); err == nil {
			t.Error("typed nil fallback accepted without an error")
		}
	}
}

func TestTimezoneFallbackPreservesMapperForRecurrence(t *testing.T) {
	// The mapper already applies to recurrence date lists on master.
	// Keep it working through any shared-parser refactor (notably #136).
	loc := time.FixedZone("Example/Custom", 3*3600)
	cal, err := ParseCalendarWithOptions(strings.NewReader(fallbackRegressionCalendar), WithTimezoneMapper(func(id string) *time.Location {
		if id == loc.String() {
			return loc
		}
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	events := cal.Events()
	if len(events) != 4 {
		t.Fatalf("got %d events, want 4", len(events))
	}
	for _, tt := range []struct {
		label string
		read  func() ([]time.Time, error)
		day   int
	}{
		{"RDATE", events[2].GetRDates, 16},
		{"EXDATE", events[2].GetExDates, 17},
	} {
		t.Run(tt.label, func(t *testing.T) {
			values, err := tt.read()
			if err != nil {
				t.Fatal(err)
			}
			if len(values) != 1 {
				t.Fatalf("got %d values, want 1", len(values))
			}
			checkFallbackRegressionTime(t, tt.label, values[0], nil, time.Date(2024, 1, tt.day, 9, 0, 0, 0, loc))
		})
	}
}
