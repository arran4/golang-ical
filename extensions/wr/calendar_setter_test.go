package wr

import (
	"reflect"
	"strings"
	"testing"

	ical "github.com/arran4/golang-ical"
)

func TestCalendarSetterReplacement(t *testing.T) {
	tests := []struct {
		name          string
		property      ical.Property
		set           func(*ical.Calendar, string, ...ical.PropertyParameter)
		first, second string
	}{
		{"SetTimezone", PropertyTimezone, SetTimezone, "Europe/Berlin", "Australia/Melbourne"},
		{"SetCalName", PropertyCalName, SetCalName, "old", "new"},
		{"SetCalDesc", PropertyCalDesc, SetCalDesc, "old", "new"},
		{"SetRelCalId", PropertyRelCalId, SetRelCalId, "old", "new"},
		{"SetProperty", "X-TEST-PROPERTY", func(cal *ical.Calendar, value string, params ...ical.PropertyParameter) {
			SetProperty(cal, "X-TEST-PROPERTY", value, params...)
		}, "old", "new"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cal := ical.NewCalendar()
			oldParams := map[string][]string{"X-OLD": {"old"}}
			newParams := map[string][]string{"X-NEW": {"new", "other"}}
			tt.set(nil, tt.first)
			tt.set(cal, tt.first, &ical.KeyValues{Key: "X-OLD", Value: oldParams["X-OLD"]})
			check := func(cal *ical.Calendar, value string, params map[string][]string) {
				t.Helper()
				count := 0
				for _, p := range cal.CalendarProperties {
					if p.IANAToken == string(tt.property) {
						count++
						if p.Value != value || !reflect.DeepEqual(p.ICalParameters, params) {
							t.Fatalf("property = %#v; want value %q and params %v", p, value, params)
						}
					}
				}
				if count != 1 {
					t.Fatalf("got %d occurrences of %s; want 1", count, tt.property)
				}
			}
			check(cal, tt.first, oldParams)
			tt.set(cal, tt.second, &ical.KeyValues{Key: "X-NEW", Value: newParams["X-NEW"]})
			check(cal, tt.second, newParams)
			parsed, err := ical.ParseCalendar(strings.NewReader(cal.Serialize(ical.WithNewLineWindows)))
			if err != nil {
				t.Fatal(err)
			}
			check(parsed, tt.second, newParams)
			tt.set(parsed, tt.first)
			check(parsed, tt.first, map[string][]string{})
		})
	}
}
