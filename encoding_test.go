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

	// SerializeTo with WithStandardsSerialization rejects disallowed controls by default.
	cal2 := NewCalendar()
	e2 := cal2.AddEvent("reject")
	e2.SetProperty(ComponentPropertyUrl, "https://example.com/\r\nX-FORGED:yes")
	var out strings.Builder
	err = cal2.SerializeTo(&out, WithInvalidCharHandler(RejectInvalidChars))
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrDisallowedControlChar)

	out.Reset()
	err = cal2.SerializeTo(&out, WithStandardsSerialization())
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrDisallowedControlChar)

	// Explicit StripInvalidChars strips CR/LF from non-TEXT values to prevent line injection.
	serialized := cal2.Serialize(WithStandardsSerialization(), WithInvalidCharHandler(StripInvalidChars))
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

	// WithStandardsSerialization rejects disallowed controls (\x00, \x07) while normalizing line breaks and encoding RFC 6868.
	calCtrl := NewCalendar()
	eCtrl := calCtrl.AddEvent("std")
	eCtrl.SetSummary("A\x00\r\nB")
	eCtrl.AddAttendee("u@example.com", WithCN("O\"B\x07rien; Inc\nFloor 2"))
	var stdBuf strings.Builder
	err = calCtrl.SerializeTo(&stdBuf, WithStandardsSerialization())
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrDisallowedControlChar)

	// Clean values under WithStandardsSerialization use CRLF, normalized line breaks, and RFC 6868.
	calClean := NewCalendar()
	eClean := calClean.AddEvent("std-clean")
	eClean.SetSummary("A\r\nB")
	eClean.AddAttendee("u@example.com", WithCN("O\"Brien; Inc\nFloor 2"))
	stdClean := calClean.Serialize(WithStandardsSerialization())
	assert.Contains(t, stdClean, "SUMMARY:A\\nB\r\n")
	assert.Contains(t, stdClean, "ATTENDEE;CN=\"O^'Brien; Inc^nFloor 2\":mailto:u@example.com\r\n")

	// WithStandardsSerialization + explicit StripInvalidChars drops \x00 and \x07 while preserving \r\n->\n in TEXT.
	stdOut := calCtrl.Serialize(WithStandardsSerialization(), WithInvalidCharHandler(StripInvalidChars))
	assert.Contains(t, stdOut, "SUMMARY:A\\nB\r\n")
	assert.Contains(t, stdOut, "ATTENDEE;CN=\"O^'Brien; Inc^nFloor 2\":mailto:u@example.com\r\n")
}

