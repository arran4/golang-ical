package ics

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseRecurrenceRule(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    *RecurrenceRule
		wantErr bool
	}{
		{
			name:  "simple daily with count",
			input: "FREQ=DAILY;COUNT=10",
			want: &RecurrenceRule{
				Freq:     FrequencyDaily,
				Count:    10,
				Interval: 1,
			},
		},
		{
			name:  "yearly with BYMONTH and BYDAY",
			input: "FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU",
			want: &RecurrenceRule{
				Freq:     FrequencyYearly,
				Interval: 1,
				ByMonth:  []int{10},
				ByDay:    []WeekdayNum{{OrdWeek: -1, Day: WeekdaySunday}},
			},
		},
		{
			name:  "weekly with interval and multiple days",
			input: "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE,FR",
			want: &RecurrenceRule{
				Freq:     FrequencyWeekly,
				Interval: 2,
				ByDay: []WeekdayNum{
					{Day: WeekdayMonday},
					{Day: WeekdayWednesday},
					{Day: WeekdayFriday},
				},
			},
		},
		{
			name:  "monthly with BYMONTHDAY",
			input: "FREQ=MONTHLY;BYMONTHDAY=15",
			want: &RecurrenceRule{
				Freq:       FrequencyMonthly,
				Interval:   1,
				ByMonthDay: []int{15},
			},
		},
		{
			name:  "monthly with ordinal BYDAY",
			input: "FREQ=MONTHLY;BYDAY=2MO",
			want: &RecurrenceRule{
				Freq:     FrequencyMonthly,
				Interval: 1,
				ByDay:    []WeekdayNum{{OrdWeek: 2, Day: WeekdayMonday}},
			},
		},
		{
			name:  "yearly with UNTIL (datetime)",
			input: "FREQ=YEARLY;UNTIL=20251231T235959Z",
			want: &RecurrenceRule{
				Freq:     FrequencyYearly,
				Interval: 1,
				Until:    time.Date(2025, 12, 31, 23, 59, 59, 0, time.UTC),
			},
		},
		{
			name:  "yearly with UNTIL (date only)",
			input: "FREQ=YEARLY;UNTIL=20251231",
			want: &RecurrenceRule{
				Freq:          FrequencyYearly,
				Interval:      1,
				Until:         time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC),
				UntilDateOnly: true,
			},
		},
		{
			name:  "with WKST",
			input: "FREQ=WEEKLY;WKST=SU",
			want: &RecurrenceRule{
				Freq:     FrequencyWeekly,
				Interval: 1,
				Wkst:     WeekdaySunday,
			},
		},
		{
			name:  "complex with multiple BY rules",
			input: "FREQ=YEARLY;BYMONTH=3;BYDAY=SU;BYHOUR=2;BYMINUTE=0;BYSECOND=0",
			want: &RecurrenceRule{
				Freq:     FrequencyYearly,
				Interval: 1,
				ByMonth:  []int{3},
				ByDay:    []WeekdayNum{{Day: WeekdaySunday}},
				ByHour:   []int{2},
				ByMinute: []int{0},
				BySecond: []int{0},
			},
		},
		{
			name:  "with BYSETPOS",
			input: "FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1",
			want: &RecurrenceRule{
				Freq:     FrequencyMonthly,
				Interval: 1,
				ByDay: []WeekdayNum{
					{Day: WeekdayMonday}, {Day: WeekdayTuesday}, {Day: WeekdayWednesday},
					{Day: WeekdayThursday}, {Day: WeekdayFriday},
				},
				BySetPos: []int{-1},
			},
		},
		{
			name:  "with BYYEARDAY and BYWEEKNO",
			input: "FREQ=YEARLY;BYYEARDAY=1,100,200;BYWEEKNO=20",
			want: &RecurrenceRule{
				Freq:      FrequencyYearly,
				Interval:  1,
				ByYearDay: []int{1, 100, 200},
				ByWeekNo:  []int{20},
			},
		},
		{
			name:    "missing FREQ",
			input:   "COUNT=10",
			wantErr: true,
		},
		{
			name:    "invalid FREQ",
			input:   "FREQ=BIWEEKLY",
			wantErr: true,
		},
		{
			name:    "invalid BYDAY",
			input:   "FREQ=WEEKLY;BYDAY=XX",
			wantErr: true,
		},
		{
			// RFC 5545 Section 3.3.10: ordwk = 1*2DIGIT ;1 to 53.
			// A zero ordinal is not representable by the grammar and must not
			// be silently treated as "no ordinal" (OrdWeek == 0).
			name:    "invalid BYDAY zero ordinal",
			input:   "FREQ=MONTHLY;BYDAY=0MO",
			wantErr: true,
		},
		{
			name:    "invalid BYDAY negative zero ordinal",
			input:   "FREQ=MONTHLY;BYDAY=-0MO",
			wantErr: true,
		},
		{
			name:    "invalid BYDAY ordinal above 53",
			input:   "FREQ=MONTHLY;BYDAY=54MO",
			wantErr: true,
		},
		{
			name:    "invalid BYDAY ordinal below -53",
			input:   "FREQ=MONTHLY;BYDAY=-54MO",
			wantErr: true,
		},
		{
			name:  "valid BYDAY boundary ordinals",
			input: "FREQ=MONTHLY;BYDAY=53MO,-53SU",
			want: &RecurrenceRule{
				Freq:     FrequencyMonthly,
				Interval: 1,
				ByDay:    []WeekdayNum{{OrdWeek: 53, Day: WeekdayMonday}, {OrdWeek: -53, Day: WeekdaySunday}},
			},
		},
		{
			name:    "invalid COUNT",
			input:   "FREQ=DAILY;COUNT=abc",
			wantErr: true,
		},
		{
			name:    "empty string",
			input:   "",
			wantErr: true,
		},
		{
			name:  "unknown keys are ignored per RFC 5545",
			input: "FREQ=DAILY;X-CUSTOM=foo;COUNT=5",
			want: &RecurrenceRule{
				Freq:     FrequencyDaily,
				Count:    5,
				Interval: 1,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseRecurrenceRule(tt.input)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want.Freq, got.Freq)
			assert.Equal(t, tt.want.Count, got.Count)
			assert.Equal(t, tt.want.Interval, got.Interval)
			assert.Equal(t, tt.want.ByMonth, got.ByMonth)
			assert.Equal(t, tt.want.ByDay, got.ByDay)
			assert.Equal(t, tt.want.ByMonthDay, got.ByMonthDay)
			assert.Equal(t, tt.want.ByYearDay, got.ByYearDay)
			assert.Equal(t, tt.want.ByWeekNo, got.ByWeekNo)
			assert.Equal(t, tt.want.ByHour, got.ByHour)
			assert.Equal(t, tt.want.ByMinute, got.ByMinute)
			assert.Equal(t, tt.want.BySecond, got.BySecond)
			assert.Equal(t, tt.want.BySetPos, got.BySetPos)
			assert.Equal(t, tt.want.Wkst, got.Wkst)
			if !tt.want.Until.IsZero() {
				assert.True(t, tt.want.Until.Equal(got.Until), "Until: want %v, got %v", tt.want.Until, got.Until)
				assert.Equal(t, tt.want.UntilDateOnly, got.UntilDateOnly)
			}
		})
	}
}

