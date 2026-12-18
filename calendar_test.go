package ics

import (
	"bytes"
	"embed"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	//go:embed testdata/*
	TestData embed.FS
)

func captureMalformedPropertyParser(lines *[]string, next PropertyParser) PropertyParser {
	return func(rawLine ContentLine) (*BaseProperty, error) {
		line, err := parseProperty(rawLine)
		if err == nil {
			return line, nil
		}
		if lines != nil {
			*lines = append(*lines, string(rawLine))
		}
		if next == nil {
			return nil, nil
		}
		return next(rawLine)
	}
}

func TestComponentPropertyExtended(t *testing.T) {
	for _, input := range []string{"CUSTOM", "X-CUSTOM"} {
		if got := ComponentPropertyExtended(input); got != "X-CUSTOM" {
			t.Errorf("ComponentPropertyExtended(%q) = %q, want %q", input, got, "X-CUSTOM")
		}
	}
}

func TestTimeParsing(t *testing.T) {
	calFile, err := TestData.Open("testdata/timeparsing.ics")
	if err != nil {
		t.Errorf("read file: %v", err)
	}
	cal, err := ParseCalendar(calFile)
	if err != nil && !errors.Is(err, io.EOF) {
		t.Errorf("parse calendar: %v", err)
	}

	cphLoc, locErr := time.LoadLocation("Europe/Copenhagen")
	if locErr != nil {
		t.Errorf("could not load location")
	}

	var tests = []struct {
		name        string
		uid         string
		start       time.Time
		end         time.Time
		allDayStart time.Time
		allDayEnd   time.Time
	}{
		{
			"FORM 1",
			"be7c9690-d42a-40ef-b82f-1634dc5033b4",
			time.Date(1998, 1, 18, 23, 0, 0, 0, time.Local),
			time.Date(1998, 1, 19, 23, 0, 0, 0, time.Local),
			time.Date(1998, 1, 18, 0, 0, 0, 0, time.Local),
			time.Date(1998, 1, 19, 0, 0, 0, 0, time.Local),
		},
		{
			"FORM 2",
			"53634aed-1b7d-4d85-aa38-ede76a2e4fe3",
			time.Date(2022, 1, 22, 17, 0, 0, 0, time.UTC),
			time.Date(2022, 1, 22, 20, 0, 0, 0, time.UTC),
			time.Date(2022, 1, 22, 0, 0, 0, 0, time.UTC),
			time.Date(2022, 1, 22, 0, 0, 0, 0, time.UTC),
		},
		{
			"FORM 3",
			"269cf715-4e14-4a10-8753-f2feeb9d060e",
			time.Date(2021, 12, 7, 14, 0, 0, 0, cphLoc),
			time.Date(2021, 12, 7, 15, 0, 0, 0, cphLoc),
			time.Date(2021, 12, 7, 0, 0, 0, 0, cphLoc),
			time.Date(2021, 12, 7, 0, 0, 0, 0, cphLoc),
		},
		{
			"Unknown local date, with 'VALUE'",
			"fb54680e-7f69-46d3-9632-00aed2469f7b",
			time.Date(2021, 6, 27, 0, 0, 0, 0, time.Local),
			time.Date(2021, 6, 28, 0, 0, 0, 0, time.Local),
			time.Date(2021, 6, 27, 0, 0, 0, 0, time.Local),
			time.Date(2021, 6, 28, 0, 0, 0, 0, time.Local),
		},
		{
			"Unknown UTC date",
			"62475ad0-a76c-4fab-8e68-f99209afcca6",
			time.Date(2021, 5, 27, 0, 0, 0, 0, time.UTC),
			time.Date(2021, 5, 28, 0, 0, 0, 0, time.UTC),
			time.Date(2021, 5, 27, 0, 0, 0, 0, time.UTC),
			time.Date(2021, 5, 28, 0, 0, 0, 0, time.UTC),
		},
	}

	assertTime := func(evtUid string, exp time.Time, timeFunc func() (given time.Time, err error)) {
		given, err := timeFunc()
		if err == nil {
			if !exp.Equal(given) {
				t.Errorf("no match on '%s', expected=%v != given=%v", evtUid, exp, given)
			}
		} else {
			t.Errorf("get time on uid '%s', %v", evtUid, err)
		}
	}
	eventMap := map[string]*VEvent{}
	for _, e := range cal.Events() {
		eventMap[e.Id()] = e
	}

	for _, tt := range tests {
		t.Run(tt.uid, func(t *testing.T) {
			evt, ok := eventMap[tt.uid]
			if !ok {
				t.Errorf("Test %#v, event UID not found, %s", tt.name, tt.uid)
				return
			}

			assertTime(tt.uid, tt.start, evt.GetStartAt)
			assertTime(tt.uid, tt.end, evt.GetEndAt)
			assertTime(tt.uid, tt.allDayStart, evt.GetAllDayStartAt)
			assertTime(tt.uid, tt.allDayEnd, evt.GetAllDayEndAt)
		})
	}
}

func TestCalendarStream(t *testing.T) {
	i := `
ATTENDEE;RSVP=TRUE;ROLE=REQ-PARTICIPANT;CUTYPE=GROUP:
 mailto:employee-A@example.com
DESCRIPTION:Project XYZ Review Meeting
CATEGORIES:MEETING
CLASS:PUBLIC
`
	expected := []ContentLine{
		ContentLine("ATTENDEE;RSVP=TRUE;ROLE=REQ-PARTICIPANT;CUTYPE=GROUP:mailto:employee-A@example.com"),
		ContentLine("DESCRIPTION:Project XYZ Review Meeting"),
		ContentLine("CATEGORIES:MEETING"),
		ContentLine("CLASS:PUBLIC"),
	}
	c := NewCalendarStream(strings.NewReader(i))
	cont := true
	for i := 0; cont; i++ {
		l, _, err := c.ReadLine()
		if err != nil {
			switch {
			case errors.Is(err, io.EOF):
				cont = false
			default:
				t.Logf("Unknown error; %v", err)
				t.Fail()
				return
			}
		}
		if l == nil {
			if errors.Is(err, io.EOF) && i == len(expected) {
				cont = false
			} else {
				t.Logf("Nil response...")
				t.Fail()
				return
			}
		}
		if i < len(expected) {
			if string(*l) != string(expected[i]) {
				t.Logf("Got %s expected %s", string(*l), string(expected[i]))
				t.Fail()
			}
		} else if l != nil {
			t.Logf("Larger than expected")
			t.Fail()
			return
		}
	}
}

