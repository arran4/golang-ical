package ics

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Component To determine what this is please use a type switch or typecast to each of:
// - *VEvent
// - *VTodo
// - *VBusy
// - *VJournal
type Component interface {
	UnknownPropertiesIANAProperties() []IANAProperty
	SubComponents() []Component
	SerializeTo(b io.Writer, serialConfig *SerializationConfiguration) error
}

var (
	_ Component = (*VEvent)(nil)
	_ Component = (*VTodo)(nil)
	_ Component = (*VBusy)(nil)
	_ Component = (*VJournal)(nil)
)

// ComponentBase provides common storage for properties and subcomponents.
// It is embedded in the concrete component structs such as VEvent and VTodo.
// Each component begins with a "BEGIN" content line and ends with "END" as
// defined in RFC 5545 section 3.4.
type ComponentBase struct {
	Properties     []IANAProperty
	Components     []Component
	timezoneMapper TimezoneMapper
}

func (cb *ComponentBase) UnknownPropertiesIANAProperties() []IANAProperty {
	return cb.Properties
}

func (cb *ComponentBase) SubComponents() []Component {
	return cb.Components
}

type timezoneMapperSetter interface {
	setTimezoneMapper(TimezoneMapper)
}

type timezoneMapperGetter interface {
	getTimezoneMapper() TimezoneMapper
}

func (cb *ComponentBase) setTimezoneMapper(mapper TimezoneMapper) {
	cb.timezoneMapper = mapper
	if mapper == nil {
		return
	}
	for _, child := range cb.Components {
		if setter, ok := child.(timezoneMapperSetter); ok {
			setter.setTimezoneMapper(mapper)
		}
	}
}

func (cb *ComponentBase) getTimezoneMapper() TimezoneMapper {
	return cb.timezoneMapper
}

func (cb *ComponentBase) addComponent(c Component) {
	if c == nil {
		return
	}
	if cb.timezoneMapper != nil {
		if setter, ok := c.(timezoneMapperSetter); ok {
			if getter, ok := c.(timezoneMapperGetter); !ok || getter.getTimezoneMapper() == nil {
				setter.setTimezoneMapper(cb.timezoneMapper)
			}
		}
	}
	cb.Components = append(cb.Components, c)
}

func (cb *ComponentBase) serializeThis(writer io.Writer, componentType ComponentType, serialConfig *SerializationConfiguration) error {
	if _, err := io.WriteString(writer, "BEGIN:"+string(componentType)+serialConfig.NewLine); err != nil {
		return err
	}
	for _, p := range cb.Properties {
		err := p.SerializeTo(writer, serialConfig)
		if err != nil {
			return err
		}
	}
	for _, c := range cb.Components {
		err := c.SerializeTo(writer, serialConfig)
		if err != nil {
			return err
		}
	}
	_, err := io.WriteString(writer, "END:"+string(componentType)+serialConfig.NewLine)
	return err
}

// NewComponent initializes component storage with the supplied UID.
// It does not add DTSTAMP or otherwise guarantee a valid RFC 5545 component.
func NewComponent(uniqueId string) ComponentBase {
	return ComponentBase{
		Properties: []IANAProperty{
			{BaseProperty{IANAToken: string(ComponentPropertyUniqueId), Value: uniqueId}},
		},
	}
}

// GetProperty returns the first exact token match, or the first ASCII
// case-insensitive match if no exact match exists, or nil. Use GetProperties
// for repeated properties. ComponentProperty cardinality helpers are incomplete.
func (cb *ComponentBase) GetProperty(componentProperty ComponentProperty) *IANAProperty {
	return cb.GetPropertyWithOptions(componentProperty)
}

// GetPropertyWithOptions returns the first matching property using an optional
// IdentifierMatcher (defaulting to exact match first, then ASCII case-insensitive).
func (cb *ComponentBase) GetPropertyWithOptions(componentProperty ComponentProperty, opts ...any) *IANAProperty {
	var matcher IdentifierMatcher
	for _, opt := range opts {
		switch v := opt.(type) {
		case IdentifierMatcher:
			matcher = v
		case func(string, string) bool:
			matcher = IdentifierMatcher(v)
		}
	}
	target := string(componentProperty)
	if matcher != nil {
		for i := range cb.Properties {
			if matcher(cb.Properties[i].IANAToken, target) {
				return &cb.Properties[i]
			}
		}
		return nil
	}
	for i := range cb.Properties {
		if cb.Properties[i].IANAToken == target {
			return &cb.Properties[i]
		}
	}
	for i := range cb.Properties {
		if componentProperty.Matches(cb.Properties[i].IANAToken) {
			return &cb.Properties[i]
		}
	}
	return nil
}

// GetProperties returns all ASCII case-insensitive token matches in storage order.
// ComponentProperty.Singular and Multiple describe a subset of RFC rules.
func (cb *ComponentBase) GetProperties(componentProperty ComponentProperty) []*IANAProperty {
	return cb.GetPropertiesWithOptions(componentProperty)
}

// GetPropertiesWithOptions returns all matching properties using an optional
// IdentifierMatcher (defaulting to ASCIIIdentifierMatch).
func (cb *ComponentBase) GetPropertiesWithOptions(componentProperty ComponentProperty, opts ...any) []*IANAProperty {
	matcher := ASCIIIdentifierMatch
	for _, opt := range opts {
		switch v := opt.(type) {
		case IdentifierMatcher:
			if v != nil {
				matcher = v
			}
		case func(string, string) bool:
			if v != nil {
				matcher = IdentifierMatcher(v)
			}
		}
	}
	target := string(componentProperty)
	var result []*IANAProperty
	for i := range cb.Properties {
		if matcher(cb.Properties[i].IANAToken, target) {
			result = append(result, &cb.Properties[i])
		}
	}
	return result
}

// HasProperty returns true if a matching component property is in the component.
func (cb *ComponentBase) HasProperty(componentProperty ComponentProperty) bool {
	return cb.GetProperty(componentProperty) != nil
}

// SetProperty replaces the first exact match (or first ASCII case-insensitive
// match, preserving its existing IANAToken spelling) for the property, otherwise
// adds it. Existing parameters on the matched property are replaced.
func (cb *ComponentBase) SetProperty(property ComponentProperty, value string, params ...PropertyParameter) {
	cb.setPropertyWithOptions(property, value, nil, false, false, params)
}

// SetPropertyWithOptions updates or adds a component property with optional
// IdentifierMatcher, PropertyParameter, PreserveParametersOption, and
// MergeParametersOption arguments.
func (cb *ComponentBase) SetPropertyWithOptions(property ComponentProperty, value string, opts ...any) error {
	var matcher IdentifierMatcher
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
			matcher = v
		case func(string, string) bool:
			matcher = IdentifierMatcher(v)
		case PreserveParametersOption:
			preserve = bool(v)
		case MergeParametersOption:
			merge = bool(v)
		default:
			return fmt.Errorf("%w %d: %T", ErrInvalidOpArg, i, opt)
		}
	}
	cb.setPropertyWithOptions(property, value, matcher, preserve, merge, params)
	return nil
}

func (cb *ComponentBase) setPropertyWithOptions(property ComponentProperty, value string, matcher IdentifierMatcher, preserve bool, merge bool, params []PropertyParameter) {
	target := string(property)
	idx := -1
	if matcher != nil {
		for i := range cb.Properties {
			if matcher(cb.Properties[i].IANAToken, target) {
				idx = i
				break
			}
		}
	} else {
		for i := range cb.Properties {
			if cb.Properties[i].IANAToken == target {
				idx = i
				break
			}
		}
		if idx < 0 {
			for i := range cb.Properties {
				if property.Matches(cb.Properties[i].IANAToken) {
					idx = i
					break
				}
			}
		}
	}
	if idx >= 0 {
		cb.Properties[idx].Value = value
		cb.Properties[idx].ICalParameters = applyPropertyParameters(cb.Properties[idx].ICalParameters, params, preserve, merge)
		return
	}
	cb.AddProperty(property, value, params...)
}

