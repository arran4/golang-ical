package ics

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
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

func NewComponent(uniqueId string) ComponentBase {
	return ComponentBase{
		Properties: []IANAProperty{
			{BaseProperty{IANAToken: string(ComponentPropertyUniqueId), Value: uniqueId}},
		},
	}
}

// GetProperty returns the first match for the particular property you're after. Please consider using:
// ComponentProperty.Required to determine if GetProperty or GetProperties is more appropriate.
func (cb *ComponentBase) GetProperty(componentProperty ComponentProperty) *IANAProperty {
	return IANAProperties(cb.Properties).GetProperty(componentProperty)
}

// GetProperties returns all matches for the particular property you're after. Please consider using:
// ComponentProperty.Singular/ComponentProperty.Multiple to determine if GetProperty or GetProperties is more appropriate.
func (cb *ComponentBase) GetProperties(componentProperty ComponentProperty) []*IANAProperty {
	var result []*IANAProperty
	for i := range cb.Properties {
		if cb.Properties[i].IANAToken == string(componentProperty) {
			result = append(result, &cb.Properties[i])
		}
	}
	return result
}

// HasProperty returns true if a component property is in the component.
func (cb *ComponentBase) HasProperty(componentProperty ComponentProperty) bool {
	for i := range cb.Properties {
		if cb.Properties[i].IANAToken == string(componentProperty) {
			return true
		}
	}
	return false
}

// SetProperty replaces the first match for the particular property you're setting, otherwise adds it. Please consider using:
// ComponentProperty.Singular/ComponentProperty.Multiple to determine if AddProperty, SetProperty or ReplaceProperty is
// more appropriate.
func (cb *ComponentBase) SetProperty(property ComponentProperty, value string, params ...PropertyParameter) {
	for i := range cb.Properties {
		if cb.Properties[i].IANAToken == string(property) {
			cb.Properties[i].Value = value
			cb.Properties[i].ICalParameters = map[string][]string{}
			for _, p := range params {
				k, v := p.KeyValue()
				cb.Properties[i].ICalParameters[k] = v
			}
			return
		}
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
		k, v := p.KeyValue()
		r.ICalParameters[k] = v
	}
	cb.Properties = append(cb.Properties, r)
}

// RemoveProperty removes from the component all properties that is of a particular property type, returning an slice of
// removed entities
func (cb *ComponentBase) RemoveProperty(removeProp ComponentProperty) []IANAProperty {
	var keptProperties []IANAProperty
	var removedProperties []IANAProperty
	for i := range cb.Properties {
		if cb.Properties[i].IANAToken != string(removeProp) {
			keptProperties = append(keptProperties, cb.Properties[i])
		} else {
			removedProperties = append(removedProperties, cb.Properties[i])
		}
	}
	cb.Properties = keptProperties
	return removedProperties
}

// RemovePropertyByValue removes properties matching the given type and value.
// It returns a slice of the removed properties.
func (cb *ComponentBase) RemovePropertyByValue(removeProp ComponentProperty, value string) []IANAProperty {
	return cb.RemovePropertyByFunc(removeProp, func(p IANAProperty) bool {
		return p.Value == value
	})
}

// RemovePropertyByFunc removes from the component all properties that has a particular property type and the function
// remove returns true for
func (cb *ComponentBase) RemovePropertyByFunc(removeProp ComponentProperty, remove func(p IANAProperty) bool) []IANAProperty {
	var keptProperties []IANAProperty
	var removedProperties []IANAProperty
	for i := range cb.Properties {
		if cb.Properties[i].IANAToken != string(removeProp) || !remove(cb.Properties[i]) {
			keptProperties = append(keptProperties, cb.Properties[i])
		} else {
			removedProperties = append(removedProperties, cb.Properties[i])
		}
	}
	cb.Properties = keptProperties
	return removedProperties
}

const (
	icalTimestampFormatUTC = "20060102T150405Z"
	icalTimestampFormat    = "20060102T150405"
	icalDateFormatUTC      = "20060102Z"
	icalDateFormat         = "20060102"
)