func TestRfc5545Sec4Examples(t *testing.T) {
	rnReplace := regexp.MustCompile("\r?\n")

	err := fs.WalkDir(TestData, "testdata/rfc5545sec4", func(path string, info fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}

		inputBytes, err := fs.ReadFile(TestData, path)
		if err != nil {
			return err
		}

		input := rnReplace.ReplaceAllString(string(inputBytes), "\r\n")
		structure, err := ParseCalendar(strings.NewReader(input))
		if err != nil && !errors.Is(err, io.EOF) {
			assert.Nil(t, err, path)
			// This should fail as the sample data doesn't conform to https://tools.ietf.org/html/rfc5545#page-45
			// Probably due to RFC width guides
			assert.NotNil(t, structure)

			output := structure.Serialize()
			assert.NotEqual(t, input, output)
		}

		return nil
	})

	if err != nil {
		t.Fatalf("cannot read test directory: %v", err)
	}
}

func TestLineFolding(t *testing.T) {
	testCases := []struct {
		name   string
		input  string
		output string
	}{
		{
			name:  "fold lines at nearest space",
			input: "some really long line with spaces to fold on and the line should fold",
			output: `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//arran4//Golang ICS Library
DESCRIPTION:some really long line with spaces to fold on and the line
  should fold
END:VCALENDAR
`,
		},
		{
			name:  "fold lines if no space",
			input: "somereallylonglinewithnospacestofoldonandthelineshouldfoldtothenextline",
			output: `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//arran4//Golang ICS Library
DESCRIPTION:somereallylonglinewithnospacestofoldonandthelineshouldfoldtothe
 nextline
END:VCALENDAR
`,
		},
		{
			name:  "fold lines at nearest space",
			input: "some really long line with spaces howeverthelastpartofthelineisactuallytoolongtofitonsowehavetofoldpartwaythrough",
			output: `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//arran4//Golang ICS Library
DESCRIPTION:some really long line with spaces
  howeverthelastpartofthelineisactuallytoolongtofitonsowehavetofoldpartwayt
 hrough
END:VCALENDAR
`,
		},
		{
			name:  "75 chars line should not fold",
			input: " this line is exactly 75 characters long with the property name",
			output: `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//arran4//Golang ICS Library
DESCRIPTION: this line is exactly 75 characters long with the property name
END:VCALENDAR
`,
		},
		{
			name: "runes should not be split",
			// the 75 bytes mark is in the middle of a rune
			input: "éé界世界世界世界世界世界世界世界世界世界世界世界世界",
			output: `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//arran4//Golang ICS Library
DESCRIPTION:éé界世界世界世界世界世界世界世界世界世界
 世界世界世界
END:VCALENDAR
`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := NewCalendar()
			c.SetDescription(tc.input)
			// we're not testing for encoding here so lets make the actual output line breaks == expected line breaks
			text := strings.ReplaceAll(c.Serialize(), "\r\n", "\n")

			assert.Equal(t, tc.output, text)
			assert.True(t, utf8.ValidString(text), "Serialized .ics calendar isn't valid UTF-8 string")
		})
	}
}

func TestParseCalendar(t *testing.T) {
	testCases := []struct {
		name         string
		input        string
		output       string
		parseOptions []any
	}{
		{
			name: "test custom fields in calendar",
			input: `BEGIN:VCALENDAR
VERSION:2.0
X-CUSTOM-FIELD:test
PRODID:-//arran4//Golang ICS Library
DESCRIPTION:test
END:VCALENDAR
`,
			output: `BEGIN:VCALENDAR
VERSION:2.0
X-CUSTOM-FIELD:test
PRODID:-//arran4//Golang ICS Library
DESCRIPTION:test
END:VCALENDAR
`,
		},
		{
			name: "test multiline description - multiple custom fields suppress",
			input: `BEGIN:VCALENDAR
VERSION:2.0
X-CUSTOM-FIELD:test
PRODID:-//arran4//Golang ICS Library
DESCRIPTION:test
BEGIN:VEVENT
DESCRIPTION:blablablablablablablablablablablablablablablabl
	testtesttest
CLASS:PUBLIC
END:VEVENT
END:VCALENDAR
`,
			output: `BEGIN:VCALENDAR
VERSION:2.0
X-CUSTOM-FIELD:test
PRODID:-//arran4//Golang ICS Library
DESCRIPTION:test
BEGIN:VEVENT
DESCRIPTION:blablablablablablablablablablablablablablablabltesttesttest
CLASS:PUBLIC
END:VEVENT
END:VCALENDAR
`,
		},
		{
			name: "test semicolon in attendee property parameter",
			input: `BEGIN:VCALENDAR
VERSION:2.0
X-CUSTOM-FIELD:test
PRODID:-//arran4//Golang ICS Library
DESCRIPTION:test
BEGIN:VEVENT
ATTENDEE;CN=Test\;User:mailto:user@example.com
CLASS:PUBLIC
END:VEVENT
END:VCALENDAR
`,
			output: `BEGIN:VCALENDAR
VERSION:2.0
X-CUSTOM-FIELD:test
PRODID:-//arran4//Golang ICS Library
DESCRIPTION:test
BEGIN:VEVENT
ATTENDEE;CN=Test\;User:mailto:user@example.com
CLASS:PUBLIC
END:VEVENT
END:VCALENDAR
`,
		},
		{
			name: "test RRULE escaping",
			input: `BEGIN:VCALENDAR
VERSION:2.0
X-CUSTOM-FIELD:test
PRODID:-//arran4//Golang ICS Library
DESCRIPTION:test
BEGIN:VEVENT
RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=SU
CLASS:PUBLIC
END:VEVENT
END:VCALENDAR
`,
			output: `BEGIN:VCALENDAR
VERSION:2.0
X-CUSTOM-FIELD:test
PRODID:-//arran4//Golang ICS Library
DESCRIPTION:test
BEGIN:VEVENT
RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=SU
CLASS:PUBLIC
END:VEVENT
END:VCALENDAR
`,
		},
		{
			name: "test properties after components",
			input: `BEGIN:VCALENDAR
VERSION:2.0
BEGIN:VTIMEZONE
TZID:Europe/London
BEGIN:STANDARD
TZOFFSETFROM:+0100
TZOFFSETTO:+0000
DTSTART:19701025T020000
END:STANDARD
END:VTIMEZONE
TIMEZONE-ID:VT
X-WR-TIMEZONE:VT
BEGIN:VEVENT
DTSTART:20230101T120000Z
SUMMARY:Test Event
END:VEVENT
END:VCALENDAR
`,
			parseOptions: []any{WithUnknownPropertyHandler(AcceptUnknownPropertyHandler)},
			output: `BEGIN:VCALENDAR
VERSION:2.0
TIMEZONE-ID:VT
X-WR-TIMEZONE:VT
BEGIN:VTIMEZONE
TZID:Europe/London
BEGIN:STANDARD
TZOFFSETFROM:+0100
TZOFFSETTO:+0000
DTSTART:19701025T020000
END:STANDARD
END:VTIMEZONE
BEGIN:VEVENT
DTSTART:20230101T120000Z
SUMMARY:Test Event
END:VEVENT
END:VCALENDAR
`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var c *Calendar
			var err error
			if len(tc.parseOptions) > 0 {
				c, err = ParseCalendarWithOptions(strings.NewReader(tc.input), tc.parseOptions...)
			} else {
				c, err = ParseCalendar(strings.NewReader(tc.input))
			}
			if !assert.NoError(t, err) {
				return
			}

			// we're not testing for encoding here so lets make the actual output line breaks == expected line breaks
			text := strings.ReplaceAll(c.Serialize(), "\r\n", "\n")
			if !assert.Equal(t, tc.output, text) {
				return
			}
		})
	}
}