// ReplaceProperty replaces all matches of the particular property you're setting, otherwise adds it. Returns a slice
// of removed properties. Please consider using:
// ComponentProperty.Singular/ComponentProperty.Multiple to determine if AddProperty, SetProperty or ReplaceProperty is
// more appropriate.
func (cb *ComponentBase) ReplaceProperty(property ComponentProperty, value string, params ...PropertyParameter) []IANAProperty {
	removed := cb.RemoveProperty(property)
	cb.AddProperty(property, value, params...)
	return removed
}

// AddProperty appends a property
func (cb *ComponentBase) AddProperty(property ComponentProperty, value string, params ...PropertyParameter) {
	r := IANAProperty{
		BaseProperty{
			IANAToken:      string(property),
			Value:          value,
			ICalParameters: map[string][]string{},
		},
	}
	for _, p := range params {
		if p == nil {
			continue
		}
		k, v := p.KeyValue()
		r.ICalParameters[k] = v
	}
	cb.Properties = append(cb.Properties, r)
}

// RemoveProperty removes from the component all properties matching removeProp
// (ASCII case-insensitively), returning a slice of removed entities.
func (cb *ComponentBase) RemoveProperty(removeProp ComponentProperty) []IANAProperty {
	return cb.RemovePropertyByFunc(removeProp, func(IANAProperty) bool {
		return true
	})
}

// RemovePropertyWithOptions removes matching properties using optional
// IdentifierMatcher (defaulting to ASCIIIdentifierMatch) and filter predicates.
func (cb *ComponentBase) RemovePropertyWithOptions(removeProp ComponentProperty, opts ...any) ([]IANAProperty, error) {
	matcher := ASCIIIdentifierMatch
	var predicate func(IANAProperty) bool
	for i, opt := range opts {
		switch v := opt.(type) {
		case nil:
			continue
		case IdentifierMatcher:
			if v != nil {
				matcher = v
			}
		case func(string, string) bool:
			if v != nil {
				matcher = IdentifierMatcher(v)
			}
		case func(IANAProperty) bool:
			predicate = v
		default:
			return nil, fmt.Errorf("%w %d: %T", ErrInvalidOpArg, i, opt)
		}
	}
	target := string(removeProp)
	var keptProperties []IANAProperty
	var removedProperties []IANAProperty
	for i := range cb.Properties {
		matches := matcher(cb.Properties[i].IANAToken, target)
		if !matches || (predicate != nil && !predicate(cb.Properties[i])) {
			keptProperties = append(keptProperties, cb.Properties[i])
		} else {
			removedProperties = append(removedProperties, cb.Properties[i])
		}
	}
	cb.Properties = keptProperties
	return removedProperties, nil
}

// RemovePropertyByValue removes properties matching the given type and value.
// It returns a slice of the removed properties.
func (cb *ComponentBase) RemovePropertyByValue(removeProp ComponentProperty, value string) []IANAProperty {
	return cb.RemovePropertyByFunc(removeProp, func(p IANAProperty) bool {
		return p.Value == value
	})
}

// RemovePropertyByFunc removes from the component all properties that match
// removeProp (ASCII case-insensitively) and for which remove returns true.
func (cb *ComponentBase) RemovePropertyByFunc(removeProp ComponentProperty, remove func(p IANAProperty) bool) []IANAProperty {
	var keptProperties []IANAProperty
	var removedProperties []IANAProperty
	for i := range cb.Properties {
		if !removeProp.Matches(cb.Properties[i].IANAToken) || !remove(cb.Properties[i]) {
			keptProperties = append(keptProperties, cb.Properties[i])
		} else {
			removedProperties = append(removedProperties, cb.Properties[i])
		}
	}
	cb.Properties = keptProperties
	return removedProperties
}

// The following layout constants format DATE and DATE-TIME values according to
// RFC 5545 section 3.3.
const (
	// icalTimestampFormatUtc is the layout for DATE-TIME in UTC.
	icalTimestampFormatUtc = "20060102T150405Z"
	// icalTimestampFormatLocal is the layout for DATE-TIME without timezone.
	icalTimestampFormatLocal = "20060102T150405"
	// icalDateFormatUtc is the layout for DATE in UTC.
	icalDateFormatUtc = "20060102Z"
	// icalDateFormatLocal is the layout for DATE in local time.
	icalDateFormatLocal = "20060102"
)

var timeStampVariations = regexp.MustCompile("^([0-9]{8})?([TZ])?([0-9]{6})?(Z)?$")

func (cb *ComponentBase) SetCreatedTime(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyCreated, t.UTC().Format(icalTimestampFormatUtc), params...)
}

func (cb *ComponentBase) SetDtStampTime(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyDtstamp, t.UTC().Format(icalTimestampFormatUtc), params...)
}

func (cb *ComponentBase) SetModifiedAt(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyLastModified, t.UTC().Format(icalTimestampFormatUtc), params...)
}

func (cb *ComponentBase) SetSequence(seq int, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertySequence, strconv.Itoa(seq), params...)
}

func (cb *ComponentBase) SetStartAt(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyDtStart, t.UTC().Format(icalTimestampFormatUtc), params...)
}

func (cb *ComponentBase) SetAllDayStartAt(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(
		ComponentPropertyDtStart,
		t.Format(icalDateFormatLocal),
		append(params, WithValue(string(ValueDataTypeDate)))...,
	)
}

func (cb *ComponentBase) SetEndAt(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyDtEnd, t.UTC().Format(icalTimestampFormatUtc), params...)
}

func (cb *ComponentBase) SetAllDayEndAt(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(
		ComponentPropertyDtEnd,
		t.Format(icalDateFormatLocal),
		append(params, WithValue(string(ValueDataTypeDate)))...,
	)
}

// SetDuration adjusts DTEND using DTSTART when available, otherwise adjusts
// DTSTART using DTEND. It does not write DURATION. An error is returned when
// neither boundary can be read. Use explicit properties for RFC 5545 DURATION.
func (cb *ComponentBase) SetDuration(d time.Duration) error {
	startProp := cb.GetProperty(ComponentPropertyDtStart)
	if startProp != nil {
		t, err := cb.GetStartAt()
		if err == nil {
			v, _ := startProp.parameterValue(ParameterValue)
			if equalASCIIToken(v, string(ValueDataTypeDate)) {
				cb.SetAllDayEndAt(t.Add(d))
			} else {
				cb.SetEndAt(t.Add(d))
			}
			return nil
		}
	}
	endProp := cb.GetProperty(ComponentPropertyDtEnd)
	if endProp != nil {
		t, err := cb.GetEndAt()
		if err == nil {
			v, _ := endProp.parameterValue(ParameterValue)
			if equalASCIIToken(v, string(ValueDataTypeDate)) {
				cb.SetAllDayStartAt(t.Add(-d))
			} else {
				cb.SetStartAt(t.Add(-d))
			}
			return nil
		}
	}
	return errors.New("start or end not yet defined")
}

// GetEndAt gets the date and time that the component finishes at, must not be an all day event.
// Warning: by default uses "Local" timezone -- To overwrite it, supply the desired timezone as one of the optional arguments. Ie, GetEndAt(time.UTC)
// If you have a property that specifies a timezone then that is used instead.
func (cb *ComponentBase) GetEndAt(ops ...any) (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyDtEnd, false, ops...)
}

// getTimeProp extracts a date and (optionally if not expectAllDay) time from the specified property.
// Warning: by default uses "Local" timezone -- To overwrite it, supply the desired timezone as one of the optional arguments. Ie, getTimeProp(..., time.UTC)
// If you have a property that specifies a timezone then that is used instead.
func (cb *ComponentBase) getTimeProp(componentProperty ComponentProperty, expectAllDay bool, ops ...any) (time.Time, error) {
	fallBackTimezone := time.Local
	for opi, op := range ops {
		switch op := op.(type) {
		case time.Location:
			fallBackTimezone = &op
		case *time.Location:
			fallBackTimezone = op
		default:
			return time.Time{}, fmt.Errorf("%w: option %d: %s", ErrorUnsupportedOptionalArgument, opi, reflect.TypeOf(op))
		}
	}
	timeProp := cb.GetProperty(componentProperty)
	if timeProp == nil {
		return time.Time{}, fmt.Errorf("%w: %s", ErrPropertyNotFound, componentProperty)
	}

	if cb.timezoneMapper != nil {
		return parseTimeValue(timeProp.Value, timeProp.ICalParameters, expectAllDay, fallBackTimezone, cb.timezoneMapper)
	}
	return parseTimeValue(timeProp.Value, timeProp.ICalParameters, expectAllDay, fallBackTimezone)
}

