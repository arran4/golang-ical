package ics_test

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	ics "github.com/arran4/golang-ical"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDownstreamUsagePatterns verifies public API compatibility from an external
// package, using real-world patterns extracted from downstream Go modules.
func TestDownstreamUsagePatterns(t *testing.T) {
	// Source: github.com/git-calendar/core @ 8cc08efaaeb766adbc6300a765017dd639b19e21 (pkg/core/ical.go)
	t.Run("git-calendar/core date check, ErrorPropertyNotFound, and in-place TZID rewrite", func(t *testing.T) {
		raw := "BEGIN:VCALENDAR\r\n" +
			"VERSION:2.0\r\n" +
			"PRODID:-//Core//EN\r\n" +
			"BEGIN:VEVENT\r\n" +
			"UID:core-1\r\n" +
			"DTSTART;VALUE=DATE:20250615\r\n" +
			"END:VEVENT\r\n" +
			"BEGIN:VEVENT\r\n" +
			"UID:core-2\r\n" +
			"DTSTART;TZID=Eastern Standard Time:20250615T090000\r\n" +
			"END:VEVENT\r\n" +
			"END:VCALENDAR\r\n"

		cal, err := ics.ParseCalendar(strings.NewReader(raw))
		require.NoError(t, err)
		require.Len(t, cal.Events(), 2)

		evDate := cal.Events()[0]
		startProp := evDate.GetProperty(ics.ComponentPropertyDtStart)
		require.NotNil(t, startProp)
		assert.Equal(t, ics.ValueDataTypeDate, startProp.GetValueType())
		_, err = evDate.GetEndAt()
		assert.ErrorIs(t, err, ics.ErrorPropertyNotFound)

		// Mutating TZID slice in event.Properties[i].ICalParameters[string(ics.ParameterTzid)]
		evWin := cal.Events()[1]
		for i := range evWin.Properties {
			tzid := evWin.Properties[i].ICalParameters[string(ics.ParameterTzid)]
			if len(tzid) == 1 && tzid[0] == "Eastern Standard Time" {
				tzid[0] = "America/New_York"
			}
		}
		assert.Contains(t, cal.Serialize(ics.WithNewLineWindows), "TZID=America/New_York")
	})

	// Source: eink-morning-announcements @ bbc54fa40d98e15d4d09e94f560d8afb1e1e4667 (backend/pkg/calendar/parser.go)
	t.Run("eink-morning-announcements TZID parameter inspection and all-day check", func(t *testing.T) {
		raw := "BEGIN:VCALENDAR\r\n" +
			"VERSION:2.0\r\n" +
			"PRODID:-//Eink//EN\r\n" +
			"BEGIN:VEVENT\r\n" +
			"UID:eink-1\r\n" +
			"DTSTART;VALUE=DATE:20250704\r\n" +
			"END:VEVENT\r\n" +
			"BEGIN:VEVENT\r\n" +
			"UID:eink-2\r\n" +
			"DTSTART;TZID=Europe/Oslo:20250704T080000\r\n" +
			"END:VEVENT\r\n" +
			"END:VCALENDAR\r\n"

		cal, err := ics.ParseCalendar(strings.NewReader(raw))
		require.NoError(t, err)

		p0 := cal.Events()[0].GetProperty(ics.ComponentPropertyDtStart)
		assert.True(t, p0 != nil && p0.GetValueType() == ics.ValueDataTypeDate)

		p1 := cal.Events()[1].GetProperty(ics.ComponentPropertyDtStart)
		require.NotNil(t, p1)
		assert.Equal(t, []string{"Europe/Oslo"}, p1.ICalParameters[string(ics.ParameterTzid)])
	})

	// Source: webcal-proxy @ 5d208a0994d8578d8dceecd589e525a528dfb321 (calendar.go, ical.go)
	t.Run("webcal-proxy fallback location migration and parameter forwarding", func(t *testing.T) {
		ny, err := time.LoadLocation("America/New_York")
		require.NoError(t, err)

		raw := "BEGIN:VCALENDAR\r\n" +
			"VERSION:2.0\r\n" +
			"PRODID:-//WebcalProxy//EN\r\n" +
			"BEGIN:VEVENT\r\n" +
			"UID:wp-1\r\n" +
			"DTSTART;VALUE=DATE:20250801\r\n" +
			"DTEND;VALUE=DATE:20250802\r\n" +
			"END:VEVENT\r\n" +
			"BEGIN:VEVENT\r\n" +
			"UID:wp-2\r\n" +
			"DTSTART:20250801T120000Z\r\n" +
			"END:VEVENT\r\n" +
			"END:VCALENDAR\r\n"

		cal, err := ics.ParseCalendar(strings.NewReader(raw))
		require.NoError(t, err)

		// Migrated fallback location pattern (replacing manual time.Local rewriting).
		ev0 := cal.Events()[0]
		start, err := ev0.GetStartAtWithOptions(ics.WithFallbackLocation(ny))
		require.NoError(t, err)
		assert.Equal(t, ny, start.Location())
		assert.Equal(t, time.Date(2025, 8, 1, 0, 0, 0, 0, ny), start)

		// Both ErrorPropertyNotFound and ErrPropertyNotFound continue working.
		_, err = cal.Events()[1].GetEndAtWithOptions(ics.WithFallbackLocation(ny))
		assert.ErrorIs(t, err, ics.ErrorPropertyNotFound)
		assert.ErrorIs(t, err, ics.ErrPropertyNotFound)

		// Parameter forwarding with &ics.KeyValues via SetProperty.
		var props []ics.PropertyParameter
		for k, v := range ev0.GetProperty(ics.ComponentPropertyDtEnd).ICalParameters {
			props = append(props, &ics.KeyValues{Key: k, Value: v})
		}
		target := cal.Events()[1]
		target.SetProperty(ics.ComponentPropertyDtEnd, ev0.GetProperty(ics.ComponentPropertyDtEnd).Value, props...)
		assert.Equal(t, []string{"DATE"}, target.GetProperty(ics.ComponentPropertyDtEnd).ICalParameters["VALUE"])
	})

	// Source: pimtrace @ a975ff653cb7fce7ede3361442918de9ac593e32 (funcs/duration.go, dataformats/icaldata/data.go)
	t.Run("pimtrace DURATION parsing and GetDuration/Interval support", func(t *testing.T) {
		raw := "BEGIN:VCALENDAR\r\n" +
			"VERSION:2.0\r\n" +
			"PRODID:-//Pimtrace//EN\r\n" +
			"BEGIN:VEVENT\r\n" +
			"UID:pt-1\r\n" +
			"DTSTART;TZID=UTC:20250901T100000\r\n" +
			"DURATION:PT1H30M\r\n" +
			"END:VEVENT\r\n" +
			"END:VCALENDAR\r\n"

		cal, err := ics.ParseCalendar(strings.NewReader(raw))
		require.NoError(t, err)
		ev := cal.Events()[0]

		dur, err := ev.GetDuration()
		require.NoError(t, err)
		assert.Equal(t, 90*time.Minute, dur.TimeDuration())

		iv, err := ev.Interval()
		require.NoError(t, err)
		assert.Equal(t, time.Date(2025, 9, 1, 11, 30, 0, 0, time.UTC), iv.End)
	})

	// Source: ics-redact-proxy @ 9d293a4dff8c3fdfe4122d0b24520c99c83cdc67 (internal/ics/filter.go)
	t.Run("ics-redact-proxy partial SerializationConfiguration literal and v0.3.6+ ReadLine signature", func(t *testing.T) {
		serialCfg := &ics.SerializationConfiguration{
			MaxLength:         75,
			PropertyMaxLength: 75,
			NewLine:           string(ics.NewLine),
		}
		p := &ics.BaseProperty{
			IANAToken: "SUMMARY",
			Value:     "Redacted Meeting",
		}
		var out bytes.Buffer
		require.NoError(t, p.SerializeTo(&out, serialCfg))
		assert.Equal(t, "SUMMARY:Redacted Meeting\n", out.String())

		// Note: ics-redact-proxy pinned v0.3.4 (2-return ReadLine); since v0.3.6 / v0.3.8 / master,
		// ReadLine returns (*ContentLine, int, error). Verify v0.3.8 streaming contract remains intact.
		stream := ics.NewCalendarStream(strings.NewReader("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nEND:VCALENDAR\r\n"))
		var lines []string
		for {
			l, lineNo, err := stream.ReadLine()
			if l != nil && len(*l) > 0 {
				assert.Positive(t, lineNo)
				lines = append(lines, string(*l))
			}
			if errors.Is(err, io.EOF) {
				break
			}
			require.NoError(t, err)
		}
		assert.Equal(t, []string{"BEGIN:VCALENDAR", "VERSION:2.0", "END:VCALENDAR"}, lines)
	})
}
