package ics

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ComponentType enumerates the component names defined in RFC 5545 section 3.6.
// Use these constants when switching on component type or when serializing a
// calendar object.
type ComponentType string

const (
	// ComponentVCalendar is the VCALENDAR container component.
	ComponentVCalendar ComponentType = "VCALENDAR"
	// ComponentVEvent represents a VEVENT component.
	ComponentVEvent ComponentType = "VEVENT"
	// ComponentVTodo represents a VTODO component.
	ComponentVTodo ComponentType = "VTODO"
	// ComponentVJournal represents a VJOURNAL component.
	ComponentVJournal ComponentType = "VJOURNAL"
	// ComponentVFreeBusy represents a VFREEBUSY component.
	ComponentVFreeBusy ComponentType = "VFREEBUSY"
	// ComponentVTimezone represents a VTIMEZONE component.
	ComponentVTimezone ComponentType = "VTIMEZONE"
	// ComponentVAlarm represents a VALARM subcomponent.
	ComponentVAlarm ComponentType = "VALARM"
	// ComponentStandard represents a STANDARD timezone subcomponent.
	ComponentStandard ComponentType = "STANDARD"
	// ComponentDaylight represents a DAYLIGHT timezone subcomponent.
	ComponentDaylight ComponentType = "DAYLIGHT"
)

// ComponentProperty enumerates the iCalendar property names used by
// components.  Each constant is the textual property name defined in RFC 5545
// section 3.8.  These identifiers are used with methods such as
// ComponentBase.SetProperty or ComponentBase.GetProperty to manipulate
// component data without having to type property strings manually.
//
// Example (VEVENT):
//
//	cal := NewCalendar()
//	e := cal.AddEvent("20240601T120000Z-1234@example.com")
//	e.SetProperty(ComponentPropertySummary, "Sprint Review")
//	e.SetProperty(ComponentPropertyDtStart, "20240601T120000Z")
//	e.SetProperty(ComponentPropertyDtEnd, "20240601T130000Z")
//
// Using the constants ensures the property names are spelled correctly and
// provides the expected Go type; it does not validate placement or value.
type ComponentProperty Property

const (
	// ComponentPropertyUniqueId maps to the UID property (RFC 5545 section 3.8.4.7).
	// Every VEVENT or VTODO must include exactly one UID so calendar clients can
	// track the item across updates.
	// AddEvent and AddTodo populate UID from the ID argument; Id reads it.
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyUniqueId, "19960901T130000Z-123401@example.com")
	ComponentPropertyUniqueId = ComponentProperty(PropertyUid) // TEXT
	// ComponentPropertyDtstamp maps to the DTSTAMP property (section 3.8.7.2).
	// DTSTAMP records scheduling-message creation when METHOD is present, or
	// component revision time otherwise. CREATED records original creation.
	// Example using the helper:
	//
	//     e.SetDtStampTime(time.Now())
	//
	// Example using the getter helper:
	//
	//     stamp, err := e.GetDtStampTime()
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyDtstamp, time.Now().UTC().Format("20060102T150405Z"))
	ComponentPropertyDtstamp = ComponentProperty(PropertyDtstamp)
	// ComponentPropertyOrganizer maps to the ORGANIZER property (section 3.8.4.3).
	// It stores the calendar address of the meeting organizer as a CAL-ADDRESS
	// (typically "mailto:" followed by an email address).
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyOrganizer, "mailto:boss@example.com")
	//
	// Example using the helper, which automatically adds the "mailto:" prefix:
	//
	//     e.SetOrganizer("boss@example.com")
	ComponentPropertyOrganizer = ComponentProperty(PropertyOrganizer)
	// ComponentPropertyAttendee maps to the ATTENDEE property (section 3.8.4.1).
	// It lists participants invited to the event.
	// Example using the helper:
	//
	//     e.AddAttendee("dev@example.com", CalendarUserTypeIndividual, ParticipationStatusNeedsAction, ParticipationRoleReqParticipant, WithRSVP(true))
	//
	// Example without the helper:
	//
	//     e.AddProperty(ComponentPropertyAttendee, "mailto:dev@example.com", CalendarUserTypeIndividual, ParticipationStatusNeedsAction, ParticipationRoleReqParticipant, WithRSVP(true))
	ComponentPropertyAttendee = ComponentProperty(PropertyAttendee)
	// ComponentPropertyAttach maps to the ATTACH property (section 3.8.1.1).
	// Example using the helper:
	//
	//     e.AddAttachmentURL("https://example.com/menu.pdf", "application/pdf")
	//
	// Example without the helper:
	//
	//     e.AddProperty(ComponentPropertyAttach, "https://example.com/menu.pdf", WithFmtType("application/pdf"))
	ComponentPropertyAttach = ComponentProperty(PropertyAttach)
	// ComponentPropertyDescription maps to DESCRIPTION (section 3.8.1.5).
	// This text is presented to users as the event body or notes.
	// Example using the helper:
	//
	//     e.SetDescription("Discuss project status")
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyDescription, "Discuss project status")
	ComponentPropertyDescription = ComponentProperty(PropertyDescription) // TEXT
	// ComponentPropertyCategories maps to CATEGORIES (section 3.8.1.2).
	// Categories group similar events for filtering.
	// Example using the helper:
	//
	//     e.AddCategory("MEETING")
	//
	// Example without the helper:
	//
	//     e.AddProperty(ComponentPropertyCategories, "MEETING")
	ComponentPropertyCategories = ComponentProperty(PropertyCategories) // TEXT
	// ComponentPropertyClass maps to CLASS (section 3.8.1.3).
	// CLASS controls the access level (PUBLIC, PRIVATE, CONFIDENTIAL).
	// Example using the helper:
	//
	//     e.SetClass(ClassificationPublic)
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyClass, string(ClassificationPublic))
	ComponentPropertyClass = ComponentProperty(PropertyClass) // TEXT
	// ComponentPropertyColor maps to COLOR (RFC 7986 section 5.9).
	// Standard values are CSS3 named colours; the setter does not validate them.
	// Example using the helper:
	//
	//     e.SetColor("red")
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyColor, "red")
	ComponentPropertyColor = ComponentProperty(PropertyColor) // TEXT
	// ComponentPropertyCreated maps to CREATED (RFC 5545 section 3.8.7.1).
	// Example using the helper:
	//     e.SetCreatedTime(time.Now())
	//
	// Example without the helper:
	//     e.SetProperty(ComponentPropertyCreated, time.Now().UTC().Format("20060102T150405Z"))
	ComponentPropertyCreated = ComponentProperty(PropertyCreated)
	// ComponentPropertySummary maps to SUMMARY (section 3.8.1.12).
	// Example using the helper:
	//
	//     e.SetSummary("Weekly Sync")
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertySummary, "Weekly Sync")
	ComponentPropertySummary = ComponentProperty(PropertySummary) // TEXT
	// ComponentPropertyDtStart maps to DTSTART (section 3.8.2.4).
	// Example using the helper:
	//
	//     e.SetStartAt(time.Now())
	//
	// Example using the getter helper:
	//
	//     start, err := e.GetStartAt()
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyDtStart, time.Now().UTC().Format("20060102T150405Z"))
	ComponentPropertyDtStart = ComponentProperty(PropertyDtstart)
	// ComponentPropertyDtEnd maps to DTEND (section 3.8.2.2).
	// Example using the helper:
	//
	//     e.SetEndAt(time.Now().Add(1 * time.Hour))
	//
	// Example using the getter helper:
	//
	//     end, err := e.GetEndAt()
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyDtEnd, time.Now().Add(1*time.Hour).UTC().Format("20060102T150405Z"))
	ComponentPropertyDtEnd = ComponentProperty(PropertyDtend)
	// ComponentPropertyLocation maps to LOCATION (section 3.8.1.7).
	// Example using the helper:
	//
	//     e.SetLocation("Conference Room 1")
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyLocation, "Conference Room 1")
	ComponentPropertyLocation = ComponentProperty(PropertyLocation) // TEXT
	// ComponentPropertyStatus maps to STATUS (section 3.8.1.11).
	// Example using the helper:
	//
	//     e.SetStatus(ObjectStatusConfirmed)
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyStatus, string(ObjectStatusConfirmed))
	ComponentPropertyStatus = ComponentProperty(PropertyStatus) // TEXT
	// ComponentPropertyFreebusy maps to FREEBUSY (section 3.8.2.6).
	// There is no dedicated helper for this property.
	// Example without the helper:
	//
	//     fb := NewBusy("id")
	//     fb.AddProperty(ComponentPropertyFreebusy, "20240601T120000Z/20240601T130000Z")
	ComponentPropertyFreebusy = ComponentProperty(PropertyFreebusy)
	// ComponentPropertyLastModified maps to LAST-MODIFIED (section 3.8.7.3).
	// Example using the helper:
	//
	//     e.SetLastModifiedAt(time.Now())
	//
	// Example using the getter helper:
	//
	//     modified, err := e.GetLastModifiedAt()
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyLastModified, time.Now().UTC().Format("20060102T150405Z"))
	ComponentPropertyLastModified = ComponentProperty(PropertyLastModified)
	// ComponentPropertyUrl maps to URL (section 3.8.4.6).
	// Example using the helper:
	//
	//     e.SetURL("https://example.com/event")
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyUrl, "https://example.com/event")
	ComponentPropertyUrl = ComponentProperty(PropertyUrl)
	// ComponentPropertyGeo maps to GEO (section 3.8.1.6).
	// Example using the helper:
	//
	//     e.SetGeo(37.386013, -122.082932)
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyGeo, "37.386013;-122.082932")
	ComponentPropertyGeo = ComponentProperty(PropertyGeo)
	// ComponentPropertyTransp maps to TRANSP (section 3.8.2.7).
	// Example using the helper:
	//
	//     e.SetTimeTransparency(TransparencyTransparent)
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyTransp, string(TransparencyTransparent))
	ComponentPropertyTransp = ComponentProperty(PropertyTransp)
	// ComponentPropertySequence maps to SEQUENCE (section 3.8.7.4).
	// Example using the helper:
	//
	//     e.SetSequence(2)
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertySequence, "2")
	ComponentPropertySequence = ComponentProperty(PropertySequence)
	// ComponentPropertyExdate maps to EXDATE (section 3.8.5.1).
	// Example using the helper:
	//
	//     e.AddExdate("20240608T120000Z")
	//
	// Example using the getter helper:
	//
	//     exDates, err := e.GetExDates()
	//
	// Example without the helper:
	//
	//     e.AddProperty(ComponentPropertyExdate, "20240608T120000Z")
	ComponentPropertyExdate = ComponentProperty(PropertyExdate)
	// ComponentPropertyExrule represents the deprecated EXRULE property
	// (originally RFC 2445 section 4.8.5.2).
	// Example using the helper:
	//
	//     e.AddExrule("FREQ=DAILY")
	//
	// Example using the getter helper:
	//
	//     exRules, err := e.GetExRules()
	//
	// Example without the helper:
	//
	//     e.AddProperty(ComponentPropertyExrule, "FREQ=DAILY")
	ComponentPropertyExrule = ComponentProperty(PropertyExrule)
	// ComponentPropertyRdate maps to RDATE (section 3.8.5.2).
	// Example using the helper:
	//
	//     e.AddRdate("20240615T120000Z")
	//
	// Example using the getter helper:
	//
	//     rDates, err := e.GetRDates()
	//
	// Example without the helper:
	//
	//     e.AddProperty(ComponentPropertyRdate, "20240615T120000Z")
	ComponentPropertyRdate = ComponentProperty(PropertyRdate)
	// ComponentPropertyRrule maps to RRULE (section 3.8.5.3).
	// Example using the helper:
	//
	//     e.AddRrule("FREQ=WEEKLY;BYDAY=MO")
	//
	// Example using the getter helper:
	//
	//     rRules, err := e.GetRRules()
	//
	// Example without the helper:
	//
	//     e.AddProperty(ComponentPropertyRrule, "FREQ=WEEKLY;BYDAY=MO")
	ComponentPropertyRrule = ComponentProperty(PropertyRrule)
	// ComponentPropertyAction maps to the ACTION property (section 3.8.6.1).
	// Example using the helper:
	//
	//     alarm.SetAction(ActionDisplay)
	//
	// Example without the helper:
	//
	//     alarm.SetProperty(ComponentPropertyAction, string(ActionDisplay))
	ComponentPropertyAction = ComponentProperty(PropertyAction)
	// ComponentPropertyTrigger maps to TRIGGER (section 3.8.6.3).
	// Example using the helper:
	//
	//     alarm.SetTrigger("-PT15M")
	//
	// Example without the helper:
	//
	//     alarm.SetProperty(ComponentPropertyTrigger, "-PT15M")
	ComponentPropertyTrigger = ComponentProperty(PropertyTrigger)
	// ComponentPropertyPriority maps to PRIORITY (section 3.8.1.9).
	// Example using the helper:
	//
	//     e.SetPriority(1)
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyPriority, "1")
	ComponentPropertyPriority = ComponentProperty(PropertyPriority)
	// ComponentPropertyResources maps to RESOURCES (section 3.8.1.10).
	// Example using the helper:
	//
	//     e.SetResources("PROJECTOR")
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyResources, "PROJECTOR")
	ComponentPropertyResources = ComponentProperty(PropertyResources)
	// ComponentPropertyCompleted maps to COMPLETED (section 3.8.2.1).
	// Example using the helper:
	//
	//     todo.SetCompletedAt(time.Date(2024, 6, 1, 17, 0, 0, 0, time.UTC))
	//
	// Example without the helper:
	//
	//     todo.SetProperty(ComponentPropertyCompleted, time.Date(2024, 6, 1, 17, 0, 0, 0, time.UTC).UTC().Format("20060102T150405Z"))
	ComponentPropertyCompleted = ComponentProperty(PropertyCompleted)
	// ComponentPropertyDue maps to DUE (section 3.8.2.3).
	// Example using the helper:
	//
	//     todo.SetDueAt(time.Date(2024, 6, 7, 12, 0, 0, 0, time.UTC))
	//
	// Example without the helper:
	//
	//     todo.SetProperty(ComponentPropertyDue, time.Date(2024, 6, 7, 12, 0, 0, 0, time.UTC).UTC().Format("20060102T150405Z"))
	ComponentPropertyDue = ComponentProperty(PropertyDue)
	// ComponentPropertyPercentComplete maps to PERCENT-COMPLETE (section 3.8.1.8).
	// Example using the helper:
	//
	//     todo.SetPercentComplete(50)
	//
	// Example without the helper:
	//
	//     todo.SetProperty(ComponentPropertyPercentComplete, "50")
	ComponentPropertyPercentComplete = ComponentProperty(PropertyPercentComplete)
	// ComponentPropertyTzid maps to TZID (section 3.8.3.1).
	// There is no dedicated helper for this property.
	// Example without the helper:
	//
	//     timezone.SetProperty(ComponentPropertyTzid, "America/New_York")
	ComponentPropertyTzid = ComponentProperty(PropertyTzid)
	// ComponentPropertyComment maps to COMMENT (section 3.8.1.4).
	// Example using the helper:
	//
	//     e.AddComment("Bring slides")
	//
	// Example without the helper:
	//
	//     e.AddProperty(ComponentPropertyComment, "Bring slides")
	ComponentPropertyComment = ComponentProperty(PropertyComment)
	// ComponentPropertyRelatedTo maps to RELATED-TO (section 3.8.4.5).
	// There is no dedicated helper for this property.
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyRelatedTo, "19960901T130000Z-123401@example.com")
	ComponentPropertyRelatedTo = ComponentProperty(PropertyRelatedTo)
	// ComponentPropertyMethod names METHOD (RFC 5545 section 3.7.2).
	// METHOD belongs on VCALENDAR, not an individual component.
	// Example using the helper:
	//
	//     cal.SetMethod(MethodPublish)
	//
	// Example without the helper:
	//
	//     cal.CalendarProperties = append(cal.CalendarProperties, CalendarProperty{
	//         BaseProperty: BaseProperty{IANAToken: string(PropertyMethod), Value: string(MethodPublish)},
	//     })
	ComponentPropertyMethod = ComponentProperty(PropertyMethod)
	// ComponentPropertyRecurrenceId maps to RECURRENCE-ID (section 3.8.4.4).
	// There is no dedicated setter for this property.
	// Example using the getter helper:
	//
	//     recID, err := e.GetRecurrenceID()
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyRecurrenceId, "20240608T120000Z")
	ComponentPropertyRecurrenceId = ComponentProperty(PropertyRecurrenceId)
	// ComponentPropertyDuration maps to DURATION (section 3.8.2.5).
	// SetDuration adjusts date-time boundaries; it does not set DURATION.
	// Use the direct example to encode DURATION instead of DTEND or DUE.
	// Example using the helper:
	//
	//     err := e.SetDuration(time.Hour)
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyDuration, "PT1H")
	ComponentPropertyDuration = ComponentProperty(PropertyDuration)
	// ComponentPropertyContact maps to CONTACT (section 3.8.4.2).
	// There is no dedicated helper for this property.
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyContact, "mailto:hr@example.com")
	ComponentPropertyContact = ComponentProperty(PropertyContact)
	// ComponentPropertyRequestStatus maps to REQUEST-STATUS (RFC 5545 section 3.8.8.3).
	// Its fields are separated by semicolons. The current generic TEXT serializer
	// escapes semicolons, so structured serialization remains to be implemented.
	ComponentPropertyRequestStatus = ComponentProperty(PropertyRequestStatus)
	// ComponentPropertyRDate is kept for backward compatibility and is
	// equivalent to ComponentPropertyRdate.
	// There is no dedicated helper for this alias.
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyRDate, "20240615T120000Z")
	ComponentPropertyRDate = ComponentProperty(PropertyRdate)
	// ComponentPropertyRepeat maps to REPEAT (RFC 5545 section 3.8.6.2).
	ComponentPropertyRepeat = ComponentProperty(PropertyRepeat)
	// ComponentPropertyTzname maps to TZNAME (RFC 5545 section 3.8.3.2).
	ComponentPropertyTzname = ComponentProperty(PropertyTzname)
	// ComponentPropertyTzoffsetfrom maps to TZOFFSETFROM (RFC 5545 section 3.8.3.3).
	ComponentPropertyTzoffsetfrom = ComponentProperty(PropertyTzoffsetfrom)
	// ComponentPropertyTzoffsetto maps to TZOFFSETTO (RFC 5545 section 3.8.3.4).
	ComponentPropertyTzoffsetto = ComponentProperty(PropertyTzoffsetto)
	// ComponentPropertyTzurl maps to TZURL (RFC 5545 section 3.8.3.5).
	ComponentPropertyTzurl = ComponentProperty(PropertyTzurl)
	// ComponentPropertyImage maps to IMAGE (RFC 7986 section 5.10).
	ComponentPropertyImage = ComponentProperty(PropertyImage)
)

