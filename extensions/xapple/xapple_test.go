package xapple

import (
	"image/color"
	"strings"
	"testing"

	ical "github.com/arran4/golang-ical"
)

func TestAppleProperties(t *testing.T) {
	cal := ical.NewCalendar()
	SetCalendarColor(cal, "red")
	SetRegion(cal, "US")

	event := cal.AddEvent("id")
	SetStructuredLocation(event, "geo:37.3318,-122.0312")
	SetTravelDuration(event, "PT1H")

	output := cal.Serialize()

	if !strings.Contains(output, "X-APPLE-CALENDAR-COLOR:red") {
		t.Errorf("Expected output to contain X-APPLE-CALENDAR-COLOR:red, got %s", output)
	}
	if !strings.Contains(output, "X-APPLE-REGION:US") {
		t.Errorf("Expected output to contain X-APPLE-REGION:US, got %s", output)
	}
	if !strings.Contains(output, "X-APPLE-STRUCTURED-LOCATION:geo:37.3318\\,-122.0312") {
		t.Errorf("Expected output to contain X-APPLE-STRUCTURED-LOCATION:geo:37.3318\\,-122.0312, got %s", output)
	}
	if !strings.Contains(output, "X-APPLE-TRAVEL-DURATION:PT1H") {
		t.Errorf("Expected output to contain X-APPLE-TRAVEL-DURATION:PT1H, got %s", output)
	}
}

func TestCalendarColorFromColor(t *testing.T) {
	cal := ical.NewCalendar()
	if err := SetCalendarColorFromColor(cal, color.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 255}); err != nil {
		t.Fatal(err)
	}

	if got := GetCalendarColorAsString(cal); got != "#123456" {
		t.Fatalf("got %s, want #123456", got)
	}

	c, err := GetCalendarColorAsColor(cal)
	if err != nil {
		t.Fatalf("GetCalendarColorAsColor() error = %v", err)
	}
	if c != (color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 255}) {
		t.Fatalf("got %v, want #123456 as color.NRGBA", c)
	}
}

func TestParsedCalendarColor(t *testing.T) {
	cal, err := ical.ParseCalendar(strings.NewReader("BEGIN:VCALENDAR\nVERSION:2.0\nX-APPLE-CALENDAR-COLOR:#123456\nEND:VCALENDAR"))
	if err != nil {
		t.Fatalf("ParseCalendar() error = %v", err)
	}

	p := GetCalendarColor(cal)
	if p == nil {
		t.Fatal("expected X-APPLE-CALENDAR-COLOR property")
	}

	c, err := GetCalendarColorAsColor(cal)
	if err != nil {
		t.Fatalf("GetCalendarColorAsColor() error = %v", err)
	}
	if c != (color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 255}) {
		t.Fatalf("got %v, want #123456 as color.NRGBA", c)
	}
}

func TestCalendarColorMissing(t *testing.T) {
	if _, err := GetCalendarColorAsColor(ical.NewCalendar()); err == nil {
		t.Fatal("expected missing calendar color error")
	}
}

func TestCalendarColorAlphaAndIndependentProperties(t *testing.T) {
	cal := ical.NewCalendar()
	cal.SetColor("red")
	want := color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 0x80}
	if err := SetCalendarColorFromColor(cal, want); err != nil {
		t.Fatal(err)
	}
	if got := GetCalendarColorAsString(cal); got != "#12345680" {
		t.Fatalf("got %q, want #12345680", got)
	}
	if err := SetCalendarColorFromColor(cal, nil); err == nil {
		t.Fatal("expected nil color error")
	}
	if cal.GetColorAsString() != "red" || GetCalendarColorAsString(cal) != "#12345680" {
		t.Fatal("unexpected modification to color properties")
	}
	parsed, err := ical.ParseCalendar(strings.NewReader(cal.Serialize()))
	if err != nil {
		t.Fatal(err)
	}
	got, err := GetCalendarColorAsColor(parsed)
	if err != nil || got != want {
		t.Fatalf("got %v, %v; want %v", got, err, want)
	}
	SetCalendarColor(cal, "#nothex")
	if _, err := GetCalendarColorAsColor(cal); err == nil {
		t.Fatal("expected malformed hex error")
	}
}
