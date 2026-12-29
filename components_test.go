package ics

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetDuration(t *testing.T) {
	date, _ := time.Parse(time.RFC822, time.RFC822)
	duration := time.Duration(float64(time.Hour) * 2)

	testCases := []struct {
		name   string
		start  time.Time
		end    time.Time
		output string
	}{
		{
			name:  "test set duration - start",
			start: date,
			output: `BEGIN:VEVENT
UID:test-duration
DTSTART:20060102T150400Z
DTEND:20060102T170400Z
END:VEVENT
`,
		},
		{
			name: "test set duration - end",
			end:  date,
			output: `BEGIN:VEVENT
UID:test-duration
DTEND:20060102T150400Z
DTSTART:20060102T130400Z
END:VEVENT
`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			e := NewEvent("test-duration")
			if !tc.start.IsZero() {
				e.SetStartAt(tc.start)
			}
			if !tc.end.IsZero() {
				e.SetEndAt(tc.end)
			}
			err := e.SetDuration(duration)

			// we're not testing for encoding here so lets make the actual output line breaks == expected line breaks
			text := strings.ReplaceAll(e.Serialize(defaultSerializationOptions()), "\r\n", "\n")

			assert.Equal(t, tc.output, text)
			assert.Equal(t, nil, err)
		})
	}
}

func TestSetGeo(t *testing.T) {
	testCases := []struct {
		name     string
		lat      interface{}
		lng      interface{}
		expected string
	}{
		{
			name:     "float",
			lat:      1.23,
			lng:      4.56,
			expected: "1.23;4.56",
		},
		{
			name:     "int",
			lat:      1,
			lng:      2,
			expected: "1;2",
		},
		{
			name:     "string",
			lat:      "1.234",
			lng:      "4.567",
			expected: "1.234;4.567",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			e := NewEvent("test-geo")

			switch lat := tc.lat.(type) {
			case float64:
				SetGeo(e, lat, tc.lng.(float64))
			case int:
				SetGeo(e, lat, tc.lng.(int))
			case string:
				SetGeo(e, lat, tc.lng.(string))
			}

			prop := e.GetProperty(ComponentPropertyGeo)
			assert.NotNil(t, prop)
			assert.Equal(t, tc.expected, prop.Value)
		})
	}

	t.Run("legacy", func(t *testing.T) {
		e := NewEvent("test-geo-legacy")
		e.SetGeo(1.23, 4.56)
		prop := e.GetProperty(ComponentPropertyGeo)
		assert.NotNil(t, prop)
		assert.Equal(t, "1.23;4.56", prop.Value)
	})
}

func TestSetAllDay(t *testing.T) {
	date, _ := time.Parse(time.RFC822, time.RFC822)

	testCases := []struct {
		name     string
		start    time.Time
		end      time.Time
		duration time.Duration
		output   string
	}{
		{
			name:  "test set all day - start",
			start: date,
			output: `BEGIN:VEVENT
UID:test-allday
DTSTART;VALUE=DATE:20060102
END:VEVENT
`,
		},
		{
			name: "test set all day - end",
			end:  date,
			output: `BEGIN:VEVENT
UID:test-allday
DTEND;VALUE=DATE:20060102
END:VEVENT
`,
		},
		{
			name:     "test set all day - duration",
			start:    date,
			duration: time.Hour * 24,
			output: `BEGIN:VEVENT
UID:test-allday
DTSTART;VALUE=DATE:20060102
DTEND;VALUE=DATE:20060103
END:VEVENT
`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			e := NewEvent("test-allday")
			if !tc.start.IsZero() {
				e.SetAllDayStartAt(tc.start)
			}
			if !tc.end.IsZero() {
				e.SetAllDayEndAt(tc.end)
			}
			if tc.duration != 0 {
				err := e.SetDuration(tc.duration)
				assert.NoError(t, err)
			}

			text := strings.ReplaceAll(e.Serialize(defaultSerializationOptions()), "\r\n", "\n")

			assert.Equal(t, tc.output, text)
		})
	}
}

