package ics

import (
	"strings"
	"testing"
	"time"
)

func BenchmarkParseCalendar(b *testing.B) {
	ics := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//Bench//EN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:bench-1\r\n" +
		"DTSTAMP:20250101T000000Z\r\n" +
		"DTSTART:20250601T090000Z\r\n" +
		"DURATION:PT1H\r\n" +
		"SUMMARY:Benchmark meeting\\, room 42\r\n" +
		"RDATE;VALUE=PERIOD:20250602T090000Z/PT1H\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParseCalendar(strings.NewReader(ics)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSerializeCalendar(b *testing.B) {
	cal := NewCalendar()
	ev := cal.AddEvent("bench-ser")
	ev.SetSummary("Hello; World, Test\nNext line")
	ev.SetStartAt(time.Date(2025, 6, 1, 9, 0, 0, 0, time.UTC))
	ev.SetEndAt(time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = cal.Serialize(WithStandardsSerialization())
	}
}

func BenchmarkParseDuration(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParseDuration("P15DT5H0M20S"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGetStartAt(b *testing.B) {
	ev := NewEvent("bench-start")
	ev.SetProperty(ComponentPropertyDtStart, "20250601T090000", WithTZID("UTC"))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ev.GetStartAt(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkIsDuring(b *testing.B) {
	ev := NewEvent("bench-during")
	ev.SetStartAt(time.Date(2025, 6, 1, 9, 0, 0, 0, time.UTC))
	ev.SetEndAt(time.Date(2025, 6, 1, 10, 0, 0, 0, time.UTC))
	pt := time.Date(2025, 6, 1, 9, 30, 0, 0, time.UTC)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		ok, err := ev.IsDuring(pt)
		if err != nil || !ok {
			b.Fatal(err)
		}
	}
}

func BenchmarkToText(b *testing.B) {
	input := "Project review; Q1, Q2\\notes\nAction items"
	b.Run("default", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = ToText(input)
		}
	})
	b.Run("with_options", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if _, err := ToTextWithOptions(input, WithInvalidCharHandler(StripInvalidChars), WithNormalizeLineBreaks(true)); err != nil {
				b.Fatal(err)
			}
		}
	})
}