// Required reports whether the property is mandatory for the given component
// type according to the tables in RFC 5545 section 3.6.  The implementation
// currently handles a subset of VEVENT properties. A false result does not
// establish invalidity; the rules are incomplete and do not cover extensions.
func (cp ComponentProperty) Required(c Component) bool {
	// https://www.rfc-editor.org/rfc/rfc5545#section-3.6.1
	switch cp {
	case ComponentPropertyDtstamp, ComponentPropertyUniqueId:
		switch c.(type) {
		case *VEvent:
			return true
		}
	case ComponentPropertyDtStart:
		switch c := c.(type) {
		case *VEvent:
			return !c.HasProperty(ComponentPropertyMethod)
		}
	}
	return false
}

// Exclusive returns the set of properties that cannot coexist with cp on the
// provided component as described in RFC 5545 section 3.6.  Only a limited set
// of relationships are implemented.
func (cp ComponentProperty) Exclusive(c Component) []ComponentProperty {
	// https://www.rfc-editor.org/rfc/rfc5545#section-3.6.1
	switch cp {
	case ComponentPropertyDtEnd:
		switch c := c.(type) {
		case *VEvent:
			if c.HasProperty(ComponentPropertyDuration) {
				return []ComponentProperty{ComponentPropertyDuration}
			}
		}
	case ComponentPropertyDuration:
		switch c := c.(type) {
		case *VEvent:
			if c.HasProperty(ComponentPropertyDtEnd) {
				return []ComponentProperty{ComponentPropertyDtEnd}
			}
		}
	}
	return nil
}

// Singular reports whether cp is restricted to a single occurrence within the
// given component according to RFC 5545 section 3.6.  Only common properties are
// recognized.
func (cp ComponentProperty) Singular(c Component) bool {
	// https://www.rfc-editor.org/rfc/rfc5545#section-3.6.1
	switch cp {
	case ComponentPropertyClass, ComponentPropertyCreated, ComponentPropertyDescription, ComponentPropertyGeo,
		ComponentPropertyLastModified, ComponentPropertyLocation, ComponentPropertyOrganizer, ComponentPropertyPriority,
		ComponentPropertySequence, ComponentPropertyStatus, ComponentPropertySummary, ComponentPropertyTransp,
		ComponentPropertyUrl, ComponentPropertyRecurrenceId:
		switch c.(type) {
		case *VEvent:
			return true
		}
	}
	return false
}

// Optional reports whether cp may appear in the component per the property
// tables in RFC 5545 section 3.6.  This helper only covers selected properties.
func (cp ComponentProperty) Optional(c Component) bool {
	// https://www.rfc-editor.org/rfc/rfc5545#section-3.6.1
	switch cp {
	case ComponentPropertyClass, ComponentPropertyCreated, ComponentPropertyDescription, ComponentPropertyGeo,
		ComponentPropertyLastModified, ComponentPropertyLocation, ComponentPropertyOrganizer, ComponentPropertyPriority,
		ComponentPropertySequence, ComponentPropertyStatus, ComponentPropertySummary, ComponentPropertyTransp,
		ComponentPropertyUrl, ComponentPropertyRecurrenceId, ComponentPropertyRrule, ComponentPropertyAttach,
		ComponentPropertyAttendee, ComponentPropertyCategories, ComponentPropertyComment,
		ComponentPropertyContact, ComponentPropertyExdate, ComponentPropertyRequestStatus, ComponentPropertyRelatedTo,
		ComponentPropertyResources, ComponentPropertyRDate:
		switch c.(type) {
		case *VEvent:
			return true
		}
	}
	return false
}

// Multiple reports whether cp may occur more than once within the component as
// described in RFC 5545 section 3.6.  The coverage is not exhaustive.
func (cp ComponentProperty) Multiple(c Component) bool {
	// https://www.rfc-editor.org/rfc/rfc5545#section-3.6.1
	switch cp {
	case ComponentPropertyAttach, ComponentPropertyAttendee, ComponentPropertyCategories, ComponentPropertyComment,
		ComponentPropertyContact, ComponentPropertyExdate, ComponentPropertyRequestStatus, ComponentPropertyRelatedTo,
		ComponentPropertyResources, ComponentPropertyRDate:
		switch c.(type) {
		case *VEvent:
			return true
		}
	}
	return false
}

func ComponentPropertyExtended(s string) ComponentProperty {
	return ComponentProperty("X-" + strings.TrimPrefix(s, "X-"))
}

// Property enumerates iCalendar property names, including RFC 5545 sections
// 3.7 and 3.8 and extensions. ComponentBase methods take ComponentProperty;
// convert a Property explicitly when no matching ComponentProperty exists.
// Calendar-level setters, GetProperty, SetProperty or CalendarProperties are used on Calendar.
type Property string