func TestGetLastModifiedAt(t *testing.T) {
	e := NewEvent("test-last-modified")
	lastModified := time.Unix(123456789, 0)
	e.SetLastModifiedAt(lastModified)
	got, err := e.GetLastModifiedAt()
	if err != nil {
		t.Fatalf("e.GetLastModifiedAt: %v", err)
	}

	if !got.Equal(lastModified) {
		t.Errorf("got last modified = %q, want %q", got, lastModified)
	}
}

func TestSetMailtoPrefix(t *testing.T) {
	e := NewEvent("test-set-organizer")

	e.SetOrganizer("org1@provider.com")
	if !strings.Contains(e.Serialize(defaultSerializationOptions()), "ORGANIZER:mailto:org1@provider.com") {
		t.Errorf("expected single mailto: prefix for email org1")
	}

	e.SetOrganizer("mailto:org2@provider.com")
	if !strings.Contains(e.Serialize(defaultSerializationOptions()), "ORGANIZER:mailto:org2@provider.com") {
		t.Errorf("expected single mailto: prefix for email org2")
	}

	e.AddAttendee("att1@provider.com")
	if !strings.Contains(e.Serialize(defaultSerializationOptions()), "ATTENDEE:mailto:att1@provider.com") {
		t.Errorf("expected single mailto: prefix for email att1")
	}

	e.AddAttendee("mailto:att2@provider.com")
	if !strings.Contains(e.Serialize(defaultSerializationOptions()), "ATTENDEE:mailto:att2@provider.com") {
		t.Errorf("expected single mailto: prefix for email att2")
	}

	e.SetOrganizer("MAILTO:org3@provider.com")
	if !strings.Contains(e.Serialize(defaultSerializationOptions()), "ORGANIZER:MAILTO:org3@provider.com") {
		t.Errorf("expected single mailto: prefix for email org3")
	}

	e.SetOrganizer("Mailto:org4@provider.com")
	if !strings.Contains(e.Serialize(defaultSerializationOptions()), "ORGANIZER:Mailto:org4@provider.com") {
		t.Errorf("expected single mailto: prefix for email org4")
	}

	e.AddAttendee("MAILTO:att3@provider.com")
	if !strings.Contains(e.Serialize(defaultSerializationOptions()), "ATTENDEE:MAILTO:att3@provider.com") {
		t.Errorf("expected single mailto: prefix for email att3")
	}

	e.AddAttendee("Mailto:att4@provider.com")
	if !strings.Contains(e.Serialize(defaultSerializationOptions()), "ATTENDEE:Mailto:att4@provider.com") {
		t.Errorf("expected single mailto: prefix for email att4")
	}
}

func TestAttendeeEmail(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
		want  string
	}{
		{name: "lower case scheme", value: "mailto:a@example.com", want: "a@example.com"},
		{name: "upper case scheme", value: "MAILTO:a@example.com", want: "a@example.com"},
		{name: "mixed case scheme", value: "Mailto:a@example.com", want: "a@example.com"},
		{name: "no scheme", value: "a@example.com", want: "a@example.com"},
		{name: "scheme only", value: "mailto:", want: ""},
		{name: "value shorter than scheme", value: "mail", want: "mail"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := NewEvent("test-attendee-email")
			e.AddProperty(ComponentPropertyAttendee, tc.value)
			attendees := e.Attendees()
			if assert.Len(t, attendees, 1) {
				assert.Equal(t, tc.want, attendees[0].Email())
			}
		})
	}
}

func TestRemoveProperty(t *testing.T) {
	testCases := []struct {
		name   string
		output string
	}{
		{
			name: "test RemoveProperty - start",
			output: `BEGIN:VTODO
UID:test-removeproperty
X-TEST:42
END:VTODO
`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			e := NewTodo("test-removeproperty")
			e.AddProperty("X-TEST", "42")
			e.AddProperty("X-TESTREMOVE", "FOO")
			e.AddProperty("X-TESTREMOVE", "BAR")
			e.RemoveProperty("X-TESTREMOVE")

			// adjust to expected linebreaks, since we're not testing the encoding
			text := strings.ReplaceAll(e.Serialize(defaultSerializationOptions()), "\r\n", "\n")

			assert.Equal(t, tc.output, text)
		})
	}
}

