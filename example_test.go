package ics_test

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	ics "github.com/arran4/golang-ical"
)

func ExampleParseCalendar_readEventDetails() {
	raw := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Example//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:meeting@example.com\r\n" +
		"DTSTAMP:20260101T000000Z\r\n" +
		"SUMMARY:Planning meeting\r\n" +
		"DESCRIPTION:Discuss agenda\\, budget and schedule\r\n" +
		"DTSTART:20260601T090000Z\r\n" +
		"DTEND:20260601T100000Z\r\n" +
		"ORGANIZER:mailto:organizer@example.com\r\n" +
		"ATTENDEE;PARTSTAT=ACCEPTED:mailto:alice@example.com\r\n" +
		"ATTENDEE;PARTSTAT=TENTATIVE:mailto:bob@example.com\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:reminder@example.com\r\n" +
		"DTSTAMP:20260101T000000Z\r\n" +
		"DTSTART:20260602T120000Z\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"

	cal, err := ics.ParseCalendar(strings.NewReader(raw))
	if err != nil {
		panic(err)
	}
	for _, event := range cal.Events() {
		if summary := event.GetProperty(ics.ComponentPropertySummary); summary != nil {
			fmt.Println("Summary:", summary.Value)
		}
		if description := event.GetProperty(ics.ComponentPropertyDescription); description != nil {
			fmt.Println("Description:", description.Value)
		}

		start, err := event.GetStartAt()
		if err != nil {
			fmt.Println("Start:", err)
		} else {
			fmt.Println("Start:", start.Format(time.RFC3339))
		}
		if event.GetProperty(ics.ComponentPropertyDtEnd) != nil {
			end, err := event.GetEndAt()
			if err != nil {
				fmt.Println("End:", err)
			} else {
				fmt.Println("End:", end.Format(time.RFC3339))
			}
		}

		if organizer := event.GetProperty(ics.ComponentPropertyOrganizer); organizer != nil {
			fmt.Println("Organizer:", organizer.Value)
		}
		for _, attendee := range event.Attendees() {
			fmt.Println("Attendee:", attendee.Email(), attendee.ParticipationStatus())
		}
	}
	// Output:
	// Summary: Planning meeting
	// Description: Discuss agenda, budget and schedule
	// Start: 2026-06-01T09:00:00Z
	// End: 2026-06-01T10:00:00Z
	// Organizer: mailto:organizer@example.com
	// Attendee: alice@example.com ACCEPTED
	// Attendee: bob@example.com TENTATIVE
	// Start: 2026-06-02T12:00:00Z
}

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
	ev.SetSummary("Planning\r\nSession")
	ev.AddAttendee("alex@example.com", ics.WithCN("O\"Brien, Alex\nEng"))

	var buf strings.Builder
	if err := cal.SerializeTo(&buf, ics.WithStandardsSerialization()); err != nil {
		panic(err)
	}
	out := buf.String()
	fmt.Println(strings.Contains(out, `SUMMARY:Planning\nSession`))
	fmt.Println(strings.Contains(out, `CN="O^'Brien, Alex^nEng"`))

	// Disallowed control characters are rejected under WithStandardsSerialization:
	bad := ics.NewCalendar()
	bad.AddEvent("std-bad").SetSummary("Bad\x00Control")
	buf.Reset()
	err := bad.SerializeTo(&buf, ics.WithStandardsSerialization())
	fmt.Println(err != nil)
	// Output:
	// true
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

func Example_historicalPreservation() {
	cal := ics.NewCalendar()
	ev := cal.AddEvent("legacy-1")
	ev.SetSummary("Draft\x00Note")

	// Default Serialize preserves historical raw bytes without stripping controls.
	var buf strings.Builder
	if err := cal.SerializeTo(&buf); err != nil {
		panic(err)
	}
	fmt.Println(strings.Contains(buf.String(), "SUMMARY:Draft\x00Note"))
	// Output:
	// true
}

func ExampleWithInvalidCharHandler_strip() {
	cal := ics.NewCalendar()
	ev := cal.AddEvent("strip-1")
	ev.SetSummary("Note\x00Here")

	var buf strings.Builder
	if err := cal.SerializeTo(&buf, ics.WithInvalidCharHandler(ics.StripInvalidChars), ics.WithNewLineWindows); err != nil {
		panic(err)
	}
	fmt.Println(strings.Contains(buf.String(), "SUMMARY:NoteHere\r\n"))
	// Output:
	// true
}

func ExampleWithInvalidCharHandler_replace() {
	cal := ics.NewCalendar()
	ev := cal.AddEvent("replace-1")
	ev.SetSummary("A\x00B")

	var buf strings.Builder
	if err := cal.SerializeTo(&buf, ics.WithInvalidCharHandler(ics.ReplaceInvalidChars("?")), ics.WithNewLineWindows); err != nil {
		panic(err)
	}
	fmt.Println(strings.Contains(buf.String(), "SUMMARY:A?B\r\n"))
	// Output:
	// true
}

func ExampleWithNormalizeLineBreaks() {
	escaped, err := ics.ToTextWithOptions("Line1\r\nLine2\rLine3", ics.WithNormalizeLineBreaks(true))
	if err != nil {
		panic(err)
	}
	fmt.Println(escaped)
	// Output:
	// Line1\nLine2\nLine3
}