func TestRecurrenceRuleString(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "simple daily",
			input: "FREQ=DAILY;COUNT=10",
			want:  "FREQ=DAILY;COUNT=10",
		},
		{
			name:  "yearly with BYMONTH and BYDAY",
			input: "FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU",
			want:  "FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10",
		},
		{
			name:  "weekly with interval",
			input: "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE,FR",
			want:  "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE,FR",
		},
		{
			name:  "with UNTIL datetime",
			input: "FREQ=YEARLY;UNTIL=20251231T235959Z",
			want:  "FREQ=YEARLY;UNTIL=20251231T235959Z",
		},
		{
			name:  "with UNTIL date only",
			input: "FREQ=YEARLY;UNTIL=20251231",
			want:  "FREQ=YEARLY;UNTIL=20251231",
		},
		{
			name:  "with WKST",
			input: "FREQ=WEEKLY;WKST=SU",
			want:  "FREQ=WEEKLY;WKST=SU",
		},
		{
			name:  "midnight UTC UNTIL round-trips as datetime not date-only",
			input: "FREQ=YEARLY;UNTIL=20251231T000000Z",
			want:  "FREQ=YEARLY;UNTIL=20251231T000000Z",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rule, err := ParseRecurrenceRule(tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.want, rule.String())
		})
	}
}

func TestRecurrenceRuleStringUntilIsUTC(t *testing.T) {
	// UNTIL is written with a literal "Z", so a non-UTC Until has to be
	// converted rather than formatted in place (RFC 5545 3.3.10).
	jst := time.FixedZone("JST", 9*60*60)
	until := time.Date(2026, 3, 1, 10, 0, 0, 0, jst)

	r := &RecurrenceRule{Freq: FrequencyDaily, Until: until}
	assert.Equal(t, "FREQ=DAILY;UNTIL=20260301T010000Z", r.String())

	back, tv, err := ParseRecurrenceRuleWithTemporal(r.String())
	require.NoError(t, err)
	assert.True(t, back.Until.Equal(until),
		"round trip moved the instant: got %s, want %s", back.Until.UTC(), until.UTC())
	assert.False(t, back.UntilDateOnly)
	_, isUTC := tv.(UTCDateTime)
	assert.True(t, isUTC)
}

func TestRecurrenceRuleUntilFloatingAndStringForStart(t *testing.T) {
	t.Run("floating UNTIL preserves temporal kind via ParseRecurrenceRuleWithTemporal", func(t *testing.T) {
		raw := "FREQ=WEEKLY;UNTIL=20260301T100000"
		r, tv, err := ParseRecurrenceRuleWithTemporal(raw)
		require.NoError(t, err)
		assert.False(t, r.UntilDateOnly)
		ftv, ok := tv.(FloatingDateTime)
		require.True(t, ok)
		assert.Equal(t, "20260301T100000", ftv.String())
		formatted, err := r.StringForStart(FloatingDateTime{Year: 2026, Month: time.March, Day: 1, Hour: 9})
		require.NoError(t, err)
		assert.Equal(t, raw, formatted)
		// Default String() continues to emit UTC Z per PR #154 / v0.3.8 struct compatibility.
		assert.NotEmpty(t, r.String())
	})

	t.Run("date-only UNTIL preserves wall-clock across offsets", func(t *testing.T) {
		ny := time.FixedZone("EST", -5*3600)
		r := &RecurrenceRule{
			Freq:          FrequencyDaily,
			Until:         time.Date(2026, 3, 1, 0, 0, 0, 0, ny),
			UntilDateOnly: true,
		}
		assert.Equal(t, "FREQ=DAILY;UNTIL=20260301", r.String())
	})

	t.Run("StringForStart validates RFC 5545 3.3.10 and Erratum 4414", func(t *testing.T) {
		dateStart := CivilDate{Year: 2026, Month: time.March, Day: 1}
		floatStart := FloatingDateTime{Year: 2026, Month: time.March, Day: 1, Hour: 9}
		utcStart := UTCDateTime{Time: time.Date(2026, time.March, 1, 9, 0, 0, 0, time.UTC)}
		jst := time.FixedZone("JST", 9*3600)
		zonedStart := ZonedDateTime{
			Year: 2026, Month: time.March, Day: 1, Hour: 9,
			TZID: "Asia/Tokyo", Location: jst,
		}

		dateRule := &RecurrenceRule{
			Freq:          FrequencyDaily,
			Until:         time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
			UntilDateOnly: true,
		}
		floatRule := &RecurrenceRule{
			Freq:  FrequencyDaily,
			Until: time.Date(2026, 4, 1, 9, 0, 0, 0, jst),
		}
		utcRule := &RecurrenceRule{
			Freq:  FrequencyDaily,
			Until: time.Date(2026, 4, 1, 9, 0, 0, 0, jst),
		}
		noUntilRule := &RecurrenceRule{Freq: FrequencyDaily, Count: 5}

		got, err := dateRule.StringForStart(dateStart)
		require.NoError(t, err)
		assert.Equal(t, "FREQ=DAILY;UNTIL=20260401", got)

		got, err = floatRule.StringForStart(floatStart)
		require.NoError(t, err)
		assert.Equal(t, "FREQ=DAILY;UNTIL=20260401T090000", got)

		got, err = utcRule.StringForStart(utcStart)
		require.NoError(t, err)
		assert.Equal(t, "FREQ=DAILY;UNTIL=20260401T000000Z", got)

		got, err = utcRule.StringForStart(zonedStart)
		require.NoError(t, err)
		assert.Equal(t, "FREQ=DAILY;UNTIL=20260401T000000Z", got)

		for _, tc := range []struct {
			name  string
			rule  *RecurrenceRule
			start TemporalValue
		}{
			{"nil start", utcRule, nil},
			{"date start with utc until", utcRule, dateStart},
			{"floating start with date until", dateRule, floatStart},
			{"utc start with date until", dateRule, utcStart},
			{"zoned start with date until", dateRule, zonedStart},
		} {
			t.Run(tc.name, func(t *testing.T) {
				_, err := tc.rule.StringForStart(tc.start)
				require.Error(t, err)
			})
		}

		for _, s := range []TemporalValue{dateStart, floatStart, utcStart, zonedStart} {
			got, err := noUntilRule.StringForStart(s)
			require.NoError(t, err)
			assert.Equal(t, "FREQ=DAILY;COUNT=5", got)
		}
	})

	t.Run("GetRRules does not mutate stored RRULE property text", func(t *testing.T) {
		ev := NewEvent("rrule-immut")
		const raw = "freq=daily;until=20260301t100000;interval=2"
		ev.AddRrule(raw)

		rules, err := ev.GetRRules()
		require.NoError(t, err)
		require.Len(t, rules, 1)
		assert.False(t, rules[0].UntilDateOnly)
		assert.Equal(t, raw, ev.GetProperty(ComponentPropertyRrule).Value)
	})
}

func TestGetRRules(t *testing.T) {
	event := NewEvent("test-rrule")
	event.AddRrule("FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU")

	rules, err := event.GetRRules()
	require.NoError(t, err)
	require.Len(t, rules, 1)
	assert.Equal(t, FrequencyYearly, rules[0].Freq)
	assert.Equal(t, []int{10}, rules[0].ByMonth)
	assert.Equal(t, []WeekdayNum{{OrdWeek: -1, Day: WeekdaySunday}}, rules[0].ByDay)
}

func TestGetRRulesMultiple(t *testing.T) {
	event := NewEvent("test-rrule-multi")
	event.AddRrule("FREQ=DAILY;COUNT=5")
	event.AddRrule("FREQ=WEEKLY;BYDAY=MO")

	rules, err := event.GetRRules()
	require.NoError(t, err)
	require.Len(t, rules, 2)
	assert.Equal(t, FrequencyDaily, rules[0].Freq)
	assert.Equal(t, FrequencyWeekly, rules[1].Freq)
}

func TestGetRRulesEmpty(t *testing.T) {
	event := NewEvent("test-no-rrule")
	rules, err := event.GetRRules()
	require.NoError(t, err)
	assert.Nil(t, rules)
}

func TestGetExRules(t *testing.T) {
	event := NewEvent("test-exrule")
	event.AddExrule("FREQ=YEARLY;BYMONTH=12;BYMONTHDAY=25")

	rules, err := event.GetExRules()
	require.NoError(t, err)
	require.Len(t, rules, 1)
	assert.Equal(t, FrequencyYearly, rules[0].Freq)
}