// parseTimeValue parses a single iCal time value string with the given parameters.
// This is the core time parsing logic shared by getTimeProp and multi-value time getters.
func parseTimeValue(timeVal string, params map[string][]string, expectAllDay bool, fallBackTimezone *time.Location, ops ...any) (time.Time, error) {
	matched := timeStampVariations.FindStringSubmatch(timeVal)
	if matched == nil {
		return time.Time{}, fmt.Errorf("%w, got '%s'", ErrTimeValueNotMatched, timeVal)
	}
	tOrZGrp := matched[2]
	zGrp := matched[4]
	grp1len := len(matched[1])
	grp3len := len(matched[3])

	tzId, tzIdOk, tzLookupErr := lookupParameterValues(params, ParameterTzid, AmbiguityPreferCanonical, nil)
	if tzLookupErr != nil {
		return time.Time{}, ErrExpectedOneTZID
	}
	var propLoc *time.Location
	if tzIdOk {
		if len(tzId) != 1 {
			return time.Time{}, ErrExpectedOneTZID
		}
		var tzErr error
		propLoc, tzErr = resolveTimezone(tzId[0], ops...)
		if tzErr != nil {
			return time.Time{}, tzErr
		}
	}
	dateStr := matched[1]

	if expectAllDay {
		if grp1len > 0 {
			if tOrZGrp == "Z" || zGrp == "Z" {
				return time.ParseInLocation(icalDateFormatUtc, dateStr+"Z", time.UTC)
			} else {
				if propLoc == nil {
					return time.ParseInLocation(icalDateFormatLocal, dateStr, fallBackTimezone)
				} else {
					return time.ParseInLocation(icalDateFormatLocal, dateStr, propLoc)
				}
			}
		}

		return time.Time{}, fmt.Errorf("%w, got '%s'", ErrTimeValueMatchedButUnsupportedAllDayTimeStamp, timeVal)
	}

	switch {
	case grp1len > 0 && grp3len > 0 && tOrZGrp == "T" && zGrp == "Z":
		return time.ParseInLocation(icalTimestampFormatUtc, timeVal, time.UTC)
	case grp1len > 0 && grp3len > 0 && tOrZGrp == "T" && zGrp == "":
		if propLoc == nil {
			return time.ParseInLocation(icalTimestampFormatLocal, timeVal, fallBackTimezone)
		} else {
			return time.ParseInLocation(icalTimestampFormatLocal, timeVal, propLoc)
		}
	case grp1len > 0 && grp3len == 0 && tOrZGrp == "Z" && zGrp == "":
		return time.ParseInLocation(icalDateFormatUtc, dateStr+"Z", time.UTC)
	case grp1len > 0 && grp3len == 0 && tOrZGrp == "" && zGrp == "":
		if propLoc == nil {
			return time.ParseInLocation(icalDateFormatLocal, dateStr, fallBackTimezone)
		} else {
			return time.ParseInLocation(icalDateFormatLocal, dateStr, propLoc)
		}
	}

	return time.Time{}, fmt.Errorf("%w, got '%s'", ErrTimeValueMatchedButNotSupported, timeVal)
}

// GetStartAt Gets the time an event starts at, must not be an all day event
// Warning: by default uses "Local" timezone -- To overwrite it, supply the desired timezone as one of the optional arguments. Ie, GetStartAt(time.UTC)
// If you have a property that specifies a timezone then that is used instead.
func (cb *ComponentBase) GetStartAt(ops ...any) (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyDtStart, false, ops...)
}

// GetAllDayStartAt gets the start date (in time.Time) of an all day event. Must not have a "time" associated with it.
// Warning: by default uses "Local" timezone -- To overwrite it, supply the desired timezone as one of the optional arguments. Ie, GetAllDayStartAt(time.UTC)
// If you have a property that specifies a timezone then that is used instead.
func (cb *ComponentBase) GetAllDayStartAt(ops ...any) (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyDtStart, true, ops...)
}

// GetLastModifiedAt parses and returns the last modified date and time in time.Time format.
// Warning: by default uses "Local" timezone -- To overwrite it, supply the desired timezone as one of the optional arguments. Ie, GetLastModifiedAt(time.UTC)
// If you have a property that specifies a timezone then that is used instead.
func (cb *ComponentBase) GetLastModifiedAt(ops ...any) (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyLastModified, false, ops...)
}

// GetDtStampTime gets the Dtstamp time date in time.Time format for a property
// Warning: by default uses "Local" timezone -- To overwrite it, supply the desired timezone as one of the optional arguments. Ie, GetDtStampTime(time.UTC)
// If you have a property that specifies a timezone then that is used instead.
func (cb *ComponentBase) GetDtStampTime(ops ...any) (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyDtstamp, false, ops...)
}

// GetRRules returns all RRULE properties parsed into RecurrenceRule structs.
func (cb *ComponentBase) GetRRules() ([]*RecurrenceRule, error) {
	return cb.getRecurrenceRules(ComponentPropertyRrule)
}

// GetExRules returns all EXRULE properties parsed into RecurrenceRule structs.
func (cb *ComponentBase) GetExRules() ([]*RecurrenceRule, error) {
	return cb.getRecurrenceRules(ComponentPropertyExrule)
}

func (cb *ComponentBase) getRecurrenceRules(prop ComponentProperty) ([]*RecurrenceRule, error) {
	props := cb.GetProperties(prop)
	if len(props) == 0 {
		return nil, nil
	}
	rules := make([]*RecurrenceRule, 0, len(props))
	for _, p := range props {
		r, err := ParseRecurrenceRule(p.Value)
		if err != nil {
			return nil, fmt.Errorf("parsing %s: %w", prop, err)
		}
		rules = append(rules, r)
	}
	return rules, nil
}

// GetRDates returns all RDATE times, handling both comma-separated values
// within a single property and multiple RDATE properties.
func (cb *ComponentBase) GetRDates() ([]time.Time, error) {
	return cb.getMultiTimeProp(ComponentPropertyRdate)
}

// GetExDates returns all EXDATE times, handling both comma-separated values
// within a single property and multiple EXDATE properties.
func (cb *ComponentBase) GetExDates() ([]time.Time, error) {
	return cb.getMultiTimeProp(ComponentPropertyExdate)
}

// GetRecurrenceID returns the RECURRENCE-ID property as a time.Time.
func (cb *ComponentBase) GetRecurrenceID() (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyRecurrenceId, false)
}

func (cb *ComponentBase) getMultiTimeProp(prop ComponentProperty) ([]time.Time, error) {
	props := cb.GetProperties(prop)
	if len(props) == 0 {
		return nil, nil
	}
	var times []time.Time
	for _, p := range props {
		values := strings.Split(p.Value, ",")
		// Check if VALUE=DATE is explicitly set in parameters
		isDateOnly := p.parameterHasValue(ParameterValue, string(ValueDataTypeDate))
		for _, v := range values {
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			var ops []any
			if cb.timezoneMapper != nil {
				ops = append(ops, cb.timezoneMapper)
			}
			t, err := parseTimeValue(v, p.ICalParameters, isDateOnly, time.Local, ops...)
			if err != nil {
				return nil, fmt.Errorf("parsing %s value %q: %w", prop, v, err)
			}
			times = append(times, t)
		}
	}
	return times, nil
}

func (cb *ComponentBase) SetSummary(s string, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertySummary, s, params...)
}

func (cb *ComponentBase) SetStatus(s ObjectStatus, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyStatus, string(s), params...)
}