func TestRemovePropertyByValue(t *testing.T) {
	for _, tc := range []struct {
		name    string
		value   string
		removed []int
		kept    []int
	}{
		{"matching attendees", "mailto:a@x", []int{1, 3}, []int{0, 2, 4}},
		{"other property value", "u", nil, []int{0, 1, 2, 3, 4}},
		{"missing value", "mailto:missing@x", nil, []int{0, 1, 2, 3, 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cal := NewCalendar()
			e := cal.AddEvent("u")
			e.AddAttendee("a@x", WithCN("First"))
			e.AddAttendee("b@x", WithCN("Second"))
			e.AddAttendee("a@x", WithCN("Duplicate"))
			e.SetSummary("mailto:a@x")

			var wantRemoved, wantKept []IANAProperty
			for _, i := range tc.removed {
				wantRemoved = append(wantRemoved, e.Properties[i])
			}
			for _, i := range tc.kept {
				wantKept = append(wantKept, e.Properties[i])
			}

			removed := e.RemovePropertyByValue(ComponentPropertyAttendee, tc.value)

			assert.Equal(t, wantRemoved, removed)
			assert.Equal(t, wantKept, e.Properties)
			parsed, err := ParseCalendar(strings.NewReader(cal.Serialize()))
			if assert.NoError(t, err) && assert.Len(t, parsed.Events(), 1) {
				assert.Equal(t, cal.Serialize(), parsed.Serialize())
			}
		})
	}
}

func TestRemovePropertyByFunc(t *testing.T) {
	for _, tc := range []struct {
		name     string
		property ComponentProperty
		remove   func(IANAProperty) bool
		removed  []int
		kept     []int
		visited  []int
	}{
		{
			name: "matching parameter", property: ComponentPropertyAttendee,
			remove:  func(p IANAProperty) bool { return p.ICalParameters["CN"][0] == "Remove" },
			removed: []int{2}, kept: []int{0, 1, 3}, visited: []int{1, 2},
		},
		{
			name: "no predicate matches", property: ComponentPropertyAttendee,
			remove: func(IANAProperty) bool { return false },
			kept:   []int{0, 1, 2, 3}, visited: []int{1, 2},
		},
		{
			name: "all predicate matches", property: ComponentPropertyAttendee,
			remove:  func(IANAProperty) bool { return true },
			removed: []int{1, 2}, kept: []int{0, 3}, visited: []int{1, 2},
		},
		{
			name: "missing property", property: ComponentPropertyComment,
			remove: func(IANAProperty) bool { return true },
			kept:   []int{0, 1, 2, 3},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := NewEvent("u")
			e.AddAttendee("a@x", WithCN("Keep"))
			e.AddAttendee("a@x", WithCN("Remove"))
			e.SetSummary("s")

			var wantRemoved, wantKept, wantVisited []IANAProperty
			for _, i := range tc.removed {
				wantRemoved = append(wantRemoved, e.Properties[i])
			}
			for _, i := range tc.kept {
				wantKept = append(wantKept, e.Properties[i])
			}
			for _, i := range tc.visited {
				wantVisited = append(wantVisited, e.Properties[i])
			}

			var visited []IANAProperty
			removed := e.RemovePropertyByFunc(tc.property, func(p IANAProperty) bool {
				visited = append(visited, p)
				if !assert.Equal(t, string(tc.property), p.IANAToken) {
					return false
				}
				return tc.remove(p)
			})

			assert.Equal(t, wantRemoved, removed)
			assert.Equal(t, wantKept, e.Properties)
			assert.Equal(t, wantVisited, visited)
		})
	}
}

// Helper function to create a *time.Time from a string
func MustNewTime(value string) *time.Time {
	t, err := time.ParseInLocation(time.RFC3339, value, time.UTC)
	if err != nil {
		return nil
	}
	return &t
}