func TestIssue52(t *testing.T) {
	err := fs.WalkDir(TestData, "testdata/issue52", func(path string, info fs.DirEntry, _ error) error {
		if info.IsDir() {
			return nil
		}
		_, fn := filepath.Split(path)
		t.Run(fn, func(t *testing.T) {
			f, err := TestData.Open(path)
			if err != nil {
				t.Fatalf("Error reading file: %s", err)
			}
			defer func() {
				if err := f.Close(); err != nil {
					t.Errorf("Error closing %s: %v", path, err)
				}
			}()

			if _, err := ParseCalendar(f); err != nil && !errors.Is(err, io.EOF) {
				t.Fatalf("Error parsing file: %s", err)
			}

		})
		return nil
	})

	if err != nil {
		t.Fatalf("cannot read test directory: %v", err)
	}
}

// Unfold only the physical line breaks specified by RFC 5545, section 3.1.
// Preserve the remaining whitespace, including a space at the start of a value.
func unfoldIssue97(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.NewReplacer("\n ", "", "\n\t", "").Replace(s)
}

const issue97AltRep = "data:text/html,I%20want%20a%20custom%20linkout%20for%20Thunderbird.%3Cbr%3EThis%20is%20the%20Github%20%3Ca%20href%3D%22https%3A%2F%2Fgithub.com%2Farran4%2Fgolang-ical%2Fissues%2F97%22%3EIssue%3C%2Fa%3E."
const issue97Description = "I want a custom linkout for Thunderbird.\nThis is the Github Issue."

func assertIssue97Description(t *testing.T, cal *Calendar) {
	t.Helper()
	require.Len(t, cal.Events(), 1)
	description := cal.Events()[0].GetProperty(ComponentPropertyDescription)
	require.NotNil(t, description)
	assert.Equal(t, issue97Description, description.Value)
	assert.Equal(t, []string{issue97AltRep}, description.ICalParameters[string(ParameterAltrep)])
}

func TestIssue97(t *testing.T) {
	err := fs.WalkDir(TestData, "testdata/issue97", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".ics") {
			return nil
		}
		t.Run(path, func(t *testing.T) {
			b, err := TestData.ReadFile(path)
			require.NoError(t, err)
			cal, err := ParseCalendar(bytes.NewReader(b))
			require.NoError(t, err)

			got := cal.Serialize(WithLineLength(74), WithNewLineWindows)
			if d.Name() == "thunderbird.ics" {
				assertIssue97Description(t, cal)
				// Thunderbird chooses different legal fold positions. Compare
				// the logical content lines, not the physical representation.
				assert.Equal(t, unfoldIssue97(string(b)), unfoldIssue97(got))
				reparsed, err := ParseCalendar(strings.NewReader(got))
				require.NoError(t, err)
				assertIssue97Description(t, reparsed)
				return
			}
			if diff := cmp.Diff(string(b), got, cmp.Transformer("ToUnixText", func(a string) string {
				return strings.ReplaceAll(a, "\r\n", "\n")
			})); diff != "" {
				t.Errorf("ParseCalendar() mismatch (-want +got):\n%s", diff)
				t.Errorf("Complete got:\n%s", got)
			}
		})
		return nil
	})
	require.NoError(t, err)
}

// TestIssue97GenerateThunderbird preserves the programmatic reproducer from #106.
func TestIssue97GenerateThunderbird(t *testing.T) {
	i := NewCalendarFor("Mozilla.org/NONSGML Mozilla Calendar V1.1")
	tz := i.AddTimezone("Europe/Berlin")
	tz.AddProperty(ComponentPropertyExtended("TZINFO"), "Europe/Berlin[2024a]")
	tzstd := tz.AddStandard()
	tzstd.AddProperty(ComponentProperty(PropertyTzoffsetto), "+010000")
	tzstd.AddProperty(ComponentProperty(PropertyTzoffsetfrom), "+005328")
	tzstd.AddProperty(ComponentProperty(PropertyTzname), "Europe/Berlin(STD)")
	tzstd.AddProperty(ComponentProperty(PropertyDtstart), "18930401T000000")
	tzstd.AddProperty(ComponentProperty(PropertyRdate), "18930401T000000")
	vEvent := i.AddEvent("d23cef0d-9e58-43c4-9391-5ad8483ca346")
	vEvent.AddProperty(ComponentPropertyCreated, "20240929T120640Z")
	vEvent.AddProperty(ComponentPropertyLastModified, "20240929T120731Z")
	vEvent.AddProperty(ComponentPropertyDtstamp, "20240929T120731Z")
	vEvent.AddProperty(ComponentPropertySummary, "Test Event")
	vEvent.AddProperty(ComponentPropertyDtStart, "20240929T144500", WithTZID("Europe/Berlin"))
	vEvent.AddProperty(ComponentPropertyDtEnd, "20240929T154500", WithTZID("Europe/Berlin"))
	vEvent.AddProperty(ComponentPropertyTransp, "OPAQUE")
	vEvent.AddProperty(ComponentPropertyLocation, "Github")
	uri := &url.URL{
		Scheme: "data",
		Opaque: strings.TrimPrefix(issue97AltRep, "data:"),
	}
	vEvent.AddProperty(ComponentPropertyDescription, issue97Description, WithAlternativeRepresentation(uri))
	var buf strings.Builder
	require.NoError(t, i.SerializeTo(&buf, WithLineLength(74), WithNewLineWindows))
	raw := buf.String()
	assert.Contains(t, raw, "\r\n ")
	unfolded := unfoldIssue97(raw)
	assert.Contains(t, unfolded, "X-TZINFO:Europe/Berlin[2024a]\n")
	assert.Contains(t, unfolded, "DTSTART;TZID=Europe/Berlin:20240929T144500\n")
	assert.Contains(t, unfolded, "DTEND;TZID=Europe/Berlin:20240929T154500\n")
	assert.Contains(t, unfolded, "DESCRIPTION;ALTREP=\""+issue97AltRep+"\":I want a custom linkout for Thunderbird.\\nThis is the Github Issue.\n")
	cal, err := ParseCalendar(strings.NewReader(raw))
	require.NoError(t, err)
	assertIssue97Description(t, cal)
}