const (
	// PropertyCalscale corresponds to CALSCALE (section 3.7.1).
	// Example using the helper:
	//
	//     cal := NewCalendar()
	//     cal.SetCalscale("GREGORIAN")
	//
	// Example without the helper:
	//
	//     p := CalendarProperty{BaseProperty: BaseProperty{
	//         IANAToken: string(PropertyCalscale), Value: "GREGORIAN",
	//     }}
	//     // Append p only if the calendar does not already contain this property.
	PropertyCalscale Property = "CALSCALE" // TEXT
	// PropertyMethod corresponds to METHOD (section 3.7.2).
	// Example using the helper:
	//
	//     cal := NewCalendar()
	//     cal.SetMethod(MethodPublish)
	//
	// Example without the helper:
	//
	//     cal.CalendarProperties = append(cal.CalendarProperties, CalendarProperty{
	//         BaseProperty: BaseProperty{IANAToken: string(PropertyMethod), Value: string(MethodPublish)},
	//     })
	PropertyMethod Property = "METHOD" // TEXT
	// PropertyProductId corresponds to PRODID (section 3.7.3).
	// Example using the helper:
	//
	//     cal := NewCalendar()
	//     cal.SetProductId("-//Example Corp//Calendar")
	//
	// Example without the helper:
	//
	//     p := CalendarProperty{BaseProperty: BaseProperty{
	//         IANAToken: string(PropertyProductId), Value: "-//Example Corp//Calendar",
	//     }}
	//     // Append p only if the calendar does not already contain this property.
	PropertyProductId Property = "PRODID" // TEXT
	// PropertyVersion corresponds to VERSION (section 3.7.4).
	// Example using the helper:
	//
	//     cal := NewCalendar()
	//     cal.SetVersion("2.0")
	//
	// Example without the helper:
	//
	//     p := CalendarProperty{BaseProperty: BaseProperty{
	//         IANAToken: string(PropertyVersion), Value: "2.0",
	//     }}
	//     // Append p only if the calendar does not already contain this property.
	PropertyVersion Property = "VERSION" // TEXT
	// PropertyXPublishedTTL is a common extension used to signal how long
	// the calendar data may be cached.
	// Retained for compatibility with earlier releases; prefer extension packages
	// for new vendor-specific code.
	// Example:
	//
	//     cal := NewCalendar()
	//     cal.SetXPublishedTTL("PT1H")
	//
	PropertyXPublishedTTL Property = "X-PUBLISHED-TTL"
	// PropertyRefreshInterval indicates how often clients should refresh the
	// calendar (RFC 7986 section 5.7).
	// Example:
	//
	//     cal := NewCalendar()
	//     cal.SetRefreshInterval("PT1H")
	//
	PropertyRefreshInterval Property = "REFRESH-INTERVAL;VALUE=DURATION"
	// PropertyRefreshIntervalName is the bare REFRESH-INTERVAL property token
	// (RFC 7986 section 5.7). PropertyRefreshInterval is retained for
	// compatibility with SetRefreshInterval callers.
	PropertyRefreshIntervalName Property = "REFRESH-INTERVAL"
	// PropertyAttach adds a binary or URI attachment (section 3.8.1.1).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.AddAttachment("https://example.com/info.pdf")
	//
	PropertyAttach Property = "ATTACH"
	// PropertyCategories corresponds to CATEGORIES (section 3.8.1.2).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.AddCategory("MEETING")
	//
	PropertyCategories Property = "CATEGORIES" // TEXT
	// PropertyClass corresponds to CLASS (section 3.8.1.3).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetClass(ClassificationPublic)
	//
	PropertyClass Property = "CLASS" // TEXT
	// PropertyColor is a CSS3 named colour (RFC 7986 section 5.9).
	// Example:
	//
	//     cal := NewCalendar()
	//     cal.SetColor("green")
	//
	PropertyColor Property = "COLOR" // TEXT
	// PropertyComment corresponds to COMMENT (section 3.8.1.4).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.AddComment("Bring projector")
	//
	PropertyComment Property = "COMMENT" // TEXT
	// PropertyDescription corresponds to DESCRIPTION (section 3.8.1.5).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetDescription("Sprint review meeting")
	//
	PropertyDescription Property = "DESCRIPTION" // TEXT
	// PropertyXWRCalDesc is an Apple extension describing the calendar.
	// Retained for compatibility with earlier releases; prefer extension packages
	// for new vendor-specific code.
	// Example:
	//
	//     cal := NewCalendar()
	//     cal.SetXWRCalDesc("Team schedule")
	//
	PropertyXWRCalDesc Property = "X-WR-CALDESC"
	// PropertyGeo stores geographic position in "lat;lon" format
	// (section 3.8.1.6).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetGeo(51.5, -0.1)
	//
	PropertyGeo Property = "GEO"
	// PropertyLocation corresponds to LOCATION (section 3.8.1.7).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetLocation("Conference Room")
	//
	PropertyLocation Property = "LOCATION" // TEXT
	// PropertyPercentComplete indicates task completion percentage
	// (section 3.8.1.8).
	// Example:
	//
	//     todo := NewTodo("id")
	//     todo.SetPercentComplete(50)
	//
	PropertyPercentComplete Property = "PERCENT-COMPLETE"
	// PropertyPriority sets the task or event priority (section 3.8.1.9).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetPriority(1)
	//
	PropertyPriority Property = "PRIORITY"
	// PropertyResources lists resources needed (section 3.8.1.10).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetResources("PROJECTOR")
	//
	PropertyResources Property = "RESOURCES" // TEXT
	// PropertyStatus sets the overall status (section 3.8.1.11).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetStatus(ObjectStatusConfirmed)
	//
	PropertyStatus Property = "STATUS" // TEXT
	// PropertySummary holds the title of the component (section 3.8.1.12).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetSummary("Weekly Sync")
	//
	PropertySummary Property = "SUMMARY" // TEXT
	// PropertyCompleted records when a VTODO was completed (section 3.8.2.1).
	// Example:
	//
	//     todo := NewTodo("id")
	//     todo.SetCompletedAt(time.Now())
	//
	PropertyCompleted Property = "COMPLETED"
	// PropertyDtend gives the end time of a VEVENT (section 3.8.2.2).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetEndAt(time.Now().Add(1*time.Hour))
	//
	// Example using the getter helper:
	//
	//     end, err := e.GetEndAt()
	//
	PropertyDtend Property = "DTEND"
	// PropertyDue sets the due date of a VTODO (section 3.8.2.3).
	// Example:
	//
	//     todo := NewTodo("id")
	//     todo.SetDueAt(time.Now().Add(24 * time.Hour))
	//
	// Example using the getter helper:
	//
	//     due, err := todo.GetDueAt()
	//
	PropertyDue Property = "DUE"
	// PropertyDtstart defines the start time of the component (section 3.8.2.4).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetStartAt(time.Now())
	//
	// Example using the getter helper:
	//
	//     start, err := e.GetStartAt()
	//
	PropertyDtstart Property = "DTSTART"
	// PropertyDuration specifies duration (section 3.8.2.5). Do not combine
	// event DURATION with DTEND, or task DURATION with DUE.
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetProperty(ComponentPropertyDuration, "PT1H")
	//
	PropertyDuration Property = "DURATION"
	// PropertyFreebusy conveys free/busy time information (section 3.8.2.6).
	// Example:
	//
	//     fb := NewBusy("id")
	//     fb.AddProperty(ComponentPropertyFreebusy, "20240601T120000Z/20240601T130000Z")
	//
	PropertyFreebusy Property = "FREEBUSY"
	// PropertyTransp corresponds to TRANSP (section 3.8.2.7).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetTimeTransparency(TransparencyTransparent)
	//
	PropertyTransp Property = "TRANSP" // TEXT
	// PropertyTzid identifies the timezone of a VTIMEZONE (section 3.8.3.1).
	// Example:
	//
	//     tz := NewTimezone("America/New_York")
	//     tz.SetProperty(ComponentPropertyTzid, "America/New_York")
	//
	PropertyTzid Property = "TZID" // TEXT
	// PropertyTzname gives the customary name for a timezone (section 3.8.3.2).
	// Example:
	//
	//     tz := NewTimezone("America/New_York")
	//     std := tz.AddStandard()
	//     std.SetProperty(ComponentProperty(PropertyTzname), "EST")
	//
	PropertyTzname Property = "TZNAME" // TEXT
	// PropertyTzoffsetfrom specifies the offset before a transition
	// (section 3.8.3.3).
	PropertyTzoffsetfrom Property = "TZOFFSETFROM"
	// PropertyTzoffsetto specifies the offset after a transition
	// (section 3.8.3.4).
	PropertyTzoffsetto Property = "TZOFFSETTO"
	// PropertyTzurl points to timezone information (section 3.8.3.5).
	// Example:
	//
	//     tz := NewTimezone("America/New_York")
	//     tz.SetProperty(ComponentProperty(PropertyTzurl), "https://tz.example.com/nyc")
	//
	PropertyTzurl Property = "TZURL"
	// PropertyAttendee lists a participant (section 3.8.4.1).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.AddAttendee("mailto:dev@example.com")
	//
	PropertyAttendee Property = "ATTENDEE"
	// PropertyContact supplies contact information (section 3.8.4.2).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetProperty(ComponentProperty(PropertyContact), "mailto:hr@example.com")
	//
	PropertyContact Property = "CONTACT" // TEXT
	// PropertyOrganizer gives the organizer's address (section 3.8.4.3).
	// Example without helper:
	//
	//     e := NewEvent("id")
	//     e.SetProperty(ComponentProperty(PropertyOrganizer), "mailto:boss@example.com")
	//
	// The SetOrganizer helper automatically prefixes the value with "mailto:"
	// when needed:
	//
	//     e.SetOrganizer("boss@example.com")
	PropertyOrganizer Property = "ORGANIZER"
	// PropertyRecurrenceId identifies a specific recurrence (section 3.8.4.4).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetProperty(ComponentProperty(PropertyRecurrenceId), "20240608T120000Z")
	//
	// Example using the getter helper:
	//
	//     recID, err := e.GetRecurrenceID()
	//
	PropertyRecurrenceId Property = "RECURRENCE-ID"
	// PropertyRelatedTo corresponds to RELATED-TO (section 3.8.4.5).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetProperty(ComponentProperty(PropertyRelatedTo), "19960901T130000Z-123401@example.com")
	//
	PropertyRelatedTo Property = "RELATED-TO" // TEXT
	// PropertyUrl provides a link to additional information (section 3.8.4.6).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetURL("https://example.com/event")
	//
	PropertyUrl Property = "URL"
	// PropertyUid holds the globally unique identifier (section 3.8.4.7).
	// Example:
	//
	//     e := NewEvent("19960901T130000Z-123401@example.com")
	//     e.SetProperty(ComponentProperty(PropertyUid), "19960901T130000Z-123401@example.com")
	//
	PropertyUid Property = "UID" // TEXT
	// PropertyExdate excludes a recurrence date (section 3.8.5.1).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.AddExdate("20240608T120000Z")
	//
	// Example using the getter helper:
	//
	//     exDates, err := e.GetExDates()
	//
	PropertyExdate Property = "EXDATE"
	// PropertyExrule is deprecated but represents exception rules for
	// recurrence (RFC 2445 section 4.8.5.2).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.AddExrule("FREQ=WEEKLY;BYDAY=MO")
	//
	// Example using the getter helper:
	//
	//     exRules, err := e.GetExRules()
	//
	PropertyExrule Property = "EXRULE"
	// PropertyRdate specifies additional recurrence dates (section 3.8.5.2).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.AddRdate("20240615T120000Z")
	//
	// Example using the getter helper:
	//
	//     rDates, err := e.GetRDates()
	//
	PropertyRdate Property = "RDATE"
	// PropertyRrule defines a recurrence rule (section 3.8.5.3).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.AddRrule("FREQ=DAILY")
	//
	// Example using the getter helper:
	//
	//     rRules, err := e.GetRRules()
	//
	PropertyRrule Property = "RRULE"
	// PropertyAction corresponds to ACTION (section 3.8.6.1).
	// Example:
	//
	//     alarm := NewAlarm("")
	//     alarm.SetAction(ActionDisplay)
	//
	// Example without the helper:
	//
	//     alarm.SetProperty(ComponentProperty(PropertyAction), string(ActionDisplay))
	//
	PropertyAction Property = "ACTION" // TEXT
	// PropertyRepeat indicates how often to repeat an alarm (section 3.8.6.2).
	PropertyRepeat Property = "REPEAT"
	// PropertyTrigger defines when an alarm triggers (section 3.8.6.3).
	// Example:
	//
	//     alarm := NewAlarm("")
	//     alarm.SetTrigger("-PT15M")
	//
	// Example without the helper:
	//
	//     alarm.SetProperty(ComponentProperty(PropertyTrigger), "-PT15M")
	//
	PropertyTrigger Property = "TRIGGER"
	// PropertyCreated records the creation time (section 3.8.7.1).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetCreatedTime(time.Now())
	//
	PropertyCreated Property = "CREATED"
	// PropertyDtstamp records message creation or component revision time
	// (RFC 5545 section 3.8.7.2), not original creation.
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetDtStampTime(time.Now())
	//
	// Example using the getter helper:
	//
	//     stamp, err := e.GetDtStampTime()
	//
	PropertyDtstamp Property = "DTSTAMP"
	// PropertyLastModified records the last modification time (section 3.8.7.3).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetModifiedAt(time.Now())
	//
	// Example using the getter helper:
	//
	//     modified, err := e.GetLastModifiedAt()
	//
	PropertyLastModified Property = "LAST-MODIFIED"
	// PropertyRequestStatus conveys a scheduling request result (RFC 5545 section
	// 3.8.8.3). See ComponentPropertyRequestStatus for the current serialization limitation.
	PropertyRequestStatus Property = "REQUEST-STATUS" // TEXT
	// PropertyName names the calendar (RFC 7986 section 5.1).
	// SetName also writes X-WR-CALNAME for compatibility.
	// Example:
	//
	//     cal := NewCalendar()
	//     cal.SetName("Company Events")
	//
	PropertyName Property = "NAME"
	// PropertyXWRCalName stores the display name for Apple clients.
	// Retained for compatibility with earlier releases; prefer extension packages
	// for new vendor-specific code.
	// Example:
	//
	//     cal := NewCalendar()
	//     cal.SetXWRCalName("Company Events")
	//
	PropertyXWRCalName Property = "X-WR-CALNAME"
	// PropertyXWRTimezone defines the default timezone for the calendar.
	// Retained for compatibility with earlier releases; prefer extension packages
	// for new vendor-specific code.
	// Example:
	//
	//     cal := NewCalendar()
	//     cal.SetXWRTimezone("America/New_York")
	//
	PropertyXWRTimezone Property = "X-WR-TIMEZONE"
	// PropertySequence records the revision sequence of a component (section 3.8.7.4).
	// Example:
	//
	//     e := NewEvent("id")
	//     e.SetSequence(2)
	//
	PropertySequence Property = "SEQUENCE"
	// PropertyXWRCalID is an Apple extension storing a stable calendar ID.
	// Retained for compatibility with earlier releases; prefer extension packages
	// for new vendor-specific code.
	// Example:
	//
	//     cal := NewCalendar()
	//     cal.SetXWRCalID("a1b2c3")
	//
	PropertyXWRCalID Property = "X-WR-RELCALID"
	// PropertyTimezoneId is a non-standard calendar property supported for
	// compatibility. For RFC 5545 timezone definitions use PropertyTzid in
	// VTIMEZONE, and ParameterTzid on local DATE-TIME properties.
	PropertyTimezoneId Property = "TIMEZONE-ID"
	// PropertySource identifies the URI from which calendar data can be refreshed
	// (RFC 7986 section 5.8).
	PropertySource Property = "SOURCE"
	// PropertyImage identifies an image associated with a calendar or component
	// (RFC 7986 section 5.10).
	PropertyImage Property = "IMAGE"
)

