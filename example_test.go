package ics_test

import (
	"fmt"
	"strings"
	"time"

	ics "github.com/arran4/golang-ical"
)

func ExampleParseCalendarWithOptions_timezoneFallback() {
	raw := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Example//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:tz-example\r\n" +
		"DTSTAMP:20250101T000000Z\r\n" +
		"DTSTART:20250615T093000\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	ny, _ := time.LoadLocation("America/New_York")
	cal, err := ics.ParseCalendarWithOptions(strings.NewReader(raw), ics.WithFallbackLocation(ny))
	if err != nil {
		panic(err)
	}
	ev := cal.Events()[0]
	start, _ := ev.GetStartAt()
	override, _ := ev.GetStartAtWithOptions(time.UTC)
	fmt.Println(start.Location().String(), start.Hour(), start.Minute())
	fmt.Println(override.Location().String(), override.Hour(), override.Minute())
	// Output:
	// America/New_York 9 30
	// UTC 9 30
}

func ExampleComponentBase_GetTemporalProperty() {
	raw := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Example//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:temporal-example\r\n" +
		"DTSTAMP:20250101T000000Z\r\n" +
		"DTSTART;VALUE=DATE:20250704\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	cal, _ := ics.ParseCalendar(strings.NewReader(raw))
	tv, err := cal.Events()[0].GetTemporalProperty(ics.ComponentPropertyDtStart)
	if err != nil {
		panic(err)
	}
	cd := tv.(ics.CivilDate)
	fmt.Println(cd.ValueType(), cd.String())
	// Output:
	// DATE 20250704
}

func ExampleVEvent_IsDuring() {
	ev := ics.NewEvent("meeting")
	ev.SetStartAt(time.Date(2025, 6, 1, 9, 0, 0, 0, time.UTC))
	_ = ev.SetDurationStr("PT1H30M")
	ev.AddRdate("20250602T140000Z/PT1H")

	duringBase, _ := ev.IsDuring(time.Date(2025, 6, 1, 9, 45, 0, 0, time.UTC))
	atEndBoundary, _ := ev.IsDuring(time.Date(2025, 6, 1, 10, 30, 0, 0, time.UTC))
	duringRDate, _ := ev.IsDuring(time.Date(2025, 6, 2, 14, 30, 0, 0, time.UTC))
	fmt.Println(duringBase, atEndBoundary, duringRDate)
	// Output:
	// true false true
}

func ExampleComponentBase_GetRDateValues() {
	ev := ics.NewEvent("rdate-period")
	ev.AddRdate("20250601T090000Z/PT2H")

	vals, err := ev.GetRDateValues()
	if err != nil {
		panic(err)
	}
	p := vals[0].(ics.DurationPeriod)
	start, _ := p.StartTime()
	end, _ := p.EndTime()
	fmt.Println(start.Format(time.RFC3339), end.Format(time.RFC3339))
	// Output:
	// 2025-06-01T09:00:00Z 2025-06-01T11:00:00Z
}

func ExampleWithStandardsSerialization() {
	cal := ics.NewCalendar()
	ev := cal.AddEvent("std-1")
	ev.SetSummary("Planning\x00\r\nSession")
	ev.AddAttendee("alex@example.com", ics.WithCN("O\"Brien, Alex\nEng"))

	out := cal.Serialize(ics.WithStandardsSerialization())
	fmt.Println(strings.Contains(out, `SUMMARY:Planning\nSession`))
	fmt.Println(strings.Contains(out, `CN="O^'Brien, Alex^nEng"`))
	// Output:
	// true
	// true
}

func ExampleRecurrenceRule_StringForStart() {
	jst := time.FixedZone("JST", 9*3600)
	rule := &ics.RecurrenceRule{
		Freq:  ics.FrequencyDaily,
		Until: time.Date(2026, 3, 1, 10, 0, 0, 0, jst),
	}
	start := ics.UTCDateTime{Time: time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)}
	formatted, err := rule.StringForStart(start)
	if err != nil {
		panic(err)
	}
	fmt.Println(formatted)
	// Output:
	// FREQ=DAILY;UNTIL=20260301T010000Z
}