type MockHttpClient struct {
	Response *http.Response
	Error    error
}

func (m *MockHttpClient) Do(req *http.Request) (*http.Response, error) {
	return m.Response, m.Error
}

var (
	_ HttpClientLike = &MockHttpClient{}
	//go:embed "testdata/rfc5545sec4/input1.ics"
	input1TestData []byte
)

func TestIssue77(t *testing.T) {
	url := "https://proseconsult.umontpellier.fr/jsp/custom/modules/plannings/direct_cal.jsp?data=58c99062bab31d256bee14356aca3f2423c0f022cb9660eba051b2653be722c4c7f281e4e3ad06b85d3374100ac416a4dc5c094f7d1a811b903031bde802c7f50e0bd1077f9461bed8f9a32b516a3c63525f110c026ed6da86f487dd451ca812c1c60bb40b1502b6511435cf9908feb2166c54e36382c1aa3eb0ff5cb8980cdb,1"

	_, err := ParseCalendarFromUrl(url, &MockHttpClient{
		Response: &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(bytes.NewReader(input1TestData)),
		},
	})

	if err != nil {
		t.Fatalf("Error reading file: %s", err)
	}
}

func TestWithPropertyParser_Skip(t *testing.T) {
	// Tockify-style property with underscore in parameter name.
	// Without the parser override, this aborts the entire calendar parse.
	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
BEGIN:VEVENT
DTSTART:20240101T120000Z
SUMMARY:Test Event
X-TKF-PROMOTION-BUTTON;skip_details=false;button_text=Buy Tickets:https://example.com
END:VEVENT
END:VCALENDAR
`
	// Verify it fails without the parser override.
	_, err := ParseCalendar(strings.NewReader(input))
	assert.Error(t, err, "should fail without handler")
	assert.Contains(t, err.Error(), "missing property value for skip")

	// With the parser override set to skip, parsing succeeds.
	var skippedLines []string
	cal, err := ParseCalendarWithOptions(strings.NewReader(input),
		captureMalformedPropertyParser(&skippedLines, SkipPropertyParser),
	)
	if !assert.NoError(t, err) {
		return
	}
	assert.NotNil(t, cal)
	assert.Len(t, cal.Events(), 1)
	assert.Equal(t, "Test Event", cal.Events()[0].GetProperty(ComponentPropertySummary).Value)
	assert.Len(t, skippedLines, 1)
	assert.Contains(t, skippedLines[0], "X-TKF-PROMOTION-BUTTON")
}

func TestWithPropertyParser_Abort(t *testing.T) {
	// Parser override that returns an error aborts parsing with that error.
	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
BEGIN:VEVENT
DTSTART:20240101T120000Z
SUMMARY:Test Event
X-BAD;under_score=val:value
END:VEVENT
END:VCALENDAR
`
	customErr := errors.New("custom abort")
	_, err := ParseCalendarWithOptions(strings.NewReader(input),
		func(rawLine ContentLine) (*BaseProperty, error) {
			_, parseErr := parseProperty(rawLine)
			if parseErr != nil {
				return nil, customErr
			}
			return nil, nil
		},
	)
	assert.Error(t, err)
	assert.ErrorIs(t, err, customErr)
}

func TestWithPropertyParser_Recover(t *testing.T) {
	// Parser override that returns a replacement property.
	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
BEGIN:VEVENT
DTSTART:20240101T120000Z
SUMMARY:Test Event
X-BAD;under_score=val:the-value
END:VEVENT
END:VCALENDAR
`
	cal, err := ParseCalendarWithOptions(strings.NewReader(input),
		FallbackParser(LooseParser),
	)
	if !assert.NoError(t, err) {
		return
	}
	assert.NotNil(t, cal)
	events := cal.Events()
	assert.Len(t, events, 1)
	// The recovered property should be present.
	badProp := events[0].GetProperty("X-BAD")
	if assert.NotNil(t, badProp) {
		assert.Equal(t, "the-value", badProp.Value)
	}
}

func TestWithPropertyParser_FallbackChain(t *testing.T) {
	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
BEGIN:VEVENT
DTSTART:20240101T120000Z
SUMMARY:Test Event
X-BAD;under_score=val:the-value
END:VEVENT
END:VCALENDAR
`
	var firstFallbackCalls int
	parser := FallbackParser(
		func(rawLine ContentLine) (*BaseProperty, error) {
			firstFallbackCalls++
			return nil, nil
		},
		LooseParser,
	)
	cal, err := ParseCalendarWithOptions(strings.NewReader(input), parser)
	if !assert.NoError(t, err) {
		return
	}
	assert.Equal(t, 1, firstFallbackCalls)
	badProp := cal.Events()[0].GetProperty("X-BAD")
	if assert.NotNil(t, badProp) {
		assert.Equal(t, "the-value", badProp.Value)
	}
}

func TestWithPropertyParser_CalendarLevel(t *testing.T) {
	// Malformed property at the calendar level (outside any component).
	input := `BEGIN:VCALENDAR
VERSION:2.0
X-BAD-CAL;under_score=val:cal-value
PRODID:-//Test//Test//EN
BEGIN:VEVENT
DTSTART:20240101T120000Z
SUMMARY:Test Event
END:VEVENT
END:VCALENDAR
`
	var skippedLines []string
	cal, err := ParseCalendarWithOptions(strings.NewReader(input),
		captureMalformedPropertyParser(&skippedLines, SkipPropertyParser),
	)
	if !assert.NoError(t, err) {
		return
	}
	assert.NotNil(t, cal)
	assert.Len(t, skippedLines, 1)
	assert.Contains(t, skippedLines[0], "X-BAD-CAL")
	// Valid properties should still be parsed.
	assert.Len(t, cal.Events(), 1)
}

func TestWithPropertyParser_NoHandler(t *testing.T) {
	// Without the parser override, malformed properties still cause errors (backward compat).
	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
BEGIN:VEVENT
DTSTART:20240101T120000Z
SUMMARY:Test Event
X-BAD;under_score=val:value
END:VEVENT
END:VCALENDAR
`
	_, err := ParseCalendar(strings.NewReader(input))
	assert.Error(t, err)
}

func TestParseCalendar_MalformedErrorIncludesLine(t *testing.T) {
	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
BEGIN:VEVENT
DTSTART:20240101T120000Z
SUMMARY:Test Event
X-BAD;under_score=val:value
END:VEVENT
END:VCALENDAR
`

	_, err := ParseCalendar(strings.NewReader(input))
	if !assert.Error(t, err) {
		return
	}
	var malformed *MalformedError
	if assert.True(t, errors.As(err, &malformed)) {
		assert.Equal(t, 7, malformed.Line)
		assert.False(t, malformed.HasChar)
		assert.ErrorIs(t, err, ErrMissingPropertyValue)
	}
}