func TestGetExDates(t *testing.T) {
	event := NewEvent("test-exdate")
	event.AddExdate("20231225T120000Z")

	dates, err := event.GetExDates()
	require.NoError(t, err)
	require.Len(t, dates, 1)
	assert.True(t, dates[0].Equal(time.Date(2023, 12, 25, 12, 0, 0, 0, time.UTC)))
}

func TestGetExDatesCommaSeparated(t *testing.T) {
	event := NewEvent("test-exdate-csv")
	event.AddExdate("20231225T120000Z,20231226T120000Z")

	dates, err := event.GetExDates()
	require.NoError(t, err)
	require.Len(t, dates, 2)
	assert.True(t, dates[0].Equal(time.Date(2023, 12, 25, 12, 0, 0, 0, time.UTC)))
	assert.True(t, dates[1].Equal(time.Date(2023, 12, 26, 12, 0, 0, 0, time.UTC)))
}

func TestGetExDatesMultipleProperties(t *testing.T) {
	event := NewEvent("test-exdate-multi")
	event.AddExdate("20231225T120000Z")
	event.AddExdate("20231226T120000Z")

	dates, err := event.GetExDates()
	require.NoError(t, err)
	require.Len(t, dates, 2)
}

func TestGetExDatesAllDay(t *testing.T) {
	event := NewEvent("test-exdate-allday")
	event.AddExdate("20231225")

	dates, err := event.GetExDates()
	require.NoError(t, err)
	require.Len(t, dates, 1)
	assert.Equal(t, 2023, dates[0].Year())
	assert.Equal(t, time.December, dates[0].Month())
	assert.Equal(t, 25, dates[0].Day())
}

func TestGetExDatesEmpty(t *testing.T) {
	event := NewEvent("test-no-exdate")
	dates, err := event.GetExDates()
	require.NoError(t, err)
	assert.Nil(t, dates)
}

func TestGetRDates(t *testing.T) {
	event := NewEvent("test-rdate")
	event.AddRdate("20240101T000000Z")

	dates, err := event.GetRDates()
	require.NoError(t, err)
	require.Len(t, dates, 1)
	assert.True(t, dates[0].Equal(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)))
}

func TestGetRDatesCommaSeparated(t *testing.T) {
	event := NewEvent("test-rdate-csv")
	event.AddRdate("20240101T000000Z,20240201T000000Z")

	dates, err := event.GetRDates()
	require.NoError(t, err)
	require.Len(t, dates, 2)
}

func TestGetRDatesRFC5545Examples(t *testing.T) {
	ical := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:test-rdate-rfc-examples
DTSTART:19970714T123000Z
RDATE:19970714T123000Z
RDATE;TZID=America/New_York:19970714T083000
RDATE;VALUE=PERIOD:19960403T020000Z/19960403T040000Z,19960404T010000Z/PT3H
RDATE;VALUE=DATE:19970101,19970120,19970217,19970421,
 19970526,19970704,19970901,19971014,19971128,19971129,19971225
SUMMARY:RDATE RFC examples
END:VEVENT
END:VCALENDAR`

	cal, err := ParseCalendar(strings.NewReader(ical))
	require.NoError(t, err)

	events := cal.Events()
	require.Len(t, events, 1)

	dates, err := events[0].GetRDates()
	require.NoError(t, err)
	require.Len(t, dates, 15)

	assert.True(t, dates[0].Equal(time.Date(1997, 7, 14, 12, 30, 0, 0, time.UTC)))

	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	assert.True(t, dates[1].Equal(time.Date(1997, 7, 14, 8, 30, 0, 0, ny)))

	assert.True(t, dates[2].Equal(time.Date(1996, 4, 3, 2, 0, 0, 0, time.UTC)))
	assert.True(t, dates[3].Equal(time.Date(1996, 4, 4, 1, 0, 0, 0, time.UTC)))

	wantDateOnly := []struct {
		y int
		m time.Month
		d int
	}{
		{1997, time.January, 1},
		{1997, time.January, 20},
		{1997, time.February, 17},
		{1997, time.April, 21},
		{1997, time.May, 26},
		{1997, time.July, 4},
		{1997, time.September, 1},
		{1997, time.October, 14},
		{1997, time.November, 28},
		{1997, time.November, 29},
		{1997, time.December, 25},
	}
	for i, want := range wantDateOnly {
		got := dates[i+4]
		assert.Equal(t, want.y, got.Year())
		assert.Equal(t, want.m, got.Month())
		assert.Equal(t, want.d, got.Day())
		assert.Equal(t, 0, got.Hour())
		assert.Equal(t, 0, got.Minute())
		assert.Equal(t, 0, got.Second())
	}
}

func TestGetRecurrenceID(t *testing.T) {
	ical := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:test-recurrence-id
RECURRENCE-ID:20231225T120000Z
DTSTART:20231226T120000Z
DTEND:20231226T130000Z
SUMMARY:Modified occurrence
END:VEVENT
END:VCALENDAR`

	cal, err := ParseCalendar(strings.NewReader(ical))
	require.NoError(t, err)

	events := cal.Events()
	require.Len(t, events, 1)

	recID, err := events[0].GetRecurrenceID()
	require.NoError(t, err)
	assert.True(t, recID.Equal(time.Date(2023, 12, 25, 12, 0, 0, 0, time.UTC)))
}

func TestGetRecurrenceIDNotSet(t *testing.T) {
	event := NewEvent("test-no-recurrence-id")
	_, err := event.GetRecurrenceID()
	assert.Error(t, err)
}

