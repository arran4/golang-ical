package main

import (
	"fmt"
	"time"

	ics "github.com/arran4/golang-ical"
)

func main() {
	cal := ics.NewCalendar()
	cal.SetProductId("-//Example Corp//Timezone Example//EN")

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
	fmt.Print(cal.Serialize(ics.WithNewLineWindows))
}