func dateFormatForTime(t time.Time, props []PropertyParameter) (string, []PropertyParameter) {
	// For implementation details see legacy + https://icalendar.org/iCalendar-RFC-5545/3-3-5-date-time.html
	layout := icalDateFormat
	tzid := PropertyParameters(props).GetProperty(ComponentPropertyTzid)
	l := t.Location()
	var ls string
	if l != nil {
		ls = l.String()
	}
	if (l == time.UTC /* || ls == "MST"*/ || ls == "") && tzid == nil {
		layout = icalDateFormatUTC
	} else if tzid == nil && l != time.Local /* && ls != "MST"*/ {
		props = append(props, WithTZID(ls))
	}
	return layout, props
}

func timestampFormatForTime(t time.Time, props []PropertyParameter) (string, []PropertyParameter) {
	layout := icalTimestampFormat
	tzid := PropertyParameters(props).GetProperty(ComponentPropertyTzid)
	l := t.Location()
	var ls string
	if l != nil {
		ls = l.String()
	}
	if (l == time.UTC || /*ls == "MST" ||*/ ls == "") && tzid == nil {
		layout = icalTimestampFormatUTC
	} else if tzid == nil && l != time.Local /* && ls != "MST"*/ {
		props = append(props, WithTZID(ls))
	}
	return layout, props
}

/*
 * RFC 2445                       iCalendar                   November 1998
 *
 * 4.3.4 Date
 *
 * Value Name: DATE
 *
 * Purpose: This value type is used to identify values that contain a
 * calendar date.
 *
 * Formal Definition: The value type is defined by the following
 * notation:
 *
 *   date               = date-value
 *
 *   date-value         = date-fullyear date-month date-mday
 *   date-fullyear      = 4DIGIT
 *
 *  date-month         = 2DIGIT        ;01-12
 *  date-mday          = 2DIGIT        ;01-28, 01-29, 01-30, 01-31
 * 									;based on month/year
 *
 * Description: If the property permits, multiple "date" values are
 * specified as a COMMA character (US-ASCII decimal 44) separated list
 * of values. The format for the value type is expressed as the [ISO
 * 8601] complete representation, basic format for a calendar date. The
 * textual format specifies a four-digit year, two-digit month, and
 * two-digit day of the month. There are no separator characters between
 * the year, month and day component text.
 *
 * No additional content value encoding (i.e., BACKSLASH character
 * encoding) is defined for this value type.
 *
 * Example: The following represents July 14, 1997:
 *
 *  19970714
 *
 * Value Name: DATE-TIME
 *
 * Purpose: This value type is used to identify values that specify a
 * precise calendar date and time of day.
 *
 * Formal Definition: The value type is defined by the following
 * notation:
 *
 *  date-time  = date "T" time ;As specified in the date and time
 * 							;value definitions
 *
 * Description: If the property permits, multiple "date-time" values are
 * specified as a COMMA character (US-ASCII decimal 44) separated list
 * of values. No additional content value encoding (i.e., BACKSLASH
 * character encoding) is defined for this value type.
 *
 * The "DATE-TIME" data type is used to identify values that contain a
 * precise calendar date and time of day. The format is based on the
 * [ISO 8601] complete representation, basic format for a calendar date
 * and time of day. The text format is a concatenation of the "date",
 * followed by the LATIN CAPITAL LETTER T character (US-ASCII decimal
 * 84) time designator, followed by the "time" format.
 *
 * The "DATE-TIME" data type expresses time values in three forms:
 *
 * The form of date and time with UTC offset MUST NOT be used. For
 * example, the following is not valid for a date-time value:
 *
 *  DTSTART:19980119T230000-0800       ;Invalid time format
 *
 * FORM #1: DATE WITH LOCAL TIME
 *
 * The date with local time form is simply a date-time value that does
 * not contain the UTC designator nor does it reference a time zone. For
 * example, the following represents Janurary 18, 1998, at 11 PM:
 *
 *  DTSTART:19980118T230000
 *
 * Date-time values of this type are said to be "floating" and are not
 * bound to any time zone in particular. They are used to represent the
 * same hour, minute, and second value regardless of which time zone is
 * currently being observed. For example, an event can be defined that
 * indicates that an individual will be busy from 11:00 AM to 1:00 PM
 * every day, no matter which time zone the person is in. In these
 * cases, a local time can be specified. The recipient of an iCalendar
 * object with a property value consisting of a local time, without any
 * relative time zone information, SHOULD interpret the value as being
 * fixed to whatever time zone the ATTENDEE is in at any given moment.
 * This means that two ATTENDEEs, in different time zones, receiving the
 * same event definition as a floating time, may be participating in the
 * event at different actual times. Floating time SHOULD only be used
 * where that is the reasonable behavior.
 *
 * In most cases, a fixed time is desired. To properly communicate a
 * fixed time in a property value, either UTC time or local time with
 * time zone reference MUST be specified.
 *
 * The use of local time in a DATE-TIME value without the TZID property
 * parameter is to be interpreted as floating time, regardless of the
 * existence of "VTIMEZONE" calendar components in the iCalendar object.
 *
 * FORM #2: DATE WITH UTC TIME
 *
 * The date with UTC time, or absolute time, is identified by a LATIN
 * CAPITAL LETTER Z suffix character (US-ASCII decimal 90), the UTC
 * designator, appended to the time value. For example, the following
 * represents January 19, 1998, at 0700 UTC:
 *
 *  DTSTART:19980119T070000Z
 *
 * The TZID property parameter MUST NOT be applied to DATE-TIME
 * properties whose time values are specified in UTC.
 *
 * FORM #3: DATE WITH LOCAL TIME AND TIME ZONE REFERENCE
 *
 * The date and local time with reference to time zone information is
 * identified by the use the TZID property parameter to reference the
 * appropriate time zone definition. TZID is discussed in detail in the
 * section on Time Zone. For example, the following represents 2 AM in
 * New York on Janurary 19, 1998:
 *
 * 	  DTSTART;TZID=US-Eastern:19980119T020000
 *
 * Example: The following represents July 14, 1997, at 1:30 PM in New
 * York City in each of the three time formats, using the "DTSTART"
 * property.
 *
 *  DTSTART:19970714T133000            ;Local time
 *  DTSTART:19970714T173000Z           ;UTC time
 *  DTSTART;TZID=US-Eastern:19970714T133000    ;Local time and time
 * 					; zone reference
 *
 * A time value MUST ONLY specify 60 seconds when specifying the
 * periodic "leap second" in the time value. For example:
 *
 *  COMPLETED:19970630T235960Z
 */