func TestParseCalendar_MalformedErrorFirstLine(t *testing.T) {
	input := `BOGUS:VCALENDAR
VERSION:2.0
END:VCALENDAR
`

	_, err := ParseCalendar(strings.NewReader(input))
	if !assert.Error(t, err) {
		return
	}
	var malformed *MalformedError
	if assert.True(t, errors.As(err, &malformed)) {
		assert.Equal(t, 1, malformed.Line)
		assert.False(t, malformed.HasChar)
		assert.ErrorIs(t, err, ErrExpectedBegin)
	}
}

func TestParseCalendar_MalformedErrorNestedComponentLine(t *testing.T) {
	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
BEGIN:VEVENT
DTSTART:20240101T120000Z
SUMMARY:Test Event
BEGIN:VALARM
TRIGGER:-PT15M
ACTION:DISPLAY
X-ALARM-BAD;under_score=val:alarm-value
DESCRIPTION:Reminder
END:VALARM
END:VEVENT
END:VCALENDAR
`

	_, err := ParseCalendar(strings.NewReader(input))
	if !assert.Error(t, err) {
		return
	}
	var malformed *MalformedError
	if assert.True(t, errors.As(err, &malformed)) {
		assert.Equal(t, 10, malformed.Line)
		assert.False(t, malformed.HasChar)
		assert.ErrorIs(t, err, ErrMissingPropertyValue)
	}
}

func TestWithPropertyParser_NestedComponent(t *testing.T) {
	// Parser override should propagate into nested components (e.g. VALARM inside VEVENT).
	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
BEGIN:VEVENT
DTSTART:20240101T120000Z
SUMMARY:Test Event
BEGIN:VALARM
TRIGGER:-PT15M
ACTION:DISPLAY
X-ALARM-BAD;under_score=val:alarm-value
DESCRIPTION:Reminder
END:VALARM
END:VEVENT
END:VCALENDAR
`
	var skippedLines []string
	cal, err := ParseCalendarWithOptions(strings.NewReader(input),
		captureMalformedPropertyParser(&skippedLines, SkipPropertyParser),
	)
	if !assert.NoError(t, err) {
		return
	}
	assert.NotNil(t, cal)
	assert.Len(t, skippedLines, 1)
	assert.Contains(t, skippedLines[0], "X-ALARM-BAD")
	events := cal.Events()
	assert.Len(t, events, 1)
	alarms := events[0].Alarms()
	assert.Len(t, alarms, 1)
	// The valid alarm properties should still be there.
	assert.NotNil(t, alarms[0].GetProperty(ComponentPropertyTrigger))
	assert.NotNil(t, alarms[0].GetProperty(ComponentPropertyAction))
}

func TestWithPropertyParser_CalendarLevelRecover(t *testing.T) {
	input := `BEGIN:VCALENDAR
VERSION:2.0
X-BAD-CAL;under_score=val:cal-value
PRODID:-//Test//Test//EN
END:VCALENDAR
`

	cal, err := ParseCalendarWithOptions(strings.NewReader(input),
		FallbackParser(LooseParser),
	)
	if !assert.NoError(t, err) {
		return
	}

	found := false
	for _, p := range cal.CalendarProperties {
		if p.IANAToken == "X-BAD-CAL" {
			found = true
			assert.Equal(t, "cal-value", p.Value)
		}
	}
	assert.True(t, found, "expected recovered calendar-level property")
}

func TestWithPropertyParser_NestedComponentRecover(t *testing.T) {
	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
BEGIN:VEVENT
DTSTART:20240101T120000Z
SUMMARY:Test Event
BEGIN:VALARM
TRIGGER:-PT15M
ACTION:DISPLAY
X-ALARM-BAD;under_score=val:alarm-value
DESCRIPTION:Reminder
END:VALARM
END:VEVENT
END:VCALENDAR
`

	cal, err := ParseCalendarWithOptions(strings.NewReader(input),
		FallbackParser(LooseParser),
	)
	if !assert.NoError(t, err) {
		return
	}

	events := cal.Events()
	assert.Len(t, events, 1)
	alarms := events[0].Alarms()
	assert.Len(t, alarms, 1)
	recovered := alarms[0].GetProperty("X-ALARM-BAD")
	if assert.NotNil(t, recovered) {
		assert.Equal(t, "alarm-value", recovered.Value)
	}
}

func TestWithPropertyParser_MultipleConsecutive(t *testing.T) {
	// Multiple malformed properties in the same component should all be
	// passed to the parser override individually.
	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
BEGIN:VEVENT
DTSTART:20240101T120000Z
X-BAD-ONE;under_score=val:value1
SUMMARY:Test Event
X-BAD-TWO;another_bad=yes:value2
X-BAD-THREE;yet_another=no:value3
DTEND:20240101T130000Z
END:VEVENT
END:VCALENDAR
`
	var skippedLines []string
	cal, err := ParseCalendarWithOptions(strings.NewReader(input),
		captureMalformedPropertyParser(&skippedLines, SkipPropertyParser),
	)
	if !assert.NoError(t, err) {
		return
	}
	assert.NotNil(t, cal)
	assert.Len(t, cal.Events(), 1)
	// All three malformed properties should have been skipped.
	assert.Len(t, skippedLines, 3)
	assert.Contains(t, skippedLines[0], "X-BAD-ONE")
	assert.Contains(t, skippedLines[1], "X-BAD-TWO")
	assert.Contains(t, skippedLines[2], "X-BAD-THREE")
	// Valid properties should still be present.
	ev := cal.Events()[0]
	assert.Equal(t, "Test Event", ev.GetProperty(ComponentPropertySummary).Value)
	assert.NotNil(t, ev.GetProperty(ComponentPropertyDtStart))
	assert.NotNil(t, ev.GetProperty(ComponentPropertyDtEnd))
}