func TestGetExDatesWithTZID(t *testing.T) {
	ical := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:test-exdate-tzid
DTSTART;TZID=America/New_York:20231201T090000
EXDATE;TZID=America/New_York:20231208T090000
SUMMARY:Weekly meeting
RRULE:FREQ=WEEKLY;COUNT=10
END:VEVENT
END:VCALENDAR`

	cal, err := ParseCalendar(strings.NewReader(ical))
	require.NoError(t, err)

	events := cal.Events()
	require.Len(t, events, 1)

	dates, err := events[0].GetExDates()
	require.NoError(t, err)
	require.Len(t, dates, 1)

	loc, _ := time.LoadLocation("America/New_York")
	expected := time.Date(2023, 12, 8, 9, 0, 0, 0, loc)
	assert.True(t, dates[0].Equal(expected), "want %v, got %v", expected, dates[0])
}

func TestParseRecurrenceRuleCaseInsensitive(t *testing.T) {
	for _, input := range []string{
		"freq=weekly;count=5;interval=2;byday=mo,we,fr;wkst=su",
		"FrEq=WeEkLy;CoUnT=5;InTeRvAl=2;ByDaY=mO,wE,fR;WkSt=sU",
		"FREQ=weekly;COUNT=5;INTERVAL=2;BYDAY=mo,we,fr;WKST=su",
		"freq=WEEKLY;count=5;interval=2;byday=MO,WE,FR;wkst=SU",
		"FREQ=WEEKLY;count=5;interval=2;byday=MO,WE,FR;wkst=SU",
	} {
		t.Run(input, func(t *testing.T) {
			rule, err := ParseRecurrenceRule(input)
			require.NoError(t, err)
			assert.Equal(t, FrequencyWeekly, rule.Freq)
			assert.Equal(t, 5, rule.Count)
			assert.Equal(t, 2, rule.Interval)
			assert.Equal(t, []WeekdayNum{{Day: WeekdayMonday}, {Day: WeekdayWednesday}, {Day: WeekdayFriday}}, rule.ByDay)
			assert.Equal(t, WeekdaySunday, rule.Wkst)
			assert.Equal(t, "FREQ=WEEKLY;COUNT=5;INTERVAL=2;BYDAY=MO,WE,FR;WKST=SU", rule.String())
		})
	}
}

func TestGetRRulesMixedCase(t *testing.T) {
	cal, err := ParseCalendar(strings.NewReader("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:example\r\nRRULE:FREQ=Monthly;COUNT=3;BYDAY=-1fR\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"))
	require.NoError(t, err)
	rules, err := cal.Events()[0].GetRRules()
	require.NoError(t, err)
	require.Len(t, rules, 1)
	assert.Equal(t, FrequencyMonthly, rules[0].Freq)
	assert.Equal(t, []WeekdayNum{{OrdWeek: -1, Day: WeekdayFriday}}, rules[0].ByDay)
	assert.Equal(t, 3, rules[0].Count)
}

func TestParseRecurrenceRuleRejectsNonASCIIEnums(t *testing.T) {
	for _, input := range []string{"FREQ=daıly", "FREQ=WEEKLY;BYDAY=ſu", "FREQ=WEEKLY;WKST=ſu"} {
		_, err := ParseRecurrenceRule(input)
		require.Error(t, err, input)
	}
}

// TestGetRDatesPeriodStartEnd verifies that RDATE period values of the form
// "start/end" (RFC 5545 §3.3.9) are accepted and the start time is returned.
func TestGetRDatesPeriodStartEnd(t *testing.T) {
	ical := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:test-rdate-period
DTSTART:20230119T163000Z
DTEND:20230119T180000Z
RDATE;VALUE=PERIOD:20230119T163000Z/20230119T180000Z
SUMMARY:Period RDATE event
END:VEVENT
END:VCALENDAR`

	cal, err := ParseCalendar(strings.NewReader(ical))
	require.NoError(t, err)

	events := cal.Events()
	require.Len(t, events, 1)

	dates, err := events[0].GetRDates()
	require.NoError(t, err)
	require.Len(t, dates, 1)
	assert.True(t, dates[0].Equal(time.Date(2023, 1, 19, 16, 30, 0, 0, time.UTC)),
		"want 2023-01-19T16:30:00Z, got %v", dates[0])
}

// TestGetRDatesPeriodSpacesAroundSlash verifies that malformed PERIOD values with
// spaces around the "/" separator (e.g. "start / end") are handled correctly.
func TestGetRDatesPeriodSpacesAroundSlash(t *testing.T) {
	ical := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:test-rdate-period-spaces
DTSTART:20230119T163000Z
DTEND:20230119T180000Z
RDATE;VALUE=PERIOD:20230119T163000Z / 20230119T180000Z
SUMMARY:Period RDATE event with spaces
END:VEVENT
END:VCALENDAR`

	cal, err := ParseCalendar(strings.NewReader(ical))
	require.NoError(t, err)

	events := cal.Events()
	require.Len(t, events, 1)

	dates, err := events[0].GetRDates()
	require.NoError(t, err)
	require.Len(t, dates, 1)
	assert.True(t, dates[0].Equal(time.Date(2023, 1, 19, 16, 30, 0, 0, time.UTC)),
		"want 2023-01-19T16:30:00Z, got %v", dates[0])
}

// TestGetRDatesPeriodStartDuration verifies that RDATE period values of the form
// "start/duration" (RFC 5545 §3.3.9) are accepted and the start time is returned.
func TestGetRDatesPeriodStartDuration(t *testing.T) {
	ical := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:test-rdate-period-dur
DTSTART:20230119T163000Z
DTEND:20230119T180000Z
RDATE;VALUE=PERIOD:20230119T163000Z/PT1H30M
SUMMARY:Period duration RDATE event
END:VEVENT
END:VCALENDAR`

	cal, err := ParseCalendar(strings.NewReader(ical))
	require.NoError(t, err)

	events := cal.Events()
	require.Len(t, events, 1)

	dates, err := events[0].GetRDates()
	require.NoError(t, err)
	require.Len(t, dates, 1)
	assert.True(t, dates[0].Equal(time.Date(2023, 1, 19, 16, 30, 0, 0, time.UTC)),
		"want 2023-01-19T16:30:00Z, got %v", dates[0])
}