var timeStampVariations = regexp.MustCompile("^([0-9]{8})?([TZ])?([0-9]{6})?(Z)?$")

// SetCreatedTime writes the timestamp in UTC (RFC 5545 section 3.8.7.1).
// Property parameters are passed through for compatibility; callers must not supply TZID.
func (cb *ComponentBase) SetCreatedTime(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyCreated, t.UTC().Format(icalTimestampFormatUTC), params...)
}

// SetDtStampTime writes the timestamp in UTC (RFC 5545 section 3.8.7.2).
// Property parameters are passed through for compatibility; callers must not supply TZID.
func (cb *ComponentBase) SetDtStampTime(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyDtstamp, t.UTC().Format(icalTimestampFormatUTC), params...)
}

// SetModifiedAt writes the timestamp in UTC (RFC 5545 section 3.8.7.3).
// Property parameters are passed through for compatibility; callers must not supply TZID.
func (cb *ComponentBase) SetModifiedAt(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyLastModified, t.UTC().Format(icalTimestampFormatUTC), params...)
}

func (cb *ComponentBase) SetSequence(seq int, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertySequence, strconv.Itoa(seq), params...)
}

func (cb *ComponentBase) SetStartAt(t time.Time, params ...PropertyParameter) {
	layout, params := timestampFormatForTime(t, params)
	cb.SetProperty(ComponentPropertyDtStart, t.Format(layout), params...)
}

func (cb *ComponentBase) SetAllDayStartAt(t time.Time, params ...PropertyParameter) {
	layout, params := dateFormatForTime(t, params)
	cb.SetProperty(
		ComponentPropertyDtStart,
		t.Format(layout),
		append(params, WithValue(string(ValueDataTypeDate)))...,
	)
}

func (cb *ComponentBase) SetEndAt(t time.Time, params ...PropertyParameter) {
	layout, params := timestampFormatForTime(t, params)
	cb.SetProperty(ComponentPropertyDtEnd, t.Format(layout), params...)
}

func (cb *ComponentBase) SetAllDayEndAt(t time.Time, params ...PropertyParameter) {
	layout, params := dateFormatForTime(t, params)
	cb.SetProperty(
		ComponentPropertyDtEnd,
		t.Format(layout),
		append(params, WithValue(string(ValueDataTypeDate)))...,
	)
}