func TestIsDuring(t *testing.T) {
	tests := []struct {
		name           string
		startTime      *time.Time
		endTime        *time.Time
		duration       string
		pointInTime    time.Time
		expectedResult bool
		expectedError  error
		allDayStart    bool
		allDayEnd      bool
	}{
		{
			name:           "Valid start and end time",
			startTime:      MustNewTime("2024-10-15T09:00:00Z"),
			endTime:        MustNewTime("2024-10-15T17:00:00Z"),
			pointInTime:    time.Date(2024, 10, 15, 10, 0, 0, 0, time.UTC),
			expectedResult: true,
			expectedError:  nil,
		},
		{
			name:           "Valid start time, no end, duration inside interval",
			startTime:      MustNewTime("2024-10-15T09:00:00Z"),
			duration:       "PT2H",
			pointInTime:    time.Date(2024, 10, 15, 10, 30, 0, 0, time.UTC),
			expectedResult: true,
			expectedError:  nil,
		},
		{
			name:           "Valid start time, no end, duration exclusive boundary",
			startTime:      MustNewTime("2024-10-15T09:00:00Z"),
			duration:       "PT2H",
			pointInTime:    time.Date(2024, 10, 15, 11, 0, 0, 0, time.UTC),
			expectedResult: false,
			expectedError:  nil,
		},
		{
			name:           "No start or end time",
			pointInTime:    time.Date(2024, 10, 15, 10, 0, 0, 0, time.UTC),
			expectedResult: false,
			expectedError:  ErrStartAndEndDateNotDefined,
		},
		{
			name:           "All-day event",
			startTime:      MustNewTime("2024-10-15T00:00:00Z"),
			endTime:        MustNewTime("2024-10-16T00:00:00Z"),
			pointInTime:    time.Date(2024, 10, 15, 12, 0, 0, 0, time.UTC),
			expectedResult: true,
			expectedError:  nil,
			allDayStart:    true,
			allDayEnd:      true,
		},
		{
			name:           "Point outside event duration",
			startTime:      MustNewTime("2024-10-15T09:00:00Z"),
			endTime:        MustNewTime("2024-10-15T17:00:00Z"),
			pointInTime:    time.Date(2024, 10, 15, 18, 0, 0, 0, time.UTC),
			expectedResult: false,
			expectedError:  nil,
		},
		{
			name:           "Mixed DATE start and DATE-TIME end rejected",
			startTime:      MustNewTime("2024-10-15T00:00:00Z"),
			endTime:        MustNewTime("2024-10-15T17:00:00Z"),
			pointInTime:    time.Date(2024, 10, 15, 12, 0, 0, 0, time.UTC),
			expectedResult: false,
			expectedError:  ErrInvalidEventInterval,
			allDayStart:    true,
		},
		{
			name:           "Duration 1 day, point within event",
			startTime:      MustNewTime("2024-10-15T09:00:00Z"),
			duration:       "P1D",
			pointInTime:    time.Date(2024, 10, 15, 10, 0, 0, 0, time.UTC),
			expectedResult: true,
			expectedError:  nil,
		},
		{
			name:           "Duration 2 hours, point before event",
			startTime:      MustNewTime("2024-10-15T09:00:00Z"),
			duration:       "PT2H",
			pointInTime:    time.Date(2024, 10, 15, 8, 0, 0, 0, time.UTC),
			expectedResult: false,
			expectedError:  nil,
		},
		{
			name:           "Duration 2 hours, point after event",
			startTime:      MustNewTime("2024-10-15T09:00:00Z"),
			duration:       "PT2H",
			pointInTime:    time.Date(2024, 10, 15, 12, 0, 0, 0, time.UTC),
			expectedResult: false,
			expectedError:  nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := NewEvent("test-isduring")
			if tt.startTime != nil {
				if tt.allDayStart {
					e.SetAllDayStartAt(*tt.startTime)
				} else {
					e.SetStartAt(*tt.startTime)
				}
			}
			if tt.endTime != nil {
				if tt.allDayEnd {
					e.SetAllDayEndAt(*tt.endTime)
				} else {
					e.SetEndAt(*tt.endTime)
				}
			}
			if tt.duration != "" {
				err := e.SetDurationStr(tt.duration)
				if err != nil {
					t.Fatalf("Duration parse failed: %s", err)
				}
			}
			result, err := e.IsDuring(tt.pointInTime, time.UTC)

			if err != nil || tt.expectedError != nil {
				if !errors.Is(err, tt.expectedError) {
					t.Fatalf("expected error: %v, got: %v", tt.expectedError, err)
				}
			}

			if result != tt.expectedResult {
				t.Errorf("expected result: %v, got: %v", tt.expectedResult, result)
			}
		})
	}
}