// Parameter enumerates the named property parameters used when serializing
// iCalendar content lines. Prefer the helper constructors and enum KeyValue
// implementations below over raw strings.
type Parameter string

// IsQuoted reports whether the parameter's value should be quoted when serialized.
// Currently only ALTREP is selected by this helper; RFC 5545 section 3.2
// also requires quoting for several other parameters.
func (p Parameter) IsQuoted() bool {
	switch Parameter(upperASCIIToken(string(p))) {
	case ParameterAltrep:
		return true
	}
	return false
}

const (
	// ParameterAltrep references an alternate text representation (section 3.2.1).
	// Example using the helper:
	//
	//     e.SetDescription("Agenda", WithAlternativeRepresentation(u))
	//
	// Example without the helper:
	//
	//     e.SetDescription("Agenda", &KeyValues{Key: string(ParameterAltrep), Value: []string{"https://example.com/agenda"}})
	ParameterAltrep Parameter = "ALTREP"
	// ParameterCn provides a common name (section 3.2.2).
	// Example using the helper:
	//
	//     e.SetOrganizer("boss@example.com", WithCN("Boss"))
	//
	// Example without the helper:
	//
	//     e.SetOrganizer("boss@example.com", &KeyValues{Key: string(ParameterCn), Value: []string{"Boss"}})
	ParameterCn Parameter = "CN"
	// ParameterCutype defines the calendar user type (section 3.2.3).
	// Example using the helper:
	//
	//     e.AddAttendee("dev@example.com", CalendarUserTypeIndividual)
	//
	// Example without the helper:
	//
	//     e.AddAttendee("dev@example.com", &KeyValues{Key: string(ParameterCutype), Value: []string{string(CalendarUserTypeIndividual)}})
	ParameterCutype Parameter = "CUTYPE"
	// ParameterDelegatedFrom lists addresses from which participation was delegated (section 3.2.4).
	// RFC 5545 requires quoted URI values; the current serializer does not
	// automatically quote them.
	ParameterDelegatedFrom Parameter = "DELEGATED-FROM"
	// ParameterDelegatedTo lists addresses to which participation was delegated (section 3.2.5).
	// RFC 5545 requires quoted URI values; the current serializer does not
	// automatically quote them.
	ParameterDelegatedTo Parameter = "DELEGATED-TO"
	// ParameterDir references directory information (section 3.2.6).
	// RFC 5545 requires quoted URI values; the current serializer does not
	// automatically quote them.
	ParameterDir Parameter = "DIR"
	// ParameterEncoding defines inline attachment encoding (section 3.2.7).
	// Example using the helper:
	//
	//     e.AddAttachment("SGVsbG8=", WithEncoding("BASE64"), WithValue("BINARY"))
	//
	// Example without the helper:
	//
	//     e.AddAttachment("SGVsbG8=", &KeyValues{Key: string(ParameterEncoding), Value: []string{"BASE64"}}, WithValue("BINARY"))
	ParameterEncoding Parameter = "ENCODING"
	// ParameterFmttype is the media type for an attachment (section 3.2.8).
	// Example using the helper:
	//
	//     e.AddAttachmentURL("https://example.com/menu.pdf", "application/pdf")
	//
	// Example without the helper:
	//
	//     e.AddAttachment("https://example.com/menu.pdf", WithFmtType("application/pdf"))
	ParameterFmttype Parameter = "FMTTYPE"
	// ParameterFbtype specifies free/busy time type (section 3.2.9).
	// There is no dedicated helper for this parameter.
	// Example without the helper:
	//
	//     fb.AddProperty(ComponentPropertyFreebusy, "20240601T120000Z/20240601T130000Z", &KeyValues{Key: string(ParameterFbtype), Value: []string{"BUSY"}})
	ParameterFbtype Parameter = "FBTYPE"
	// ParameterLanguage indicates the language for text values (section 3.2.10).
	// There is no dedicated helper for this parameter.
	// Example without the helper:
	//
	//     e.SetDescription("Agenda", &KeyValues{Key: string(ParameterLanguage), Value: []string{"en-AU"}})
	ParameterLanguage Parameter = "LANGUAGE"
	// ParameterMember identifies group membership (section 3.2.11).
	// RFC 5545 requires quoted URI values; the current serializer does not
	// automatically quote them.
	ParameterMember Parameter = "MEMBER"
	// ParameterParticipationStatus holds participation status (section 3.2.12).
	// Example using the helper:
	//
	//     e.AddAttendee("dev@example.com", ParticipationStatusNeedsAction)
	//
	// Example without the helper:
	//
	//     e.AddAttendee("dev@example.com", &KeyValues{Key: string(ParameterParticipationStatus), Value: []string{string(ParticipationStatusNeedsAction)}})
	ParameterParticipationStatus Parameter = "PARTSTAT"
	// ParameterRange is used with RECURRENCE-ID (section 3.2.13).
	// There is no dedicated helper for this parameter.
	// Example without the helper:
	//
	//     e.SetProperty(ComponentProperty(PropertyRecurrenceId), "20240608T120000Z", &KeyValues{Key: string(ParameterRange), Value: []string{"THISANDFUTURE"}})
	ParameterRange Parameter = "RANGE"
	// ParameterRelated selects the start or end of the event/task for a relative
	// alarm TRIGGER (RFC 5545 section 3.2.14).
	//
	//     alarm.SetTrigger("-PT15M", &KeyValues{Key: string(ParameterRelated), Value: []string{"END"}})
	ParameterRelated Parameter = "RELATED"
	// ParameterReltype specifies relationship type for RELATED-TO (section 3.2.15).
	// There is no dedicated helper for this parameter.
	// Example without the helper:
	//
	//     e.SetProperty(ComponentProperty(PropertyRelatedTo), "uid@example.com", &KeyValues{Key: string(ParameterReltype), Value: []string{"PARENT"}})
	ParameterReltype Parameter = "RELTYPE"
	// ParameterRole indicates participant role (section 3.2.16).
	// Example using the helper:
	//
	//     e.AddAttendee("dev@example.com", ParticipationRoleReqParticipant)
	//
	// Example without the helper:
	//
	//     e.AddAttendee("dev@example.com", &KeyValues{Key: string(ParameterRole), Value: []string{string(ParticipationRoleReqParticipant)}})
	ParameterRole Parameter = "ROLE"
	// ParameterRsvp indicates whether a response is requested (section 3.2.17).
	// Example using the helper:
	//
	//     e.AddAttendee("dev@example.com", WithRSVP(true))
	//
	// Example without the helper:
	//
	//     e.AddAttendee("dev@example.com", &KeyValues{Key: string(ParameterRsvp), Value: []string{"TRUE"}})
	ParameterRsvp Parameter = "RSVP"
	// ParameterSentBy identifies the user acting for another (section 3.2.18).
	// RFC 5545 requires quoted URI values; the current serializer does not
	// automatically quote them.
	ParameterSentBy Parameter = "SENT-BY"
	// ParameterTzid references a time zone identifier (section 3.2.19).
	// Use on local DATE-TIME with a matching VTIMEZONE; SetStartAt emits UTC.
	// Example using the helper:
	//
	//     e.SetProperty(ComponentPropertyDtStart, "20240611T090000", WithTZID("America/New_York"))
	//
	// Example without the helper:
	//
	//     e.SetProperty(ComponentPropertyDtStart, "20240611T090000", &KeyValues{Key: string(ParameterTzid), Value: []string{"America/New_York"}})
	ParameterTzid Parameter = "TZID"
	// ParameterValue sets the value data type of the property (section 3.2.20).
	// All-day setters already supply VALUE=DATE.
	// Example using the helper:
	//
	//     todo.SetAllDayDueAt(time.Now())
	//
	// Example without the helper:
	//
	//     todo.SetProperty(ComponentPropertyDue, "20240611", &KeyValues{Key: string(ParameterValue), Value: []string{string(ValueDataTypeDate)}})
	ParameterValue Parameter = "VALUE"
)

type ValueDataType string

// ValueDataType lists the VALUE parameter types described in RFC 5545 section 3.3.
const (
	// ValueDataTypeBinary represents binary data (section 3.3.1).
	ValueDataTypeBinary ValueDataType = "BINARY"
	// ValueDataTypeBoolean represents boolean values (section 3.3.2).
	ValueDataTypeBoolean ValueDataType = "BOOLEAN"
	// ValueDataTypeCalAddress represents a calendar address (section 3.3.3).
	ValueDataTypeCalAddress ValueDataType = "CAL-ADDRESS"
	// ValueDataTypeDate represents a DATE value (section 3.3.4).
	ValueDataTypeDate ValueDataType = "DATE"
	// ValueDataTypeDateTime represents a DATE-TIME (section 3.3.5).
	ValueDataTypeDateTime ValueDataType = "DATE-TIME"
	// ValueDataTypeDuration represents a DURATION (section 3.3.6).
	ValueDataTypeDuration ValueDataType = "DURATION"
	// ValueDataTypeFloat represents floating point values (section 3.3.7).
	ValueDataTypeFloat ValueDataType = "FLOAT"
	// ValueDataTypeInteger represents integer values (section 3.3.8).
	ValueDataTypeInteger ValueDataType = "INTEGER"
	// ValueDataTypePeriod represents a PERIOD value (section 3.3.9).
	ValueDataTypePeriod ValueDataType = "PERIOD"
	// ValueDataTypeRecur represents a RECUR value (section 3.3.10).
	ValueDataTypeRecur ValueDataType = "RECUR"
	// ValueDataTypeText represents a TEXT value (section 3.3.11).
	ValueDataTypeText ValueDataType = "TEXT"
	// ValueDataTypeTime represents a TIME value (section 3.3.12).
	ValueDataTypeTime ValueDataType = "TIME"
	// ValueDataTypeUri represents a URI (section 3.3.13).
	ValueDataTypeUri ValueDataType = "URI"
	// ValueDataTypeUtcOffset represents UTC-OFFSET (section 3.3.14).
	ValueDataTypeUtcOffset ValueDataType = "UTC-OFFSET"
)

type CalendarUserType string

// CalendarUserType enumerates the CUTYPE parameter values from RFC 5545 section 3.2.3.
const (
	// CalendarUserTypeIndividual identifies an individual calendar user.
	CalendarUserTypeIndividual CalendarUserType = "INDIVIDUAL"
	// CalendarUserTypeGroup identifies a group of users.
	CalendarUserTypeGroup CalendarUserType = "GROUP"
	// CalendarUserTypeResource identifies a physical resource.
	CalendarUserTypeResource CalendarUserType = "RESOURCE"
	// CalendarUserTypeRoom identifies a room resource.
	CalendarUserTypeRoom CalendarUserType = "ROOM"
	// CalendarUserTypeUnknown is used when the user type is unknown.
	CalendarUserTypeUnknown CalendarUserType = "UNKNOWN"
)

