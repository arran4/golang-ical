package ics

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestControlCharPolicies(t *testing.T) {
	input := "A\x00B\x07C\tD\r\nE\x7fF"

	// Default preserves controls and does not alter CR/CRLF.
	cal := NewCalendar()
	ev := cal.AddEvent("preserve-default")
	ev.SetSummary("ABC\x00DEF")
	assert.Contains(t, cal.Serialize(), "SUMMARY:ABC\x00DEF")
	assert.Equal(t, "ABC\x00DEF", ToText("ABC\x00DEF"))

	// PreserveInvalidChars keeps controls unchanged while still escaping TEXT specials.
	gotPreserve, err := ToTextWithOptions(input, WithInvalidCharHandler(PreserveInvalidChars))
	require.NoError(t, err)
	assert.Equal(t, "A\x00B\x07C\tD\r\\nE\x7fF", gotPreserve)

	// StripInvalidChars drops disallowed controls (and normalizes CRLF when enabled).
	gotStrip, err := ToTextWithOptions(input, StripInvalidChars, WithNormalizeLineBreaks(true))
	require.NoError(t, err)
	assert.Equal(t, "ABC\tD\\nEF", gotStrip)

	// RejectInvalidChars fails on disallowed control characters wrapping ErrDisallowedControlChar.
	_, err = ToTextWithOptions("ok\x00bad", WithInvalidCharHandler(RejectInvalidChars))
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrDisallowedControlChar)

	// ReplaceInvalidChars substitutes a custom string.
	gotReplace, err := ToTextWithOptions("a\x00b\x07c", ReplaceInvalidChars("?"))
	require.NoError(t, err)
	assert.Equal(t, "a?b?c", gotReplace)

	// SerializeTo with RejectInvalidChars aborts on disallowed controls in TEXT or non-TEXT values.
	cal2 := NewCalendar()
	e2 := cal2.AddEvent("reject")
	e2.SetProperty(ComponentPropertyUrl, "https://example.com/\r\nX-FORGED:yes")
	var out strings.Builder
	err = cal2.SerializeTo(&out, WithInvalidCharHandler(RejectInvalidChars))
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrDisallowedControlChar)

	// WithStandardsSerialization strips CR/LF from non-TEXT values to prevent line injection.
	serialized := cal2.Serialize(WithStandardsSerialization())
	assert.NotContains(t, serialized, "\r\nX-FORGED:yes")
	assert.Contains(t, serialized, "URL:https://example.com/X-FORGED:yes\r\n")

	// Reject unsupported option arguments in ToTextWithOptions.
	_, err = ToTextWithOptions("hello", "bad-option")
	assert.ErrorIs(t, err, ErrInvalidOpArg)
}

func TestRFC6868ParametersRoundTripAndMemory(t *testing.T) {
	codec := RFC6868ParameterCodec{}

	// RFC 6868 §3 decoding rules: ^n -> LF, ^^ -> ^, ^' -> ", unknown ^x -> literal ^x.
	decoded, err := codec.Decode(`O^'Brien^nLine 2^^ ^x trailing^`)
	require.NoError(t, err)
	assert.Equal(t, "O\"Brien\nLine 2^ ^x trailing^", decoded)

	rawICS := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Test//Test//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:rfc6868\r\n" +
		"DTSTAMP:20240101T000000Z\r\n" +
		"ORGANIZER;CN=\"Doe, John^nDept ^'A^' ^^2\":mailto:cal@example.com\r\n" +
		"ATTENDEE;CN=\"Smith, Jane^nTeam\":mailto:jane@example.com\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	cal, err := ParseCalendarWithOptions(strings.NewReader(rawICS), WithRFC6868Parameters(true))
	require.NoError(t, err)

	ev := cal.Events()[0]
	org := ev.GetProperty(ComponentPropertyOrganizer)
	require.NotNil(t, org)
	assert.Equal(t, []string{"Doe, John\nDept \"A\" ^2"}, org.ICalParameters["CN"])
	att := ev.GetProperty(ComponentPropertyAttendee)
	require.NotNil(t, att)
	assert.Equal(t, []string{"Smith, Jane\nTeam"}, att.ICalParameters["CN"])

	// Default Serialize remembers the parse-time RFC6868ParameterCodec.
	reSerialized := cal.Serialize(WithNewLineWindows)
	assert.Contains(t, reSerialized, `CN="Smith, Jane^nTeam"`)
	assert.Contains(t, reSerialized, `CN="Doe, John^nDept ^'A^' ^^2"`)

	// Per-call override switches back to legacy encoding.
	legacyOut := cal.Serialize(WithRFC6868Parameters(false), WithNewLineWindows)
	assert.NotContains(t, legacyOut, "^n")
	assert.Contains(t, legacyOut, `CN=Smith\, Jane`)

	// WithStandardsSerialization uses CRLF, strips controls, and encodes RFC 6868.
	calCtrl := NewCalendar()
	eCtrl := calCtrl.AddEvent("std")
	eCtrl.SetSummary("A\x00\r\nB")
	eCtrl.AddAttendee("u@example.com", WithCN("O\"B\x07rien; Inc\nFloor 2"))
	stdOut := calCtrl.Serialize(WithStandardsSerialization())
	assert.Contains(t, stdOut, "SUMMARY:A\\nB\r\n")
	assert.Contains(t, stdOut, "ATTENDEE;CN=\"O^'Brien; Inc^nFloor 2\":mailto:u@example.com\r\n")
}

