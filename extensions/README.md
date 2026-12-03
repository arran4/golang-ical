# iCalendar extensions

These packages provide optional access to non-standard iCalendar properties. Import only the packages your application needs. Existing core extension setters remain available for compatibility.

| Package | Properties | API |
| --- | --- | --- |
| [microsoft](microsoft/) | Microsoft and Outlook calendar and component properties, including X-MICROSOFT-* and X-MS-OLK-* | [Go documentation](https://pkg.go.dev/github.com/arran4/golang-ical/extensions/microsoft) |
| [wg](wg/) | X-WG-TIMEZONE, X-WG-CALNAME, X-WG-CALDESC, X-WG-RELCALID | [Go documentation](https://pkg.go.dev/github.com/arran4/golang-ical/extensions/wg) |
| [wr](wr/) | X-WR-TIMEZONE, X-WR-CALNAME, X-WR-CALDESC, X-WR-RELCALID | [Go documentation](https://pkg.go.dev/github.com/arran4/golang-ical/extensions/wr) |
| [xapple](xapple/) | X-APPLE-CALENDAR-COLOR, X-APPLE-REGION, X-APPLE-STRUCTURED-LOCATION, X-APPLE-TRAVEL-DURATION | [Go documentation](https://pkg.go.dev/github.com/arran4/golang-ical/extensions/xapple) |

## Using extension properties

```go
import (
    ics "github.com/arran4/golang-ical"
    "github.com/arran4/golang-ical/extensions/microsoft"
    "github.com/arran4/golang-ical/extensions/wg"
    "github.com/arran4/golang-ical/extensions/wr"
    "github.com/arran4/golang-ical/extensions/xapple"
)

func calendar() *ics.Calendar {
    cal := ics.NewCalendar()
    microsoft.SetMicrosoftCalscale(cal, "GREGORIAN")
    wg.SetTimezone(cal, "Europe/Berlin")
    wr.SetCalName(cal, "Team calendar")
    xapple.SetCalendarColor(cal, "#6495ed")
    return cal
}
```

The calendar setters replace the first matching property and its parameters, or append a new property when absent. Generic setters also allow other extension property names. These packages do not guarantee that every client supports every extension.

## Apple calendar colors

Standard COLOR and X-APPLE-CALENDAR-COLOR are independent properties. Applications can choose which to prefer when displaying a calendar.

```go
cal.SetColor("cornflowerblue")
xapple.SetCalendarColor(cal, "#6495ed")
```

Read the raw property with `xapple.GetCalendarColor(cal)` (nil if absent) or `xapple.GetCalendarColorAsString(cal)` (empty if absent). `xapple.GetCalendarColorAsColor(cal)` decodes hexadecimal values and returns an error for missing or malformed values.

For typed conversion, see [the optional color helpers](../helpers/README.md). Six-digit RGB is the recommended portable hexadecimal format; eight-digit RGBA support may vary by calendar client.
