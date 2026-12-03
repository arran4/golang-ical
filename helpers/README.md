# Optional helpers

Helpers provide application-facing conveniences without adding third-party dependencies to the core iCalendar package.

## Color conversion

The [color package](color/) ([Go documentation](https://pkg.go.dev/github.com/arran4/golang-ical/helpers/color)) provides hexadecimal conversion and exact named-color lookup. It does not include a palette. Applications can use [golang.org/x/image/colornames](https://pkg.go.dev/golang.org/x/image/colornames) directly, or supply their own lowercase name-to-`color.RGBA` map.

```go
import (
    ics "github.com/arran4/golang-ical"
    "github.com/arran4/golang-ical/extensions/xapple"
    icalcolor "github.com/arran4/golang-ical/helpers/color"
    "golang.org/x/image/colornames"
)

func setCalendarColor(cal *ics.Calendar) error {
    if name, ok := icalcolor.ExactName(colornames.Cornflowerblue, colornames.Map); ok {
        cal.SetColor(name)
    }
    return xapple.SetCalendarColorFromColor(cal, colornames.Cornflowerblue)
}
```

To read a standard named color, use `icalcolor.LookupName(cal.GetColorAsString(), colornames.Map)`, or directly look up the lowercase string in `colornames.Map`. To read an Apple hexadecimal color, use `xapple.GetCalendarColorAsColor(cal)`.

Exact lookup chooses the lexicographically first name for equivalent values and never approximates colors. Choose a fallback explicitly if no exact name exists. Hexadecimal conversion supports RGB and RGBA (alpha last), with optional # on input, and quantizes Go colors to eight-bit non-premultiplied channels. Six-digit RGB is preferable for interoperability; eight-digit alpha support is client-dependent.

Only applications that import x/image need that module. The helpers themselves depend only on the standard library.