// SetDescription updates the DESCRIPTION property on the component.
// RFC 5545 section 3.8.1.5 explains this text supplies descriptive
// information that calendar clients typically display to the user.
func (cb *ComponentBase) SetDescription(s string, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyDescription, s, params...)
}

// SetLocation stores the LOCATION property (RFC 5545 section 3.8.1.7)
// describing where the event will take place.
func (cb *ComponentBase) SetLocation(s string, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyLocation, s, params...)
}

func (cb *ComponentBase) setGeo(lat interface{}, lng interface{}, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyGeo, fmt.Sprintf("%v;%v", lat, lng), params...)
}

type GeoType interface {
	~float32 | ~float64 | ~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~string
}

type SetPropertyOwner interface {
	SetProperty(property ComponentProperty, value string, params ...PropertyParameter)
}

func SetGeo[T GeoType](c SetPropertyOwner, lat T, lng T, params ...PropertyParameter) {
	c.SetProperty(ComponentPropertyGeo, fmt.Sprintf("%v;%v", lat, lng), params...)
}

// SetURL sets the URL property as defined in RFC 5545 section 3.8.4.6.
// The URL points to additional information about the component.
func (cb *ComponentBase) SetURL(s string, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyUrl, s, params...)
}

func hasMailtoPrefix(s string) bool {
	return len(s) >= len("mailto:") && strings.EqualFold(s[:len("mailto:")], "mailto:")
}

// SetOrganizer sets the ORGANIZER property (RFC 5545 section 3.8.4.3)
// to the specified calendar address. The address is prefixed with
// "mailto:" if not already present.
func (cb *ComponentBase) SetOrganizer(s string, params ...PropertyParameter) {
	if !hasMailtoPrefix(s) {
		s = "mailto:" + s
	}
	cb.SetProperty(ComponentPropertyOrganizer, s, params...)
}

// SetColor stores the COLOR property (RFC 7986 section 5.9). Use a CSS3
// colour name for standard interoperability; the setter does not validate it.
func (cb *ComponentBase) SetColor(s string, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyColor, s, params...)
}

// SetClass sets the CLASS property controlling access to the
// component as described in RFC 5545 section 3.8.1.3.
func (cb *ComponentBase) SetClass(c Classification, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyClass, string(c), params...)
}

func (cb *ComponentBase) setPriority(p int, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyPriority, strconv.Itoa(p), params...)
}

func (cb *ComponentBase) setResources(r string, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyResources, ToText(r), params...)
}

// AddAttendee appends an ATTENDEE property (RFC 5545 section 3.8.4.1)
// identifying a participant of the event.
func (cb *ComponentBase) AddAttendee(s string, params ...PropertyParameter) {
	if !hasMailtoPrefix(s) {
		s = "mailto:" + s
	}
	cb.AddProperty(ComponentPropertyAttendee, s, params...)
}

// AddExdate adds an EXDATE property (RFC 5545 section 3.8.5.1)
// excluding the specified recurrence date.
func (cb *ComponentBase) AddExdate(s string, params ...PropertyParameter) {
	cb.AddProperty(ComponentPropertyExdate, s, params...)
}

// AddExrule appends the deprecated EXRULE property. It remains for
// backward compatibility with RFC 2445 calendars.
func (cb *ComponentBase) AddExrule(s string, params ...PropertyParameter) {
	cb.AddProperty(ComponentPropertyExrule, s, params...)
}

// AddRdate appends an RDATE property containing an additional
// recurrence date (RFC 5545 section 3.8.5.2).
func (cb *ComponentBase) AddRdate(s string, params ...PropertyParameter) {
	cb.AddProperty(ComponentPropertyRdate, s, params...)
}

// AddRrule appends an RRULE property (RFC 5545 section 3.8.5.3)
// defining the recurrence rule for the component.
func (cb *ComponentBase) AddRrule(s string, params ...PropertyParameter) {
	cb.AddProperty(ComponentPropertyRrule, s, params...)
}

// AddAttachment appends an ATTACH property (RFC 5545 section 3.8.1.1).
// Use AddAttachmentURL or AddAttachmentBinary for convenience.
func (cb *ComponentBase) AddAttachment(s string, params ...PropertyParameter) {
	cb.AddProperty(ComponentPropertyAttach, s, params...)
}

// AddAttachmentURL is a helper that records an attachment by URL with
// its associated MIME type.
func (cb *ComponentBase) AddAttachmentURL(uri string, contentType string) {
	cb.AddAttachment(uri, WithFmtType(contentType))
}

// AddAttachmentBinary attaches raw binary data to the component. The
// data is base64 encoded and stored in an ATTACH property.
func (cb *ComponentBase) AddAttachmentBinary(binary []byte, contentType string) {
	cb.AddAttachment(base64.StdEncoding.EncodeToString(binary),
		WithFmtType(contentType), WithEncoding("base64"), WithValue("binary"),
	)
}

// AddComment appends a COMMENT property (RFC 5545 section 3.8.1.4).
func (cb *ComponentBase) AddComment(s string, params ...PropertyParameter) {
	cb.AddProperty(ComponentPropertyComment, s, params...)
}

// AddCategory adds a single category, escaping any literal commas. CATEGORIES
// may be repeated (RFC 5545 section 3.8.1.2).
func (cb *ComponentBase) AddCategory(s string, params ...PropertyParameter) {
	cb.AddProperty(ComponentPropertyCategories, ToText(s), params...)
}

type Attendee struct {
	IANAProperty
}

func (p *Attendee) Email() string {
	if hasMailtoPrefix(p.Value) {
		return p.Value[len("mailto:"):]
	}
	return p.Value
}

func (p *Attendee) ParticipationStatus() ParticipationStatus {
	return ParticipationStatus(p.getPropertyFirst(ParameterParticipationStatus))
}

func (p *Attendee) getPropertyFirst(parameter Parameter) string {
	vs := p.getProperty(parameter)
	if len(vs) > 0 {
		return vs[0]
	}
	return ""
}

func (p *Attendee) getProperty(parameter Parameter) []string {
	vs, ok, err := lookupParameterValues(p.ICalParameters, parameter, AmbiguityPreferCanonical, nil)
	if err != nil || !ok {
		return nil
	}
	return vs
}

func (cb *ComponentBase) Attendees() []*Attendee {
	var r []*Attendee
	for i := range cb.Properties {
		if ComponentPropertyAttendee.Matches(cb.Properties[i].IANAToken) {
			a := &Attendee{
				cb.Properties[i],
			}
			r = append(r, a)
		}
	}
	return r
}

func (cb *ComponentBase) Id() string {
	p := cb.GetProperty(ComponentPropertyUniqueId)
	if p != nil {
		return FromText(p.Value)
	}
	return ""
}

func (cb *ComponentBase) addAlarm() *VAlarm {
	a := &VAlarm{
		ComponentBase: ComponentBase{timezoneMapper: cb.timezoneMapper},
	}
	cb.Components = append(cb.Components, a)
	return a
}

func (cb *ComponentBase) addVAlarm(a *VAlarm) {
	if a != nil && cb.timezoneMapper != nil {
		a.setTimezoneMapper(cb.timezoneMapper)
	}
	cb.Components = append(cb.Components, a)
}

func (cb *ComponentBase) alarms() []*VAlarm {
	var r []*VAlarm
	for i := range cb.Components {
		switch alarm := cb.Components[i].(type) {
		case *VAlarm:
			r = append(r, alarm)
		}
	}
	return r
}

type VEvent struct {
	ComponentBase
}

func (event *VEvent) SerializeTo(w io.Writer, serialConfig *SerializationConfiguration) error {
	return event.serializeThis(w, ComponentVEvent, serialConfig)
}

func (event *VEvent) Serialize(serialConfig *SerializationConfiguration) string {
	s, _ := event.serialize(serialConfig)
	return s
}

func (event *VEvent) serialize(serialConfig *SerializationConfiguration) (string, error) {
	b := &strings.Builder{}
	err := event.serializeThis(b, ComponentVEvent, serialConfig)
	return b.String(), err
}