func TestTextListPreservedWithSanitization(t *testing.T) {
	// Under WithStandardsSerialization, CATEGORIES/RESOURCES commas/escapes remain intact (#165).
	ev2 := NewCalendar()
	ev2.AddEvent("cats").SetProperty(ComponentPropertyCategories, `Work\, Project,Personal`)
	out := ev2.Serialize(WithStandardsSerialization())
	assert.Contains(t, out, `CATEGORIES:Work\, Project,Personal`+"\r\n")

	// Disallowed controls reject under WithStandardsSerialization and strip when StripInvalidChars is explicitly selected.
	cal3 := NewCalendar()
	e3 := cal3.AddEvent("ctrl-cats")
	e3.SetProperty(ComponentPropertyCategories, "A\x00\\,B,C\r\nD")
	var b3 strings.Builder
	err := cal3.SerializeTo(&b3, WithStandardsSerialization())
	assert.ErrorIs(t, err, ErrDisallowedControlChar)
	out3 := cal3.Serialize(WithStandardsSerialization(), WithInvalidCharHandler(StripInvalidChars))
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

func TestContextualInvalidCharHandlingAndStructuralChecks(t *testing.T) {
	t.Run("InvalidCharContext metadata and contextual recovery", func(t *testing.T) {
		cal := NewCalendar()
		ev := cal.AddEvent("ctx-1")
		ev.SetSummary("Hello\x00World")
		ev.SetDescription("Desc\x07Body")
		ev.AddAttendee("u@example.com", WithCN("Jane\x00Doe"))

		var contexts []InvalidCharContext
		handler := InvalidCharHandler(func(ctx InvalidCharContext) (string, error) {
			contexts = append(contexts, ctx)
			if PropertyDescription.Matches(ctx.PropertyName) {
				return "", nil // strip disallowed control in DESCRIPTION
			}
			if ctx.Context == EncodingContextParameterValue && ParameterCn.Matches(ctx.ParameterName) {
				return " ", nil // replace in CN parameter
			}
			return "", ErrDisallowedControlChar
		})

		var buf strings.Builder
		err := cal.SerializeTo(&buf, WithInvalidCharHandler(handler))
		assert.ErrorIs(t, err, ErrDisallowedControlChar) // UID didn't fail; SUMMARY failed

		// Strip DESCRIPTION, reject UID/URL:
		cal2 := NewCalendar()
		ev2 := cal2.AddEvent("bad\x00uid")
		ev2.SetDescription("Desc\x07OK")
		var buf2 strings.Builder
		err = cal2.SerializeTo(&buf2, WithInvalidCharHandler(handler))
		assert.ErrorIs(t, err, ErrDisallowedControlChar)

		// Capture full metadata for TEXT, TEXT_LIST, and PARAMETER_VALUE contexts.
		contexts = nil
		cal3 := NewCalendar()
		ev3 := cal3.AddEvent("meta-1")
		ev3.SetDescription("A\x07B")
		ev3.AddProperty(ComponentPropertyCategories, "Cat1,Cat\x07Two")
		ev3.AddAttendee("a@example.com", &KeyValues{Key: "CN", Value: []string{"First", "Sec\x07ond"}})
		var buf3 strings.Builder
		require.NoError(t, cal3.SerializeTo(&buf3, WithInvalidCharHandler(func(ctx InvalidCharContext) (string, error) {
			contexts = append(contexts, ctx)
			return "_", nil
		}), WithNewLineWindows))

		var sawDesc, sawCat, sawCN bool
		for _, c := range contexts {
			switch c.PropertyName {
			case string(PropertyDescription):
				sawDesc = true
				assert.NotNil(t, c.Property)
				assert.Equal(t, EncodingContextText, c.Context)
				assert.Equal(t, ValueDataTypeText, c.ValueType)
				assert.Equal(t, rune('\x07'), c.Rune)
				assert.Equal(t, byte(0x07), c.Byte)
				assert.Equal(t, 1, c.Offset)
			case string(PropertyCategories):
				sawCat = true
				assert.Equal(t, EncodingContextTextList, c.Context)
			case string(PropertyAttendee):
				sawCN = true
				assert.Equal(t, EncodingContextParameterValue, c.Context)
				assert.Equal(t, "CN", c.ParameterName)
				assert.Equal(t, 1, c.ValueIndex)
			}
		}
		assert.True(t, sawDesc && sawCat && sawCN, "expected all three contexts, got %#v", contexts)
	})

	t.Run("RuneInvalidCharHandler adapter", func(t *testing.T) {
		h := RuneInvalidCharHandler(func(r rune) (string, error) {
			return "[X]", nil
		})
		got, err := ToTextWithOptions("a\x00b", WithInvalidCharHandler(h))
		require.NoError(t, err)
		assert.Equal(t, "a[X]b", got)
	})

	t.Run("grammar-aware replacement re-encoding and control rejection", func(t *testing.T) {
		cal := NewCalendar()
		ev := cal.AddEvent("repl-1")
		ev.SetSummary("A\x00B")
		ev.AddProperty(ComponentPropertyCategories, "Cat\x00One,CatTwo")
		ev.AddAttendee("a@example.com", WithCN("Doe\x00John"))

		var buf strings.Builder
		err := cal.SerializeTo(&buf, WithInvalidCharHandler(ReplaceInvalidChars(",;\\\n:\"")), WithRFC6868Parameters(true), WithNewLineWindows)
		require.NoError(t, err)
		out := buf.String()
		assert.Contains(t, out, `SUMMARY:A\,\;\\\n:"B`)
		assert.Contains(t, out, `CATEGORIES:Cat\,\;\\\n:"One,CatTwo`)

		// Parse back to verify syntax wasn't corrupted by replacement characters.
		parsed, err := ParseCalendarWithOptions(strings.NewReader(out), WithRFC6868Parameters(true))
		require.NoError(t, err)
		pev := parsed.Events()[0]
		assert.Equal(t, "A,;\\\n:\"B", pev.GetProperty(ComponentPropertySummary).Value)
		assert.Equal(t, []string{"Doe,;\\\n:\"John"}, pev.GetProperty(ComponentPropertyAttendee).ICalParameters["CN"])

		// Replacement containing disallowed control characters must be rejected.
		var badBuf strings.Builder
		err = cal.SerializeTo(&badBuf, WithInvalidCharHandler(ReplaceInvalidChars("\x07")))
		assert.ErrorIs(t, err, ErrDisallowedControlChar)
	})

	t.Run("structural identifier sanitization and VALUE consistency", func(t *testing.T) {
		calBadProp := NewCalendar()
		calBadProp.AddEvent("p1").AddProperty(ComponentProperty("BAD\x00PROP"), "val")
		var buf strings.Builder
		assert.ErrorIs(t, calBadProp.SerializeTo(&buf, WithStandardsSerialization()), ErrDisallowedControlChar)
		buf.Reset()
		// Even replacing \x00 with invalid identifier chars like ":" must fail structural validation.
		assert.ErrorIs(t, calBadProp.SerializeTo(&buf, WithInvalidCharHandler(ReplaceInvalidChars(":"))), ErrDisallowedControlChar)

		calBadParam := NewCalendar()
		calBadParam.AddEvent("p2").SetProperty(ComponentPropertySummary, "ok", &KeyValues{Key: "BAD PARAM", Value: []string{"x"}})
		buf.Reset()
		assert.ErrorIs(t, calBadParam.SerializeTo(&buf, WithStandardsSerialization()), ErrDisallowedControlChar)

		// VALUE=TE\x00XT stripped to TEXT changes resolved value type -> ErrInvalidValueType.
		calBadValue := NewCalendar()
		calBadValue.AddEvent("v1").SetProperty(ComponentPropertyDtStart, "20250101", &KeyValues{Key: "VALUE", Value: []string{"DA\x00TE"}})
		buf.Reset()
		err := calBadValue.SerializeTo(&buf, WithInvalidCharHandler(StripInvalidChars))
		assert.ErrorIs(t, err, ErrInvalidValueType)
	})

	t.Run("non-mutation of stored properties during serialization", func(t *testing.T) {
		cal := NewCalendar()
		ev := cal.AddEvent("immut-ser")
		rawSummary := "Hello\x00\r\nWorld"
		rawCN := "O\"Brien\x07\nInc"
		ev.SetSummary(rawSummary)
		ev.AddAttendee("a@example.com", WithCN(rawCN))

		var b strings.Builder
		_ = cal.SerializeTo(&b, WithInvalidCharHandler(RejectInvalidChars))
		_ = cal.Serialize(WithInvalidCharHandler(StripInvalidChars), WithNormalizeLineBreaks(true), WithRFC6868Parameters(true))
		_ = cal.Serialize(WithInvalidCharHandler(ReplaceInvalidChars("?")))

		assert.Equal(t, rawSummary, ev.GetProperty(ComponentPropertySummary).Value)
		assert.Equal(t, []string{rawCN}, ev.GetProperty(ComponentPropertyAttendee).ICalParameters["CN"])
	})
}

func TestExtendedIssue7UnicodeFolding(t *testing.T) {
	samples := []string{
		strings.Repeat("é", 40),       // 2-byte UTF-8
		strings.Repeat("予定会議", 20),    // 3-byte CJK
		strings.Repeat("📅🎉🚀", 15),     // 4-byte emoji
		strings.Repeat("e\u0301", 35), // combining acute accent
		"ASCII-" + strings.Repeat("こんにちは", 8) + "-🌍-" + strings.Repeat("end", 10),
	}

	for _, maxLen := range []int{75, 12, 4, 1, 0} {
		for idx, summary := range samples {
			cal := NewCalendar()
			cal.AddEvent("fold").SetSummary(summary)
			out := cal.Serialize(WithLineLength(maxLen), WithNewLineWindows)

			for _, line := range strings.Split(out, "\r\n") {
				assert.True(t, utf8.ValidString(line), "sample=%d maxLen=%d invalid UTF-8: %q", idx, maxLen, line)
				if maxLen >= 5 && !strings.HasPrefix(line, "BEGIN:") && !strings.HasPrefix(line, "END:") {
					// Folded content lines never split UTF-8 runes and stay within maxLen when maxLen >= 1 (leading space) + 4 (max UTF-8 bytes).
					assert.LessOrEqual(t, len(line), maxLen, "sample=%d maxLen=%d line too long: %q", idx, maxLen, line)
				}
			}

			// Parse back and verify exact round-trip across repeated serialize/parse cycles.
			p1, err := ParseCalendar(strings.NewReader(out))
			require.NoError(t, err)
			assert.Equal(t, summary, p1.Events()[0].GetProperty(ComponentPropertySummary).Value)

			out2 := p1.Serialize(WithLineLength(maxLen), WithNewLineWindows)
			p2, err := ParseCalendar(strings.NewReader(out2))
			require.NoError(t, err)
			assert.Equal(t, summary, p2.Events()[0].GetProperty(ComponentPropertySummary).Value)
		}
	}

	// Verify both SPACE and HTAB continuation whitespace unfold cleanly.
	raw := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Fold//EN\r\nBEGIN:VEVENT\r\nUID:tab-fold\r\nSUMMARY:Hello\r\n\t World\r\n !\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	parsed, err := ParseCalendar(strings.NewReader(raw))
	require.NoError(t, err)
	assert.Equal(t, "Hello World!", parsed.Events()[0].GetProperty(ComponentPropertySummary).Value)
}