// SetDuration updates the duration of an event.
// This function will set either the end or start time of an event depending on what is already given.
// The duration defines the length of an event relative to start or end time.
//
// Notice: It will not set the DURATION key of the ics - only DTSTART and DTEND will be affected. See SetDurationStr for
// setting the actual property.
func (cb *ComponentBase) SetDuration(d time.Duration) error {
	return cb.SetDurationWithParameters(d)
}

// SetDurationWithParameters is the same as SetDuration but with parameters which as passed to the appropriate 'set'
func (cb *ComponentBase) SetDurationWithParameters(d time.Duration, params ...PropertyParameter) error {
	startProp := cb.GetProperty(ComponentPropertyDtStart)
	if startProp != nil {
		t, allDay, err := startProp.ParseTime(false)
		if t != nil && err == nil {
			v, _ := startProp.parameterValue(ParameterValue)
			if v == string(ValueDataTypeDate) || allDay {
				cb.SetAllDayEndAt(t.Add(d), params...)
			} else {
				cb.SetEndAt(t.Add(d), params...)
			}
			return nil
		}
	}
	endProp := cb.GetProperty(ComponentPropertyDtEnd)
	if endProp != nil {
		t, allDay, err := endProp.ParseTime(false)
		if t != nil && err == nil {
			v, _ := endProp.parameterValue(ParameterValue)
			if v == string(ValueDataTypeDate) || allDay {
				cb.SetAllDayStartAt(t.Add(-d), params...)
			} else {
				cb.SetStartAt(t.Add(-d), params...)
			}
			return nil
		}
	}
	return errors.New("start or end not yet defined")
}

func (cb *ComponentBase) IsDuring(point time.Time, ops ...any) (bool, error) {
	var effectiveStartTime *time.Time
	var effectiveEndTime *time.Time
	var durations []Duration
	var startAllDay bool
	var endAllDay bool
	var err error
	parseOps := cb.timeParseOptions(ops...)
	startProp := cb.GetProperty(ComponentPropertyDtStart)
	if startProp != nil {
		effectiveStartTime, startAllDay, err = parsePropertyTime(startProp, false, parseOps...)
		if err != nil {
			return false, fmt.Errorf("start time: %w", err)
		}
	}
	endProp := cb.GetProperty(ComponentPropertyDtEnd)
	if endProp != nil {
		effectiveEndTime, endAllDay, err = parsePropertyTime(endProp, false, parseOps...)
		if err != nil {
			return false, fmt.Errorf("end time: %w", err)
		}
	}
	durationProp := cb.GetProperty(ComponentPropertyDuration)
	if durationProp != nil {
		durations, err = durationProp.ParseDurations()
		if err != nil {
			return false, fmt.Errorf("duration: %w", err)
		}
	}
	switch {
	case len(durations) == 1 && effectiveStartTime == nil && effectiveEndTime != nil:
		d := durations[0].Duration
		days := durations[0].Days
		// TODO clarify expected behavior
		if durations[0].Positive {
			d = -d
			days = -days
		}
		t := effectiveEndTime.Add(d).AddDate(0, 0, days)
		effectiveStartTime = &t
	case len(durations) == 1 && effectiveStartTime != nil && effectiveEndTime == nil:
		d := durations[0].Duration
		days := durations[0].Days
		// TODO clarify expected behavior
		if !durations[0].Positive {
			d = -d
			days = -days
		}
		t := effectiveStartTime.Add(d).AddDate(0, 0, days)
		effectiveEndTime = &t
	case effectiveStartTime == nil && effectiveEndTime == nil:
		return false, ErrStartAndEndDateNotDefined
	}
	if effectiveStartTime != nil && effectiveEndTime != nil {
		// If it starts and ends on the same day and at least one of the "allDays" is set, then it is an all day
		if effectiveStartTime.Truncate(24*time.Hour-1).Equal(effectiveEndTime.Truncate(24*time.Hour-1)) && (startAllDay || endAllDay) {
			startAllDay, endAllDay = true, true
		}
	}
	if startAllDay && effectiveStartTime != nil {
		t := effectiveStartTime.Truncate(24*time.Hour + 1)
		effectiveStartTime = &t
	}
	if endAllDay && effectiveEndTime != nil {
		t := effectiveEndTime.AddDate(0, 0, 1).Truncate(24*time.Hour - 1).Add(-1)
		effectiveEndTime = &t
	}
	switch {
	case effectiveStartTime == nil && effectiveEndTime == nil:
		return false, nil
	case effectiveStartTime != nil && effectiveEndTime != nil:
		return (point.Equal(*effectiveStartTime) || point.After(*effectiveStartTime)) && (point.Equal(*effectiveEndTime) || point.Before(*effectiveEndTime)), nil
	}
	return false, fmt.Errorf("unsupported state")
}