func NewEvent(uniqueId string) *VEvent {
	e := &VEvent{
		NewComponent(uniqueId),
	}
	return e
}

func (event *VEvent) SetEndAt(t time.Time, props ...PropertyParameter) {
	event.SetProperty(ComponentPropertyDtEnd, t.UTC().Format(icalTimestampFormatUtc), props...)
}

func (event *VEvent) SetLastModifiedAt(t time.Time, props ...PropertyParameter) {
	event.SetProperty(ComponentPropertyLastModified, t.UTC().Format(icalTimestampFormatUtc), props...)
}

// SetGeo records the geographic position of the event. Latitude and longitude
// may be provided as any numeric type. Values are formatted using fmt.Sprintf
// and stored in the GEO property (RFC 5545 section 3.8.1.6).
func (event *VEvent) SetGeo(lat interface{}, lng interface{}, params ...PropertyParameter) {
	event.setGeo(lat, lng, params...)
}

func (event *VEvent) SetPriority(p int, params ...PropertyParameter) {
	event.setPriority(p, params...)
}

func (event *VEvent) SetResources(r string, params ...PropertyParameter) {
	event.setResources(r, params...)
}

func (event *VEvent) AddAlarm() *VAlarm {
	return event.addAlarm()
}

func (event *VEvent) AddVAlarm(a *VAlarm) {
	event.addVAlarm(a)
}

func (event *VEvent) Alarms() []*VAlarm {
	return event.alarms()
}

// GetAllDayEndAt gets the end date (in time.Time) of an all day event. Must not have a "time" associated with it.
// Warning: by default uses "Local" timezone -- To overwrite it, supply the desired timezone as one of the optional arguments. Ie, GetAllDayEndAt(time.UTC)
// If you have a property that specifies a timezone then that is used instead.
func (event *VEvent) GetAllDayEndAt(ops ...any) (time.Time, error) {
	return event.getTimeProp(ComponentPropertyDtEnd, true, ops...)
}

type TimeTransparency string

// TimeTransparency enumerates values for the TRANSP property (RFC 5545 section 3.8.2.7).
const (
	// TransparencyOpaque marks busy time that blocks availability.
	TransparencyOpaque TimeTransparency = "OPAQUE" // default
	// TransparencyTransparent marks busy time that does not block availability.
	TransparencyTransparent TimeTransparency = "TRANSPARENT"
)

func (event *VEvent) SetTimeTransparency(v TimeTransparency, params ...PropertyParameter) {
	event.SetProperty(ComponentPropertyTransp, string(v), params...)
}

type VTodo struct {
	ComponentBase
}

func (todo *VTodo) SerializeTo(w io.Writer, serialConfig *SerializationConfiguration) error {
	return todo.serializeThis(w, ComponentVTodo, serialConfig)
}

func (todo *VTodo) Serialize(serialConfig *SerializationConfiguration) string {
	s, _ := todo.serialize(serialConfig)
	return s
}

func (todo *VTodo) serialize(serialConfig *SerializationConfiguration) (string, error) {
	b := &strings.Builder{}
	err := todo.serializeThis(b, ComponentVTodo, serialConfig)
	if err != nil {
		return "", err
	}
	return b.String(), nil
}

func NewTodo(uniqueId string) *VTodo {
	e := &VTodo{
		NewComponent(uniqueId),
	}
	return e
}

func (cal *Calendar) AddTodo(id string) *VTodo {
	e := NewTodo(id)
	cal.addComponent(e)
	return e
}

func (cal *Calendar) AddVTodo(e *VTodo) {
	cal.addComponent(e)
}

func (cal *Calendar) Todos() []*VTodo {
	var r []*VTodo
	for i := range cal.Components {
		switch todo := cal.Components[i].(type) {
		case *VTodo:
			r = append(r, todo)
		}
	}
	return r
}

func (todo *VTodo) SetCompletedAt(t time.Time, params ...PropertyParameter) {
	todo.SetProperty(ComponentPropertyCompleted, t.UTC().Format(icalTimestampFormatUtc), params...)
}

func (todo *VTodo) SetAllDayCompletedAt(t time.Time, params ...PropertyParameter) {
	params = append(params, WithValue(string(ValueDataTypeDate)))
	todo.SetProperty(ComponentPropertyCompleted, t.Format(icalDateFormatLocal), params...)
}

func (todo *VTodo) SetDueAt(t time.Time, params ...PropertyParameter) {
	todo.SetProperty(ComponentPropertyDue, t.UTC().Format(icalTimestampFormatUtc), params...)
}

func (todo *VTodo) SetAllDayDueAt(t time.Time, params ...PropertyParameter) {
	params = append(params, WithValue(string(ValueDataTypeDate)))
	todo.SetProperty(ComponentPropertyDue, t.Format(icalDateFormatLocal), params...)
}

func (todo *VTodo) SetPercentComplete(p int, params ...PropertyParameter) {
	todo.SetProperty(ComponentPropertyPercentComplete, strconv.Itoa(p), params...)
}

// SetGeo sets the geo property
func (todo *VTodo) SetGeo(lat interface{}, lng interface{}, params ...PropertyParameter) {
	todo.setGeo(lat, lng, params...)
}

func (todo *VTodo) SetPriority(p int, params ...PropertyParameter) {
	todo.setPriority(p, params...)
}

func (todo *VTodo) SetResources(r string, params ...PropertyParameter) {
	todo.setResources(r, params...)
}

// SetDuration adjusts DUE from DTSTART, or DTSTART from DUE, on a VTODO.
// It does not write DURATION and returns an error if neither boundary is usable.
func (todo *VTodo) SetDuration(d time.Duration) error {
	t, err := todo.GetStartAt()
	if err == nil {
		todo.SetDueAt(t.Add(d))
		return nil
	} else {
		t, err = todo.GetDueAt()
		if err == nil {
			todo.SetStartAt(t.Add(-d))
			return nil
		}
	}
	return errors.New("start or end not yet defined")
}

func (todo *VTodo) AddAlarm() *VAlarm {
	return todo.addAlarm()
}

func (todo *VTodo) AddVAlarm(a *VAlarm) {
	todo.addVAlarm(a)
}

func (todo *VTodo) Alarms() []*VAlarm {
	return todo.alarms()
}

// GetDueAt parses and returns the date and time of a due date for a todo
// Warning: by default uses "Local" timezone -- To overwrite it, supply the desired timezone as one of the optional arguments. Ie, GetDueAt(time.UTC)
// If you have a property that specifies a timezone then that is used instead.
func (todo *VTodo) GetDueAt(ops ...any) (time.Time, error) {
	return todo.getTimeProp(ComponentPropertyDue, false, ops...)
}

// GetAllDayDueAt gets the due date (in time.Time) of an vtodo. Must not have a "time" associated with it.
// Warning: by default uses "Local" timezone -- To overwrite it, supply the desired timezone as one of the optional arguments. Ie, GetAllDayDueAt(time.UTC)
// If you have a property that specifies a timezone then that is used instead.
func (todo *VTodo) GetAllDayDueAt(ops ...any) (time.Time, error) {
	return todo.getTimeProp(ComponentPropertyDue, true, ops...)
}

type VJournal struct {
	ComponentBase
}

func (journal *VJournal) SerializeTo(w io.Writer, serialConfig *SerializationConfiguration) error {
	return journal.serializeThis(w, ComponentVJournal, serialConfig)
}

func (journal *VJournal) Serialize(serialConfig *SerializationConfiguration) string {
	s, _ := journal.serialize(serialConfig)
	return s
}

func (journal *VJournal) serialize(serialConfig *SerializationConfiguration) (string, error) {
	b := &strings.Builder{}
	err := journal.serializeThis(b, ComponentVJournal, serialConfig)
	if err != nil {
		return "", err
	}
	return b.String(), nil
}

func NewJournal(uniqueId string) *VJournal {
	e := &VJournal{
		NewComponent(uniqueId),
	}
	return e
}

func (cal *Calendar) AddJournal(id string) *VJournal {
	e := NewJournal(id)
	cal.addComponent(e)
	return e
}