func (cut CalendarUserType) KeyValue(_ ...interface{}) (string, []string) {
	return string(ParameterCutype), []string{string(cut)}
}

type FreeBusyTimeType string

// FreeBusyTimeType enumerates the FBTYPE parameter values used with FREEBUSY
// properties (RFC 5545 section 3.2.9).
const (
	// FreeBusyTimeTypeFree indicates the time is free.
	FreeBusyTimeTypeFree FreeBusyTimeType = "FREE"
	// FreeBusyTimeTypeBusy indicates the time is busy.
	FreeBusyTimeTypeBusy FreeBusyTimeType = "BUSY"
	// FreeBusyTimeTypeBusyUnavailable indicates the time is busy and unavailable.
	FreeBusyTimeTypeBusyUnavailable FreeBusyTimeType = "BUSY-UNAVAILABLE"
	// FreeBusyTimeTypeBusyTentative indicates tentative busy time.
	FreeBusyTimeTypeBusyTentative FreeBusyTimeType = "BUSY-TENTATIVE"
)

type ParticipationStatus string

// ParticipationStatus enumerates the PARTSTAT parameter values from RFC 5545 section 3.2.12.
const (
	// ParticipationStatusNeedsAction indicates a pending reply.
	ParticipationStatusNeedsAction ParticipationStatus = "NEEDS-ACTION"
	// ParticipationStatusAccepted indicates acceptance.
	ParticipationStatusAccepted ParticipationStatus = "ACCEPTED"
	// ParticipationStatusDeclined indicates the invitation was declined.
	ParticipationStatusDeclined ParticipationStatus = "DECLINED"
	// ParticipationStatusTentative indicates a tentative reply.
	ParticipationStatusTentative ParticipationStatus = "TENTATIVE"
	// ParticipationStatusDelegated indicates delegation to another party.
	ParticipationStatusDelegated ParticipationStatus = "DELEGATED"
	// ParticipationStatusCompleted indicates the task has been completed.
	ParticipationStatusCompleted ParticipationStatus = "COMPLETED"
	// ParticipationStatusInProcess indicates work is in progress.
	ParticipationStatusInProcess ParticipationStatus = "IN-PROCESS"
)

func (ps ParticipationStatus) KeyValue(_ ...interface{}) (string, []string) {
	return string(ParameterParticipationStatus), []string{string(ps)}
}

type ObjectStatus string

// ObjectStatus enumerates allowed STATUS property values for calendar objects
// (RFC 5545 section 3.8.1.11).
const (
	// ObjectStatusTentative indicates the object is tentative.
	ObjectStatusTentative ObjectStatus = "TENTATIVE"
	// ObjectStatusConfirmed indicates the object is confirmed.
	ObjectStatusConfirmed ObjectStatus = "CONFIRMED"
	// ObjectStatusCancelled indicates the object is cancelled.
	ObjectStatusCancelled ObjectStatus = "CANCELLED"
	// ObjectStatusNeedsAction indicates further action is required.
	ObjectStatusNeedsAction ObjectStatus = "NEEDS-ACTION"
	// ObjectStatusCompleted indicates completion.
	ObjectStatusCompleted ObjectStatus = "COMPLETED"
	// ObjectStatusInProcess indicates processing is ongoing.
	ObjectStatusInProcess ObjectStatus = "IN-PROCESS"
	// ObjectStatusDraft indicates a draft state.
	ObjectStatusDraft ObjectStatus = "DRAFT"
	// ObjectStatusFinal indicates a final state.
	ObjectStatusFinal ObjectStatus = "FINAL"
)

func (ps ObjectStatus) KeyValue(_ ...interface{}) (string, []string) {
	return string(PropertyStatus), []string{string(ps)}
}

type RelationshipType string

// RelationshipType enumerates RELTYPE parameter values for RELATED-TO
// properties (RFC 5545 section 3.2.15).
const (
	// RelationshipTypeChild indicates a child relationship.
	RelationshipTypeChild RelationshipType = "CHILD"
	// RelationshipTypeParent indicates a parent relationship.
	RelationshipTypeParent RelationshipType = "PARENT"
	// RelationshipTypeSibling indicates a sibling relationship.
	RelationshipTypeSibling RelationshipType = "SIBLING"
)

type ParticipationRole string

// ParticipationRole enumerates the ROLE parameter values for participants
// (RFC 5545 section 3.2.16).
const (
	// ParticipationRoleChair designates the chair of the meeting.
	ParticipationRoleChair ParticipationRole = "CHAIR"
	// ParticipationRoleReqParticipant indicates a required participant.
	ParticipationRoleReqParticipant ParticipationRole = "REQ-PARTICIPANT"
	// ParticipationRoleOptParticipant indicates an optional participant.
	ParticipationRoleOptParticipant ParticipationRole = "OPT-PARTICIPANT"
	// ParticipationRoleNonParticipant indicates a non-participant observer.
	ParticipationRoleNonParticipant ParticipationRole = "NON-PARTICIPANT"
)

func (pr ParticipationRole) KeyValue(_ ...interface{}) (string, []string) {
	return string(ParameterRole), []string{string(pr)}
}

type Action string

// Action enumerates VALARM ACTION property values (RFC 5545 section 3.8.6.1).
const (
	// ActionAudio plays an audio alert.
	ActionAudio Action = "AUDIO"
	// ActionDisplay shows display text.
	ActionDisplay Action = "DISPLAY"
	// ActionEmail sends an email message.
	ActionEmail Action = "EMAIL"
	// ActionProcedure is the legacy RFC 2445 PROCEDURE action, not a
	// standard RFC 5545 action.
	ActionProcedure Action = "PROCEDURE"
)

type Classification string

// Classification enumerates CLASS property values (RFC 5545 section 3.8.1.3).
const (
	// ClassificationPublic marks information as public.
	ClassificationPublic Classification = "PUBLIC"
	// ClassificationPrivate marks information as private.
	ClassificationPrivate Classification = "PRIVATE"
	// ClassificationConfidential marks information as confidential.
	ClassificationConfidential Classification = "CONFIDENTIAL"
)

// Method represents the iCalendar METHOD property.
//
// These should be used with caution when creating simple iCal (.ics) files.
// The iCalendar specification is defined in RFC 5545. It refers to RFC 5546,
// which defines the ADD method as allowing the Organizer to add one or more
// new instances to an existing VEVENT, VTODO, or VJOURNAL using a single iTIP message. The UID
// must be that of the existing event/task/journal.
//
// If you include METHOD: ADD in your .ics file (or use SetMethod(MethodAdd)),
// it is required to refer to existing calendar components. If you are simply
// writing .ics files to import into calendaring tools, it is not likely that
// you will want to use this option. Notably, the Apple Calendar program will
// reject events in .ics files that have this set if they do not refer to
// existing calendar events; some other calendars (like Microsoft Outlook)
// have a more permissive import process and will accept them.
type Method string

// Scheduling methods are defined in RFC 5546 (see RFC 5545 section 3.7.2).
const (
	// MethodPublish publishes calendar component information.
	MethodPublish Method = "PUBLISH"
	// MethodRequest requests scheduling.
	MethodRequest Method = "REQUEST"
	// MethodReply sends a scheduling reply.
	MethodReply Method = "REPLY"
	// MethodAdd adds additional information.
	MethodAdd Method = "ADD"
	// MethodCancel cancels a previously scheduled object.
	MethodCancel Method = "CANCEL"
	// MethodRefresh requests a resend of a calendar.
	MethodRefresh Method = "REFRESH"
	// MethodCounter sends a counter proposal.
	MethodCounter Method = "COUNTER"
	// MethodDeclinecounter declines a counter proposal.
	MethodDeclinecounter Method = "DECLINECOUNTER"
)

type CalendarProperty struct {
	BaseProperty
}

// Calendar represents a VCALENDAR object.  RFC 5545 section 3.6 says:
// "A 'VCALENDAR' object MUST include the 'PRODID' and 'VERSION' properties" and
// it must contain at least one component such as VEVENT.  NewCalendar and
// NewCalendarFor create a calendar populated with those required fields.
type Calendar struct {
	Components                      []Component
	CalendarProperties              []CalendarProperty
	unknownCalendarPropertyHandler  func(cal *Calendar, state string, cl *BaseProperty) error
	unknownComponentPropertyHandler UnknownComponentPropertyHandler
	unknownComponentHandler         UnknownComponentHandler
	propertyParser                  PropertyParser
	timezoneMapper                  TimezoneMapper
	fallbackLocation                *time.Location
	parameterCodec                  ParameterValueCodec
	ambiguityPolicy                 AmbiguityPolicy
	parameterResolver               ParameterResolver
}

// NewCalendar returns a basic Calendar using a default product identifier.
// It includes VERSION and PRODID; add at least one valid component before
// serializing a complete RFC 5545 calendar.
func NewCalendar() *Calendar {
	c, _ := NewCalendarWithOptions(
		WithVersion("2.0"),
		WithProductId("-//arran4//Golang ICS Library"),
	)
	return c
}

// NewCalendarFor constructs a Calendar for the given service.  The VERSION
// property is set to "2.0" as defined in RFC 5545 section 3.7.4 and PRODID is
// populated using the provided service identifier per section 3.7.3.
func NewCalendarFor(service string) *Calendar {
	c, _ := NewCalendarWithOptions(
		WithVersion("2.0"),
		WithProductId("-//"+service+"//Golang ICS Library"),
	)
	return c
}

// Serialize converts the Calendar and all its nested components (such as events,
// timezones, and alarms) into a single, fully formatted iCalendar string.
//
// It accepts optional configuration arguments (ops) to customize the output layout,
// such as setting custom line folding lengths or overriding line endings.
//
// The default line ending is platform-dependent. To require CRLF as specified
// by RFC 5545 section 3.1, use:
//
//	cal.Serialize(WithNewLineWindows)
//
// Serialize discards serialization errors; use SerializeTo to receive them.
func (cal *Calendar) Serialize(ops ...any) string {
	b := &strings.Builder{}
	// We are intentionally ignoring the return value. _ used to communicate this to lint.
	_ = cal.SerializeTo(b, ops...)
	return b.String()
}

type WithLineLength int
type WithNewLine string

func (cal *Calendar) SerializeTo(w io.Writer, ops ...any) error {
	var defaultCodec ParameterValueCodec
	defaultPolicy := AmbiguityPreferCanonical
	var defaultResolver ParameterResolver
	if cal != nil {
		defaultCodec = cal.parameterCodec
		defaultPolicy = cal.ambiguityPolicy
		defaultResolver = cal.parameterResolver
	}
	serializeConfig, err := parseSerializeOpsWithDefaults(defaultCodec, defaultPolicy, defaultResolver, ops)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(w, "BEGIN:VCALENDAR"+serializeConfig.NewLine); err != nil {
		return err
	}
	for _, p := range cal.CalendarProperties {
		err := p.SerializeTo(w, serializeConfig)
		if err != nil {
			return err
		}
	}
	for _, c := range cal.Components {
		err := c.SerializeTo(w, serializeConfig)
		if err != nil {
			return err
		}
	}
	_, err = io.WriteString(w, "END:VCALENDAR"+serializeConfig.NewLine)
	return err
}

// SerializationConfiguration controls how calendars and components are written
// out. MaxLength controls property line folding (RFC 5545 section 3.1).
// PropertyMaxLength is currently not used for folding. NewLine selects the
// line termination sequence.
type SerializationConfiguration struct {
	MaxLength           int
	NewLine             string
	PropertyMaxLength   int
	timezoneMapper      TimezoneSerializationMapper
	invalidCharHandler  InvalidCharHandler
	normalizeLineBreaks bool
	parameterCodec      ParameterValueCodec
	ambiguityPolicy     AmbiguityPolicy
	parameterResolver   ParameterResolver
}

// SerializationOption provides functional options for Serialize and SerializeTo.
type SerializationOption func(*SerializationConfiguration) error

// parseSerializeOps interprets the optional arguments provided to Serialize or
// SerializeTo. It accepts line length, newline, serialization options,
// encoding/parameter options, ambiguity policies, timezone mappers, and explicit configuration.
func parseSerializeOps(ops []any) (*SerializationConfiguration, error) {
	return parseSerializeOpsWithDefaults(nil, AmbiguityPreferCanonical, nil, ops)
}