func (cb *ComponentBase) GetEndAt() (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyDtEnd, false)
}

func (cb *ComponentBase) getTimeProp(componentProperty ComponentProperty, expectAllDay bool) (time.Time, error) {
	timeProp := cb.GetProperty(componentProperty)
	if timeProp == nil {
		return time.Time{}, fmt.Errorf("%w: %s", ErrPropertyNotFound, componentProperty)
	}
	t, _, err := parsePropertyTime(timeProp, expectAllDay, cb.timeParseOptions()...)
	if t == nil {
		return time.Time{}, err
	}
	return *t, err
}

func (cb *ComponentBase) timeParseOptions(ops ...any) []any {
	if cb.timezoneMapper == nil {
		return ops
	}
	result := make([]any, 0, len(ops)+1)
	result = append(result, ops...)
	result = append(result, cb.timezoneMapper)
	return result
}

func parsePropertyTime(prop *IANAProperty, expectAllDay bool, ops ...any) (*time.Time, bool, error) {
	t, err := parseTimeValue(prop.Value, prop.ICalParameters, expectAllDay, ops...)
	if err != nil {
		return nil, false, err
	}
	allDay := prop.GetValueType() == ValueDataTypeDate || isDateOnlyTimeValue(prop.Value)
	return &t, allDay, nil
}

func isDateOnlyTimeValue(timeVal string) bool {
	matched := timeStampVariations.FindStringSubmatch(timeVal)
	return matched != nil && len(matched[1]) > 0 && len(matched[3]) == 0
}

// parseTimeValue parses a single iCal time value string with the given parameters.
// This is the core time parsing logic shared by getTimeProp and multi-value time getters.
func parseTimeValue(timeVal string, params map[string][]string, expectAllDay bool, ops ...any) (time.Time, error) {
	matched := timeStampVariations.FindStringSubmatch(timeVal)
	if matched == nil {
		return time.Time{}, fmt.Errorf("%w, got '%s'", ErrTimeValueNotMatched, timeVal)
	}
	tOrZGrp := matched[2]
	zGrp := matched[4]
	grp1len := len(matched[1])
	grp3len := len(matched[3])

	tzId, tzIdOk := params["TZID"]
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
				return time.ParseInLocation(icalDateFormatUTC, dateStr+"Z", time.UTC)
			} else {
				if propLoc == nil {
					return time.ParseInLocation(icalDateFormat, dateStr, time.Local)
				} else {
					return time.ParseInLocation(icalDateFormat, dateStr, propLoc)
				}
			}
		}

		return time.Time{}, fmt.Errorf("%w, got '%s'", ErrTimeValueMatchedButUnsupportedAllDayTimeStamp, timeVal)
	}

	switch {
	case grp1len > 0 && grp3len > 0 && tOrZGrp == "T" && zGrp == "Z":
		return time.ParseInLocation(icalTimestampFormatUTC, timeVal, time.UTC)
	case grp1len > 0 && grp3len > 0 && tOrZGrp == "T" && zGrp == "":
		if propLoc == nil {
			return time.ParseInLocation(icalTimestampFormat, timeVal, time.Local)
		} else {
			return time.ParseInLocation(icalTimestampFormat, timeVal, propLoc)
		}
	case grp1len > 0 && grp3len == 0 && tOrZGrp == "Z" && zGrp == "":
		return time.ParseInLocation(icalDateFormatUTC, dateStr+"Z", time.UTC)
	case grp1len > 0 && grp3len == 0 && tOrZGrp == "" && zGrp == "":
		if propLoc == nil {
			return time.ParseInLocation(icalDateFormat, dateStr, time.Local)
		} else {
			return time.ParseInLocation(icalDateFormat, dateStr, propLoc)
		}
	}

	return time.Time{}, fmt.Errorf("%w, got '%s'", ErrTimeValueMatchedButNotSupported, timeVal)
}