func (cal *Calendar) AddVJournal(e *VJournal) {
	cal.addComponent(e)
}

func (cal *Calendar) Journals() []*VJournal {
	var r []*VJournal
	for i := range cal.Components {
		switch journal := cal.Components[i].(type) {
		case *VJournal:
			r = append(r, journal)
		}
	}
	return r
}

type VBusy struct {
	ComponentBase
}

func (busy *VBusy) Serialize(serialConfig *SerializationConfiguration) string {
	s, _ := busy.serialize(serialConfig)
	return s
}

func (busy *VBusy) serialize(serialConfig *SerializationConfiguration) (string, error) {
	b := &strings.Builder{}
	err := busy.serializeThis(b, ComponentVFreeBusy, serialConfig)
	if err != nil {
		return "", err
	}
	return b.String(), nil
}

func (busy *VBusy) SerializeTo(w io.Writer, serialConfig *SerializationConfiguration) error {
	return busy.serializeThis(w, ComponentVFreeBusy, serialConfig)
}

func NewBusy(uniqueId string) *VBusy {
	e := &VBusy{
		NewComponent(uniqueId),
	}
	return e
}

func (cal *Calendar) AddBusy(id string) *VBusy {
	e := NewBusy(id)
	cal.addComponent(e)
	return e
}

func (cal *Calendar) AddVBusy(e *VBusy) {
	cal.addComponent(e)
}

func (cal *Calendar) Busys() []*VBusy {
	var r []*VBusy
	for i := range cal.Components {
		switch busy := cal.Components[i].(type) {
		case *VBusy:
			r = append(r, busy)
		}
	}
	return r
}

type VTimezone struct {
	ComponentBase
}

func (timezone *VTimezone) Serialize(serialConfig *SerializationConfiguration) string {
	s, _ := timezone.serialize(serialConfig)
	return s
}

func (timezone *VTimezone) serialize(serialConfig *SerializationConfiguration) (string, error) {
	b := &strings.Builder{}
	err := timezone.serializeThis(b, ComponentVTimezone, serialConfig)
	if err != nil {
		return "", err
	}
	return b.String(), nil
}

func (timezone *VTimezone) SerializeTo(w io.Writer, serialConfig *SerializationConfiguration) error {
	return timezone.serializeThis(w, ComponentVTimezone, serialConfig)
}

func (timezone *VTimezone) AddStandard() *Standard {
	e := NewStandard()
	timezone.addComponent(e)
	return e
}

func NewTimezone(tzId string) *VTimezone {
	e := &VTimezone{
		ComponentBase{
			Properties: []IANAProperty{
				{BaseProperty{IANAToken: string(ComponentPropertyTzid), Value: tzId}},
			},
		},
	}
	return e
}

func (cal *Calendar) AddTimezone(id string) *VTimezone {
	e := NewTimezone(id)
	cal.addComponent(e)
	return e
}

func (cal *Calendar) AddVTimezone(e *VTimezone) {
	cal.addComponent(e)
}

func (cal *Calendar) Timezones() []*VTimezone {
	var r []*VTimezone
	for i := range cal.Components {
		switch timezone := cal.Components[i].(type) {
		case *VTimezone:
			r = append(r, timezone)
		}
	}
	return r
}

type VAlarm struct {
	ComponentBase
}

func (c *VAlarm) Serialize(serialConfig *SerializationConfiguration) string {
	s, _ := c.serialize(serialConfig)
	return s
}

func (c *VAlarm) serialize(serialConfig *SerializationConfiguration) (string, error) {
	b := &strings.Builder{}
	err := c.serializeThis(b, ComponentVAlarm, serialConfig)
	if err != nil {
		return "", err
	}
	return b.String(), nil
}

func (c *VAlarm) SerializeTo(w io.Writer, serialConfig *SerializationConfiguration) error {
	return c.serializeThis(w, ComponentVAlarm, serialConfig)
}

// NewAlarm creates a new VALARM component.
// The string parameter is unused. RFC 5545 did not define UID for VALARM;
// RFC 9074 permits alarm UIDs, which this constructor does not set.
func NewAlarm(_ string) *VAlarm {
	e := &VAlarm{}
	return e
}

func (cal *Calendar) AddVAlarm(e *VAlarm) {
	cal.addComponent(e)
}

func (cal *Calendar) Alarms() []*VAlarm {
	var r []*VAlarm
	for i := range cal.Components {
		switch alarm := cal.Components[i].(type) {
		case *VAlarm:
			r = append(r, alarm)
		}
	}
	return r
}

func (c *VAlarm) SetAction(a Action, params ...PropertyParameter) {
	c.SetProperty(ComponentPropertyAction, string(a), params...)
}

func (c *VAlarm) SetTrigger(s string, params ...PropertyParameter) {
	c.SetProperty(ComponentPropertyTrigger, s, params...)
}

type Standard struct {
	ComponentBase
}

func NewStandard() *Standard {
	e := &Standard{
		ComponentBase{},
	}
	return e
}

func (standard *Standard) Serialize(serialConfig *SerializationConfiguration) string {
	s, _ := standard.serialize(serialConfig)
	return s
}

func (standard *Standard) serialize(serialConfig *SerializationConfiguration) (string, error) {
	b := &strings.Builder{}
	err := standard.serializeThis(b, ComponentStandard, serialConfig)
	if err != nil {
		return "", err
	}
	return b.String(), nil
}

func (standard *Standard) SerializeTo(w io.Writer, serialConfig *SerializationConfiguration) error {
	return standard.serializeThis(w, ComponentStandard, serialConfig)
}

type Daylight struct {
	ComponentBase
}

func (daylight *Daylight) Serialize(serialConfig *SerializationConfiguration) string {
	s, _ := daylight.serialize(serialConfig)
	return s
}

func (daylight *Daylight) serialize(serialConfig *SerializationConfiguration) (string, error) {
	b := &strings.Builder{}
	err := daylight.serializeThis(b, ComponentDaylight, serialConfig)
	if err != nil {
		return "", err
	}
	return b.String(), nil
}

func (daylight *Daylight) SerializeTo(w io.Writer, serialConfig *SerializationConfiguration) error {
	return daylight.serializeThis(w, ComponentDaylight, serialConfig)
}

type GeneralComponent struct {
	ComponentBase
	Token string
}

// DefaultUnknownComponentHandler preserves unknown components as GeneralComponent
// values so they round-trip through the parser.
func DefaultUnknownComponentHandler(cs *CalendarStream, startLine *BaseProperty, opts ...any) (Component, error) {
	r, err := parseComponentWithHandler(cs, startLine, opts...)
	if err != nil {
		return nil, err
	}
	return &GeneralComponent{ComponentBase: r, Token: startLine.Value}, nil
}

// StrictUnknownComponentHandler rejects unknown component names unless they are
// experimental X- components (ASCII case-insensitive).
func StrictUnknownComponentHandler(cs *CalendarStream, startLine *BaseProperty, opts ...any) (Component, error) {
	if !hasASCIITokenPrefix(startLine.Value, "X-") {
		return nil, NewMalformedError(cs.line, -1, fmt.Errorf("%w %q", ErrUnknownComponent, startLine.Value))
	}
	return DefaultUnknownComponentHandler(cs, startLine, opts...)
}

// ConsumeUnknownComponent reads and discards lines up to the balanced END line
// matching startLine so the stream remains aligned.
func ConsumeUnknownComponent(cs *CalendarStream, startLine *BaseProperty, opts ...any) error {
	_, err := parseComponentWithHandler(cs, startLine, opts...)
	return err
}

// SkipUnknownComponentHandler consumes an unknown component and omits it from
// the parsed component slice while preserving stream alignment.
func SkipUnknownComponentHandler(cs *CalendarStream, startLine *BaseProperty, opts ...any) (Component, error) {
	if err := ConsumeUnknownComponent(cs, startLine, opts...); err != nil {
		return nil, err
	}
	return nil, nil
}