func TestParseCalendarWithOptions_InvalidOptionType(t *testing.T) {
	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
END:VCALENDAR
`

	_, err := ParseCalendarWithOptions(strings.NewReader(input), 42)
	if assert.Error(t, err) {
		assert.ErrorIs(t, err, ErrInvalidOpArg)
		assert.Contains(t, err.Error(), "0")
	}
}

func TestNewCalendarWithOptions_InvalidOptionType(t *testing.T) {
	_, err := NewCalendarWithOptions(42)
	if assert.Error(t, err) {
		assert.ErrorIs(t, err, ErrInvalidOpArg)
		assert.Contains(t, err.Error(), "0")
	}
}

func TestParseCalendarFromUrl_InvalidOptionType(t *testing.T) {
	_, err := ParseCalendarFromUrl("https://example.com", 42)
	if assert.Error(t, err) {
		assert.ErrorIs(t, err, ErrInvalidOpArg)
		assert.Contains(t, err.Error(), "0")
	}
}

func TestComponentParseWithOptions_InvalidOptionType(t *testing.T) {
	_, err := ParseComponentWithOptions(nil, nil, 42)
	if assert.Error(t, err) {
		assert.ErrorIs(t, err, ErrInvalidOpArg)
		assert.Contains(t, err.Error(), "0")
	}

	_, err = GeneralParseComponentWithOptions(nil, nil, 42)
	if assert.Error(t, err) {
		assert.ErrorIs(t, err, ErrInvalidOpArg)
		assert.Contains(t, err.Error(), "0")
	}
}

func TestSerialize_InvalidOptionType(t *testing.T) {
	_, err := parseSerializeOps([]any{42})
	if assert.Error(t, err) {
		assert.ErrorIs(t, err, ErrInvalidOpArg)
		assert.Contains(t, err.Error(), "0")
	}
}

func TestParseProperty_ExportedStrict(t *testing.T) {
	line, err := ParseProperty(ContentLine("SUMMARY:ok"))
	if !assert.NoError(t, err) {
		return
	}
	if assert.NotNil(t, line) {
		assert.Equal(t, "SUMMARY", line.IANAToken)
		assert.Equal(t, "ok", line.Value)
	}

	_, err = ParseProperty(ContentLine("X-BAD;under_score=val:value"))
	assert.Error(t, err)
}

func TestErrPropertySkippedBehavior(t *testing.T) {
	parser := func(rawLine ContentLine) (*BaseProperty, error) {
		if strings.Contains(string(rawLine), "X-SKIP") {
			return nil, fmt.Errorf("%w: intentional", ErrPropertySkipped)
		}
		return parseProperty(rawLine)
	}

	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
X-SKIP:1
BEGIN:VEVENT
SUMMARY:ok
X-SKIP:2
END:VEVENT
END:VCALENDAR
`

	cal, err := ParseCalendarWithOptions(strings.NewReader(input), parser)
	if !assert.NoError(t, err) {
		return
	}
	assert.Len(t, cal.Events(), 1)
	assert.Equal(t, "ok", cal.Events()[0].GetProperty(ComponentPropertySummary).Value)
}

func BenchmarkSerialize(b *testing.B) {
	calFile, err := TestData.Open("testdata/serialization/input2.ics")
	require.NoError(b, err)

	cal, err := ParseCalendar(calFile)
	require.NoError(b, err)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cal.Serialize()
	}
}

func BenchmarkParseCalendarFastPath(b *testing.B) {
	data, err := TestData.ReadFile("testdata/serialization/input2.ics")
	require.NoError(b, err)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseCalendar(bytes.NewReader(data)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseCalendarSlowPath(b *testing.B) {
	data, err := TestData.ReadFile("testdata/input2_slowpath.ics")
	require.NoError(b, err)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ParseCalendar(bytes.NewReader(data)); err != nil {
			b.Fatal(err)
		}
	}
}

func TestReadLineBufferBoundary(t *testing.T) {
	want := "SUMMARY:" + strings.Repeat("a", 4095-len("SUMMARY:"))

	for _, eol := range []string{"\n", "\r\n"} {
		t.Run(fmt.Sprintf("%q", eol), func(t *testing.T) {
			cs := NewCalendarStream(strings.NewReader(
				want + eol + "UID:next\r\n",
			))

			got, _, err := cs.ReadLine()
			if err != nil || got == nil {
				t.Fatalf("ReadLine: %v", err)
			}

			if string(*got) != want {
				t.Errorf(
					"line corrupted: length=%d, prefix=%.8q; want length=%d, prefix=%.8q",
					len(*got), *got, len(want), want,
				)
			}

			next, _, err := cs.ReadLine()
			if err != nil || next == nil || string(*next) != "UID:next" {
				t.Fatalf("next line = %v, %v; want UID:next", next, err)
			}
		})
	}

	t.Run("folded_crlf_boundary", func(t *testing.T) {
		cs := NewCalendarStream(strings.NewReader(
			want + "\r\n continued\r\nUID:next\r\n",
		))
		got, _, err := cs.ReadLine()
		if err != nil || got == nil {
			t.Fatalf("ReadLine: %v", err)
		}
		if string(*got) != want+"continued" {
			t.Errorf("folded line corrupted: length=%d; want %d", len(*got), len(want+"continued"))
		}
	})
}

func TestParsePropertyICalParametersInitialized(t *testing.T) {
	prop, err := parseProperty(ContentLine("SUMMARY:Hello"))
	require.NoError(t, err)
	require.NotNil(t, prop.ICalParameters)
	prop.ICalParameters["X-CUSTOM"] = []string{"val"}
	assert.Equal(t, []string{"val"}, prop.ICalParameters["X-CUSTOM"])
}

func TestCategoriesAndResourcesKeepTheirValues(t *testing.T) {
	input := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VEVENT\r\nUID:1\r\nDTSTAMP:20240101T000000Z\r\n" +
		"CATEGORIES:Work,Personal\r\n" +
		"RESOURCES:Projector,Room A\\, 2nd floor\r\n" +
		"categories:Home,Garden\r\n" +
		"Resources:Van,Trailer\r\n" +
		"END:VEVENT\r\nEND:VCALENDAR\r\n"
	cal, err := ParseCalendar(strings.NewReader(input))
	if !assert.NoError(t, err) {
		return
	}
	out := cal.Serialize(WithNewLineWindows)
	assert.Contains(t, out, "CATEGORIES:Work,Personal\r\n")
	assert.Contains(t, out, "RESOURCES:Projector,Room A\\, 2nd floor\r\n")
	assert.Contains(t, out, "categories:Home,Garden\r\n")
	assert.Contains(t, out, "Resources:Van,Trailer\r\n")

	// A value added with the setters stays a single value.
	cal = NewCalendar()
	event := cal.AddEvent("2")
	event.AddCategory("Ideas, misc")
	event.SetResources("Easel, large")
	out = cal.Serialize(WithNewLineWindows)
	assert.Contains(t, out, "CATEGORIES:Ideas\\, misc\r\n")
	assert.Contains(t, out, "RESOURCES:Easel\\, large\r\n")
}

func TestCalendarColorIntegration(t *testing.T) {
	tests := []struct {
		name      string
		iCal      string
		wantName  string
		wantColor string
	}{
		{
			name: "None",
			iCal: "BEGIN:VCALENDAR\nVERSION:2.0\nEND:VCALENDAR",
		},
		{
			name:      "NameAndColorName",
			iCal:      "BEGIN:VCALENDAR\nVERSION:2.0\nX-WR-CALNAME:Some Calendar\nCOLOR:lightblue\nEND:VCALENDAR",
			wantName:  "Some Calendar",
			wantColor: "lightblue",
		},
		{
			name:      "HexColor",
			iCal:      "BEGIN:VCALENDAR\nVERSION:2.0\nCOLOR:#123456\nEND:VCALENDAR",
			wantColor: "#123456",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cal, err := ParseCalendar(strings.NewReader(tt.iCal))
			if err != nil {
				t.Fatalf("ParseCalendar error: %v", err)
			}

			// Name validation (X-WR-CALNAME is accessed via properties currently)
			nameProp := cal.GetProperty(PropertyXWRCalName)
			if tt.wantName != "" {
				if nameProp == nil || nameProp.Value != tt.wantName {
					t.Errorf("got name %v, want %v", nameProp, tt.wantName)
				}
			}

			colorProp := cal.GetColor()
			if tt.wantColor == "" {
				if colorProp != nil || cal.GetColorAsString() != "" {
					t.Errorf("expected missing COLOR property, got %v", colorProp)
				}
			} else {
				if colorProp == nil {
					t.Errorf("expected COLOR property")
				} else if got := cal.GetColorAsString(); got != tt.wantColor {
					t.Errorf("got color %v, want %v", got, tt.wantColor)
				}
			}
		})
	}
}

