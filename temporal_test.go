package ics

import (
	_ "embed"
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

// These method signatures were public before #107. A variadic replacement
// still allows ordinary calls but changes method values and interface satisfaction.
// Keep the historical method sets available to callers.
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

//go:embed testdata/timezone_fallback.ics
var fallbackRegressionCalendar string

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

func TestDateWithoutMidnight(t *testing.T) {
	for _, tt := range []struct {
		zone string
		date CivilDate
		want string
	}{
		{"America/Santiago", CivilDate{2024, 9, 8}, "2024-09-08T01:00:00-03:00"},
		{"America/Havana", CivilDate{2024, 3, 10}, "2024-03-10T01:00:00-04:00"},
		{"Asia/Beirut", CivilDate{2024, 3, 31}, "2024-03-31T01:00:00+03:00"},
		{"America/Havana", CivilDate{2024, 11, 3}, "2024-11-03T00:00:00-04:00"}, // midnight occurs twice
		{"Europe/Berlin", CivilDate{2024, 3, 31}, "2024-03-31T00:00:00+01:00"},
	} {
		t.Run(tt.zone+" "+tt.date.String(), func(t *testing.T) {
			loc, err := time.LoadLocation(tt.zone)
			require.NoError(t, err)
			event := NewEvent("date")
			event.SetProperty(ComponentPropertyDtStart, tt.date.String(), WithValue("DATE"))
			for name, get := range map[string]func(...any) (time.Time, error){
				"GetStartAt":       event.GetStartAtWithOptions,
				"GetAllDayStartAt": event.GetAllDayStartAtWithOptions,
				"ResolveTime":      tt.date.ResolveTime,
			} {
				got, err := get(loc)
				require.NoError(t, err)
				assert.Equal(t, tt.want, got.Format(time.RFC3339), name)
			}
		})
	}
}

func TestCivilDateNormalizedBeforeSkippedMidnight(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Beirut")
	require.NoError(t, err)
	for _, date := range []CivilDate{{2024, 3, 31}, {2024, 4, 0}, {2024, 2, 60}} {
		got, err := date.ResolveTime(loc)
		require.NoError(t, err)
		assert.Equal(t, "2024-03-31T01:00:00+03:00", got.Format(time.RFC3339), "%v", date)
	}
}