// StrictUnknownComponentPropertyHandler rejects unrecognized component
// properties unless they are experimental X- extensions (ASCII case-insensitive).
func StrictUnknownComponentPropertyHandler(cb *ComponentBase, cl *BaseProperty) error {
	if !hasASCIITokenPrefix(cl.IANAToken, "X-") {
		return fmt.Errorf("%w %q", ErrUnknownComponentProperty, cl.IANAToken)
	}
	cb.Properties = append(cb.Properties, IANAProperty{*cl})
	return nil
}

// SkipUnknownComponentPropertyHandler skips unrecognized component properties
// using ErrPropertySkipped.
func SkipUnknownComponentPropertyHandler(_ *ComponentBase, _ *BaseProperty) error {
	return ErrPropertySkipped
}

func (general *GeneralComponent) Serialize(serialConfig *SerializationConfiguration) string {
	s, _ := general.serialize(serialConfig)
	return s
}

func (general *GeneralComponent) serialize(serialConfig *SerializationConfiguration) (string, error) {
	b := &strings.Builder{}
	err := general.serializeThis(b, ComponentType(general.Token), serialConfig)
	if err != nil {
		return "", err
	}
	return b.String(), nil
}

func (general *GeneralComponent) SerializeTo(w io.Writer, serialConfig *SerializationConfiguration) error {
	return general.serializeThis(w, ComponentType(general.Token), serialConfig)
}

func GeneralParseComponent(cs *CalendarStream, startLine *BaseProperty) (Component, error) {
	return generalParseComponentWithHandler(cs, startLine, parseProperty)
}

func GeneralParseComponentWithOptions(cs *CalendarStream, startLine *BaseProperty, opts ...any) (Component, error) {
	if _, err := parseComponentOptions(opts...); err != nil {
		return nil, err
	}
	if startLine == nil {
		return nil, ErrNilStartLine
	}
	return generalParseComponentWithHandler(cs, startLine, opts...)
}

func generalParseComponentWithHandler(cs *CalendarStream, startLine *BaseProperty, opts ...any) (Component, error) {
	cfg, err := parseComponentOptions(opts...)
	if err != nil {
		return nil, err
	}
	if startLine == nil {
		return nil, ErrNilStartLine
	}
	var co Component
	switch ComponentType(upperASCIIToken(startLine.Value)) {
	case ComponentVCalendar:
		return nil, ErrVCalendarNotWhereExpected
	case ComponentVEvent:
		r, rerr := parseComponentWithHandler(cs, startLine, opts...)
		if rerr != nil {
			return nil, rerr
		}
		co = &VEvent{ComponentBase: r}
	case ComponentVTodo:
		r, rerr := parseComponentWithHandler(cs, startLine, opts...)
		if rerr != nil {
			return nil, rerr
		}
		co = &VTodo{ComponentBase: r}
	case ComponentVJournal:
		r, rerr := parseComponentWithHandler(cs, startLine, opts...)
		if rerr != nil {
			return nil, rerr
		}
		co = &VJournal{ComponentBase: r}
	case ComponentVFreeBusy:
		r, rerr := parseComponentWithHandler(cs, startLine, opts...)
		if rerr != nil {
			return nil, rerr
		}
		co = &VBusy{ComponentBase: r}
	case ComponentVTimezone:
		r, rerr := parseComponentWithHandler(cs, startLine, opts...)
		if rerr != nil {
			return nil, rerr
		}
		co = &VTimezone{ComponentBase: r}
	case ComponentVAlarm:
		r, rerr := parseComponentWithHandler(cs, startLine, opts...)
		if rerr != nil {
			return nil, rerr
		}
		co = &VAlarm{ComponentBase: r}
	case ComponentStandard:
		r, rerr := parseComponentWithHandler(cs, startLine, opts...)
		if rerr != nil {
			return nil, rerr
		}
		co = &Standard{ComponentBase: r}
	case ComponentDaylight:
		r, rerr := parseComponentWithHandler(cs, startLine, opts...)
		if rerr != nil {
			return nil, rerr
		}
		co = &Daylight{ComponentBase: r}
	default:
		prevLine := cs.line
		co, err := cfg.unknownComponentHandler(cs, startLine, cfg.childOptions...)
		if err != nil {
			if errors.Is(err, ErrPropertySkipped) {
				if cs.line == prevLine {
					if cerr := ConsumeUnknownComponent(cs, startLine, cfg.childOptions...); cerr != nil {
						return nil, cerr
					}
				}
				return nil, nil
			}
			return nil, err
		}
		return co, nil
	}
	return co, nil
}

func ParseVEvent(cs *CalendarStream, startLine *BaseProperty) *VEvent {
	ev, _ := ParseVEventWithError(cs, startLine)
	return ev
}

func ParseVEventWithError(cs *CalendarStream, startLine *BaseProperty) (*VEvent, error) {
	r, err := ParseComponent(cs, startLine)
	if err != nil {
		return nil, fmt.Errorf("failed to parse event: %w", err)
	}
	rr := &VEvent{
		ComponentBase: r,
	}
	return rr, nil
}

func ParseVTodo(cs *CalendarStream, startLine *BaseProperty) *VTodo {
	c, _ := ParseVTodoWithError(cs, startLine)
	return c
}

func ParseVTodoWithError(cs *CalendarStream, startLine *BaseProperty) (*VTodo, error) {
	r, err := ParseComponent(cs, startLine)
	if err != nil {
		return nil, err
	}
	rr := &VTodo{
		ComponentBase: r,
	}
	return rr, nil
}

func ParseVJournal(cs *CalendarStream, startLine *BaseProperty) *VJournal {
	c, _ := ParseVJournalWithError(cs, startLine)
	return c
}

func ParseVJournalWithError(cs *CalendarStream, startLine *BaseProperty) (*VJournal, error) {
	r, err := ParseComponent(cs, startLine)
	if err != nil {
		return nil, err
	}
	rr := &VJournal{
		ComponentBase: r,
	}
	return rr, nil
}

func ParseVBusy(cs *CalendarStream, startLine *BaseProperty) *VBusy {
	c, _ := ParseVBusyWithError(cs, startLine)
	return c
}

func ParseVBusyWithError(cs *CalendarStream, startLine *BaseProperty) (*VBusy, error) {
	r, err := ParseComponent(cs, startLine)
	if err != nil {
		return nil, err
	}
	rr := &VBusy{
		ComponentBase: r,
	}
	return rr, nil
}

func ParseVTimezone(cs *CalendarStream, startLine *BaseProperty) *VTimezone {
	c, _ := ParseVTimezoneWithError(cs, startLine)
	return c
}

func ParseVTimezoneWithError(cs *CalendarStream, startLine *BaseProperty) (*VTimezone, error) {
	r, err := ParseComponent(cs, startLine)
	if err != nil {
		return nil, err
	}
	rr := &VTimezone{
		ComponentBase: r,
	}
	return rr, nil
}

func ParseVAlarm(cs *CalendarStream, startLine *BaseProperty) *VAlarm {
	c, _ := ParseVAlarmWithError(cs, startLine)
	return c
}

func ParseVAlarmWithError(cs *CalendarStream, startLine *BaseProperty) (*VAlarm, error) {
	r, err := ParseComponent(cs, startLine)
	if err != nil {
		return nil, err
	}
	rr := &VAlarm{
		ComponentBase: r,
	}
	return rr, nil
}

func ParseStandard(cs *CalendarStream, startLine *BaseProperty) *Standard {
	c, _ := ParseStandardWithError(cs, startLine)
	return c
}

func ParseStandardWithError(cs *CalendarStream, startLine *BaseProperty) (*Standard, error) {
	r, err := ParseComponent(cs, startLine)
	if err != nil {
		return nil, err
	}
	rr := &Standard{
		ComponentBase: r,
	}
	return rr, nil
}

func ParseDaylight(cs *CalendarStream, startLine *BaseProperty) *Daylight {
	c, _ := ParseDaylightWithError(cs, startLine)
	return c
}

func ParseDaylightWithError(cs *CalendarStream, startLine *BaseProperty) (*Daylight, error) {
	r, err := ParseComponent(cs, startLine)
	if err != nil {
		return nil, err
	}
	rr := &Daylight{
		ComponentBase: r,
	}
	return rr, nil
}