func TestWithUnknownPropertyHandler_CalendarLevel(t *testing.T) {
	input := `BEGIN:VCALENDAR
VERSION:2.0
X-CUSTOM-FIELD:test
PRODID:-//Test//Test//EN
END:VCALENDAR
`

	var states []string
	cal, err := ParseCalendarWithOptions(strings.NewReader(input),
		WithUnknownPropertyHandler(func(cal *Calendar, state string, cl *BaseProperty) error {
			states = append(states, state)
			cal.CalendarProperties = append(cal.CalendarProperties, CalendarProperty{*cl})
			return nil
		}),
	)
	if !assert.NoError(t, err) {
		return
	}

	assert.Equal(t, []string{"properties"}, states)
	found := false
	for _, p := range cal.CalendarProperties {
		if p.IANAToken == "X-CUSTOM-FIELD" {
			found = true
			assert.Equal(t, "test", p.Value)
		}
	}
	assert.True(t, found, "expected recovered calendar-level property")
}

func TestStrictUnknownCalendarPropertyHandler_AllowsExperimentalXProperty(t *testing.T) {
	input := `BEGIN:VCALENDAR
VERSION:2.0
X-CUSTOM-FIELD:test
PRODID:-//Test//Test//EN
END:VCALENDAR
`

	cal, err := ParseCalendarWithOptions(strings.NewReader(input),
		WithUnknownPropertyHandler(StrictUnknownCalendarPropertyHandler),
	)
	if !assert.NoError(t, err) {
		return
	}

	found := false
	for _, p := range cal.CalendarProperties {
		if p.IANAToken == "X-CUSTOM-FIELD" {
			found = true
			assert.Equal(t, "test", p.Value)
		}
	}
	assert.True(t, found, "expected experimental calendar property to be preserved")
}

func TestStrictUnknownCalendarPropertyHandler_RejectsNonExperimentalProperty(t *testing.T) {
	input := `BEGIN:VCALENDAR
VERSION:2.0
BAD-CALENDAR-PROP:test
PRODID:-//Test//Test//EN
END:VCALENDAR
`

	_, err := ParseCalendarWithOptions(strings.NewReader(input),
		WithUnknownPropertyHandler(StrictUnknownCalendarPropertyHandler),
	)
	if assert.Error(t, err) {
		assert.Contains(t, err.Error(), "unknown calendar property")
	}
}