func TestParseDurationRFCExamples(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []Duration
		wantErr  bool
	}{
		{
			name:     "days hours minutes seconds",
			input:    "P15DT5H0M20S",
			expected: []Duration{{Days: 15, Clock: 5*time.Hour + 20*time.Second}},
		},
		{
			name:     "weeks",
			input:    "P7W",
			expected: []Duration{{Days: 7 * 7}},
		},
		{
			name:     "negative duration",
			input:    "-P1DT3H",
			expected: []Duration{{Days: -1, Clock: -3 * time.Hour}},
		},
		{
			name:    "missing designator",
			input:   "15DT5H0M20S",
			wantErr: true,
		},
		{
			name:    "random string",
			input:   "INVALID",
			wantErr: true,
		},
		{
			name:     "comma separated list",
			input:    "P1DT5H,P2DT3H",
			expected: []Duration{{Days: 1, Clock: 5 * time.Hour}, {Days: 2, Clock: 3 * time.Hour}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.wantErr {
				got, err := ParseDuration(tt.input)
				require.Error(t, err)
				assert.Equal(t, Duration{}, got)
				return
			}

			if strings.Contains(tt.input, ",") {
				got, err := ParseDurations(tt.input)
				require.NoError(t, err)
				assert.Equal(t, tt.expected, got)
				return
			}

			got, err := ParseDuration(tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.expected[0], got)
		})
	}
}

func TestParseDurationRejectsInvalidRFCForms(t *testing.T) {
	tests := []struct {
		input  string
		wantIs error
	}{
		{input: "", wantIs: ErrorInvalidICalDurationMissingDesignator},
		{input: "1H", wantIs: ErrorInvalidICalDurationMissingDesignator},
		{input: "P", wantIs: ErrorInvalidICalDurationMissingDesignator},
		{input: "PT", wantIs: ErrorInvalidICalDurationMissingTimeComponent},
		{input: "P1H", wantIs: ErrorInvalidICalDurationHoursRequireTimeSection},
		{input: "P1M", wantIs: ErrorInvalidICalDurationMinutesRequireTimeSection},
		{input: "P1W2D", wantIs: ErrorInvalidICalDurationWeeksOnlyComponent},
		{input: "P1DT2H3M4S5", wantIs: ErrorInvalidICalDurationMissingUnit},
		{input: "P1D2H", wantIs: ErrorInvalidICalDurationHoursRequireTimeSection},
		{input: "PT1D", wantIs: ErrorInvalidICalDurationUnknownUnit},
		{input: "PT1H2D", wantIs: ErrorInvalidICalDurationUnknownUnit},
		{input: "PT30M1H", wantIs: ErrorInvalidICalDurationDuplicateOrOutOfOrderHoursComponent},
		{input: "PT1H2M3H", wantIs: ErrorInvalidICalDurationDuplicateOrOutOfOrderHoursComponent},
		{input: "PT1S30M", wantIs: ErrorInvalidICalDurationDuplicateOrOutOfOrderMinutesComponent},
		{input: "PX1D", wantIs: ErrorInvalidICalDurationExpectedDigits},
		{input: "P1WT1H", wantIs: ErrorInvalidICalDurationWeeksOnlyComponent},
		{input: "PTX1H", wantIs: ErrorInvalidICalDurationExpectedDigits},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			_, err := ParseDuration(tt.input)
			require.Error(t, err)
			if tt.wantIs != nil {
				assert.True(t, errors.Is(err, tt.wantIs), "expected %v to wrap %v", err, tt.wantIs)
			}
		})
	}
}