func TestRecurrenceGrammarContextualAndSupportSeparation(t *testing.T) {
	t.Run("grammar validation independent of context and support", func(t *testing.T) {
		validRules := []string{
			"FREQ=DAILY",
			"FREQ=SECONDLY;BYSECOND=0,30,60;BYMINUTE=0,59;BYHOUR=0,23;COUNT=1",
			"FREQ=MONTHLY;BYDAY=2MO,-1FR;BYMONTHDAY=-31,15,31",
			"FREQ=YEARLY;BYYEARDAY=-366,1,366;BYMONTH=1,12",
			"FREQ=YEARLY;BYWEEKNO=-53,1,53;BYDAY=MO;WKST=MO",
			"FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1",
			"RSCALE=CHINESE;SKIP=FORWARD;FREQ=YEARLY;BYMONTH=5L;BYMONTHDAY=1",
			"FREQ=DAILY;X-VENDOR-EXT=keepme;COUNT=3",
		}
		for _, r := range validRules {
			assert.NoError(t, ValidateRecurrenceRuleString(r), "expected valid grammar for %q", r)
		}

		invalidRules := []struct {
			name string
			raw  string
		}{
			{"empty", ""},
			{"trailing semicolon", "FREQ=DAILY;"},
			{"missing FREQ", "COUNT=3"},
			{"duplicate same case", "FREQ=DAILY;COUNT=2;COUNT=3"},
			{"duplicate mixed case", "FREQ=DAILY;count=2;COUNT=3"},
			{"duplicate FREQ mixed case", "FREQ=DAILY;freq=WEEKLY"},
			{"COUNT and UNTIL mutually exclusive", "FREQ=DAILY;COUNT=5;UNTIL=20261231T000000Z"},
			{"COUNT zero", "FREQ=DAILY;COUNT=0"},
			{"COUNT negative", "FREQ=DAILY;COUNT=-2"},
			{"INTERVAL zero", "FREQ=DAILY;INTERVAL=0"},
			{"INTERVAL negative", "FREQ=DAILY;INTERVAL=-1"},
			{"BYSECOND too high", "FREQ=MINUTELY;BYSECOND=61"},
			{"BYSECOND negative", "FREQ=MINUTELY;BYSECOND=-1"},
			{"BYMINUTE too high", "FREQ=HOURLY;BYMINUTE=60"},
			{"BYHOUR too high", "FREQ=DAILY;BYHOUR=24"},
			{"BYMONTHDAY zero", "FREQ=MONTHLY;BYMONTHDAY=0"},
			{"BYMONTHDAY out of range", "FREQ=MONTHLY;BYMONTHDAY=32"},
			{"BYYEARDAY zero", "FREQ=YEARLY;BYYEARDAY=0"},
			{"BYYEARDAY out of range", "FREQ=YEARLY;BYYEARDAY=367"},
			{"BYWEEKNO zero", "FREQ=YEARLY;BYWEEKNO=0"},
			{"BYWEEKNO out of range", "FREQ=YEARLY;BYWEEKNO=54"},
			{"BYMONTH zero", "FREQ=YEARLY;BYMONTH=0"},
			{"BYMONTH 13 without RSCALE", "FREQ=YEARLY;BYMONTH=13"},
			{"BYMONTH 5L without RSCALE", "FREQ=YEARLY;BYMONTH=5L"},
			{"BYSETPOS zero", "FREQ=MONTHLY;BYDAY=MO;BYSETPOS=0"},
			{"ordinal BYDAY with DAILY", "FREQ=DAILY;BYDAY=1MO"},
			{"ordinal BYDAY with WEEKLY", "FREQ=WEEKLY;BYDAY=-1SU"},
			{"ordinal BYDAY with YEARLY+BYWEEKNO", "FREQ=YEARLY;BYWEEKNO=20;BYDAY=1MO"},
			{"BYWEEKNO with MONTHLY", "FREQ=MONTHLY;BYWEEKNO=1"},
			{"BYYEARDAY with MONTHLY", "FREQ=MONTHLY;BYYEARDAY=10"},
			{"BYYEARDAY with WEEKLY", "FREQ=WEEKLY;BYYEARDAY=10"},
			{"BYYEARDAY with DAILY", "FREQ=DAILY;BYYEARDAY=10"},
			{"BYMONTHDAY with WEEKLY", "FREQ=WEEKLY;BYMONTHDAY=1"},
			{"BYSETPOS without other BY part", "FREQ=MONTHLY;BYSETPOS=1"},
			{"RFC 7529 SKIP without RSCALE", "SKIP=BACKWARD;FREQ=MONTHLY;BYMONTHDAY=31"},
			{"RFC 7529 invalid SKIP", "RSCALE=GREGORIAN;SKIP=LATER;FREQ=DAILY"},
			{"non-standard UNTIL date Z", "FREQ=DAILY;UNTIL=20261231Z"},
		}
		for _, tc := range invalidRules {
			t.Run(tc.name, func(t *testing.T) {
				err := ValidateRecurrenceRuleString(tc.raw)
				require.Error(t, err)
				assert.ErrorIs(t, err, ErrInvalidRecurrenceRule)
			})
		}

		// Programmatic struct validation via RecurrenceRule.Validate()
		assert.NoError(t, (&RecurrenceRule{Freq: FrequencyDaily, Interval: 1}).Validate())
		assert.ErrorIs(t, (&RecurrenceRule{Freq: FrequencyDaily, Count: 2, Until: time.Now()}).Validate(), ErrInvalidRecurrenceRule)
		assert.ErrorIs(t, (&RecurrenceRule{Freq: FrequencyWeekly, ByDay: []WeekdayNum{{OrdWeek: 1, Day: WeekdayMonday}}}).Validate(), ErrInvalidRecurrenceRule)
	})

	t.Run("unsupported extensions vs calendar preservation", func(t *testing.T) {
		rawICS := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//RFC7529//EN\r\nBEGIN:VEVENT\r\nUID:rscale-1\r\nDTSTART;TZID=Asia/Tokyo:20250129T090000\r\nRRULE:RSCALE=CHINESE;SKIP=FORWARD;FREQ=YEARLY;BYMONTH=5L;BYMONTHDAY=1;COUNT=3;X-FOO=bar\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

		// Raw calendar parsing and serialization preserve RFC 7529 RRULE verbatim without data loss.
		cal, err := ParseCalendar(strings.NewReader(rawICS))
		require.NoError(t, err)
		out := cal.Serialize(WithLineLength(0), WithNewLineWindows)
		assert.Contains(t, out, "RRULE:RSCALE=CHINESE;SKIP=FORWARD;FREQ=YEARLY;BYMONTH=5L;BYMONTHDAY=1;COUNT=3;X-FOO=bar\r\n")
		roundTrip, err := ParseCalendar(strings.NewReader(cal.Serialize(WithNewLineWindows)))
		require.NoError(t, err)
		assert.Equal(t, "RSCALE=CHINESE;SKIP=FORWARD;FREQ=YEARLY;BYMONTH=5L;BYMONTHDAY=1;COUNT=3;X-FOO=bar", roundTrip.Events()[0].GetProperty(ComponentPropertyRrule).Value)

		// Grammar validation succeeds on valid RFC 7529 syntax.
		rawRule := cal.Events()[0].GetProperty(ComponentPropertyRrule).Value
		require.NoError(t, ValidateRecurrenceRuleString(rawRule))

		// Historical permissive typed parsing ignores RSCALE/SKIP rather than
		// failing; the leap-month token "5L" is not an integer there, as in v0.3.8.
		gregorian := NewEvent("rscale-permissive")
		gregorian.SetStartAt(time.Date(2025, 1, 31, 9, 0, 0, 0, time.UTC))
		gregorian.AddRrule("RSCALE=GREGORIAN;SKIP=FORWARD;FREQ=MONTHLY;BYMONTHDAY=31;COUNT=4")
		rules, err := gregorian.GetRRules()
		require.NoError(t, err)
		require.Len(t, rules, 1)
		assert.Equal(t, FrequencyMonthly, rules[0].Freq)
		assert.Equal(t, 4, rules[0].Count)
		_, err = cal.Events()[0].GetRRules()
		assert.Error(t, err)

		// Strict interpretation reports the unsupported semantics instead.
		assert.ErrorIs(t, CheckRecurrenceRuleSupport("RSCALE=GREGORIAN;SKIP=FORWARD;FREQ=MONTHLY;BYMONTHDAY=31"), ErrUnsupportedRecurrenceRule)
		assert.ErrorIs(t, ValidateComponentRecurrence(gregorian, StrictRecurrenceRule(true)), ErrUnsupportedRecurrenceRule)
		assert.NoError(t, ValidateComponentRecurrence(gregorian))

		// CheckRecurrenceRuleSupport distinguishes RFC 7529 and unknown extensions from standard parts.
		assert.ErrorIs(t, CheckRecurrenceRuleSupport("FREQ=DAILY;X-FOO=bar"), ErrUnsupportedRecurrenceRule)
		assert.NoError(t, CheckRecurrenceRuleSupport("FREQ=DAILY;COUNT=2"))
	})

	t.Run("strict lexical grammar", func(t *testing.T) {
		for _, raw := range []string{
			"FREQ=DAILY;COUNT=+5",
			"FREQ=DAILY;COUNT=-5",
			"FREQ=DAILY;COUNT= 5",
			"FREQ=DAILY;INTERVAL=+2",
			"FREQ=DAILY;INTERVAL=-2",
			"FREQ=MINUTELY;BYSECOND=+5",
			"FREQ=HOURLY;BYMINUTE=+30",
			"FREQ=DAILY;BYMINUTE= 30",
			"FREQ=DAILY;BYHOUR=+9",
			"FREQ=DAILY;BYHOUR=1, 2",
			"FREQ=DAILY;BYHOUR=1,",
			"FREQ=YEARLY;BYMONTH=+1",
			"FREQ=YEARLY;BYMONTH=001",
			"FREQ=DAILY;BYSECOND=005",
			"FREQ=MONTHLY;BYMONTHDAY=001",
			"FREQ=MONTHLY;BYMONTHDAY=--1",
			"FREQ=YEARLY;BYYEARDAY=0001",
			"FREQ=YEARLY;BYWEEKNO=005",
			"FREQ=MONTHLY;BYDAY=MO;BYSETPOS=0001",
			"FREQ=MONTHLY;BYDAY=001MO",
			"FREQ=MONTHLY;BYDAY=+001MO",
			"FREQ=MONTHLY;BYDAY= 1MO",
			"FREQ=MONTHLY;BYDAY=1 MO",
			"FREQ=MONTHLY;BYDAY=MO,",
			"FREQ=DAILY;WKST= MO",
		} {
			t.Run(raw, func(t *testing.T) {
				assert.ErrorIs(t, ValidateRecurrenceRuleString(raw), ErrInvalidRecurrenceRule)
			})
		}

		for _, raw := range []string{
			"FREQ=DAILY;COUNT=5",
			"FREQ=DAILY;COUNT=0005",
			"FREQ=MINUTELY;BYSECOND=05,60",
			"FREQ=DAILY;BYHOUR=09",
			"FREQ=YEARLY;BYMONTH=01,12",
			"FREQ=MONTHLY;BYMONTHDAY=+1,-31,31",
			"FREQ=YEARLY;BYYEARDAY=+1,-366,366",
			"FREQ=YEARLY;BYWEEKNO=+1,-53,53;BYDAY=MO",
			"FREQ=MONTHLY;BYDAY=+1MO,-1fr,53SU;BYSETPOS=+1,-366",
			"freq=monthly;byday=1mo",
		} {
			assert.NoError(t, ValidateRecurrenceRuleString(raw), raw)
		}

		// The historical permissive parser keeps accepting what strict grammar rejects.
		for _, raw := range []string{
			"FREQ=DAILY;COUNT=+5",
			"FREQ=DAILY;BYHOUR=+9",
			"FREQ=YEARLY;BYMONTH=001",
			"FREQ=DAILY;BYMINUTE= 30",
			"FREQ=MONTHLY;BYDAY=001MO",
		} {
			_, err := ParseRecurrenceRule(raw)
			assert.NoError(t, err, raw)
		}
	})

	t.Run("RSCALE separates syntax semantics and support", func(t *testing.T) {
		// Calendar-specific ceilings are not Gregorian ones for other RSCALE calendars.
		nonGregorian := []string{
			"RSCALE=HEBREW;FREQ=YEARLY;BYYEARDAY=385",
			"RSCALE=ETHIOPIC;FREQ=YEARLY;BYMONTH=13",
			"RSCALE=CHINESE;SKIP=FORWARD;FREQ=YEARLY;BYMONTH=5L;BYMONTHDAY=1",
			"BYMONTH=13;FREQ=YEARLY;RSCALE=ETHIOPIC",
		}
		for _, raw := range nonGregorian {
			assert.NoError(t, ValidateRecurrenceRuleString(raw), raw)
			assert.ErrorIs(t, CheckRecurrenceRuleSupport(raw), ErrUnsupportedRecurrenceRule, raw)
		}

		// Lexical rules still apply, and Gregorian semantics apply to GREGORIAN.
		for _, raw := range []string{
			"RSCALE=HEBREW;FREQ=YEARLY;BYYEARDAY=0",
			"RSCALE=HEBREW;FREQ=YEARLY;BYYEARDAY=+0001",
			"RSCALE=HEBREW;FREQ=YEARLY;BYMONTH=+5",
			"RSCALE=GREGORIAN;FREQ=YEARLY;BYMONTH=5L",
			"RSCALE=GREGORIAN;FREQ=YEARLY;BYMONTH=13",
			"RSCALE=GREGORIAN;FREQ=YEARLY;BYYEARDAY=367",
			"FREQ=YEARLY;BYYEARDAY=385",
			"SKIP=FORWARD;FREQ=YEARLY",
		} {
			assert.ErrorIs(t, ValidateRecurrenceRuleString(raw), ErrInvalidRecurrenceRule, raw)
		}
	})

	t.Run("contextual validation across DTSTART value types and component types", func(t *testing.T) {
		dateStart := CivilDate{Year: 2026, Month: 12, Day: 1}
		floatStart := FloatingDateTime{Year: 2026, Month: 12, Day: 1, Hour: 9}
		utcStart := UTCDateTime{Time: time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC)}
		ny, err := time.LoadLocation("America/New_York")
		require.NoError(t, err)
		zonedStart := ZonedDateTime{Year: 2026, Month: 12, Day: 1, Hour: 9, TZID: "America/New_York", Location: ny}

		assert.NoError(t, ValidateRecurrenceRuleContext("FREQ=DAILY;UNTIL=20261231", RecurrenceContext{ComponentType: ComponentVEvent, DTStart: dateStart}))
		assert.NoError(t, ValidateRecurrenceRuleContext("FREQ=DAILY;UNTIL=20261231T090000", RecurrenceContext{ComponentType: ComponentVEvent, DTStart: floatStart}))
		assert.NoError(t, ValidateRecurrenceRuleContext("FREQ=DAILY;UNTIL=20261231T140000Z", RecurrenceContext{ComponentType: ComponentVTodo, DTStart: utcStart}))
		assert.NoError(t, ValidateRecurrenceRuleContext("FREQ=DAILY;UNTIL=20261231T140000Z", RecurrenceContext{ComponentType: ComponentVJournal, DTStart: zonedStart}))
		assert.NoError(t, ValidateRecurrenceRuleContext("FREQ=YEARLY;UNTIL=20261231T070000Z", RecurrenceContext{ComponentType: ComponentDaylight, DTStart: floatStart}))

		// Sub-daily rules with DATE DTSTART fail context validation.
		assert.ErrorIs(t, ValidateRecurrenceRuleContext("FREQ=HOURLY;COUNT=3", RecurrenceContext{ComponentType: ComponentVEvent, DTStart: dateStart}), ErrInvalidRecurrenceRule)
		assert.ErrorIs(t, ValidateRecurrenceRuleContext("FREQ=DAILY;BYHOUR=9", RecurrenceContext{ComponentType: ComponentVEvent, DTStart: dateStart}), ErrInvalidRecurrenceRule)

		// Unsupported components for RRULE (VFREEBUSY, VALARM, VTIMEZONE).
		assert.ErrorIs(t, ValidateRecurrenceRuleContext("FREQ=DAILY;COUNT=2", RecurrenceContext{ComponentType: ComponentVFreeBusy, DTStart: utcStart}), ErrInvalidRecurrenceRule)
		assert.ErrorIs(t, ValidateRecurrenceRuleContext("FREQ=DAILY;COUNT=2", RecurrenceContext{ComponentType: ComponentVAlarm, DTStart: utcStart}), ErrInvalidRecurrenceRule)
		assert.ErrorIs(t, ValidateRecurrenceRuleContext("FREQ=DAILY;COUNT=2", RecurrenceContext{ComponentType: ComponentVTimezone, DTStart: utcStart}), ErrInvalidRecurrenceRule)

		// STANDARD / DAYLIGHT with floating UNTIL (invalid per RFC 5545 §3.6.5) vs valid UTC UNTIL.
		std := NewStandard()
		std.SetProperty(ComponentPropertyDtStart, "20071104T020000")
		std.SetProperty(ComponentPropertyRrule, "FREQ=YEARLY;UNTIL=20251102T020000")
		assert.ErrorIs(t, ValidateComponentRecurrence(std), ErrInvalidRecurrenceRule)
		assert.ErrorIs(t, ValidateComponentRecurrence(std, ResolveUntilInStartLocation), ErrInvalidRecurrenceRule)
		assert.NoError(t, ValidateComponentRecurrence(std, ResolveUntilInLocation(ny)))

		// StrictRecurrenceRule combines support check with context validation.
		ev := NewEvent("strict-rscale")
		ev.SetStartAt(time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC))
		ev.AddRrule("RSCALE=GREGORIAN;SKIP=OMIT;FREQ=MONTHLY;BYMONTHDAY=31")
		assert.NoError(t, ValidateComponentRecurrence(ev))
		assert.ErrorIs(t, ValidateComponentRecurrence(ev, StrictRecurrenceRule(true)), ErrUnsupportedRecurrenceRule)
	})
}

