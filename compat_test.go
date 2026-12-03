package ics

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