func TestParseDurationAsTimeDuration(t *testing.T) {
	got, err := ParseDurationAsTimeDuration("P15DT5H0M20S")
	require.NoError(t, err)
	assert.Equal(t, 15*24*time.Hour+5*time.Hour+20*time.Second, got)
}

func TestICalDurationAddTo(t *testing.T) {
	start := time.Date(2026, 5, 16, 9, 0, 0, 0, time.UTC)
	dur := Duration{Days: -1, Clock: -3 * time.Hour}

	got := dur.AddTo(start)
	want := start.AddDate(0, 0, -1).Add(-3 * time.Hour)
	assert.True(t, want.Equal(got))
}

func TestParseMultiTimeValueShapes(t *testing.T) {
	start := time.Date(2023, 1, 19, 16, 30, 0, 0, time.UTC)
	end := time.Date(2023, 1, 19, 18, 0, 0, 0, time.UTC)

	t.Run("date time", func(t *testing.T) {
		value, err := parseRecurrenceDateValue("20230119T163000Z", nil)
		require.NoError(t, err)

		single, ok := value.(DateTimeOccurrence)
		require.True(t, ok)
		gotStart, err := single.StartTime()
		require.NoError(t, err)
		assert.True(t, gotStart.Equal(start))
		assert.False(t, single.AllDay())
		_, isPeriod := value.(PeriodValue)
		assert.False(t, isPeriod)
	})

	t.Run("date time period", func(t *testing.T) {
		value, err := parseRecurrenceDateValue("20230119T163000Z/20230119T180000Z", nil)
		require.NoError(t, err)

		period, ok := value.(ExplicitPeriod)
		require.True(t, ok)
		gotStart, err := period.StartTime()
		require.NoError(t, err)
		assert.True(t, gotStart.Equal(start))
		assert.False(t, period.AllDay())
		gotEnd, err := period.EndTime()
		require.NoError(t, err)
		assert.True(t, gotEnd.Equal(end))
	})

	t.Run("date duration", func(t *testing.T) {
		value, err := parseRecurrenceDateValue("20230119T163000Z/PT1H30M", nil)
		require.NoError(t, err)

		period, ok := value.(DurationPeriod)
		require.True(t, ok)
		gotStart, err := period.StartTime()
		require.NoError(t, err)
		assert.True(t, gotStart.Equal(start))
		assert.False(t, period.AllDay())
		gotEnd, err := period.EndTime()
		require.NoError(t, err)
		assert.True(t, gotEnd.Equal(end))
		assert.Equal(t, time.Hour+30*time.Minute, period.Duration.TimeDuration())
	})

	t.Run("all day date", func(t *testing.T) {
		value, err := parseRecurrenceDateValue("20230119", map[string][]string{"VALUE": []string{"DATE"}}, ParseAllDay(true))
		require.NoError(t, err)

		single, ok := value.(DateOccurrence)
		require.True(t, ok)
		got, err := single.StartTime()
		require.NoError(t, err)
		assert.True(t, single.AllDay())
		assert.Equal(t, 2023, got.Year())
		assert.Equal(t, time.January, got.Month())
		assert.Equal(t, 19, got.Day())
		assert.Equal(t, 0, got.Hour())
		assert.Equal(t, 0, got.Minute())
		assert.Equal(t, 0, got.Second())
	})
}

func TestParseMultiTimeValueRejectsInvalidPeriods(t *testing.T) {
	tests := []string{
		"/20230119T180000Z",
		"20230119T163000Z/",
		"20230119T163000Z/BOGUS",
		"BOGUS",
	}

	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			_, err := parseRecurrenceDateValue(input, nil)
			require.Error(t, err)
		})
	}
}