func (cb *ComponentBase) GetStartAt() (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyDtStart, false)
}

func (cb *ComponentBase) GetAllDayStartAt() (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyDtStart, true)
}

func (cb *ComponentBase) GetLastModifiedAt() (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyLastModified, false)
}

func (cb *ComponentBase) GetDtStampTime() (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyDtstamp, false)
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
		isDateOnly := false
		if vals, ok := p.ICalParameters["VALUE"]; ok {
			for _, val := range vals {
				if val == "DATE" {
					isDateOnly = true
					break
				}
			}
		}
		for _, v := range values {
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			var ops []any
			if cb.timezoneMapper != nil {
				ops = append(ops, cb.timezoneMapper)
			}
			t, err := parseTimeValue(v, p.ICalParameters, isDateOnly, ops...)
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

func (cb *ComponentBase) SetDescription(s string, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyDescription, s, params...)
}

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

func (cb *ComponentBase) SetURL(s string, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyUrl, s, params...)
}

func hasMailtoPrefix(s string) bool {
	return len(s) >= len("mailto:") && strings.EqualFold(s[:len("mailto:")], "mailto:")
}

func (cb *ComponentBase) SetOrganizer(s string, params ...PropertyParameter) {
	if !hasMailtoPrefix(s) {
		s = "mailto:" + s
	}

	cb.SetProperty(ComponentPropertyOrganizer, s, params...)
}

func (cb *ComponentBase) SetColor(s string, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyColor, s, params...)
}

func (cb *ComponentBase) SetClass(c Classification, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyClass, string(c), params...)
}

func (cb *ComponentBase) setPriority(p int, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyPriority, strconv.Itoa(p), params...)
}

func (cb *ComponentBase) setResources(r string, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyResources, ToText(r), params...)
}

func (cb *ComponentBase) AddAttendee(s string, params ...PropertyParameter) {
	if !hasMailtoPrefix(s) {
		s = "mailto:" + s
	}

	cb.AddProperty(ComponentPropertyAttendee, s, params...)
}

func (cb *ComponentBase) AddExdate(s string, params ...PropertyParameter) {
	cb.AddProperty(ComponentPropertyExdate, s, params...)
}

func (cb *ComponentBase) AddExrule(s string, params ...PropertyParameter) {
	cb.AddProperty(ComponentPropertyExrule, s, params...)
}

func (cb *ComponentBase) AddRdate(s string, params ...PropertyParameter) {
	cb.AddProperty(ComponentPropertyRdate, s, params...)
}

func (cb *ComponentBase) AddRrule(s string, params ...PropertyParameter) {
	cb.AddProperty(ComponentPropertyRrule, s, params...)
}

func (cb *ComponentBase) AddAttachment(s string, params ...PropertyParameter) {
	cb.AddProperty(ComponentPropertyAttach, s, params...)
}

func (cb *ComponentBase) AddAttachmentURL(uri string, contentType string) {
	cb.AddAttachment(uri, WithFmtType(contentType))
}

func (cb *ComponentBase) AddAttachmentBinary(binary []byte, contentType string) {
	cb.AddAttachment(base64.StdEncoding.EncodeToString(binary),
		WithFmtType(contentType), WithEncoding("base64"), WithValue("binary"),
	)
}

func (cb *ComponentBase) AddComment(s string, params ...PropertyParameter) {
	cb.AddProperty(ComponentPropertyComment, s, params...)
}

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
	if vs, ok := p.ICalParameters[string(parameter)]; ok {
		return vs
	}
	return nil
}