func ParseGeneralComponent(cs *CalendarStream, startLine *BaseProperty) *GeneralComponent {
	c, _ := ParseGeneralComponentWithError(cs, startLine)
	return c
}

func ParseGeneralComponentWithError(cs *CalendarStream, startLine *BaseProperty) (*GeneralComponent, error) {
	r, err := ParseComponent(cs, startLine)
	if err != nil {
		return nil, err
	}
	rr := &GeneralComponent{
		ComponentBase: r,
		Token:         startLine.Value,
	}
	return rr, nil
}

func ParseComponent(cs *CalendarStream, startLine *BaseProperty) (ComponentBase, error) {
	return parseComponentWithHandler(cs, startLine)
}

func ParseComponentWithOptions(cs *CalendarStream, startLine *BaseProperty, opts ...any) (ComponentBase, error) {
	if _, err := parseComponentOptions(opts...); err != nil {
		return ComponentBase{}, err
	}
	if startLine == nil {
		return ComponentBase{}, ErrNilStartLine
	}
	return parseComponentWithHandler(cs, startLine, opts...)
}

type componentParseConfig struct {
	propertyParser                  PropertyParser
	unknownComponentPropertyHandler UnknownComponentPropertyHandler
	unknownComponentHandler         UnknownComponentHandler
	timezoneMapper                  TimezoneMapper
	childOptions                    []any
}

func parseComponentOptions(opts ...any) (componentParseConfig, error) {
	cfg := componentParseConfig{
		propertyParser:                  parseProperty,
		unknownComponentPropertyHandler: DefaultUnknownComponentPropertyHandler,
		unknownComponentHandler:         DefaultUnknownComponentHandler,
		childOptions:                    make([]any, 0, len(opts)),
	}
	for i, opt := range opts {
		switch opt := opt.(type) {
		case nil:
			continue
		case PropertyParser:
			if opt != nil {
				cfg.propertyParser = opt
			}
			cfg.childOptions = append(cfg.childOptions, opt)
		case func(ContentLine) (*BaseProperty, error):
			if opt != nil {
				cfg.propertyParser = PropertyParser(opt)
			}
			cfg.childOptions = append(cfg.childOptions, opt)
		case UnknownComponentPropertyHandler:
			if opt != nil {
				cfg.unknownComponentPropertyHandler = opt
			}
			cfg.childOptions = append(cfg.childOptions, opt)
		case func(*ComponentBase, *BaseProperty) error:
			if opt != nil {
				cfg.unknownComponentPropertyHandler = UnknownComponentPropertyHandler(opt)
			}
			cfg.childOptions = append(cfg.childOptions, opt)
		case UnknownComponentHandler:
			if opt != nil {
				cfg.unknownComponentHandler = opt
			}
			cfg.childOptions = append(cfg.childOptions, opt)
		case func(*CalendarStream, *BaseProperty, ...any) (Component, error):
			if opt != nil {
				cfg.unknownComponentHandler = UnknownComponentHandler(opt)
			}
			cfg.childOptions = append(cfg.childOptions, opt)
		case TimezoneMapper:
			if opt != nil {
				cfg.timezoneMapper = opt
			}
			cfg.childOptions = append(cfg.childOptions, opt)
		case func(string) *time.Location:
			if opt != nil {
				cfg.timezoneMapper = TimezoneMapper(opt)
			}
			cfg.childOptions = append(cfg.childOptions, opt)
		default:
			return cfg, fmt.Errorf("%w %d: %T", ErrInvalidOpArg, i, opt)
		}
	}
	return cfg, nil
}

// maxComponentNestingDepth bounds how deeply nested BEGIN/END components may be
// before parsing is aborted. Nested components recurse through
// parseComponentWithHandler, so without a limit an input consisting of many
// repeated BEGIN lines drives unbounded recursion and crashes the program with a
// fatal stack overflow. Real-world calendars nest only a few levels deep
// (e.g. VCALENDAR > VEVENT > VALARM), so this limit is far above any legitimate use.
const maxComponentNestingDepth = 1000

func parseComponentWithHandler(cs *CalendarStream, startLine *BaseProperty, opts ...any) (ComponentBase, error) {
	cfg, err := parseComponentOptions(opts...)
	cb := ComponentBase{timezoneMapper: cfg.timezoneMapper}
	if err != nil {
		return cb, err
	}
	if startLine == nil {
		return cb, ErrNilStartLine
	}
	cs.depth++
	defer func() { cs.depth-- }()
	if cs.depth > maxComponentNestingDepth {
		return cb, NewMalformedError(cs.line, -1, ErrComponentNestingTooDeep)
	}
	lastLine := 0
	cont := true
	for cont {
		l, lineNo, err := cs.ReadLine()
		if err != nil {
			switch {
			case errors.Is(err, io.EOF):
				cont = false
			default:
				return cb, err
			}
		}
		if l == nil || len(*l) == 0 {
			continue
		}
		line, err := cfg.propertyParser(*l)
		if err != nil {
			if errors.Is(err, ErrPropertySkipped) {
				continue
			}
			return cb, NewMalformedError(lineNo, -1, err)
		}
		if line == nil {
			continue
		}
		lastLine = lineNo
		switch upperASCIIToken(line.IANAToken) {
		case "END":
			if equalASCIIToken(line.Value, startLine.Value) {
				return cb, nil
			}
			return cb, NewMalformedError(lineNo, -1, ErrUnbalancedEnd)
		case "BEGIN":
			co, err := generalParseComponentWithHandler(cs, line, cfg.childOptions...)
			if err != nil {
				return cb, err
			}
			if co != nil {
				cb.Components = append(cb.Components, co)
			}
		// Keep recognised properties separate from the fallback path so callers
		// can opt into stricter handling without changing permissive parsing.
		case string(ComponentPropertyUniqueId), string(ComponentPropertyDtstamp), string(ComponentPropertyOrganizer),
			string(ComponentPropertyAttendee), string(ComponentPropertyAttach), string(ComponentPropertyDescription),
			string(ComponentPropertyCategories), string(ComponentPropertyClass), string(ComponentPropertyColor),
			string(ComponentPropertyCreated), string(ComponentPropertySummary), string(ComponentPropertyDtStart),
			string(ComponentPropertyDtEnd), string(ComponentPropertyLocation), string(ComponentPropertyStatus),
			string(ComponentPropertyFreebusy), string(ComponentPropertyLastModified), string(ComponentPropertyUrl),
			string(ComponentPropertyGeo), string(ComponentPropertyTransp), string(ComponentPropertySequence),
			string(ComponentPropertyExdate), string(ComponentPropertyExrule), string(ComponentPropertyRdate),
			string(ComponentPropertyRrule), string(ComponentPropertyAction), string(ComponentPropertyTrigger),
			string(ComponentPropertyPriority), string(ComponentPropertyResources), string(ComponentPropertyCompleted),
			string(ComponentPropertyDue), string(ComponentPropertyPercentComplete), string(ComponentPropertyTzid),
			string(ComponentPropertyComment), string(ComponentPropertyRelatedTo), string(ComponentPropertyMethod),
			string(ComponentPropertyRecurrenceId), string(ComponentPropertyDuration), string(ComponentPropertyContact),
			string(ComponentPropertyRequestStatus), string(ComponentPropertyRepeat), string(ComponentPropertyTzname),
			string(ComponentPropertyTzoffsetfrom), string(ComponentPropertyTzoffsetto), string(ComponentPropertyTzurl),
			string(ComponentPropertyImage):
			if err := DefaultUnknownComponentPropertyHandler(&cb, line); err != nil {
				return cb, err
			}
		default:
			if err := cfg.unknownComponentPropertyHandler(&cb, line); err != nil {
				if errors.Is(err, ErrPropertySkipped) {
					continue
				}
				return cb, NewMalformedError(lineNo, -1, fmt.Errorf("%w: %w", ErrParsingComponentProperty, err))
			}
		}
	}
	return cb, NewMalformedError(lastLine, -1, ErrOutOfLines)
}