func TestParseTimeValue(t *testing.T) {
	t.Run("timestamp utc", func(t *testing.T) {
		got, err := parseTimeValue("20230119T163000Z", nil, false)
		require.NoError(t, err)
		assert.True(t, got.Equal(time.Date(2023, 1, 19, 16, 30, 0, 0, time.UTC)))
	})

	t.Run("all day date", func(t *testing.T) {
		got, err := parseTimeValue("20230119", map[string][]string{"TZID": []string{"UTC"}}, true)
		require.NoError(t, err)
		assert.Equal(t, 2023, got.Year())
		assert.Equal(t, time.January, got.Month())
		assert.Equal(t, 19, got.Day())
		assert.Equal(t, 0, got.Hour())
	})

	t.Run("timestamp with tzid", func(t *testing.T) {
		got, err := parseTimeValue("20230119T163000", map[string][]string{"TZID": []string{"UTC"}}, false)
		require.NoError(t, err)
		assert.True(t, got.Equal(time.Date(2023, 1, 19, 16, 30, 0, 0, time.UTC)))
	})
}

func TestGetRDateValues(t *testing.T) {
	event := NewEvent("test-rdate-values")
	event.AddRdate("20240101T000000Z,20240102T030000Z/PT2H")

	values, err := event.GetRDateValues(time.UTC)
	require.NoError(t, err)
	require.Len(t, values, 2)

	first, ok := values[0].(DateTimeOccurrence)
	require.True(t, ok)
	firstStart, err := first.StartTime()
	require.NoError(t, err)
	assert.True(t, firstStart.Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)))
	assert.False(t, first.AllDay())

	second, ok := values[1].(DurationPeriod)
	require.True(t, ok)
	secondStart, err := second.StartTime()
	require.NoError(t, err)
	assert.True(t, secondStart.Equal(time.Date(2024, 1, 2, 3, 0, 0, 0, time.UTC)))
	assert.False(t, second.AllDay())
	end, err := second.EndTime()
	require.NoError(t, err)
	assert.True(t, end.Equal(time.Date(2024, 1, 2, 5, 0, 0, 0, time.UTC)))

	dates, err := event.GetRDates()
	require.NoError(t, err)
	require.Len(t, dates, 2)
	assert.True(t, dates[0].Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)))
	assert.True(t, dates[1].Equal(time.Date(2024, 1, 2, 3, 0, 0, 0, time.UTC)))

	_, err = event.GetRDateValues("invalid-option")
	assert.ErrorIs(t, err, ErrInvalidOpArg)
}

func TestGetRDateValuesStartOnly(t *testing.T) {
	event := NewEvent("test-rdate-values-start-only")
	event.AddRdate("20240102T030000Z/BOGUS")

	values, err := event.GetRDateValues(ParseStartOnly(true))
	require.NoError(t, err)
	require.Len(t, values, 1)

	single, ok := values[0].(DateTimeOccurrence)
	require.True(t, ok)
	gotStart, err := single.StartTime()
	require.NoError(t, err)
	assert.True(t, gotStart.Equal(time.Date(2024, 1, 2, 3, 0, 0, 0, time.UTC)))
	assert.False(t, single.AllDay())
}

func TestGetRDateValuesStartOnlyAllDay(t *testing.T) {
	event := NewEvent("test-rdate-values-start-only-allday")
	event.AddRdate("20240102/BOGUS", WithValue(string(ValueDataTypeDate)))

	values, err := event.GetRDateValues(ParseStartOnly(true))
	require.NoError(t, err)
	require.Len(t, values, 1)

	single, ok := values[0].(DateOccurrence)
	require.True(t, ok)
	gotStart, err := single.StartTime()
	require.NoError(t, err)
	assert.True(t, single.AllDay())
	assert.Equal(t, 2024, gotStart.Year())
	assert.Equal(t, time.January, gotStart.Month())
	assert.Equal(t, 2, gotStart.Day())
}

func TestGetRDatesSkipsMalformedPeriodEnd(t *testing.T) {
	event := NewEvent("test-rdate-start-only")
	event.AddRdate("20240102T030000Z/BOGUS")

	dates, err := event.GetRDates()
	require.NoError(t, err)
	require.Len(t, dates, 1)
	assert.True(t, dates[0].Equal(time.Date(2024, 1, 2, 3, 0, 0, 0, time.UTC)))

	_, err = event.GetRDateValues()
	require.Error(t, err)
}