func TestUntilResolutionContractsAndStringForStart(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	require.NoError(t, err)

	zonedStart := ZonedDateTime{Year: 2026, Month: 12, Day: 1, Hour: 9, TZID: "America/New_York", Location: ny}
	floatStart := FloatingDateTime{Year: 2026, Month: 12, Day: 1, Hour: 9}
	dateStart := CivilDate{Year: 2026, Month: 12, Day: 1}

	// Example from specification: TZID DTSTART paired with floating UNTIL must NOT silently turn into Z.
	rule, origUntil, err := ParseRecurrenceRuleWithTemporal("FREQ=DAILY;UNTIL=20261231T090000")
	require.NoError(t, err)

	_, err = rule.StringForStart(zonedStart, WithOriginalUntil(origUntil))
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInvalidRecurrenceRule)
	assert.ErrorIs(t, err, ErrInvalidValueType)

	// PreserveUntil retains original floating representation without silent UTC rewrite.
	preserved, err := rule.StringForStart(zonedStart, WithOriginalUntil(origUntil), PreserveUntil)
	require.NoError(t, err)
	assert.Equal(t, "FREQ=DAILY;UNTIL=20261231T090000", preserved)

	// ConvertUnambiguousUntil rejects floating UNTIL -> UTC, but converts explicit ZonedDateTime UNTIL -> UTC.
	_, err = rule.StringForStart(zonedStart, WithOriginalUntil(origUntil), ConvertUnambiguousUntil)
	assert.ErrorIs(t, err, ErrInvalidRecurrenceRule)

	zonedUntil := ZonedDateTime{Year: 2026, Month: 12, Day: 31, Hour: 9, TZID: "Asia/Tokyo", Location: tokyo}
	converted, err := rule.StringForStart(zonedStart, WithOriginalUntil(zonedUntil), ConvertUnambiguousUntil)
	require.NoError(t, err)
	assert.Equal(t, "FREQ=DAILY;UNTIL=20261231T000000Z", converted)

	// ResolveUntilInStartLocation interprets floating UNTIL in America/New_York (-05:00 -> 14:00:00Z).
	resolvedStart, err := rule.StringForStart(zonedStart, WithOriginalUntil(origUntil), ResolveUntilInStartLocation)
	require.NoError(t, err)
	assert.Equal(t, "FREQ=DAILY;UNTIL=20261231T140000Z", resolvedStart)

	// STANDARD / DAYLIGHT observances reject ResolveUntilInStartLocation (local DTSTART has no TZID),
	// while ResolveUntilInLocation(ny) resolves unambiguously.
	_, err = rule.StringForStart(floatStart, ComponentStandard, WithOriginalUntil(origUntil))
	assert.ErrorIs(t, err, ErrInvalidRecurrenceRule)
	_, err = rule.StringForStart(floatStart, ComponentStandard, WithOriginalUntil(origUntil), ResolveUntilInStartLocation)
	assert.ErrorIs(t, err, ErrInvalidRecurrenceRule)
	stdResolved, err := rule.StringForStart(floatStart, ComponentStandard, WithOriginalUntil(origUntil), ResolveUntilInLocation(ny))
	require.NoError(t, err)
	assert.Equal(t, "FREQ=DAILY;UNTIL=20261231T140000Z", stdResolved)

	// ResolveUntilInLocation rejects nil location and DATE <-> DATE-TIME conversions.
	_, err = rule.StringForStart(zonedStart, WithOriginalUntil(origUntil), ResolveUntilInLocation(nil))
	assert.ErrorIs(t, err, ErrInvalidOpArg)
	_, err = rule.StringForStart(dateStart, WithOriginalUntil(origUntil), ResolveUntilInLocation(ny))
	assert.ErrorIs(t, err, ErrInvalidValueType)

	// Custom UntilResolver receives complete UntilResolutionContext metadata.
	customOut, err := rule.StringForStart(zonedStart, WithOriginalUntil(origUntil), UntilResolver(func(ctx UntilResolutionContext, _ ...any) (TemporalValue, error) {
		assert.Equal(t, UntilFormUTCDateTime, ctx.ExpectedForm)
		assert.ErrorIs(t, ctx.Reason, ErrInvalidRecurrenceRule)
		assert.Equal(t, "20261231T090000", ctx.OriginalUntil.String())
		return UTCDateTime{Time: time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)}, nil
	}))
	require.NoError(t, err)
	assert.Equal(t, "FREQ=DAILY;UNTIL=20261231T235959Z", customOut)

	// RecurrenceRule.String() continues emitting UTC Z per #154 regardless of DTSTART helpers.
	assert.Equal(t, "FREQ=DAILY;UNTIL=20261231T090000Z", rule.String())
}