func parseSerializeOpsWithDefaults(defaultCodec ParameterValueCodec, defaultPolicy AmbiguityPolicy, defaultResolver ParameterResolver, ops []any) (*SerializationConfiguration, error) {
	serializeConfig := defaultSerializationOptions()
	serializeConfig.parameterCodec = defaultCodec
	serializeConfig.ambiguityPolicy = defaultPolicy
	serializeConfig.parameterResolver = defaultResolver
	for opi, op := range ops {
		switch op := op.(type) {
		case WithLineLength:
			serializeConfig.MaxLength = int(op)
		case WithNewLine:
			serializeConfig.NewLine = string(op)
		case SerializationOption:
			if op != nil {
				if err := op(serializeConfig); err != nil {
					return nil, err
				}
			}
		case InvalidCharHandlerOption:
			serializeConfig.invalidCharHandler = op.handler
		case InvalidCharHandler:
			serializeConfig.invalidCharHandler = op
		case func(InvalidCharContext) (string, error):
			serializeConfig.invalidCharHandler = InvalidCharHandler(op)
		case NormalizeLineBreaksOption:
			serializeConfig.normalizeLineBreaks = bool(op)
		case ParameterCodecOption:
			serializeConfig.parameterCodec = op.codec
		case ParameterValueCodec:
			serializeConfig.parameterCodec = op
		case AmbiguityPolicy:
			serializeConfig.ambiguityPolicy = op
		case ParameterResolver:
			serializeConfig.parameterResolver = op
		case func(Parameter, map[string][]string) (string, []string, error):
			serializeConfig.parameterResolver = ParameterResolver(op)
		case *SerializationConfiguration:
			return op, nil
		case TimezoneSerializationMapper:
			serializeConfig.timezoneMapper = op
		case func(*time.Location) (string, bool):
			serializeConfig.timezoneMapper = TimezoneSerializationMapper(op)
		case error:
			return nil, op
		default:
			return nil, fmt.Errorf("%w %d: %T", ErrInvalidOpArg, opi, op)
		}
	}
	return serializeConfig, nil
}

// defaultSerializationOptions returns the default values used for calendar
// serialization.  The line length defaults to 75 bytes as recommended by
// the specification and the newline is platform specific.
func defaultSerializationOptions() *SerializationConfiguration {
	serializeConfig := &SerializationConfiguration{
		MaxLength:         75,
		PropertyMaxLength: 75,
		NewLine:           string(NewLine),
	}
	return serializeConfig
}

// WithTimezoneMapper supplies a custom timezone identifier resolver for parsing.
func WithTimezoneMapper(mapper TimezoneMapper) ParseOption {
	return func(c *Calendar) error {
		c.timezoneMapper = mapper
		return nil
	}
}

// WithWindowsTimezoneMapping enables mapping of Windows timezone names to
// IANA equivalents during calendar parsing.
func WithWindowsTimezoneMapping() ParseOption {
	return WithTimezoneMapper(WindowsTimezoneToIANA)
}

// WithSerializationTimezoneMapper configures how timezone identifiers are mapped during serialization.
func WithSerializationTimezoneMapper(mapper TimezoneSerializationMapper) SerializationOption {
	return func(c *SerializationConfiguration) error {
		c.timezoneMapper = mapper
		return nil
	}
}

// WithWindowsTimezoneMappingForSerialization enables mapping of IANA timezone names
// to Windows equivalents during serialization.
func WithWindowsTimezoneMappingForSerialization() SerializationOption {
	return WithSerializationTimezoneMapper(IANAToWindowsTimezone)
}

// SetMethod sets the METHOD property for the calendar.
//
// These should be used with caution when creating simple iCal (.ics) files.
// The iCalendar specification is defined in RFC 5545. It refers to RFC 5546,
// which defines the ADD method as allowing the Organizer to add one or more
// new instances to an existing VEVENT, VTODO, or VJOURNAL using a single iTIP message. The UID
// must be that of the existing event/task/journal.
//
// If you include METHOD: ADD in your .ics file (or use SetMethod(MethodAdd)),
// it is required to refer to existing calendar components. If you are simply
// writing .ics files to import into calendaring tools, it is not likely that
// you will want to use this option. Notably, the Apple Calendar program will
// reject events in .ics files that have this set if they do not refer to
// existing calendar events; some other calendars (like Microsoft Outlook)
// have a more permissive import process and will accept them.
func (cal *Calendar) SetMethod(method Method, params ...PropertyParameter) {
	cal.setProperty(PropertyMethod, string(method), params...)
}

// SetXPublishedTTL sets X-PUBLISHED-TTL.
// This vendor extension is retained for compatibility with earlier releases.
// It should not be in the core package; prefer an optional extension package for new code.
func (cal *Calendar) SetXPublishedTTL(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyXPublishedTTL, s, params...)
}

func (cal *Calendar) SetVersion(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyVersion, s, params...)
}

func (cal *Calendar) SetProductId(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyProductId, s, params...)
}

// SetName sets NAME and, for compatibility with earlier releases, X-WR-CALNAME.
// The vendor extension should not be in the core package; prefer an optional extension package for new code.
func (cal *Calendar) SetName(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyName, s, params...)
	cal.setProperty(PropertyXWRCalName, s, params...)
}

func (cal *Calendar) SetColor(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyColor, s, params...)
}

// SetXWRCalName sets X-WR-CALNAME.
// This vendor extension is retained for compatibility with earlier releases.
// It should not be in the core package; prefer an optional extension package for new code.
func (cal *Calendar) SetXWRCalName(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyXWRCalName, s, params...)
}

// SetXWRCalDesc sets X-WR-CALDESC.
// This vendor extension is retained for compatibility with earlier releases.
// It should not be in the core package; prefer an optional extension package for new code.
func (cal *Calendar) SetXWRCalDesc(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyXWRCalDesc, s, params...)
}

// SetXWRTimezone sets X-WR-TIMEZONE.
// This vendor extension is retained for compatibility with earlier releases.
// It should not be in the core package; prefer an optional extension package for new code.
func (cal *Calendar) SetXWRTimezone(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyXWRTimezone, s, params...)
}

// SetXWRCalID sets X-WR-RELCALID.
// This vendor extension is retained for compatibility with earlier releases.
// It should not be in the core package; prefer an optional extension package for new code.
func (cal *Calendar) SetXWRCalID(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyXWRCalID, s, params...)
}

func (cal *Calendar) SetDescription(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyDescription, s, params...)
}

// SetLastModified writes the timestamp in UTC (RFC 5545 section 3.8.7.3 and RFC 7986 section 5.4).
// Property parameters are passed through for compatibility; callers must not supply TZID.
func (cal *Calendar) SetLastModified(t time.Time, params ...PropertyParameter) {
	cal.setProperty(PropertyLastModified, t.UTC().Format(icalTimestampFormatUtc), params...)
}

func (cal *Calendar) SetRefreshInterval(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyRefreshInterval, s, params...)
}

func (cal *Calendar) SetCalscale(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyCalscale, s, params...)
}

func (cal *Calendar) SetUrl(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyUrl, s, params...)
}

func (cal *Calendar) SetTzid(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyTzid, s, params...)
}

func (cal *Calendar) SetTimezoneId(s string, params ...PropertyParameter) {
	cal.setProperty(PropertyTimezoneId, s, params...)
}

// SetFallbackLocation sets the calendar-scoped fallback *time.Location used to
// interpret floating DATE-TIME and civil DATE values on the calendar's
// components when no explicit UTC or TZID timezone is present.
func (cal *Calendar) SetFallbackLocation(loc *time.Location) error {
	if loc == nil {
		return fmt.Errorf("%w: nil *time.Location", ErrInvalidOpArg)
	}
	cal.fallbackLocation = loc
	for _, c := range cal.Components {
		if setter, ok := c.(fallbackLocationSetter); ok {
			if getter, ok := c.(fallbackLocationGetter); !ok || getter.getFallbackLocation() == nil {
				setter.setFallbackLocation(loc)
			}
		}
	}
	return nil
}

// GetFallbackLocation returns the calendar's configured fallback location, or nil
// when the historical time.Local default is active.
func (cal *Calendar) GetFallbackLocation() *time.Location {
	if cal == nil {
		return nil
	}
	return cal.fallbackLocation
}

func (cal *Calendar) componentParseOptions() []any {
	opts := make([]any, 0, 5)
	if cal.propertyParser != nil {
		opts = append(opts, cal.propertyParser)
	}
	if cal.unknownComponentPropertyHandler != nil {
		opts = append(opts, cal.unknownComponentPropertyHandler)
	}
	if cal.unknownComponentHandler != nil {
		opts = append(opts, cal.unknownComponentHandler)
	}
	if cal.timezoneMapper != nil {
		opts = append(opts, cal.timezoneMapper)
	}
	if cal.fallbackLocation != nil {
		opts = append(opts, cal.fallbackLocation)
	}
	return opts
}

func (cal *Calendar) addComponent(c Component) {
	if c == nil {
		return
	}
	if cal.timezoneMapper != nil {
		if setter, ok := c.(timezoneMapperSetter); ok {
			if getter, ok := c.(timezoneMapperGetter); !ok || getter.getTimezoneMapper() == nil {
				setter.setTimezoneMapper(cal.timezoneMapper)
			}
		}
	}
	if cal.fallbackLocation != nil {
		if setter, ok := c.(fallbackLocationSetter); ok {
			if getter, ok := c.(fallbackLocationGetter); !ok || getter.getFallbackLocation() == nil {
				setter.setFallbackLocation(cal.fallbackLocation)
			}
		}
	}
	cal.Components = append(cal.Components, c)
}

// GetProperty returns the first exact matching calendar property, or the first
// ASCII case-insensitive match if no exact match exists, or nil if absent.
func (cal *Calendar) GetProperty(property Property) *CalendarProperty {
	return cal.GetPropertyWithOptions(property)
}

// GetPropertyWithOptions returns the first matching calendar property using an
// optional IdentifierMatcher or ordered IdentifierMatchers (defaulting to exact
// match first, then ASCII case-insensitive).
func (cal *Calendar) GetPropertyWithOptions(property Property, opts ...any) *CalendarProperty {
	stages := defaultFirstMatchStages
	for _, opt := range opts {
		switch v := opt.(type) {
		case IdentifierMatcher:
			if v != nil {
				stages = IdentifierMatchers{v}
			}
		case func(string, string) bool:
			if v != nil {
				stages = IdentifierMatchers{IdentifierMatcher(v)}
			}
		case IdentifierMatchers:
			if len(v) > 0 {
				stages = v
			}
		case []IdentifierMatcher:
			if len(v) > 0 {
				stages = IdentifierMatchers(v)
			}
		}
	}
	idx := findFirstMatchingIndex(cal.CalendarProperties, calendarPropToken, string(property), stages)
	if idx < 0 {
		return nil
	}
	return &cal.CalendarProperties[idx]
}

func calendarPropToken(p CalendarProperty) string { return p.IANAToken }

// GetProperties returns all calendar properties matching property using ASCII
// case-insensitive comparison.
func (cal *Calendar) GetProperties(property Property) []*CalendarProperty {
	return cal.GetPropertiesWithOptions(property)
}

// GetPropertiesWithOptions returns all matching calendar properties using an
// optional IdentifierMatcher or ordered IdentifierMatchers (defaulting to ASCIIIdentifierMatch).
func (cal *Calendar) GetPropertiesWithOptions(property Property, opts ...any) []*CalendarProperty {
	stages := defaultAllMatchStages
	for _, opt := range opts {
		switch v := opt.(type) {
		case IdentifierMatcher:
			if v != nil {
				stages = IdentifierMatchers{v}
			}
		case func(string, string) bool:
			if v != nil {
				stages = IdentifierMatchers{IdentifierMatcher(v)}
			}
		case IdentifierMatchers:
			if len(v) > 0 {
				stages = v
			}
		case []IdentifierMatcher:
			if len(v) > 0 {
				stages = IdentifierMatchers(v)
			}
		}
	}
	indices := findAllMatchingIndices(cal.CalendarProperties, calendarPropToken, string(property), stages)
	if len(indices) == 0 {
		return nil
	}
	result := make([]*CalendarProperty, 0, len(indices))
	for _, idx := range indices {
		result = append(result, &cal.CalendarProperties[idx])
	}
	return result
}

// HasProperty reports whether a matching calendar property is present.
func (cal *Calendar) HasProperty(property Property) bool {
	return cal.GetProperty(property) != nil
}