func TestGetExDateValues(t *testing.T) {
	event := NewEvent("test-exdate-values")
	event.AddExdate("20240101T000000Z,20240102T030000Z/20240102T050000Z")

	values, err := event.GetExDateValues()
	require.NoError(t, err)
	require.Len(t, values, 2)

	period, ok := values[1].(ExplicitPeriod)
	require.True(t, ok)
	gotStart, err := period.StartTime()
	require.NoError(t, err)
	assert.True(t, gotStart.Equal(time.Date(2024, 1, 2, 3, 0, 0, 0, time.UTC)))
	assert.False(t, period.AllDay())
	end, err := period.EndTime()
	require.NoError(t, err)
	assert.True(t, end.Equal(time.Date(2024, 1, 2, 5, 0, 0, 0, time.UTC)))

	dates, err := event.GetExDates()
	require.NoError(t, err)
	require.Len(t, dates, 2)
	assert.True(t, dates[0].Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)))
	assert.True(t, dates[1].Equal(time.Date(2024, 1, 2, 3, 0, 0, 0, time.UTC)))
}

func TestGetExDatesSkipsMalformedPeriodDuration(t *testing.T) {
	event := NewEvent("test-exdate-start-only")
	event.AddExdate("20240102T030000Z/PTBOGUS")

	dates, err := event.GetExDates()
	require.NoError(t, err)
	require.Len(t, dates, 1)
	assert.True(t, dates[0].Equal(time.Date(2024, 1, 2, 3, 0, 0, 0, time.UTC)))

	_, err = event.GetExDateValues()
	require.Error(t, err)
}

// Compile-time assertions preserve historical component method signatures.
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

func TestSetDurationAllDayAcrossDST(t *testing.T) {
	const day = 24 * time.Hour
	for _, tt := range []struct {
		zone, start, end string
		duration         time.Duration
	}{
		{"Europe/Berlin", "20261025", "20261026", day},        // 25 hours long
		{"Europe/Berlin", "20260329", "20260330", day},        // 23 hours long
		{"Europe/Berlin", "20261024", "20261031", 7 * day},    // week with a 25-hour day
		{"America/Santiago", "20260905", "20260906", day},     // ends on a day without midnight
		{"America/Santiago", "20260906", "20260907", day},     // starts on a day without midnight
		{"America/New_York", "20260601", "20260603", 2 * day}, // no transition
	} {
		loc, err := time.LoadLocation(tt.zone)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(tt.zone+" "+tt.start, func(t *testing.T) {
			fromStart := NewEvent("start")
			assert.NoError(t, fromStart.SetFallbackLocation(loc))
			fromStart.SetProperty(ComponentPropertyDtStart, tt.start, WithValue(string(ValueDataTypeDate)))
			assert.NoError(t, fromStart.SetDuration(tt.duration))
			assert.Equal(t, tt.end, fromStart.GetProperty(ComponentPropertyDtEnd).Value)

			fromEnd := NewEvent("end")
			assert.NoError(t, fromEnd.SetFallbackLocation(loc))
			fromEnd.SetProperty(ComponentPropertyDtEnd, tt.end, WithValue(string(ValueDataTypeDate)))
			assert.NoError(t, fromEnd.SetDuration(tt.duration))
			assert.Equal(t, tt.start, fromEnd.GetProperty(ComponentPropertyDtStart).Value)
		})
	}

	t.Run("less than 24 hours is no full day", func(t *testing.T) {
		loc, err := time.LoadLocation("Europe/Berlin")
		if err != nil {
			t.Fatal(err)
		}
		event := NewEvent("short")
		assert.NoError(t, event.SetFallbackLocation(loc))
		event.SetProperty(ComponentPropertyDtStart, "20260329", WithValue(string(ValueDataTypeDate)))
		assert.NoError(t, event.SetDuration(23*time.Hour))
		assert.Equal(t, "20260329", event.GetProperty(ComponentPropertyDtEnd).Value)
	})
}