func (cb *ComponentBase) Attendees() []*Attendee {
	var r []*Attendee
	for i := range cb.Properties {
		switch cb.Properties[i].IANAToken {
		case string(ComponentPropertyAttendee):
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

func (cb *ComponentBase) SetDurationStr(duration string) error {
	_, err := ParseDuration(duration)
	if err != nil {
		return err
	}
	cb.SetProperty(ComponentPropertyDuration, duration)
	return nil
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
	layout, props := timestampFormatForTime(t, props)
	event.SetProperty(ComponentPropertyDtEnd, t.Format(layout), props...)
}

// SetLastModifiedAt writes the timestamp in UTC (RFC 5545 section 3.8.7.3).
// Property parameters are passed through for compatibility; callers must not supply TZID.
func (event *VEvent) SetLastModifiedAt(t time.Time, props ...PropertyParameter) {
	event.SetProperty(ComponentPropertyLastModified, t.UTC().Format(icalTimestampFormatUTC), props...)
}

// SetGeo sets the geo property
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

func (event *VEvent) GetAllDayEndAt() (time.Time, error) {
	return event.getTimeProp(ComponentPropertyDtEnd, true)
}

type TimeTransparency string

const (
	TransparencyOpaque      TimeTransparency = "OPAQUE" // default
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

// SetCompletedAt writes the timestamp in UTC (RFC 5545 section 3.8.2.1).
// Property parameters are passed through for compatibility; callers must not supply TZID.
func (todo *VTodo) SetCompletedAt(t time.Time, params ...PropertyParameter) {
	todo.SetProperty(ComponentPropertyCompleted, t.UTC().Format(icalTimestampFormatUTC), params...)
}

func (todo *VTodo) SetAllDayCompletedAt(t time.Time, params ...PropertyParameter) {
	layout, params := dateFormatForTime(t, params)
	todo.SetProperty(ComponentPropertyCompleted, t.Format(layout), params...)
}

func (todo *VTodo) SetDueAt(t time.Time, params ...PropertyParameter) {
	layout, params := timestampFormatForTime(t, params)
	todo.SetProperty(ComponentPropertyDue, t.Format(layout), params...)
}

func (todo *VTodo) SetAllDayDueAt(t time.Time, params ...PropertyParameter) {
	layout, params := dateFormatForTime(t, params)
	todo.SetProperty(ComponentPropertyDue, t.Format(layout), params...)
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

// SetDuration updates the duration of an event.
// This function will set either the end or start time of an event depending what is already given.
// The duration defines the length of a event relative to start or end time.
//
// Notice: It will not set the DURATION key of the ics - only DTSTART and DTEND will be affected.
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

// TODO verify that due is only relevant to VTodo if not move to ComponentBase.
func (todo *VTodo) GetDueAt() (time.Time, error) {
	return todo.getTimeProp(ComponentPropertyDue, false)
}

func (todo *VEvent) GetAllDayDueAt() (time.Time, error) {
	return todo.getTimeProp(ComponentPropertyDue, true)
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
// Note: The string parameter is unused as VALARM components do not have a UID property per RFC 5545.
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
	var co Component
	switch ComponentType(startLine.Value) {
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
		r, rerr := parseComponentWithHandler(cs, startLine, opts...)
		if rerr != nil {
			return nil, rerr
		}
		co = &GeneralComponent{ComponentBase: r, Token: startLine.Value}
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
	propertyParser PropertyParser
	timezoneMapper TimezoneMapper
}

func parseComponentOptions(opts ...any) (componentParseConfig, error) {
	cfg := componentParseConfig{propertyParser: parseProperty}
	for i, opt := range opts {
		switch opt := opt.(type) {
		case nil:
			continue
		case PropertyParser:
			cfg.propertyParser = opt
		case func(ContentLine) (*BaseProperty, error):
			cfg.propertyParser = PropertyParser(opt)
		case TimezoneMapper:
			cfg.timezoneMapper = opt
		case func(string) *time.Location:
			cfg.timezoneMapper = TimezoneMapper(opt)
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
		switch line.IANAToken {
		case "END":
			switch line.Value {
			case startLine.Value:
				return cb, nil
			default:
				return cb, NewMalformedError(lineNo, -1, ErrUnbalancedEnd)
			}
		case "BEGIN":
			co, err := generalParseComponentWithHandler(cs, line, opts...)
			if err != nil {
				return cb, err
			}
			if co != nil {
				cb.Components = append(cb.Components, co)
			}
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
			string(ComponentPropertyRequestStatus):
			cb.Properties = append(cb.Properties, IANAProperty{*line})
		default:
			cb.Properties = append(cb.Properties, IANAProperty{*line})
		}
	}
	return cb, NewMalformedError(lastLine, -1, ErrOutOfLines)
}