// GetColor returns the calendar COLOR property, or nil if absent.
func (cal *Calendar) GetColor() *CalendarProperty {
	return cal.GetProperty(PropertyColor)
}

// GetColorAsString returns the calendar COLOR value, or an empty string if absent.
func (cal *Calendar) GetColorAsString() string {
	p := cal.GetColor()
	if p == nil {
		return ""
	}
	return p.Value
}

// SetProperty replaces the first exact matching calendar property (or first
// ASCII case-insensitive match, preserving its existing IANAToken spelling) and
// its parameters, or adds it if absent. Other occurrences are left unchanged.
func (cal *Calendar) SetProperty(property Property, value string, params ...PropertyParameter) {
	cal.setProperty(property, value, params...)
}

// SetPropertyWithOptions updates or adds a calendar property with optional
// IdentifierMatcher, IdentifierMatchers, PropertyParameter, PreserveParametersOption,
// and MergeParametersOption arguments.
func (cal *Calendar) SetPropertyWithOptions(property Property, value string, opts ...any) error {
	stages := defaultFirstMatchStages
	var preserve bool
	var merge bool
	var params []PropertyParameter
	for i, opt := range opts {
		switch v := opt.(type) {
		case nil:
			continue
		case PropertyParameter:
			params = append(params, v)
		case IdentifierMatcher:
			if v != nil {
				stages = IdentifierMatchers{v}
			}
		case func(string, string) bool:
			if v != nil {
				stages = IdentifierMatchers{IdentifierMatcher(v)}
			}
		case IdentifierMatchers:
			if len(v) > 0 {
				stages = v
			}
		case []IdentifierMatcher:
			if len(v) > 0 {
				stages = IdentifierMatchers(v)
			}
		case PreserveParametersOption:
			preserve = bool(v)
		case MergeParametersOption:
			merge = bool(v)
		default:
			return fmt.Errorf("%w %d: %T", ErrInvalidOpArg, i, opt)
		}
	}
	cal.setPropertyWithOptions(property, value, stages, preserve, merge, params)
	return nil
}

// RemovePropertyWithOptions removes matching calendar properties using optional
// IdentifierMatcher, IdentifierMatchers, and filter predicates.
func (cal *Calendar) RemovePropertyWithOptions(property Property, opts ...any) ([]CalendarProperty, error) {
	stages := defaultAllMatchStages
	var predicate func(CalendarProperty) bool
	for i, opt := range opts {
		switch v := opt.(type) {
		case nil:
			continue
		case IdentifierMatcher:
			if v != nil {
				stages = IdentifierMatchers{v}
			}
		case func(string, string) bool:
			if v != nil {
				stages = IdentifierMatchers{IdentifierMatcher(v)}
			}
		case IdentifierMatchers:
			if len(v) > 0 {
				stages = v
			}
		case []IdentifierMatcher:
			if len(v) > 0 {
				stages = IdentifierMatchers(v)
			}
		case func(CalendarProperty) bool:
			predicate = v
		default:
			return nil, fmt.Errorf("%w %d: %T", ErrInvalidOpArg, i, opt)
		}
	}
	indices := findAllMatchingIndices(cal.CalendarProperties, calendarPropToken, string(property), stages)
	matchedSet := make(map[int]bool, len(indices))
	for _, idx := range indices {
		matchedSet[idx] = true
	}
	var kept []CalendarProperty
	var removed []CalendarProperty
	for i := range cal.CalendarProperties {
		if !matchedSet[i] || (predicate != nil && !predicate(cal.CalendarProperties[i])) {
			kept = append(kept, cal.CalendarProperties[i])
		} else {
			removed = append(removed, cal.CalendarProperties[i])
		}
	}
	cal.CalendarProperties = kept
	return removed, nil
}

func (cal *Calendar) setProperty(property Property, value string, params ...PropertyParameter) {
	cal.setPropertyWithOptions(property, value, defaultFirstMatchStages, false, false, params)
}

func (cal *Calendar) setPropertyWithOptions(property Property, value string, stages IdentifierMatchers, preserve bool, merge bool, params []PropertyParameter) {
	target := string(property)
	idx := findFirstMatchingIndex(cal.CalendarProperties, calendarPropToken, target, stages)
	if idx >= 0 {
		cal.CalendarProperties[idx].Value = value
		cal.CalendarProperties[idx].ICalParameters = applyPropertyParameters(cal.CalendarProperties[idx].ICalParameters, params, preserve, merge)
		return
	}
	r := CalendarProperty{
		BaseProperty{
			IANAToken:      target,
			Value:          value,
			ICalParameters: applyPropertyParameters(nil, params, false, false),
		},
	}
	cal.CalendarProperties = append(cal.CalendarProperties, r)
}

func (calendar *Calendar) AddEvent(id string) *VEvent {
	e := NewEvent(id)
	calendar.addComponent(e)
	return e
}

func (calendar *Calendar) AddVEvent(e *VEvent) {
	calendar.addComponent(e)
}

func (calendar *Calendar) Events() (r []*VEvent) {
	r = []*VEvent{}
	for i := range calendar.Components {
		switch event := calendar.Components[i].(type) {
		case *VEvent:
			r = append(r, event)
		}
	}
	return
}

func (calendar *Calendar) RemoveEvent(id string) {
	for i := range calendar.Components {
		switch event := calendar.Components[i].(type) {
		case *VEvent:
			if event.Id() == id {
				if len(calendar.Components) > i+1 {
					calendar.Components = append(calendar.Components[:i], calendar.Components[i+1:]...)
				} else {
					calendar.Components = calendar.Components[:i]
				}
				return
			}
		}
	}
}

func WithCustomClient(client *http.Client) *http.Client {
	return client
}

func WithCustomRequest(request *http.Request) *http.Request {
	return request
}

// ParseCalendarFromUrl retrieves an iCalendar object from the provided URL and
// parses it.  Many calendaring services expose feeds over HTTP.  This helper
// performs the request and parses the response body using supplied options.
// Parsing does not guarantee complete RFC 5545 semantic validation.
func ParseCalendarFromUrl(url string, opts ...any) (*Calendar, error) {
	var ctx context.Context
	var req *http.Request
	var client HttpClientLike = http.DefaultClient
	parseOpts := make([]any, 0, len(opts))
	for i, opt := range opts {
		switch opt := opt.(type) {
		case *http.Client:
			client = opt
		case HttpClientLike:
			client = opt
		case func() *http.Client:
			client = opt()
		case *http.Request:
			req = opt
		case func() *http.Request:
			req = opt()
		case context.Context:
			ctx = opt
		case func() context.Context:
			ctx = opt()
		case ParseOption:
			parseOpts = append(parseOpts, opt)
		case CalendarOption:
			parseOpts = append(parseOpts, opt)
		case PropertyParser:
			parseOpts = append(parseOpts, opt)
		case func(ContentLine) (*BaseProperty, error):
			parseOpts = append(parseOpts, opt)
		case TimezoneMapper:
			parseOpts = append(parseOpts, opt)
		case func(string) *time.Location:
			parseOpts = append(parseOpts, opt)
		case UnknownComponentPropertyHandler:
			parseOpts = append(parseOpts, opt)
		case func(*ComponentBase, *BaseProperty) error:
			parseOpts = append(parseOpts, opt)
		case UnknownComponentHandler:
			parseOpts = append(parseOpts, opt)
		case func(*CalendarStream, *BaseProperty, ...any) (Component, error):
			parseOpts = append(parseOpts, opt)
		case *time.Location:
			parseOpts = append(parseOpts, opt)
		case time.Location:
			parseOpts = append(parseOpts, opt)
		case FallbackLocationOption:
			parseOpts = append(parseOpts, opt)
		default:
			return nil, fmt.Errorf("%w %d: %T", ErrInvalidOpArg, i, opt)
		}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		var err error
		req, err = http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return nil, fmt.Errorf("creating http request: %w", err)
		}
	}
	return parseCalendarFromHttpRequest(client, req, parseOpts...)
}

type HttpClientLike interface {
	Do(req *http.Request) (*http.Response, error)
}