func TestParseCalendarWithOptions_StrictUnknownComponentHandlerRejectsUnknown(t *testing.T) {
	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
BEGIN:FOO
SUMMARY:unsupported
END:FOO
END:VCALENDAR
`

	_, err := ParseCalendarWithOptions(strings.NewReader(input), WithUnknownComponentHandler(StrictUnknownComponentHandler))
	if assert.Error(t, err) {
		assert.Contains(t, err.Error(), "unknown component")
	}
}

func TestParseCalendarWithOptions_StrictUnknownComponentHandlerAllowsExperimentalXComponent(t *testing.T) {
	input := `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//Test//EN
BEGIN:X-FOO
SUMMARY:experimental
END:X-FOO
END:VCALENDAR
`

	cal, err := ParseCalendarWithOptions(strings.NewReader(input), WithUnknownComponentHandler(StrictUnknownComponentHandler))
	if !assert.NoError(t, err) {
		return
	}
	if assert.Len(t, cal.Components, 1) {
		general, ok := cal.Components[0].(*GeneralComponent)
		if assert.True(t, ok) {
			assert.Equal(t, "X-FOO", general.Token)
			assert.Equal(t, "experimental", general.GetProperty(ComponentPropertySummary).Value)
		}
	}
}

//go:embed testdata/calendar_props_after_component.ics
var lateCalendarPropertyFeed string

// Feeds that put calendar-level properties after VTIMEZONE (seen from
// spreefolk.de with REFRESH-INTERVAL, X-PUBLISHED-TTL and X-MS-OLK-*) must
// still parse, and the properties must be kept on the calendar.
func TestParseCalendarAcceptsCalendarPropsAfterComponent(t *testing.T) {
	feed := lateCalendarPropertyFeed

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

// Compile-time checks guaranteeing backward compatibility of existing public API signatures.
var (
	_ func(*ComponentBase) (time.Time, error)                     = (*ComponentBase).GetStartAt
	_ func(*ComponentBase) (time.Time, error)                     = (*ComponentBase).GetEndAt
	_ func(*ComponentBase) (time.Time, error)                     = (*ComponentBase).GetAllDayStartAt
	_ func(*ComponentBase) (time.Time, error)                     = (*ComponentBase).GetLastModifiedAt
	_ func(*ComponentBase) (time.Time, error)                     = (*ComponentBase).GetDtStampTime
	_ func(*ComponentBase) (time.Time, error)                     = (*ComponentBase).GetRecurrenceID
	_ func(*ComponentBase) ([]time.Time, error)                   = (*ComponentBase).GetRDates
	_ func(*ComponentBase) ([]time.Time, error)                   = (*ComponentBase).GetExDates
	_ func(*ComponentBase) ([]*RecurrenceRule, error)             = (*ComponentBase).GetRRules
	_ func(*ComponentBase) ([]*RecurrenceRule, error)             = (*ComponentBase).GetExRules
	_ func(*ComponentBase, time.Duration) error                   = (*ComponentBase).SetDuration
	_ func(*CalendarStream) (*ContentLine, int, error)            = (*CalendarStream).ReadLine
	_ func(*VEvent) (time.Time, error)                            = (*VEvent).GetAllDayEndAt
	_ func(*VEvent) (time.Time, error)                            = (*VEvent).GetAllDayDueAt
	_ func(*VTodo) (time.Time, error)                             = (*VTodo).GetDueAt
	_ func(*VTodo) (time.Time, error)                             = (*VTodo).GetAllDayDueAt
	_ func(*Calendar, ...any) string                              = (*Calendar).Serialize
	_ func(string) string                                         = ToText
	_ func(string) string                                         = FromText
	_ func(ContentLine) (*BaseProperty, error)                    = ParseProperty
	_ func(string) (*RecurrenceRule, error)                       = ParseRecurrenceRule
	_ func(string) (Duration, error)                              = ParseDuration
	_ func(*VEvent, time.Time, ...any) (bool, error)              = (*VEvent).IsDuring
	_ func(*VEvent, ...any) (EventInterval, error)                = (*VEvent).Interval
	_ func(*ComponentBase, ...any) ([]RecurrenceDateValue, error) = (*ComponentBase).GetRDateValues
	_ func(*ComponentBase, ...any) ([]RecurrenceDateValue, error) = (*ComponentBase).GetExDateValues
)

func TestBackwardCompatibilityDefaultsAndMergedFeatures(t *testing.T) {
	t.Run("historical time.Local default for floating DTSTART", func(t *testing.T) {
		raw := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Compat//EN\r\nBEGIN:VEVENT\r\nUID:compat-local\r\nDTSTAMP:20240101T000000Z\r\nDTSTART:20240615T100000\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		cal, err := ParseCalendar(strings.NewReader(raw))
		require.NoError(t, err)
		got, err := cal.Events()[0].GetStartAt()
		require.NoError(t, err)
		assert.Equal(t, time.Date(2024, 6, 15, 10, 0, 0, 0, time.Local), got)
	})

	t.Run("legacy setters write UTC regardless of input location", func(t *testing.T) {
		loc := time.FixedZone("Custom", 5*3600)
		ts := time.Date(2024, 6, 15, 12, 0, 0, 0, loc)
		e := NewEvent("utc-compat")
		e.SetStartAt(ts)
		e.SetEndAt(ts.Add(time.Hour))
		assert.Equal(t, "20240615T070000Z", e.GetProperty(ComponentPropertyDtStart).Value)
		assert.Equal(t, "20240615T080000Z", e.GetProperty(ComponentPropertyDtEnd).Value)
	})

	t.Run("default ToText and Serialize preserve existing byte strings", func(t *testing.T) {
		cal := NewCalendar()
		ev := cal.AddEvent("raw-bytes")
		ev.SetSummary("ABC\x00DEF")
		assert.Contains(t, cal.Serialize(), "SUMMARY:ABC\x00DEF")
		assert.Equal(t, "ABC\x00DEF", ToText("ABC\x00DEF"))
	})

	t.Run("default ParseCalendar structs remain comparable via Equal", func(t *testing.T) {
		raw := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Eq//EN\r\nBEGIN:VEVENT\r\nUID:eq\r\nSUMMARY:Hi\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		c1, err := ParseCalendar(strings.NewReader(raw))
		require.NoError(t, err)
		c2, err := ParseCalendar(strings.NewReader(c1.Serialize()))
		require.NoError(t, err)
		assert.Equal(t, c1, c2)
	})

	t.Run("merged features 133 144 165 166 remain intact", func(t *testing.T) {
		cal := NewCalendar()
		cal.SetColor("rebeccapurple") // #144
		ev := cal.AddEvent("merged-features")
		ev.SetColor("teal")                                               // #144
		ev.AddProperty(ComponentPropertyCategories, `Finance\, Q4,Board`) // #165
		ev.AddRrule("FREQ=WEEKLY;BYDAY=MO,FR;COUNT=4")                    // #133
		ev.AddProperty(ComponentProperty("X-CUSTOM-FIELD"), "ext-val")    // #166

		out := cal.Serialize(WithNewLineWindows)
		assert.Contains(t, out, "COLOR:rebeccapurple\r\n")
		assert.Contains(t, out, "CATEGORIES:Finance\\, Q4,Board\r\n")
		assert.Contains(t, out, "X-CUSTOM-FIELD:ext-val\r\n")

		parsed, err := ParseCalendar(strings.NewReader(out))
		require.NoError(t, err)
		pev := parsed.Events()[0]
		assert.Equal(t, "rebeccapurple", parsed.CalendarProperties[2].Value)
		assert.Equal(t, "teal", pev.GetProperty(ComponentPropertyColor).Value)
		assert.Equal(t, `Finance\, Q4,Board`, pev.GetProperty(ComponentPropertyCategories).Value)
		rules, err := pev.GetRRules()
		require.NoError(t, err)
		require.Len(t, rules, 1)
		assert.Equal(t, FrequencyWeekly, rules[0].Freq)
		assert.Equal(t, 4, rules[0].Count)
	})

	t.Run("unkeyed 15-field RecurrenceRule literal matches v0.3.8 layout", func(t *testing.T) {
		until := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
		r := RecurrenceRule{
			FrequencyDaily,
			until,
			true,
			10,
			2,
			[]int{0},
			[]int{30},
			[]int{9},
			[]WeekdayNum{{Day: WeekdayMonday}},
			[]int{1},
			[]int{1},
			[]int{1},
			[]int{6},
			[]int{1},
			WeekdaySunday,
		}
		assert.Equal(t, FrequencyDaily, r.Freq)
		assert.True(t, r.UntilDateOnly)
		assert.Equal(t, "FREQ=DAILY;UNTIL=20260601;COUNT=10;INTERVAL=2;BYSECOND=0;BYMINUTE=30;BYHOUR=9;BYDAY=MO;BYMONTHDAY=1;BYYEARDAY=1;BYWEEKNO=1;BYMONTH=6;BYSETPOS=1;WKST=SU", r.String())
	})
}

//go:embed testdata/rfc_roundtrip.ics
var rfcRoundTripCalendar string

func TestRFCRoundTripComprehensive(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)

	rawICS := rfcRoundTripCalendar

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