// TestUntilResolverResultContract covers the result contract of custom
// UntilResolver callbacks: nil and typed nil values, errors, unusable values and
// deliberately preserved nonstandard representations.
func TestUntilResolverResultContract(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	zonedStart := ZonedDateTime{Year: 2026, Month: 12, Day: 1, Hour: 9, TZID: "America/New_York", Location: ny}
	rule, floating, err := ParseRecurrenceRuleWithTemporal("FREQ=DAILY;UNTIL=20261231T090000")
	require.NoError(t, err)

	resolve := func(r UntilResolver) (string, error) {
		return rule.StringForStart(zonedStart, WithOriginalUntil(floating), r)
	}

	t.Run("nil and typed nil results do not panic", func(t *testing.T) {
		for name, res := range map[string]TemporalValue{
			"untyped nil":      nil,
			"nil floating ptr": (*FloatingDateTime)(nil),
			"nil UTC ptr":      (*UTCDateTime)(nil),
			"nil zoned ptr":    (*ZonedDateTime)(nil),
			"nil date ptr":     (*CivilDate)(nil),
		} {
			res := res
			t.Run(name, func(t *testing.T) {
				_, err := resolve(func(UntilResolutionContext, ...any) (TemporalValue, error) { return res, nil })
				assert.ErrorIs(t, err, ErrInvalidRecurrenceRule)
				assert.ErrorIs(t, err, ErrInvalidValueType)
			})
		}
	})

	t.Run("resolver errors propagate and win over results", func(t *testing.T) {
		boom := errors.New("resolver failed")
		_, err := resolve(func(UntilResolutionContext, ...any) (TemporalValue, error) {
			return UTCDateTime{Time: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)}, boom
		})
		assert.ErrorIs(t, err, boom)
	})

	t.Run("unusable results are rejected", func(t *testing.T) {
		for _, wire := range []string{"", "20261231T090000;COUNT=99", "20261231T090000\r\nX-FOO:bar", "20261231T090000+0500", "20260230", "20261231T 90000"} {
			t.Run(wire, func(t *testing.T) {
				resolver := UntilResolver(func(UntilResolutionContext, ...any) (TemporalValue, error) {
					return wireTemporal(wire), nil
				})
				got, err := resolve(resolver)
				assert.Empty(t, got)
				assert.ErrorIs(t, err, ErrInvalidRecurrenceRule)
				assert.ErrorIs(t, err, ErrInvalidValueType)
				assert.ErrorIs(t, ValidateRecurrenceRuleContext("FREQ=DAILY;UNTIL=20261231T090000",
					RecurrenceContext{DTStart: zonedStart}, resolver), ErrInvalidValueType)
			})
		}
	})

	t.Run("deliberately preserved nonstandard representations remain possible", func(t *testing.T) {
		got, err := resolve(func(ctx UntilResolutionContext, _ ...any) (TemporalValue, error) {
			assert.Equal(t, UntilFormUTCDateTime, ctx.ExpectedForm)
			return ctx.OriginalUntil, nil // floating UNTIL kept despite the TZID DTSTART
		})
		require.NoError(t, err)
		assert.Equal(t, "FREQ=DAILY;UNTIL=20261231T090000", got)

		got, err = resolve(PreserveUntil)
		require.NoError(t, err)
		assert.Equal(t, "FREQ=DAILY;UNTIL=20261231T090000", got)

		got, err = resolve(func(UntilResolutionContext, ...any) (TemporalValue, error) {
			return &FloatingDateTime{Year: 2016, Month: 12, Day: 31, Hour: 23, Minute: 59, Second: 60}, nil
		})
		require.NoError(t, err)
		assert.Equal(t, "FREQ=DAILY;UNTIL=20161231T235960", got)
	})

	t.Run("custom resolver takes precedence over the default rejection", func(t *testing.T) {
		_, err := rule.StringForStart(zonedStart, WithOriginalUntil(floating))
		assert.ErrorIs(t, err, ErrInvalidRecurrenceRule)
		got, err := resolve(ResolveUntilInLocation(ny))
		require.NoError(t, err)
		assert.Equal(t, "FREQ=DAILY;UNTIL=20261231T140000Z", got)
	})

	t.Run("typed nil inputs are rejected", func(t *testing.T) {
		_, err := rule.StringForStart((*ZonedDateTime)(nil), WithOriginalUntil(floating))
		assert.ErrorIs(t, err, ErrInvalidOpArg)
		_, err = rule.StringForStart(zonedStart, WithOriginalUntil((*FloatingDateTime)(nil)))
		assert.ErrorIs(t, err, ErrInvalidValueType)
		_, err = ResolveRecurrenceUntil(rule, floating, RecurrenceContext{DTStart: (*UTCDateTime)(nil)})
		assert.ErrorIs(t, err, ErrInvalidOpArg)
	})

	t.Run("legacy projection cannot tell floating from UTC", func(t *testing.T) {
		floatRule, err := ParseRecurrenceRule("FREQ=DAILY;UNTIL=20261231T090000")
		require.NoError(t, err)
		utcRule, err := ParseRecurrenceRule("FREQ=DAILY;UNTIL=20261231T090000Z")
		require.NoError(t, err)
		assert.True(t, floatRule.Until.Equal(utcRule.Until))
		assert.Equal(t, floatRule.UntilDateOnly, utcRule.UntilDateOnly)

		// Without the original representation the mismatch is undetectable.
		_, err = floatRule.StringForStart(zonedStart)
		assert.NoError(t, err)
		// With it, the same rule is rejected.
		_, err = floatRule.StringForStart(zonedStart, WithOriginalUntil(floating))
		assert.ErrorIs(t, err, ErrInvalidRecurrenceRule)
	})
}