func TestTextListPreservedWithSanitization(t *testing.T) {
	cal := NewCalendar()
	ev := cal.AddEvent("cats")
	ev.AddProperty(ComponentPropertyCategories, `Work\, Project,Personal,R\x00D`)
	ev.AddProperty(ComponentPropertyResources, "Room\\;101\x07,Projector")

	// Under WithStandardsSerialization, CATEGORIES/RESOURCES commas/escapes remain intact (#165),
	// while disallowed control characters are still sanitized.
	ev2 := NewCalendar()
	ev2.AddEvent("cats").SetProperty(ComponentPropertyCategories, `Work\, Project,Personal`)
	out := ev2.Serialize(WithStandardsSerialization())
	assert.Contains(t, out, `CATEGORIES:Work\, Project,Personal`+"\r\n")

	cal3 := NewCalendar()
	e3 := cal3.AddEvent("ctrl-cats")
	e3.SetProperty(ComponentPropertyCategories, "A\x00\\,B,C\r\nD")
	out3 := cal3.Serialize(WithStandardsSerialization())
	assert.Contains(t, out3, `CATEGORIES:A\,B,C\nD`+"\r\n")
}

func TestIssue7UTF8AndEdgeLineFolding(t *testing.T) {
	// Multi-byte UTF-8 characters must never be split mid-rune across fold boundaries.
	emojiSummary := strings.Repeat("📅", 30)
	cal := NewCalendar()
	ev := cal.AddEvent("utf8-fold")
	ev.SetSummary(emojiSummary)

	folded := cal.Serialize(WithNewLineWindows)
	for _, line := range strings.Split(folded, "\r\n") {
		assert.LessOrEqual(t, len(line), 75)
		assert.True(t, utf8.ValidString(line), "folded line must remain valid UTF-8: %q", line)
	}
	parsed, err := ParseCalendar(strings.NewReader(folded))
	require.NoError(t, err)
	assert.Equal(t, emojiSummary, parsed.Events()[0].GetProperty(ComponentPropertySummary).Value)

	// Invalid UTF-8 bytes must advance cleanly without panic or out-of-bounds slice.
	invalid := "abcdef\xff\xfeghij"
	prefix := trimUT8StringUpTo(7, invalid)
	assert.Equal(t, "abcdef\xff", prefix)

	// Extreme WithLineLength values (0 disables folding, 1 folds rune-by-rune without infinite loop).
	noFold := cal.Serialize(WithLineLength(0), WithNewLineWindows)
	assert.Contains(t, noFold, "SUMMARY:"+emojiSummary+"\r\n")

	tinyFold := NewCalendar()
	tinyFold.AddEvent("tiny").SetSummary("ABCDE")
	out1 := tinyFold.Serialize(WithLineLength(1), WithNewLineWindows)
	assert.Contains(t, out1, "\r\n ")
}

func TestIssue122AttachBinaryValueCase(t *testing.T) {
	icsText := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Test//Test//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:issue-122\r\n" +
		"DTSTAMP:20240101T000000Z\r\n" +
		"ATTACH;FMTTYPE=text/plain;ENCODING=BASE64;VALUE=binary:SGVsbG8sIFdvcmxkIQ==\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	cal, err := ParseCalendar(strings.NewReader(icsText))
	require.NoError(t, err)
	ev := cal.Events()[0]
	prop := ev.GetProperty(ComponentPropertyAttach)
	require.NotNil(t, prop)
	assert.Equal(t, ValueDataTypeBinary, prop.GetValueType())
	assert.Equal(t, "SGVsbG8sIFdvcmxkIQ==", prop.Value)

	serialized := cal.Serialize(WithNewLineWindows)
	assert.Contains(t, serialized, "ATTACH;ENCODING=BASE64;FMTTYPE=text/plain;VALUE=binary:SGVsbG8sIFdvcmxkIQ==")
}