func ExampleWithRFC6868Parameters() {
	cal := ics.NewCalendar()
	ev := cal.AddEvent("rfc6868-1")
	ev.SetSummary("Sync")
	ev.AddAttendee("pat@example.com", ics.WithCN("O\"Brien, Pat\nRoom ^2"))

	var buf strings.Builder
	if err := cal.SerializeTo(&buf, ics.WithRFC6868Parameters(true), ics.WithNewLineWindows); err != nil {
		panic(err)
	}
	fmt.Println(strings.Contains(buf.String(), `CN="O^'Brien, Pat^nRoom ^^2"`))
	// Output:
	// true
}

func ExampleInvalidCharContext_contextualRecovery() {
	cal := ics.NewCalendar()
	ev := cal.AddEvent("ctx-1")
	ev.SetSummary("Status\x00OK")
	ev.SetDescription("Details\x07Here")

	var buf strings.Builder
	err := cal.SerializeTo(&buf, ics.WithInvalidCharHandler(func(ctx ics.InvalidCharContext) (string, error) {
		if ctx.PropertyName == "SUMMARY" {
			return "_", nil
		}
		if ctx.PropertyName == "DESCRIPTION" {
			return "", nil
		}
		return "", ics.ErrDisallowedControlChar
	}), ics.WithNewLineWindows)
	if err != nil {
		panic(err)
	}
	out := buf.String()
	fmt.Println(strings.Contains(out, "SUMMARY:Status_OK"), strings.Contains(out, "DESCRIPTION:DetailsHere"))
	// Output:
	// true true
}

func ExampleParseRecurrenceRuleWithTemporal() {
	rule, untilTV, err := ics.ParseRecurrenceRuleWithTemporal("FREQ=WEEKLY;UNTIL=20260301T100000")
	if err != nil {
		panic(err)
	}
	formatted, err := rule.StringForStart(ics.FloatingDateTime{Year: 2026, Month: time.March, Day: 1, Hour: 9})
	if err != nil {
		panic(err)
	}
	fmt.Println(untilTV.ValueType(), formatted)
	// Output:
	// DATE-TIME FREQ=WEEKLY;UNTIL=20260301T100000
}

func ExampleRecurrenceRule_StringForStart_originalUntil() {
	start := ics.UTCDateTime{Time: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	for _, text := range []string{"FREQ=DAILY;UNTIL=20261231T090000", "FREQ=DAILY;UNTIL=20261231T090000Z"} {
		rule, original, err := ics.ParseRecurrenceRuleWithTemporal(text)
		if err != nil {
			panic(err)
		}
		// The legacy RecurrenceRule projection formats both UNTIL values alike.
		fmt.Println(rule.String())
		_, err = rule.StringForStart(start, ics.WithOriginalUntil(original))
		fmt.Printf("UNTIL %s matches UTC DTSTART: %t\n", original, err == nil)
	}
	// Output:
	// FREQ=DAILY;UNTIL=20261231T090000Z
	// UNTIL 20261231T090000 matches UTC DTSTART: false
	// FREQ=DAILY;UNTIL=20261231T090000Z
	// UNTIL 20261231T090000Z matches UTC DTSTART: true
}

func ExampleResolveUntilInStartLocation() {
	ny, _ := time.LoadLocation("America/New_York")
	dtStart := ics.ZonedDateTime{
		Year: 2026, Month: time.December, Day: 1, Hour: 9,
		TZID: "America/New_York", Location: ny,
	}
	rule, origUntil, err := ics.ParseRecurrenceRuleWithTemporal("FREQ=DAILY;UNTIL=20261231T090000")
	if err != nil {
		panic(err)
	}

	// Default validation rejects floating UNTIL paired with TZID DTSTART rather than guessing UTC.
	_, rejectErr := rule.StringForStart(dtStart, ics.WithOriginalUntil(origUntil))
	// Explicit resolver converts floating UNTIL using DTSTART's timezone.
	resolved, err := rule.StringForStart(dtStart, ics.WithOriginalUntil(origUntil), ics.ResolveUntilInStartLocation)
	if err != nil {
		panic(err)
	}
	fmt.Println(rejectErr != nil, resolved)
	// Output:
	// true FREQ=DAILY;UNTIL=20261231T140000Z
}

func ExampleValidateRecurrenceRuleContext() {
	dateStart := ics.CivilDate{Year: 2026, Month: time.December, Day: 1}
	fmt.Println(ics.ValidateRecurrenceRuleString("FREQ=HOURLY;COUNT=2") == nil)
	fmt.Println(ics.ValidateRecurrenceRuleContext("FREQ=HOURLY;COUNT=2", ics.RecurrenceContext{
		ComponentType: ics.ComponentVEvent,
		DTStart:       dateStart,
	}) == nil)
	// Output:
	// true
	// false
}

func ExampleWithAlternativeRepresentation() {
	cal := ics.NewCalendar()
	event := cal.AddEvent("html-description@example.com")
	event.AddProperty(ics.ComponentPropertyDtstamp, "20240929T120731Z")
	uri := &url.URL{
		Scheme: "data",
		Opaque: "text/html,%3Cb%3EHello%3C%2Fb%3E",
	}
	event.SetDescription("Hello", ics.WithAlternativeRepresentation(uri))

	var buf strings.Builder
	if err := cal.SerializeTo(&buf, ics.WithNewLineWindows); err != nil {
		panic(err)
	}
	parsed, err := ics.ParseCalendar(strings.NewReader(buf.String()))
	if err != nil {
		panic(err)
	}
	description := parsed.Events()[0].GetProperty(ics.ComponentPropertyDescription)
	fmt.Println(description.Value)
	fmt.Println(description.ICalParameters[string(ics.ParameterAltrep)][0])
	// Output:
	// Hello
	// data:text/html,%3Cb%3EHello%3C%2Fb%3E
}
