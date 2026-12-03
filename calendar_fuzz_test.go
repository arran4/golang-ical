//go:build go1.18
// +build go1.18

package ics

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func FuzzParseCalendar(f *testing.F) {
	ics, err := os.ReadFile("testdata/timeparsing.ics")
	require.NoError(f, err)
	f.Add(ics)
	f.Fuzz(func(t *testing.T, ics []byte) {
		_, err := ParseCalendar(bytes.NewReader(ics))
		t.Log(err)
	})
}

func FuzzParseProperty(f *testing.F) {
	f.Add("SUMMARY;LANGUAGE=en-US:Hello\\, World\\; Line\\nTwo")
	f.Add("ATTENDEE;CN=\"O^'Brien\":mailto:user@example.com")
	f.Add("DTSTART;VALUE=DATE:20241015")
	f.Fuzz(func(t *testing.T, line string) {
		_, _ = ParseProperty(ContentLine(line))
		_, _ = ParsePropertyWithOptions(ContentLine(line), WithRFC6868Parameters(true))
	})
}

func FuzzParseDuration(f *testing.F) {
	f.Add("PT0S")
	f.Add("P15DT5H0M20S")
	f.Add("-P1DT3H")
	f.Add("P7W")
	f.Add("PT999999999999999999999H")
	f.Fuzz(func(t *testing.T, raw string) {
		d, err := ParseDuration(raw)
		if err == nil {
			_ = d.String()
			_ = d.TimeDuration()
			_ = d.IsNegative()
			_ = d.IsZero()
		}
	})
}

func FuzzParseRecurrenceRule(f *testing.F) {
	f.Add("FREQ=DAILY;INTERVAL=2;UNTIL=20251231T235959Z")
	f.Add("FREQ=WEEKLY;BYDAY=MO,WE,FR;UNTIL=20260301T100000")
	f.Add("RSCALE=HEBREW;FREQ=YEARLY;BYYEARDAY=385")
	f.Fuzz(func(t *testing.T, raw string) {
		_ = ValidateRecurrenceRuleString(raw)
		r, err := ParseRecurrenceRule(raw)
		if err == nil && r != nil {
			_ = r.String()
		}
	})
}

func FuzzTrimUTF8StringUpTo(f *testing.F) {
	f.Add(75, "Hello 📅🎉 世界 test string with <tags> and spaces")
	f.Add(5, "abc\xff\xfedef")
	f.Add(0, "nonempty")
	f.Fuzz(func(t *testing.T, maxLen int, s string) {
		prefix := trimUT8StringUpTo(maxLen, s)
		if len(prefix) > len(s) {
			t.Fatalf("prefix longer than input: %d > %d", len(prefix), len(s))
		}
		if len(s) > 0 && len(prefix) == 0 {
			t.Fatalf("failed to make progress on non-empty input %q with maxLen=%d", s, maxLen)
		}
		if !strings.HasPrefix(s, prefix) {
			t.Fatalf("result %q is not a prefix of %q", prefix, s)
		}
	})
}

func FuzzRFC6868ParameterRoundTrip(f *testing.F) {
	f.Add("plain value", false)
	f.Add("O\"Brien\nLine^2; extra", true)
	f.Fuzz(func(t *testing.T, value string, quoted bool) {
		codec := RFC6868ParameterCodec{}
		encoded, err := codec.Encode(value, quoted, StripInvalidChars)
		if err != nil {
			return
		}
		if len(encoded) >= 2 && encoded[0] == '"' && encoded[len(encoded)-1] == '"' {
			encoded = encoded[1 : len(encoded)-1]
		}
		_, _ = codec.Decode(encoded)
	})
}
