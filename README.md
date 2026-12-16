# golang-ical
<p align="center">
  <img src="docs/icon.png" alt="golang-ical logo" width="160" />
</p>

An ICS / ICal parser and serialiser for Golang.

[![GoDoc](https://godoc.org/github.com/arran4/golang-ical?status.svg)](https://godoc.org/github.com/arran4/golang-ical)

Because the other libraries didn't quite do what I needed.

Optional packages: [Extensions](extensions/README.md) for vendor-specific properties and [Helpers](helpers/README.md) for application conveniences.

## How to parse an iCalendar file

```go
f, err := os.Open("calendar.ics")
if err != nil {
    log.Fatal(err)
}
defer f.Close()
cal, err := ics.ParseCalendar(f)
if err != nil {
    log.Fatal(err)
}
```

## How to parse from a URL

```go
cal, err := ics.ParseCalendarFromUrl("https://example.com/calendar.ics")
if err != nil {
    log.Fatal(err)
}
```

## How to read event details

The following program opens a calendar and prints the common properties of each event. Optional properties may be absent, and an invalid or missing timestamp can cause the time getters to return an error.

```go
package main

import (
	"fmt"
	"log"
	"os"
	"time"

	ics "github.com/arran4/golang-ical"
)

func main() {
	f, err := os.Open("calendar.ics")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	cal, err := ics.ParseCalendar(f)
	if err != nil {
		log.Fatal(err)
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
}
```

`GetProperty` returns the first matching property (or `nil`); use `GetProperties` for repeated properties. Parsed scalar TEXT values such as summary and description are already unescaped. The organizer value is a calendar address (often a `mailto:` URI); `Attendees()` returns all attendees, and `Email()` removes the `mailto:` prefix when present. An attendee without an explicit participation status may return an empty status.

`GetEndAt` reads an explicit `DTEND` property. Events can instead specify `DURATION` or have an implicit end; see [Checking event intervals](#checking-event-intervals) for interpreting those cases. For date-only and floating timestamps, see [Interpreting calendar dates and times](#interpreting-calendar-dates-and-times).

For a self-contained executable example with sample iCalendar input, see [the Go example](example_test.go).

## How to create a simple event

```go
cal := ics.NewCalendar()
cal.SetProductId("-//My App//EN")
event := cal.AddEvent("1234@example.com")
event.SetDtStampTime(time.Now())
event.SetSummary("Dinner")
event.SetStartAt(time.Date(2024, 6, 1, 19, 0, 0, 0, time.UTC))
event.SetEndAt(time.Date(2024, 6, 1, 20, 0, 0, 0, time.UTC))
fmt.Print(cal.Serialize(ics.WithNewLineWindows))
```

## Parsing Calendars

Usage, parsing:
```golang
import (
    "strings"

    ics "github.com/arran4/golang-ical"
)
cal, err := ics.ParseCalendar(strings.NewReader(input))
```

Usage, parsing from a URL:
```golang
cal, err := ics.ParseCalendarFromUrl("https://your-ics-url")
```

## Creating Calendars

Usage, creating a calendar:
```golang
cal := ics.NewCalendar()
cal.SetMethod(ics.MethodRequest)
event := cal.AddEvent(fmt.Sprintf("id@domain", p.SessionKey.IntID()))
event.SetCreatedTime(time.Now())
event.SetDtStampTime(time.Now())
event.SetModifiedAt(time.Now())
event.SetStartAt(time.Now())
event.SetEndAt(time.Now())
event.SetSummary("Summary")
event.SetLocation("Address")
event.SetDescription("Description")
event.SetURL("https://URL/")
event.AddRrule(fmt.Sprintf("FREQ=YEARLY;BYMONTH=%d;BYMONTHDAY=%d", time.Now().Month(), time.Now().Day()))
event.SetOrganizer("sender@domain", ics.WithCN("This Machine"))
event.AddAttendee("receiver or participant", ics.CalendarUserTypeIndividual, ics.ParticipationStatusNeedsAction, ics.ParticipationRoleReqParticipant, ics.WithRSVP(true))
return cal.Serialize()
```
*Helper methods created as needed feel free to send a P.R. with more.*

You can also construct a calendar with options:

```golang
cal, err := ics.NewCalendarWithOptions(
    ics.WithVersion("2.0"),
    ics.WithProductId("-//my-service//Golang ICS Library"),
)
```

When to use which constructor:
- Use `NewCalendar()` for the default metadata:
  - `VERSION:2.0`
  - `PRODID:-//arran4//Golang ICS Library`
- Use `NewCalendarFor(service)` when you want the same defaults but a service-specific `PRODID` without building options manually.
  - It sets `VERSION:2.0`.
  - It sets `PRODID:-//<service>//Golang ICS Library`.
  - Example: `ics.NewCalendarFor("my-team")` yields `PRODID:-//my-team//Golang ICS Library`.
- Use `NewCalendarWithOptions(...)` when you need full control at construction time (for example custom `WithVersion(...)` or custom `WithProductId(...)`).

Use `NewCalendarFor(service)` when you publish ICS from multiple applications/tenants and want each feed to identify its producer via `PRODID` while still using library defaults.

### Calendar colors

Set the standard `COLOR` property using a CSS3 color name ([RFC 7986 section 5.9](https://www.rfc-editor.org/rfc/rfc7986#section-5.9)):

```go
cal.SetColor("cornflowerblue")
event.SetColor("cornflowerblue")
```

For vendor-specific calendar colors and optional Go color conversion, see [Extensions](extensions/README.md) and [Helpers](helpers/README.md).

### Adding Reminders (VALARM)

To attach a reminder/alarm to an event, create a `VALARM` component and add it to the event:

```golang
event := cal.AddEvent("event-uid@domain")
event.SetDtStampTime(time.Now())
event.SetSummary("Team meeting")
event.SetStartAt(time.Now())
event.SetEndAt(time.Now().Add(time.Hour))

alarm := ics.NewAlarm("") // the string arg is unused; RFC 9074 permits optional alarm UIDs
alarm.SetAction(ics.ActionDisplay)
alarm.SetTrigger("-PT15M") // fires 15 minutes before DTSTART
alarm.SetDescription("Team meeting starting soon")
event.AddVAlarm(alarm)
```

**Note on `DISPLAY` alarms:** per RFC 5545 §3.6.6, a `DISPLAY` alarm's required properties are `ACTION`, `DESCRIPTION`, and `TRIGGER` — not `SUMMARY`. `SUMMARY` only applies to `EMAIL`-action alarms, where it's used as the message subject. Most calendar clients (Google Calendar, Apple Calendar, Outlook) read `DESCRIPTION` to render the alarm's message text, so make sure to call `SetDescription(...)` — calling only `SetSummary(...)` omits a required property and produces an invalid DISPLAY alarm.

`TRIGGER` takes an ISO-8601 duration relative to the event's start; a negative duration fires before the start (e.g. `-PT15M` = 15 minutes before, `-PT2H` = 2 hours before).

### Important Note on Line Endings (RFC 5545 Compliance)

By default, `.Serialize()` uses platform-specific line endings (LF on Unix, CRLF on Windows). To strictly comply with the iCalendar specification (**RFC 5545**), which requires Windows-style line endings (`CRLF`) for broad compatibility with email and calendar clients like Outlook and Apple Calendar, pass the explicit formatting option:

```golang
return cal.Serialize(ics.WithNewLineWindows)
```

## Parsing malformed properties (strict/skip/recover)

The default parser returns errors for many malformed content lines. It does not perform complete RFC semantic validation.

```golang
cal, err := ics.ParseCalendar(reader)
```

For real-world feeds with malformed properties, use `ParseCalendarWithOptions` and provide a custom property parser.

Pre-built parser helpers are included:
- `SkipPropertyParser`: ignore malformed lines.
- `FallbackParser(LooseParser)`: try strict parsing first, then recover by keeping token/value.

Skip malformed properties:

```golang
cal, err := ics.ParseCalendarWithOptions(reader,
    ics.WithPropertyParser(ics.SkipPropertyParser),
)
```

Recover malformed properties by keeping token + value (dropping malformed params):

```golang
cal, err := ics.ParseCalendarWithOptions(reader,
    ics.WithPropertyParser(ics.FallbackParser(ics.LooseParser)),
)
```

Custom parser behavior:

```golang
import (
    "fmt"
    "strings"

    ics "github.com/arran4/golang-ical"
)

parser := func(rawLine ics.ContentLine) (*ics.BaseProperty, error) {
    // Try strict parsing first.
    line, err := ics.ParseProperty(rawLine)
    if err == nil {
        return line, nil
    }

    // Skip specific lines and continue.
    if strings.Contains(string(rawLine), "X-TKF-") {
        return nil, fmt.Errorf("%w: skipping Tockify extension", ics.ErrPropertySkipped)
    }

    // Abort for everything else.
    return nil, err
}

cal, err := ics.ParseCalendarWithOptions(reader, parser)
```

Notes:
- `ErrPropertySkipped` means "ignore this line and continue".
- Returning `(nil, nil)` from a parser also skips the line.
- `WithPropertyParser(...)` and passing a parser directly to `ParseCalendarWithOptions(...)` are equivalent.
- The same parser is used for nested components (for example, malformed properties inside `VALARM`).
- Invalid option types return an error wrapped with `ErrInvalidOpArg`.

## Working with Recurring Events

This library parses and provides typed access to recurrence properties (`RRULE`, `RDATE`, `EXDATE`, `EXRULE`, `RECURRENCE-ID`) but does not expand them into concrete occurrence dates.
This keeps the library dependency-free and lets callers choose their own expansion strategy.

### Accessing recurrence properties

```golang
  // Parse RRULE into a structured type
  rules, err := event.GetRRules()
  for _, rule := range rules {
      fmt.Println(rule.Freq)       // e.g. ics.FrequencyYearly
      fmt.Println(rule.ByMonth)    // e.g. [10]
      fmt.Println(rule.ByDay)      // e.g. [{OrdWeek:-1 Day:SU}]
      fmt.Println(rule.Count)      // e.g. 10
      fmt.Println(rule.Interval)   // e.g. 1
  }

  // Get excluded dates (handles comma-separated values and multiple properties)
  exDates, err := event.GetExDates()    // []time.Time
  rDates, err := event.GetRDates()      // []time.Time

  // Get recurrence ID (for modified/cancelled occurrences)
  recID, err := event.GetRecurrenceID() // time.Time

  // Serialize a RecurrenceRule back to RRULE format
  rule, _ := ics.ParseRecurrenceRule("FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE,FR")
  fmt.Println(rule.String()) // "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE,FR"
```

### Expanding occurrences with rrule-go

To expand recurring events into concrete dates, use a library like [rrule-go](https://github.com/teambition/rrule-go):

```golang
  import (
      ics "github.com/arran4/golang-ical"
      "github.com/teambition/rrule-go"
  )

  // Parse your calendar
  cal, _ := ics.ParseCalendar(reader)

  for _, event := range cal.Events() {
      dtstart, _ := event.GetStartAt()
      dtend, _ := event.GetEndAt()
      duration := dtend.Sub(dtstart)

      // Build an RRuleSet from the event's recurrence properties
      set := &rrule.Set{}

      rules, _ := event.GetRRules()
      for _, r := range rules {
          rr, _ := rrule.StrToRRule(r.String())
          rr.DTStart(dtstart)
          set.RRule(rr)
      }

      rDates, _ := event.GetRDates()
      for _, rd := range rDates {
          set.RDate(rd)
      }

      exDates, _ := event.GetExDates()
      for _, exd := range exDates {
          set.ExDate(exd)
      }

      // Get all occurrences in a time range
      occurrences := set.Between(rangeStart, rangeEnd, true)

      // Each occurrence is a start time; compute the end from the original duration
      for _, occ := range occurrences {
          fmt.Printf("  %s to %s\n", occ, occ.Add(duration))
      }
  }
```

### Handling RECURRENCE-ID overrides

Calendar feeds use `RECURRENCE-ID` to modify or cancel individual occurrences of a recurring event.
These appear as separate VEVENTs with the same UID but a `RECURRENCE-ID` property indicating which occurrence they replace.

```golang
  type overrideKey struct {
      UID   string
      Start time.Time
  }

  overrides := map[overrideKey]*ics.VEvent{}
  var regularEvents []*ics.VEvent

  for _, event := range cal.Events() {
      recID, err := event.GetRecurrenceID()
      if err == nil {
          uid := event.GetProperty(ics.ComponentPropertyUniqueId).Value
          overrides[overrideKey{UID: uid, Start: recID}] = event
      } else {
          regularEvents = append(regularEvents, event)
      }
  }

  // After expanding occurrences from regularEvents, check each generated
  // occurrence against the overrides map. If a match is found, replace that
  // occurrence with the override's times/properties (or remove it if the
  // override represents a cancellation).
```

## How to add attendees and attachments

```go
event.SetOrganizer("organizer@example.com")
event.AddAttendee("guest@example.com",
    ics.CalendarUserTypeIndividual,
    ics.ParticipationStatusAccepted,
    ics.ParticipationRoleReqParticipant,
)
event.AddAttachmentURL("https://example.com/menu.pdf", "application/pdf")
```

## How to create a recurring event

```go
e := cal.AddEvent("weekly-meeting@example.com")
e.SetDtStampTime(time.Now())
e.SetSummary("Weekly Meeting")
e.SetStartAt(time.Date(2024, 6, 3, 9, 0, 0, 0, time.UTC))
e.SetEndAt(time.Date(2024, 6, 3, 10, 0, 0, 0, time.UTC))
e.AddRrule("FREQ=WEEKLY;BYDAY=MO")
e.AddExdate("20240701T090000Z")
```
## How to create a to-do item

```go
cal := ics.NewCalendar()
cal.SetProductId("-//My App//EN")

todo := cal.AddTodo("finish-report@example.com")
todo.SetDtStampTime(time.Now())
todo.SetSummary("Finish quarterly report")
todo.SetDueAt(time.Date(2024, 6, 5, 17, 0, 0, 0, time.UTC))
todo.SetPercentComplete(50)
todo.SetPriority(1)
fmt.Print(cal.Serialize(ics.WithNewLineWindows))
```

## How to add an alarm to an event

```go
e := cal.AddEvent("dentist@example.com")
e.SetDtStampTime(time.Now())
e.SetSummary("Dentist Appointment")
e.SetStartAt(time.Date(2024, 6, 10, 15, 30, 0, 0, time.UTC))
e.SetEndAt(time.Date(2024, 6, 10, 16, 0, 0, 0, time.UTC))

alarm := e.AddAlarm()
alarm.SetAction(ics.ActionDisplay)
alarm.SetDescription("Time for your appointment")
alarm.SetTrigger("-PT15M")
```

## How to specify timezone information

This example models New York's US daylight-saving rules from 2007 for a 2024 event. For other dates or regions, obtain appropriate timezone observances from a timezone database. Use local DATE-TIME values with TZID; the time setters convert to UTC.

```go
tz := cal.AddTimezone("America/New_York")
std := tz.AddStandard()
std.SetProperty(ics.ComponentProperty(ics.PropertyTzoffsetfrom), "-0400")
std.SetProperty(ics.ComponentProperty(ics.PropertyTzoffsetto), "-0500")
std.SetProperty(ics.ComponentPropertyDtStart, "20071104T020000")
std.AddRrule("FREQ=YEARLY;BYMONTH=11;BYDAY=1SU")

dst := &ics.Daylight{}
dst.SetProperty(ics.ComponentProperty(ics.PropertyTzoffsetfrom), "-0500")
dst.SetProperty(ics.ComponentProperty(ics.PropertyTzoffsetto), "-0400")
dst.SetProperty(ics.ComponentPropertyDtStart, "20070311T020000")
dst.AddRrule("FREQ=YEARLY;BYMONTH=3;BYDAY=2SU")
tz.Components = append(tz.Components, dst)

e := cal.AddEvent("meeting@example.com")
e.SetDtStampTime(time.Now())
e.SetSummary("Morning meeting")
e.SetProperty(ics.ComponentPropertyDtStart, "20240611T090000", ics.WithTZID("America/New_York"))
e.SetProperty(ics.ComponentPropertyDtEnd, "20240611T100000", ics.WithTZID("America/New_York"))
```

## Example programs

More complete programs can be found in the `examples` directory and runnable Go examples in [example_test.go](example_test.go).

## Interpreting calendar dates and times

By default, floating `DATE-TIME` (`20240601T090000`) and civil `DATE` (`20240601`) values fall back to `time.Local` when resolved to `time.Time`. You can override that fallback at parse time, calendar/component level, or per getter call without mutating the underlying property:

```go
ny, err := time.LoadLocation("America/New_York")
if err != nil { /* handle error */ }
cal, err := ics.ParseCalendarWithOptions(r, ics.WithFallbackLocation(ny))
if err != nil { /* handle error */ }
event := cal.Events()[0] // assuming the calendar contains an event
start, err := event.GetStartAt()                         // uses America/New_York for floating/DATE
startUTC, err := event.GetStartAtWithOptions(time.UTC)   // per-call override

// Inspect native RFC 5545 temporal kind (CivilDate, FloatingDateTime, UTCDateTime, ZonedDateTime):
tv, err := event.GetTemporalProperty(ics.ComponentPropertyDtStart)
```

Use `SetStartAtInLocation`, `SetEndAtInLocation`, `SetDueAtInLocation`, `SetStartAtFloating`, `SetEndAtFloating`, and `SetDueAtFloating` when you want explicit `TZID` or floating output instead of the legacy UTC setters.

### TZIDs defined by the calendar's own VTIMEZONE

A `TZID` is resolved with `time.LoadLocation`, so a name that is not an IANA zone (for example a custom or localised Outlook name) fails with `unknown time zone`. `WithWindowsTimezoneMapping()` handles Windows zone names. For any other name, `WithVTimezoneResolution()` falls back to the calendar's own `VTIMEZONE` with that `TZID`:

```go
cal, err := ics.ParseCalendarWithOptions(r, ics.WithVTimezoneResolution())
if err != nil { /* handle error */ }
start, err := cal.Events()[0].GetStartAt() // DTSTART;TZID=Custom Berlin:... resolves via its VTIMEZONE
```

IANA names and configured mappers are still tried first, and the stored properties are not changed. `(*VTimezone).Location()` performs the same conversion directly. Limitations: the current yearly `STANDARD`/`DAYLIGHT` rules are applied to all dates (earlier historical observances are not modelled), and rules without a POSIX TZ equivalent, such as `BYSETPOS`, return `ErrUnsupportedVTimezone` instead of a guessed offset.

## Checking event intervals

Evaluate event intervals and occupancy using RFC 5545 §3.6.1 half-open `[Start, End)` semantics:

```go
dur, err := ics.ParseDuration("P1DT2H")
err = event.SetDurationValue(dur) // use ics.WithReplaceEnd(true) if DTEND is present

interval, err := event.Interval()
active, err := event.IsDuring(pointInTime)
activeBaseOnly, err := event.IsDuring(pointInTime, ics.BaseOccurrenceOnly(true))
```

`IsDuring` evaluates the event's base interval and explicit `RDATE`/`EXDATE` occurrences, including occurrence-specific `PERIOD` durations. It does not expand `RRULE` or legacy `EXRULE` itself: supply a `RecurrenceEvaluator`, or explicitly use `BaseOccurrenceOnly(true)` to ignore recurrence properties. Without either, recurrence evaluation returns `ErrRecurrenceEvaluationUnsupported`. Calendar-wide detached-instance overrides are not evaluated by this event-level helper.

### Reading recurrence dates and periods

Access structured `RDATE` and `EXDATE` entries (`DateOccurrence`, `DateTimeOccurrence`, `ExplicitPeriod`, `DurationPeriod`) via `GetRDateValues` / `GetExDateValues`, while `GetRDates()` / `GetExDates()` continue returning start times cleanly even for malformed `PERIOD` tails.

## Handling unfamiliar calendar content

Recognized calendar properties and `X-` extensions may appear after components in real-world feeds. The default parser accepts these; custom handlers can control unfamiliar or misplaced content:

- `ics.WithUnknownPropertyHandler` / `ics.AcceptKnownCalendarPropertyHandler` / `ics.StrictUnknownCalendarPropertyHandler`
- `ics.WithUnknownComponentPropertyHandler` / `ics.SkipUnknownComponentPropertyHandler` / `ics.StrictUnknownComponentPropertyHandler`
- `ics.WithUnknownComponentHandler` / `ics.SkipUnknownComponentHandler` / `ics.StrictUnknownComponentHandler`

## Matching property and parameter identifiers

Property names, parameter names, `VALUE` data types, `RRULE` tokens, and `PERIOD` identifiers are matched ASCII case-insensitively while preserving original casing for round-trips. Use `BaseProperty.ResolveValueType` for custom ambiguity policies.

## Choosing serialization and recovery policies

Default `ToText` and `Serialize` preserve existing byte behavior for backward compatibility. Opt into stricter RFC 5545 / RFC 6868 output per call:

```go
// Standards bundle: CRLF line endings, RejectInvalidChars, CR/CRLF -> \n, and RFC 6868 parameters (^n, ^^, ^')
var buf strings.Builder
if err := cal.SerializeTo(&buf, ics.WithStandardsSerialization()); err != nil {
    // Handle the error; discard the buffer if serialization fails.
}

// Or configure policies individually (including contextual recovery with InvalidCharContext):
escaped, err := ics.ToTextWithOptions(rawText,
    ics.WithInvalidCharHandler(ics.StripInvalidChars), // or RejectInvalidChars / ReplaceInvalidChars("?")
    ics.WithNormalizeLineBreaks(true),
)

// Contextual recovery inspects PropertyName, ParameterName, ValueIndex, ValueType, and EncodingContext:
var customOut strings.Builder
err = cal.SerializeTo(&customOut, ics.WithInvalidCharHandler(func(ctx ics.InvalidCharContext) (string, error) {
    if ctx.PropertyName == "DESCRIPTION" {
        return "?", nil
    }
    return "", ics.ErrDisallowedControlChar
}))

// Parse & round-trip RFC 6868 parameters:
cal, err := ics.ParseCalendarWithOptions(r, ics.WithRFC6868Parameters(true))
```

## Formatting and validating recurrence rules

`RecurrenceRule.String()` converts non-UTC `UNTIL` instants to UTC (`Z`) while preserving `UntilDateOnly` (`YYYYMMDD`). Use `ParseRecurrenceRuleWithTemporal` to inspect the native `UNTIL` form (`CivilDate`, `FloatingDateTime`, or `UTCDateTime`), and use `RecurrenceRule.StringForStart(startTemporalValue, ...)` with `WithOriginalUntil(untilTV)` to validate against `DTSTART` and component context (including requiring UTC `UNTIL` on `STANDARD` and `DAYLIGHT` observances) or apply an explicit `UntilResolver` (`PreserveUntil`, `ConvertUnambiguousUntil`, `ResolveUntilInStartLocation`, or `ResolveUntilInLocation`).

Use `ValidateRecurrenceRuleString` for standalone grammar checks, `ValidateRecurrenceRuleContext` / `ValidateComponentRecurrence` for `DTSTART` and component compatibility, and `CheckRecurrenceRuleSupport` (or `StrictRecurrenceRule(true)`) to detect unsupported extensions such as RFC 7529 `RSCALE` and `SKIP`.

The legacy `RecurrenceRule` fields lose the floating versus UTC distinction for a DATE-TIME `UNTIL`. Keep the original temporal value when that distinction matters. A resolver may preserve a mismatch with `DTSTART` when its output is a valid standalone DATE or DATE-TIME.

Calendar parsing and serialization retain the original RRULE text, including extensions. Permissive typed interpretation ignores extension parts and can fail on values such as a leap-month `BYMONTH=5L`. The grammar checker applies the numeric syntax rules for non-Gregorian `RSCALE` values without validating calendar-specific ranges. Native RRULE expansion is outside the scope of these helpers.

## Design principles

- Existing behaviour, backward compatibility and RFC compliance.
- Text-oriented storage and meaningful round-trip preservation.
- Configurability, composability and optional typed interpretation.
- Simple, idiomatic Go.