// wireTemporal supplies custom resolver output for wire validation tests.
type wireTemporal string

func (wireTemporal) ResolveTime(...any) (time.Time, error) { return time.Time{}, nil }
func (wireTemporal) ValueType() ValueDataType              { return ValueDataTypeDateTime }
func (v wireTemporal) String() string                      { return string(v) }

func TestRecurrenceUntilContextRepresentations(t *testing.T) {
	for _, raw := range []string{"FREQ=DAILY", "FREQ=DAILY;UNTIL=20261231"} {
		for _, start := range []TemporalValue{nil, (*CivilDate)(nil), (*UTCDateTime)(nil)} {
			assert.ErrorIs(t, ValidateRecurrenceRuleContext(raw, RecurrenceContext{DTStart: start}), ErrInvalidRecurrenceRule)
		}
	}

	rule, until, err := ParseRecurrenceRuleWithTemporal("FREQ=DAILY;UNTIL=20261231")
	require.NoError(t, err)
	dateUntil := until.(CivilDate)
	dateStart := CivilDate{Year: 2026, Month: 12, Day: 1}
	for _, start := range []TemporalValue{dateStart, &dateStart} {
		require.NoError(t, ValidateRecurrenceRuleContext(rule.String(), RecurrenceContext{DTStart: start}))
		for _, original := range []TemporalValue{dateUntil, &dateUntil} {
			got, err := rule.StringForStart(start, WithOriginalUntil(original))
			require.NoError(t, err)
			assert.Equal(t, rule.String(), got)
		}
	}

	noUntil, err := ParseRecurrenceRule("FREQ=DAILY")
	require.NoError(t, err)
	for _, original := range []TemporalValue{nil, (*CivilDate)(nil)} {
		got, err := noUntil.StringForStart(dateStart, WithOriginalUntil(original))
		require.NoError(t, err)
		assert.Equal(t, "FREQ=DAILY", got)
	}
	_, err = noUntil.StringForStart(dateStart, RecurrenceContext{DTStart: (*CivilDate)(nil)})
	assert.ErrorIs(t, err, ErrInvalidOpArg)
	_, err = noUntil.StringForStart(dateStart, ComponentStandard)
	assert.ErrorIs(t, err, ErrInvalidValueType)
}

// TestFutureRecurrenceSpecification documents planned full recurrence-engine
// semantics (RFC 5545 Erratum 4271, RFC 7529 SKIP, BYSETPOS, inclusive UNTIL,
// and bounded queries on unbounded rules) without adding dummy production APIs.
func TestFutureRecurrenceSpecification(t *testing.T) {
	t.Run("RFC 7529 SKIP=FORWARD and SKIP=BACKWARD", func(t *testing.T) {
		cal := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Spec//EN\r\nBEGIN:VEVENT\r\nUID:skip-spec\r\nDTSTART;VALUE=DATE:20250131\r\nRRULE:RSCALE=GREGORIAN;SKIP=BACKWARD;FREQ=MONTHLY;BYMONTHDAY=31;COUNT=4\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		_ = cal
		// Expected with SKIP=BACKWARD: 2025-01-31, 2025-02-28, 2025-03-31, 2025-04-30.
		// Expected with SKIP=FORWARD:  2025-01-31, 2025-03-01, 2025-03-31, 2025-05-01.
		// Needs native RFC 7529 RSCALE/SKIP expansion in recurrence evaluator before enabling.
		t.Skip("RFC 7529 RSCALE/SKIP expansion not yet implemented in PR #170")
	})

	t.Run("RFC 5545 Erratum 4271 nonexistent DST gap vs invalid calendar date", func(t *testing.T) {
		calGap := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Spec//EN\r\nBEGIN:VEVENT\r\nUID:dst-gap\r\nDTSTART;TZID=America/New_York:20250308T023000\r\nRRULE:FREQ=DAILY;COUNT=3\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		_ = calGap
		// Expected per Erratum 4271: 2025-03-09 02:30 wall clock falls in spring-forward gap
		// and MUST resolve using pre-transition EST (-05:00) offset -> 2025-03-09T03:30:00-04:00 (07:30Z)
		// and count toward COUNT=3 (ending 2025-03-10T02:30:00-04:00), NOT be dropped.
		// By contrast, FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30 is an invalid Gregorian calendar date
		// and is omitted when SKIP=OMIT (default RFC 5545 behavior).
		// Needs native RRULE expansion reusing resolveLocalWallClock before enabling.
		t.Skip("Native RRULE expansion for RFC 5545 Erratum 4271 not yet implemented in PR #170")
	})

	t.Run("complex BYSETPOS inclusive UNTIL and bounded query", func(t *testing.T) {
		cal := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Spec//EN\r\nBEGIN:VEVENT\r\nUID:bysetpos-until\r\nDTSTART:20250131T090000Z\r\nDURATION:PT1H\r\nRRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1;UNTIL=20250331T090000Z\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
		_ = cal
		// DTSTART is the first matching occurrence (Friday 2025-01-31, the last weekday of
		// January; RFC 5545 §3.8.5.3 includes DTSTART as the first instance).
		// Expected occurrences (inclusive UNTIL, §3.3.10): 2025-01-31T09:00Z, 2025-02-28T09:00Z, 2025-03-31T09:00Z.
		// Also unbounded rules (no COUNT/UNTIL) queried over [windowStart, windowEnd] must terminate
		// after passing windowEnd without infinite iteration.
		// Needs bounded native recurrence expander / occurrence iterator before enabling.
		t.Skip("Native BYSETPOS and bounded RRULE expansion not yet implemented in PR #170")
	})
}

func TestRecurrenceUntilLeapSecond(t *testing.T) {
	const raw = "FREQ=DAILY;UNTIL=20161231T235960Z"
	rule, err := ParseRecurrenceRule(raw)
	require.NoError(t, err)
	assert.True(t, rule.Until.Equal(time.Date(2016, 12, 31, 23, 59, 59, 0, time.UTC)))
	assert.NoError(t, ValidateRecurrenceRuleString(raw))
}