// parseCalendarFromHttpRequest executes the HTTP request using the supplied
// client and parses the response body.  It is a helper for
// ParseCalendarFromUrl and allows custom HTTP clients to be injected for
// testing or advanced configuration.
func parseCalendarFromHttpRequest(client HttpClientLike, request *http.Request, opts ...any) (*Calendar, error) {
	resp, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("http request: %w", err)
	}
	defer func(closer io.ReadCloser) {
		if derr := closer.Close(); derr != nil && err == nil {
			err = fmt.Errorf("http request close: %w", derr)
		}
	}(resp.Body)
	// A custom HttpClientLike may leave StatusCode unset.
	if resp.StatusCode != 0 && (resp.StatusCode < 200 || resp.StatusCode > 299) {
		return nil, fmt.Errorf("http request: unexpected status %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	var cal *Calendar
	cal, err = ParseCalendarWithOptions(resp.Body, opts...)
	// This allows the defer func to change the error
	return cal, err
}

// ParseOption provides functional options for ParseCalendar
type ParseOption func(*Calendar) error

// CalendarOption provides functional options for Calendar construction.
type CalendarOption func(*Calendar) error

// UnknownComponentPropertyHandler controls how component properties that fall
// through the parser switch are handled. The default implementation preserves
// the property verbatim as an IANA property.
type UnknownComponentPropertyHandler func(*ComponentBase, *BaseProperty) error

// UnknownComponentHandler controls how unknown component types are handled.
// The default implementation preserves the component as a GeneralComponent,
// while the strict variant rejects non-X- experimental component names.
type UnknownComponentHandler func(*CalendarStream, *BaseProperty, ...any) (Component, error)

// DefaultUnknownComponentPropertyHandler preserves an unknown component property
// verbatim so the calendar can round-trip non-standard extensions.
func DefaultUnknownComponentPropertyHandler(cb *ComponentBase, cl *BaseProperty) error {
	cb.Properties = append(cb.Properties, IANAProperty{*cl})
	return nil
}

// WithVersion sets the calendar version.
func WithVersion(version string, params ...PropertyParameter) CalendarOption {
	return func(c *Calendar) error {
		c.SetVersion(version, params...)
		return nil
	}
}

// WithProductId sets the calendar product identifier.
func WithProductId(productID string, params ...PropertyParameter) CalendarOption {
	return func(c *Calendar) error {
		c.SetProductId(productID, params...)
		return nil
	}
}

// WithUnknownPropertyHandler allows custom handling of unknown properties
func WithUnknownPropertyHandler(f func(*Calendar, string, *BaseProperty) error) ParseOption {
	return func(c *Calendar) error {
		if f != nil {
			c.unknownCalendarPropertyHandler = f
		}
		return nil
	}
}

// WithUnknownComponentPropertyHandler allows custom handling of component
// properties that are not handled explicitly by the parser switch.
func WithUnknownComponentPropertyHandler(f UnknownComponentPropertyHandler) ParseOption {
	return func(c *Calendar) error {
		if f != nil {
			c.unknownComponentPropertyHandler = f
		}
		return nil
	}
}

// WithUnknownComponentHandler allows custom handling of unknown component
// types encountered while parsing nested BEGIN/END blocks.
func WithUnknownComponentHandler(f UnknownComponentHandler) ParseOption {
	return func(c *Calendar) error {
		if f != nil {
			c.unknownComponentHandler = f
		}
		return nil
	}
}

// WithPropertyParser allows custom handling of property parse errors.
// It is a convenience wrapper; ParseCalendarWithOptions also accepts PropertyParser directly.
// The parser replaces the default content-line parser and receives every raw
// logical line. Use FallbackParser to try the default parser before recovery.
//
// The parser can:
//   - Return (*BaseProperty, nil) to use a recovered/replacement property
//   - Return (nil, nil) to skip the property silently
//   - Return (nil, err) to abort parsing with the error
//
// Without this option, any property parse error aborts the entire calendar parse.
// This is useful for real-world ICS feeds that contain non-RFC-compliant properties
// (e.g. parameter names with underscores).
func WithPropertyParser(f PropertyParser) ParseOption {
	return func(c *Calendar) error {
		if f != nil {
			c.propertyParser = f
		}
		return nil
	}
}

// NewCalendarWithOptions constructs a calendar with parser defaults and optional
// overrides. VERSION and PRODID are not populated unless supplied as options.
func NewCalendarWithOptions(options ...any) (*Calendar, error) {
	c := &Calendar{
		Components:         []Component{},
		CalendarProperties: []CalendarProperty{},
	}
	hasCustomParser := false
	for i, opt := range options {
		switch opt := opt.(type) {
		case CalendarOption:
			if opt != nil {
				if err := opt(c); err != nil {
					return nil, err
				}
			}
		case ParseOption:
			if opt != nil {
				if err := opt(c); err != nil {
					return nil, err
				}
			}
		case TimezoneMapper:
			c.timezoneMapper = opt
		case func(string) *time.Location:
			c.timezoneMapper = TimezoneMapper(opt)
		case FallbackLocationOption:
			if opt.location == nil {
				return nil, fmt.Errorf("%w %d: nil *time.Location", ErrInvalidOpArg, i)
			}
			c.fallbackLocation = opt.location
		case *time.Location:
			if opt == nil {
				return nil, fmt.Errorf("%w %d: nil *time.Location", ErrInvalidOpArg, i)
			}
			c.fallbackLocation = opt
		case time.Location:
			loc := opt
			c.fallbackLocation = &loc
		case ParameterCodecOption:
			c.parameterCodec = opt.codec
		case ParameterValueCodec:
			c.parameterCodec = opt
		case AmbiguityPolicy:
			c.ambiguityPolicy = opt
		case ParameterResolver:
			c.parameterResolver = opt
		case func(Parameter, map[string][]string) (string, []string, error):
			c.parameterResolver = ParameterResolver(opt)
		case PropertyParser:
			if opt != nil {
				c.propertyParser = opt
				hasCustomParser = true
			}
		case UnknownComponentPropertyHandler:
			if opt != nil {
				c.unknownComponentPropertyHandler = opt
			}
		case UnknownComponentHandler:
			if opt != nil {
				c.unknownComponentHandler = opt
			}
		case func(ContentLine) (*BaseProperty, error):
			if opt != nil {
				c.propertyParser = PropertyParser(opt)
				hasCustomParser = true
			}
		case func(*ComponentBase, *BaseProperty) error:
			if opt != nil {
				c.unknownComponentPropertyHandler = UnknownComponentPropertyHandler(opt)
			}
		case func(*CalendarStream, *BaseProperty, ...any) (Component, error):
			if opt != nil {
				c.unknownComponentHandler = UnknownComponentHandler(opt)
			}
		default:
			return nil, fmt.Errorf("%w %d: %T", ErrInvalidOpArg, i, opt)
		}
	}
	if !hasCustomParser && (c.parameterCodec != nil || c.ambiguityPolicy != AmbiguityPreferCanonical || c.parameterResolver != nil) {
		codec := c.parameterCodec
		policy := c.ambiguityPolicy
		resolver := c.parameterResolver
		c.propertyParser = func(raw ContentLine) (*BaseProperty, error) {
			return parsePropertyWithOptions(raw, codec, policy, resolver)
		}
	}
	return c, nil
}

// ParseCalendar reads a VCALENDAR object from r.  It implements the grammar
// described in RFC 5545 section 3.4 which states:
//
//	"The iCalendar object MUST begin with the BEGIN property with a value of
//	 VCALENDAR and end with the END property with a value of VCALENDAR."
//
// Lines between those markers are parsed into properties and components.
// This is not a complete RFC conformance validator.
func ParseCalendar(r io.Reader) (*Calendar, error) {
	// Default behavior retains the parser policy, not full RFC validation.
	return ParseCalendarWithOptions(r)
}

func (c *Calendar) getPropertyParser() PropertyParser {
	if c != nil && c.propertyParser != nil {
		return c.propertyParser
	}
	return parseProperty
}

func (c *Calendar) getUnknownCalendarPropertyHandler() func(cal *Calendar, state string, cl *BaseProperty) error {
	if c != nil && c.unknownCalendarPropertyHandler != nil {
		return c.unknownCalendarPropertyHandler
	}
	return AcceptKnownCalendarPropertyHandler
}

// ParseCalendarWithOptions parses a VCALENDAR object from r with optional
// ParseOption, TimezoneMapper, FallbackLocationOption, PropertyParser,
// UnknownComponentPropertyHandler, UnknownComponentHandler, or
// ParameterValueCodec arguments.
func ParseCalendarWithOptions(r io.Reader, options ...any) (*Calendar, error) {
	state := "begin"
	c, err := NewCalendarWithOptions(options...)
	if err != nil {
		return nil, err
	}
	propParser := c.getPropertyParser()
	unknownCalHandler := c.getUnknownCalendarPropertyHandler()
	cs := NewCalendarStream(r)
	cont := true
	for cont {
		l, lineNo, err := cs.ReadLine()
		if err != nil {
			switch {
			case errors.Is(err, io.EOF):
				cont = false
			default:
				return c, err
			}
		}
		if l == nil || len(*l) == 0 {
			continue
		}
		line, err := propParser(*l)
		if err != nil {
			if errors.Is(err, ErrPropertySkipped) {
				continue
			}
			return nil, NewMalformedError(lineNo, -1, err)
		}
		if line == nil {
			continue
		}
		switch state {
		case "begin":
			switch upperASCIIToken(line.IANAToken) {
			case "BEGIN":
				if equalASCIIToken(line.Value, string(ComponentVCalendar)) {
					state = "properties"
				} else {
					return nil, NewMalformedError(lineNo, -1, ErrExpectedVCalendar)
				}
			default:
				return nil, NewMalformedError(lineNo, -1, ErrExpectedBegin)
			}
		case "properties":
			switch upperASCIIToken(line.IANAToken) {
			case "END":
				if equalASCIIToken(line.Value, string(ComponentVCalendar)) {
					state = "end"
				} else {
					return nil, NewMalformedError(lineNo, -1, ErrExpectedEnd)
				}
			case "BEGIN":
				state = "components"
			default:
				if isKnownCalendarProperty(line.IANAToken) {
					c.CalendarProperties = append(c.CalendarProperties, CalendarProperty{*line})
				} else if err := unknownCalHandler(c, state, line); err != nil {
					if errors.Is(err, ErrPropertySkipped) {
						continue
					}
					return nil, NewMalformedError(lineNo, -1, err)
				}
			}
			if state != "components" {
				break
			}
			fallthrough
		case "components":
			switch upperASCIIToken(line.IANAToken) {
			case "END":
				if equalASCIIToken(line.Value, string(ComponentVCalendar)) {
					state = "end"
				} else {
					return nil, NewMalformedError(lineNo, -1, ErrExpectedEnd)
				}
			case "BEGIN":
				co, err := generalParseComponentWithHandler(cs, line, c.componentParseOptions()...)
				if err != nil {
					return nil, err
				}
				if co != nil {
					c.Components = append(c.Components, co)
				}
			default:
				if err := unknownCalHandler(c, state, line); err != nil {
					if errors.Is(err, ErrPropertySkipped) {
						continue
					}
					return nil, NewMalformedError(lineNo, -1, err)
				}
			}
		case "end":
			return nil, NewMalformedError(lineNo, -1, ErrUnexpectedCalendarEnd)
		default:
			return nil, NewMalformedError(lineNo, -1, ErrBadCalendarState)
		}
	}
	return c, nil
}

// isKnownCalendarProperty reports whether name is a recognized RFC 5545,
// RFC 7986, or historical compatibility calendar-level property.
func isKnownCalendarProperty(name string) bool {
	switch Property(upperASCIIToken(name)) {
	// RFC 5545 §3.7.
	case PropertyCalscale, PropertyMethod, PropertyProductId, PropertyVersion:
		return true
	// RFC 7986 §4 & §5.
	case PropertyName, PropertyDescription, PropertyUid, PropertyLastModified,
		PropertyUrl, PropertyCategories, PropertyColor, PropertySource,
		PropertyRefreshIntervalName, PropertyImage:
		return true
	// Historical calendar-level compatibility properties.
	case PropertyTzid, PropertyTimezoneId, PropertyXWRCalName, PropertyXWRCalDesc,
		PropertyXWRTimezone, PropertyXWRCalID, PropertyXPublishedTTL:
		return true
	default:
		return false
	}
}

// AcceptKnownCalendarPropertyHandler is the default calendar property handler.
// It preserves arbitrary properties before the first component, and accepts
// recognized calendar properties and X- extensions appearing after components
// while rejecting unrecognized non-X properties after components.
func AcceptKnownCalendarPropertyHandler(cal *Calendar, state string, cl *BaseProperty) error {
	if state == "components" &&
		(isKnownCalendarProperty(cl.IANAToken) || hasASCIITokenPrefix(cl.IANAToken, "X-")) {
		cal.CalendarProperties = append(cal.CalendarProperties, CalendarProperty{*cl})
		return nil
	}
	return DefaultUnknownCalendarPropertyHandler(cal, state, cl)
}

// AcceptUnknownPropertyHandler allows properties between components (non-standard but occurs in real-world ICS files).
// These properties are added to the calendar properties list.
func AcceptUnknownPropertyHandler(cal *Calendar, state string, cl *BaseProperty) error {
	switch state {
	case "components":
		cal.CalendarProperties = append(cal.CalendarProperties, CalendarProperty{*cl})
		return nil
	default:
		return DefaultUnknownCalendarPropertyHandler(cal, state, cl)
	}
}

// DefaultUnknownCalendarPropertyHandler preserves arbitrary properties in the
// properties state and rejects properties appearing after components.
func DefaultUnknownCalendarPropertyHandler(cal *Calendar, state string, cl *BaseProperty) error {
	if state == "properties" {
		cal.CalendarProperties = append(cal.CalendarProperties, CalendarProperty{*cl})
		return nil
	}
	return ErrExpectedBeginOrEnd
}

// StrictUnknownCalendarPropertyHandler rejects unknown calendar properties in
// the properties state unless they are experimental X- properties, and rejects
// calendar properties appearing after components.
func StrictUnknownCalendarPropertyHandler(cal *Calendar, state string, cl *BaseProperty) error {
	if state == "components" {
		return ErrExpectedBeginOrEnd
	}
	if !hasASCIITokenPrefix(cl.IANAToken, "X-") {
		return fmt.Errorf("%w %q", ErrUnknownCalendarProperty, cl.IANAToken)
	}
	cal.CalendarProperties = append(cal.CalendarProperties, CalendarProperty{*cl})
	return nil
}

// CalendarStream reads content lines from an iCalendar stream. The reader
// handles line folding as described in RFC 5545 section 3.1 so that callers see
// logical lines without CRLF continuations.
type CalendarStream struct {
	r     io.Reader
	b     *bufio.Reader
	line  int
	depth int
}

// NewCalendarStream wraps r so the caller can read unfolded content lines.  The
// underlying reader is buffered, and each call to ReadLine returns a single
// logical line without trailing CRLF.  See RFC 5545 section 3.1 for details on
// the iCalendar line folding mechanism.
func NewCalendarStream(r io.Reader) *CalendarStream {
	return &CalendarStream{
		r: r,
		b: bufio.NewReader(r),
	}
}

// ReadLine reads the next unfolded content line from the stream.  Folding is
// processed per RFC 5545 section 3.1 where any CRLF followed by a space or
// horizontal tab is removed.  The returned ContentLine does not include the
// terminating newline sequence.
func (cs *CalendarStream) ReadLine() (*ContentLine, int, error) {
	r := []byte{}
	c := true
	var err error
	lineNo := cs.line + 1
	for c {
		var b []byte
		b, err = cs.b.ReadBytes('\n')
		switch {
		case len(b) == 0:
			if err == nil {
				continue
			} else {
				c = false
			}
		case b[len(b)-1] == '\n':
			o := 1
			if len(b) > 1 && b[len(b)-2] == '\r' {
				o = 2
			}
			p, err := cs.b.Peek(1)
			r = append(r, b[:len(b)-o]...)
			if errors.Is(err, io.EOF) {
				c = false
			}
			switch {
			case len(p) == 0:
				c = false
			case p[0] == ' ' || p[0] == '\t':
				_, _ = cs.b.Discard(1) // nolint:errcheck
			default:
				c = false
			}
		default:
			r = append(r, b...)
		}
		switch {
		case err == nil:
			if len(r) == 0 {
				c = true
			}
		case errors.Is(err, io.EOF):
			c = false
		default:
			// This must be as a result of boxing?
			if err != nil {
				err = fmt.Errorf("readline: %w", err)
			}
			return nil, lineNo, err
		}
	}
	if len(r) == 0 && err != nil {
		return nil, lineNo, fmt.Errorf("readline: %w", err)
	}
	cl := ContentLine(r)
	cs.line = lineNo
	if err != nil {
		err = fmt.Errorf("readline: %w", err)
	}
	return &cl, lineNo, err
}
