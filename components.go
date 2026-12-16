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

// ComponentBase provides common storage for properties and subcomponents.
// It is embedded in the concrete component structs such as VEvent and VTodo.
// Each component begins with a "BEGIN" content line and ends with "END" as
// defined in RFC 5545 section 3.4.
type ComponentBase struct {
	Properties       []IANAProperty
	Components       []Component
	timezoneMapper   TimezoneMapper
	fallbackLocation *time.Location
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

type fallbackLocationSetter interface {
	setFallbackLocation(*time.Location)
}

type fallbackLocationGetter interface {
	getFallbackLocation() *time.Location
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

func (cb *ComponentBase) setFallbackLocation(loc *time.Location) {
	cb.fallbackLocation = loc
	if loc == nil {
		return
	}
	for _, child := range cb.Components {
		if setter, ok := child.(fallbackLocationSetter); ok {
			if getter, ok := child.(fallbackLocationGetter); !ok || getter.getFallbackLocation() == nil {
				setter.setFallbackLocation(loc)
			}
		}
	}
}

func (cb *ComponentBase) getFallbackLocation() *time.Location {
	return cb.fallbackLocation
}

// SetFallbackLocation sets the component-scoped fallback *time.Location for
// interpreting floating DATE-TIME and civil DATE properties on this component
// and child components that do not specify their own fallback.
func (cb *ComponentBase) SetFallbackLocation(loc *time.Location) error {
	if loc == nil {
		return fmt.Errorf("%w: nil *time.Location", ErrInvalidOpArg)
	}
	cb.setFallbackLocation(loc)
	return nil
}

// GetFallbackLocation returns the component's configured fallback location, or
// nil when inherited/default behavior is active.
func (cb *ComponentBase) GetFallbackLocation() *time.Location {
	if cb == nil {
		return nil
	}
	return cb.fallbackLocation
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
	if cb.fallbackLocation != nil {
		if setter, ok := c.(fallbackLocationSetter); ok {
			if getter, ok := c.(fallbackLocationGetter); !ok || getter.getFallbackLocation() == nil {
				setter.setFallbackLocation(cb.fallbackLocation)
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
// GetPropertyWithOptions returns the first matching property using an optional
// IdentifierMatcher or ordered IdentifierMatchers (defaulting to exact match
// first, then ASCII case-insensitive).
func (cb *ComponentBase) GetPropertyWithOptions(componentProperty ComponentProperty, opts ...any) *IANAProperty {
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
	idx := findFirstMatchingIndex(cb.Properties, componentPropToken, string(componentProperty), stages)
	if idx < 0 {
		return nil
	}
	return &cb.Properties[idx]
}

func componentPropToken(p IANAProperty) string { return p.IANAToken }

// GetProperties returns all ASCII case-insensitive token matches in storage order.
// ComponentProperty.Singular and Multiple describe a subset of RFC rules.
func (cb *ComponentBase) GetProperties(componentProperty ComponentProperty) []*IANAProperty {
	return cb.GetPropertiesWithOptions(componentProperty)
}

// GetPropertiesWithOptions returns all matching properties using an optional
// IdentifierMatcher or ordered IdentifierMatchers (defaulting to ASCIIIdentifierMatch).
func (cb *ComponentBase) GetPropertiesWithOptions(componentProperty ComponentProperty, opts ...any) []*IANAProperty {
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
	indices := findAllMatchingIndices(cb.Properties, componentPropToken, string(componentProperty), stages)
	if len(indices) == 0 {
		return nil
	}
	result := make([]*IANAProperty, 0, len(indices))
	for _, idx := range indices {
		result = append(result, &cb.Properties[idx])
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
	cb.setPropertyWithOptions(property, value, defaultFirstMatchStages, false, false, params)
}

// SetPropertyWithOptions updates or adds a component property with optional
// IdentifierMatcher, IdentifierMatchers, PropertyParameter, PreserveParametersOption,
// and MergeParametersOption arguments.
func (cb *ComponentBase) SetPropertyWithOptions(property ComponentProperty, value string, opts ...any) error {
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
	cb.setPropertyWithOptions(property, value, stages, preserve, merge, params)
	return nil
}

func (cb *ComponentBase) setPropertyWithOptions(property ComponentProperty, value string, stages IdentifierMatchers, preserve bool, merge bool, params []PropertyParameter) {
	target := string(property)
	idx := findFirstMatchingIndex(cb.Properties, componentPropToken, target, stages)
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

// ReplacePropertyWithOptions replaces all properties matching property under the
// configured matching stages (defaulting to ASCIIIdentifierMatch) with a single
// new property entry.
func (cb *ComponentBase) ReplacePropertyWithOptions(property ComponentProperty, value string, opts ...any) ([]IANAProperty, error) {
	var matchOpts []any
	var params []PropertyParameter
	for i, opt := range opts {
		switch v := opt.(type) {
		case nil:
			continue
		case PropertyParameter:
			params = append(params, v)
		case IdentifierMatcher, func(string, string) bool, IdentifierMatchers, []IdentifierMatcher:
			matchOpts = append(matchOpts, v)
		default:
			return nil, fmt.Errorf("%w %d: %T", ErrInvalidOpArg, i, opt)
		}
	}
	removed, err := cb.RemovePropertyWithOptions(property, matchOpts...)
	if err != nil {
		return nil, err
	}
	cb.AddProperty(property, value, params...)
	return removed, nil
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
// IdentifierMatcher, ordered IdentifierMatchers (defaulting to ASCIIIdentifierMatch),
// and filter predicates.
func (cb *ComponentBase) RemovePropertyWithOptions(removeProp ComponentProperty, opts ...any) ([]IANAProperty, error) {
	stages := defaultAllMatchStages
	var predicate func(IANAProperty) bool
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
		case func(IANAProperty) bool:
			predicate = v
		default:
			return nil, fmt.Errorf("%w %d: %T", ErrInvalidOpArg, i, opt)
		}
	}
	indices := findAllMatchingIndices(cb.Properties, componentPropToken, string(removeProp), stages)
	matchedSet := make(map[int]bool, len(indices))
	for _, idx := range indices {
		matchedSet[idx] = true
	}
	var keptProperties []IANAProperty
	var removedProperties []IANAProperty
	for i := range cb.Properties {
		if !matchedSet[i] || (predicate != nil && !predicate(cb.Properties[i])) {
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

// SetCreatedTime writes the timestamp in UTC (RFC 5545 section 3.8.7.1).
// Property parameters are passed through for compatibility; callers must not supply TZID.
func (cb *ComponentBase) SetCreatedTime(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyCreated, t.UTC().Format(icalTimestampFormatUtc), params...)
}

// SetDtStampTime writes the timestamp in UTC (RFC 5545 section 3.8.7.2).
// Property parameters are passed through for compatibility; callers must not supply TZID.
func (cb *ComponentBase) SetDtStampTime(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyDtstamp, t.UTC().Format(icalTimestampFormatUtc), params...)
}

// SetModifiedAt writes the timestamp in UTC (RFC 5545 section 3.8.7.3).
// Property parameters are passed through for compatibility; callers must not supply TZID.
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

// SetStartAtInLocation formats t in loc and writes DTSTART with a TZID parameter
// when loc is non-nil and not UTC (or writes UTC when loc is UTC). If loc is nil,
// it falls back to t.Location() (or UTC if nil).
func (cb *ComponentBase) SetStartAtInLocation(t time.Time, loc *time.Location, params ...PropertyParameter) {
	cb.setTimestampInLocation(ComponentPropertyDtStart, t, loc, params...)
}

// SetEndAtInLocation formats t in loc and writes DTEND with a TZID parameter
// when loc is non-nil and not UTC (or writes UTC when loc is UTC).
func (cb *ComponentBase) SetEndAtInLocation(t time.Time, loc *time.Location, params ...PropertyParameter) {
	cb.setTimestampInLocation(ComponentPropertyDtEnd, t, loc, params...)
}

// SetStartAtFloating formats t as a floating DATE-TIME (YYYYMMDDTHHMMSS without
// Z or TZID).
func (cb *ComponentBase) SetStartAtFloating(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyDtStart, t.Format(icalTimestampFormatLocal), params...)
}

// SetEndAtFloating formats t as a floating DATE-TIME (YYYYMMDDTHHMMSS without
// Z or TZID).
func (cb *ComponentBase) SetEndAtFloating(t time.Time, params ...PropertyParameter) {
	cb.SetProperty(ComponentPropertyDtEnd, t.Format(icalTimestampFormatLocal), params...)
}

func (cb *ComponentBase) setTimestampInLocation(prop ComponentProperty, t time.Time, loc *time.Location, params ...PropertyParameter) {
	if loc == nil {
		loc = t.Location()
	}
	if loc == nil || loc == time.UTC {
		filtered := make([]PropertyParameter, 0, len(params))
		for _, p := range params {
			if p == nil {
				continue
			}
			k, _ := p.KeyValue()
			if ParameterTzid.Matches(k) {
				continue
			}
			filtered = append(filtered, p)
		}
		cb.SetProperty(prop, t.UTC().Format(icalTimestampFormatUtc), filtered...)
		return
	}
	localT := t.In(loc)
	allParams := make([]PropertyParameter, 0, len(params)+1)
	hasTZID := false
	for _, p := range params {
		if p == nil {
			continue
		}
		k, _ := p.KeyValue()
		if ParameterTzid.Matches(k) {
			hasTZID = true
		}
		allParams = append(allParams, p)
	}
	if !hasTZID {
		allParams = append(allParams, WithTZID(loc.String()))
	}
	cb.SetProperty(prop, localT.Format(icalTimestampFormatLocal), allParams...)
}

func validateTemporalParams(val TemporalValue, tzidExpected string, params []PropertyParameter) (hasValue bool, hasTZID bool, err error) {
	wantType := val.ValueType()
	for _, p := range params {
		if p == nil {
			continue
		}
		k, vs := p.KeyValue()
		switch {
		case ParameterValue.Matches(k):
			hasValue = true
			if len(vs) != 1 || canonicalValueDataType(vs[0]) != wantType {
				return false, false, fmt.Errorf("%w: VALUE=%v contradicts %s temporal value", ErrInvalidOpArg, vs, wantType)
			}
		case ParameterTzid.Matches(k):
			hasTZID = true
			if tzidExpected == "" {
				return false, false, fmt.Errorf("%w: TZID parameter is not allowed on %T", ErrInvalidOpArg, val)
			}
			if len(vs) != 1 || vs[0] != tzidExpected {
				return false, false, fmt.Errorf("%w: TZID=%v contradicts ZonedDateTime TZID %q", ErrInvalidOpArg, vs, tzidExpected)
			}
		}
	}
	return hasValue, hasTZID, nil
}

// SetTemporalProperty serializes val to prop using canonical RFC 5545 formatting
// (including VALUE=DATE for CivilDate and TZID for ZonedDateTime). It rejects
// contradictory VALUE or TZID parameters before mutating the component.
func (cb *ComponentBase) SetTemporalProperty(prop ComponentProperty, val TemporalValue, params ...PropertyParameter) error {
	if val == nil {
		return fmt.Errorf("%w: nil TemporalValue", ErrInvalidOpArg)
	}

	var tzid string
	var appendValue bool
	switch v := val.(type) {
	case CivilDate:
		appendValue = true
	case *CivilDate:
		if v == nil {
			return fmt.Errorf("%w: nil CivilDate", ErrInvalidOpArg)
		}
		appendValue = true
	case FloatingDateTime:
	case *FloatingDateTime:
		if v == nil {
			return fmt.Errorf("%w: nil FloatingDateTime", ErrInvalidOpArg)
		}
	case UTCDateTime:
	case *UTCDateTime:
		if v == nil {
			return fmt.Errorf("%w: nil UTCDateTime", ErrInvalidOpArg)
		}
	case ZonedDateTime:
		tzid = v.TZID
		if tzid == "" && v.Location != nil {
			tzid = v.Location.String()
		}
	case *ZonedDateTime:
		if v == nil {
			return fmt.Errorf("%w: nil ZonedDateTime", ErrInvalidOpArg)
		}
		tzid = v.TZID
		if tzid == "" && v.Location != nil {
			tzid = v.Location.String()
		}
	default:
		appendValue = val.ValueType() == ValueDataTypeDate
	}

	hasValue, hasTZID, err := validateTemporalParams(val, tzid, params)
	if err != nil {
		return err
	}

	allParams := make([]PropertyParameter, 0, len(params)+2)
	allParams = append(allParams, params...)
	if appendValue && !hasValue {
		allParams = append(allParams, WithValue(string(ValueDataTypeDate)))
	}
	if tzid != "" && !hasTZID {
		allParams = append(allParams, WithTZID(tzid))
	}
	cb.SetProperty(prop, val.String(), allParams...)
	return nil
}

// SetDuration adjusts DTEND using DTSTART when available, otherwise adjusts
// DTSTART using DTEND. It does not write DURATION. An error is returned when
// neither boundary can be read. Use SetDurationStr for writing DURATION.
func (cb *ComponentBase) SetDuration(d time.Duration) error {
	return cb.SetDurationWithParameters(d)
}

// SetDurationWithParameters is the same as SetDuration but passes params to the
// appropriate setter.
func (cb *ComponentBase) SetDurationWithParameters(d time.Duration, params ...PropertyParameter) error {
	startProp := cb.GetProperty(ComponentPropertyDtStart)
	if startProp != nil {
		t, err := cb.GetStartAt()
		if err == nil {
			v, _ := startProp.parameterValue(ParameterValue)
			if equalASCIIToken(v, string(ValueDataTypeDate)) {
				cb.SetAllDayEndAt(t.Add(d), params...)
			} else {
				cb.SetEndAt(t.Add(d), params...)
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
				cb.SetAllDayStartAt(t.Add(-d), params...)
			} else {
				cb.SetStartAt(t.Add(-d), params...)
			}
			return nil
		}
	}
	return errors.New("start or end not yet defined")
}

func (cb *ComponentBase) temporalOptions(ops ...any) []any {
	out := make([]any, 0, len(ops)+2)
	if cb.fallbackLocation != nil {
		out = append(out, inheritedFallbackLocation{location: cb.fallbackLocation})
	}
	if cb.timezoneMapper != nil {
		out = append(out, inheritedTimezoneMapper{mapper: cb.timezoneMapper})
	}
	out = append(out, ops...)
	return out
}

// GetEndAt gets the date and time that the component finishes at.
// By default floating DATE-TIME and DATE values use the component/calendar
// fallback location or time.Local; explicit UTC and TZID values retain their
// timezone. Use GetEndAtWithOptions to override fallback or mapping per call.
func (cb *ComponentBase) GetEndAt() (time.Time, error) {
	return cb.GetEndAtWithOptions()
}

// GetEndAtWithOptions parses DTEND with optional per-call *time.Location,
// FallbackLocationOption, TimezoneMapper, StrictTemporalOption, or
// TimeValueParser arguments.
func (cb *ComponentBase) GetEndAtWithOptions(ops ...any) (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyDtEnd, false, ops...)
}

// getTimeProp extracts a date and (optionally if not expectAllDay) time from the specified property.
func (cb *ComponentBase) getTimeProp(componentProperty ComponentProperty, expectAllDay bool, ops ...any) (time.Time, error) {
	merged := cb.temporalOptions(ops...)
	if _, err := parseTemporalOptions(merged...); err != nil {
		return time.Time{}, err
	}
	timeProp := cb.GetProperty(componentProperty)
	if timeProp == nil {
		return time.Time{}, fmt.Errorf("%w: %s", ErrPropertyNotFound, componentProperty)
	}
	return parseTimeValue(timeProp.Value, timeProp.ICalParameters, expectAllDay, merged...)
}

// GetTemporalProperty interprets prop as a typed TemporalValue (CivilDate,
// FloatingDateTime, UTCDateTime, or ZonedDateTime) without mutating the
// stored property.
func (cb *ComponentBase) GetTemporalProperty(prop ComponentProperty, ops ...any) (TemporalValue, error) {
	merged := cb.temporalOptions(ops...)
	if _, err := parseTemporalOptions(merged...); err != nil {
		return nil, err
	}
	p := cb.GetProperty(prop)
	if p == nil {
		return nil, fmt.Errorf("%w: %s", ErrPropertyNotFound, prop)
	}
	return ParseTemporalValue(&p.BaseProperty, merged...)
}

// GetStartAt returns DTSTART as a time.Time. Floating DATE-TIME and DATE values
// use the component/calendar fallback location or time.Local by default.
func (cb *ComponentBase) GetStartAt() (time.Time, error) {
	return cb.GetStartAtWithOptions()
}

// GetStartAtWithOptions parses DTSTART with optional per-call *time.Location,
// FallbackLocationOption, TimezoneMapper, StrictTemporalOption, or
// TimeValueParser arguments.
func (cb *ComponentBase) GetStartAtWithOptions(ops ...any) (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyDtStart, false, ops...)
}

// GetAllDayStartAt returns the start date of DTSTART as a time.Time.
func (cb *ComponentBase) GetAllDayStartAt() (time.Time, error) {
	return cb.GetAllDayStartAtWithOptions()
}

// GetAllDayStartAtWithOptions parses an all-day DTSTART with optional per-call
// temporal arguments.
func (cb *ComponentBase) GetAllDayStartAtWithOptions(ops ...any) (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyDtStart, true, ops...)
}

// GetLastModifiedAt parses and returns LAST-MODIFIED as a time.Time.
func (cb *ComponentBase) GetLastModifiedAt() (time.Time, error) {
	return cb.GetLastModifiedAtWithOptions()
}

// GetLastModifiedAtWithOptions parses LAST-MODIFIED with optional per-call
// temporal arguments.
func (cb *ComponentBase) GetLastModifiedAtWithOptions(ops ...any) (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyLastModified, false, ops...)
}

// GetDtStampTime parses and returns DTSTAMP as a time.Time.
func (cb *ComponentBase) GetDtStampTime() (time.Time, error) {
	return cb.GetDtStampTimeWithOptions()
}

// GetDtStampTimeWithOptions parses DTSTAMP with optional per-call temporal arguments.
func (cb *ComponentBase) GetDtStampTimeWithOptions(ops ...any) (time.Time, error) {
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
// within a single property and multiple RDATE properties. In the case of a
// PERIOD it returns only the start time without requiring end/duration validation.
func (cb *ComponentBase) GetRDates() ([]time.Time, error) {
	return cb.GetRDatesWithOptions()
}

// GetRDatesWithOptions parses all RDATE start times with optional per-call
// temporal arguments.
func (cb *ComponentBase) GetRDatesWithOptions(ops ...any) ([]time.Time, error) {
	combined := append([]any{ParseStartOnly(true)}, ops...)
	values, err := cb.getMultiTimeProp(ComponentPropertyRdate, combined...)
	if err != nil {
		return nil, err
	}
	return extractStartTimes(values)
}

// GetExDates returns all EXDATE times, handling both comma-separated values
// within a single property and multiple EXDATE properties. In the case of a
// PERIOD it returns only the start time without requiring end/duration validation.
func (cb *ComponentBase) GetExDates() ([]time.Time, error) {
	return cb.GetExDatesWithOptions()
}

// GetExDatesWithOptions parses all EXDATE start times with optional per-call
// temporal arguments.
func (cb *ComponentBase) GetExDatesWithOptions(ops ...any) ([]time.Time, error) {
	combined := append([]any{ParseStartOnly(true)}, ops...)
	values, err := cb.getMultiTimeProp(ComponentPropertyExdate, combined...)
	if err != nil {
		return nil, err
	}
	return extractStartTimes(values)
}

// GetRDateValues returns the parsed RDATE values, including PERIOD end/duration
// information when present.
func (cb *ComponentBase) GetRDateValues(ops ...any) ([]RecurrenceDateValue, error) {
	return cb.getMultiTimeProp(ComponentPropertyRdate, ops...)
}

// GetExDateValues returns the parsed EXDATE values, including PERIOD end/duration
// information when present.
func (cb *ComponentBase) GetExDateValues(ops ...any) ([]RecurrenceDateValue, error) {
	return cb.getMultiTimeProp(ComponentPropertyExdate, ops...)
}

// GetRecurrenceID returns the RECURRENCE-ID property as a time.Time.
func (cb *ComponentBase) GetRecurrenceID() (time.Time, error) {
	return cb.GetRecurrenceIDWithOptions()
}

// GetRecurrenceIDWithOptions parses RECURRENCE-ID with optional per-call
// temporal arguments.
func (cb *ComponentBase) GetRecurrenceIDWithOptions(ops ...any) (time.Time, error) {
	return cb.getTimeProp(ComponentPropertyRecurrenceId, false, ops...)
}

func (cb *ComponentBase) getMultiTimeProp(prop ComponentProperty, ops ...any) ([]RecurrenceDateValue, error) {
	merged := cb.temporalOptions(ops...)
	cfg, err := parseRecurrenceDateOptions(merged...)
	if err != nil {
		return nil, err
	}
	props := cb.GetProperties(prop)
	if len(props) == 0 {
		return nil, nil
	}

	var (
		hasDTStart    bool
		dtStartIsDate bool
	)
	if cfg.strict {
		if startProp := cb.GetProperty(ComponentPropertyDtStart); startProp != nil {
			startVT, err := startProp.ResolveValueType(AmbiguityReject)
			if err != nil {
				return nil, fmt.Errorf("validating %s against DTSTART: %w", prop, err)
			}
			hasDTStart = true
			dtStartIsDate = canonicalValueDataType(string(startVT)) == ValueDataTypeDate
		}
	}

	var values []RecurrenceDateValue
	for _, p := range props {
		var (
			declaredVT ValueDataType
			explicitVT bool
		)
		if cfg.strict {
			vt, err := p.ResolveValueType(AmbiguityReject)
			if err != nil {
				return nil, fmt.Errorf("parsing %s VALUE parameter: %w", prop, err)
			}
			_, explicitVT, _ = lookupParameterValues(p.ICalParameters, ParameterValue, AmbiguityReject, nil)
			declaredVT = ValueDataType(canonicalValueDataType(string(vt)))
			if !explicitVT {
				declaredVT = ValueDataTypeDateTime
			}
			switch prop {
			case ComponentPropertyExdate:
				if declaredVT != ValueDataTypeDate && declaredVT != ValueDataTypeDateTime {
					return nil, fmt.Errorf("%w: EXDATE does not permit VALUE=%s", ErrInvalidValueType, declaredVT)
				}
			case ComponentPropertyRdate:
				if declaredVT != ValueDataTypeDate && declaredVT != ValueDataTypeDateTime && declaredVT != ValueDataTypePeriod {
					return nil, fmt.Errorf("%w: RDATE does not permit VALUE=%s", ErrInvalidValueType, declaredVT)
				}
			}
			if hasDTStart {
				if dtStartIsDate && declaredVT != ValueDataTypeDate {
					return nil, fmt.Errorf("%w: %s VALUE=%s is incompatible with DATE DTSTART", ErrInvalidValueType, prop, declaredVT)
				}
				if !dtStartIsDate && declaredVT == ValueDataTypeDate {
					return nil, fmt.Errorf("%w: %s VALUE=DATE is incompatible with DATE-TIME DTSTART", ErrInvalidValueType, prop)
				}
			}
		} else {
			declaredVT = p.GetValueType()
		}

		parts := strings.Split(p.Value, ",")
		propOps := merged
		if declaredVT == ValueDataTypeDate {
			propOps = append([]any{ParseAllDay(true)}, merged...)
		}
		for _, raw := range parts {
			value := strings.TrimSpace(raw)
			if value == "" {
				if cfg.strict {
					return nil, fmt.Errorf("parsing %s: empty recurrence date entry in %q", prop, p.Value)
				}
				continue
			}
			parsed, err := parseRecurrenceDateValueForProperty(prop, declaredVT, explicitVT, cfg.strict, value, p.ICalParameters, propOps...)
			if err != nil {
				return nil, fmt.Errorf("parsing %s value %q: %w", prop, value, err)
			}
			values = append(values, parsed)
		}
	}
	return values, nil
}

// ParseDurationAsTimeDuration moved to duration.go; RecurrenceDateValue moved to period.go.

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

// GetPropertyOwner is implemented by components whose properties can be read,
// such as *VEvent and *VTodo.
type GetPropertyOwner interface {
	GetProperty(componentProperty ComponentProperty) *IANAProperty
}

// GetGeo is the reverse of SetGeo: it reads the GEO property (RFC 5545
// section 3.8.1.6) of c as latitude and longitude in degrees.
//
// The value must be two decimal numbers separated by a semicolon, with the
// latitude in [-90, 90] and the longitude in [-180, 180]; surrounding spaces
// are ignored. A missing property returns an error wrapping
// ErrPropertyNotFound, and any other value an error wrapping ErrInvalidGeo.
// The stored property is not changed.
func GetGeo(c GetPropertyOwner) (lat float64, lng float64, err error) {
	if c == nil {
		return 0, 0, fmt.Errorf("%w: %s", ErrPropertyNotFound, ComponentPropertyGeo)
	}
	prop := c.GetProperty(ComponentPropertyGeo)
	if prop == nil {
		return 0, 0, fmt.Errorf("%w: %s", ErrPropertyNotFound, ComponentPropertyGeo)
	}
	return parseGeoValue(prop.Value)
}

// parseGeoValue parses a GEO value "lat;lng".
func parseGeoValue(value string) (float64, float64, error) {
	latText, lngText, ok := strings.Cut(value, ";")
	if !ok {
		return 0, 0, fmt.Errorf("%w: %q: expected latitude;longitude", ErrInvalidGeo, value)
	}
	lat, err := parseGeoCoordinate(latText, 90)
	if err != nil {
		return 0, 0, fmt.Errorf("%w: %q: latitude: %v", ErrInvalidGeo, value, err)
	}
	lng, err := parseGeoCoordinate(lngText, 180)
	if err != nil {
		return 0, 0, fmt.Errorf("%w: %q: longitude: %v", ErrInvalidGeo, value, err)
	}
	return lat, lng, nil
}

// parseGeoCoordinate parses one GEO float and checks it is within ±limit.
// NaN and infinities, which strconv.ParseFloat accepts, are rejected.
func parseGeoCoordinate(s string, limit float64) (float64, error) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, err
	}
	if !(f >= -limit && f <= limit) {
		return 0, fmt.Errorf("%v is outside [-%v, %v]", f, limit, limit)
	}
	return f, nil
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
		ComponentBase: ComponentBase{
			timezoneMapper:   cb.timezoneMapper,
			fallbackLocation: cb.fallbackLocation,
		},
	}
	cb.Components = append(cb.Components, a)
	return a
}

func (cb *ComponentBase) addVAlarm(a *VAlarm) {
	if a != nil {
		if cb.timezoneMapper != nil && a.getTimezoneMapper() == nil {
			a.setTimezoneMapper(cb.timezoneMapper)
		}
		if cb.fallbackLocation != nil && a.getFallbackLocation() == nil {
			a.setFallbackLocation(cb.fallbackLocation)
		}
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

// SetDurationStr, SetDurationStrWithOptions, SetDurationValue, and GetDuration are implemented in duration.go.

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

// SetLastModifiedAt writes the timestamp in UTC (RFC 5545 section 3.8.7.3).
// Property parameters are passed through for compatibility; callers must not supply TZID.
func (event *VEvent) SetLastModifiedAt(t time.Time, props ...PropertyParameter) {
	event.SetProperty(ComponentPropertyLastModified, t.UTC().Format(icalTimestampFormatUtc), props...)
}

// SetGeo records the geographic position of the event. Latitude and longitude
// may be provided as any numeric type. Values are formatted using fmt.Sprintf
// and stored in the GEO property (RFC 5545 section 3.8.1.6).
func (event *VEvent) SetGeo(lat interface{}, lng interface{}, params ...PropertyParameter) {
	event.setGeo(lat, lng, params...)
}

// GetGeo is the reverse of SetGeo: it returns the latitude and longitude
// stored in the event's GEO property (RFC 5545 section 3.8.1.6). See the
// package-level GetGeo for the accepted format and errors.
func (event *VEvent) GetGeo() (lat float64, lng float64, err error) {
	return GetGeo(event)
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

// GetAllDayEndAt gets the end date (in time.Time) of an all-day event.
func (event *VEvent) GetAllDayEndAt() (time.Time, error) {
	return event.GetAllDayEndAtWithOptions()
}

// GetAllDayEndAtWithOptions parses an all-day DTEND with optional per-call
// temporal arguments.
func (event *VEvent) GetAllDayEndAtWithOptions(ops ...any) (time.Time, error) {
	return event.getTimeProp(ComponentPropertyDtEnd, true, ops...)
}

// GetAllDayDueAt is retained for backward compatibility with earlier releases.
// New code should use VTodo.GetAllDayDueAt.
func (event *VEvent) GetAllDayDueAt() (time.Time, error) {
	return event.getTimeProp(ComponentPropertyDue, true)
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

// SetCompletedAt writes the timestamp in UTC (RFC 5545 section 3.8.2.1).
// Property parameters are passed through for compatibility; callers must not supply TZID.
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

// GetGeo is the reverse of SetGeo: it returns the latitude and longitude
// stored in the to-do's GEO property (RFC 5545 section 3.8.1.6). See the
// package-level GetGeo for the accepted format and errors.
func (todo *VTodo) GetGeo() (lat float64, lng float64, err error) {
	return GetGeo(todo)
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

// SetDueAtInLocation formats t in loc and writes DUE with a TZID parameter
// when loc is non-nil and not UTC (or UTC otherwise).
func (todo *VTodo) SetDueAtInLocation(t time.Time, loc *time.Location, params ...PropertyParameter) {
	todo.setTimestampInLocation(ComponentPropertyDue, t, loc, params...)
}

// SetDueAtFloating formats t as a floating DATE-TIME DUE value without Z or TZID.
func (todo *VTodo) SetDueAtFloating(t time.Time, params ...PropertyParameter) {
	todo.SetProperty(ComponentPropertyDue, t.Format(icalTimestampFormatLocal), params...)
}

// GetDueAt parses and returns the DUE date/time as a time.Time.
func (todo *VTodo) GetDueAt() (time.Time, error) {
	return todo.GetDueAtWithOptions()
}

// GetDueAtWithOptions parses DUE with optional per-call temporal arguments.
func (todo *VTodo) GetDueAtWithOptions(ops ...any) (time.Time, error) {
	return todo.getTimeProp(ComponentPropertyDue, false, ops...)
}

// GetAllDayDueAt gets the all-day DUE date as a time.Time.
func (todo *VTodo) GetAllDayDueAt() (time.Time, error) {
	return todo.GetAllDayDueAtWithOptions()
}

// GetAllDayDueAtWithOptions parses an all-day DUE date with optional per-call
// temporal arguments.
func (todo *VTodo) GetAllDayDueAtWithOptions(ops ...any) (time.Time, error) {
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

// AddStandard creates, attaches, and returns a STANDARD observance subcomponent
// for this VTIMEZONE (RFC 5545 section 3.6.5).
func (timezone *VTimezone) AddStandard() *Standard {
	e := NewStandard()
	timezone.addComponent(e)
	return e
}

// AddDaylight creates, attaches, and returns a DAYLIGHT observance subcomponent
// for this VTIMEZONE (RFC 5545 section 3.6.5).
func (timezone *VTimezone) AddDaylight() *Daylight {
	e := NewDaylight()
	timezone.addComponent(e)
	return e
}

// NewTimezone creates a VTIMEZONE component with the supplied TZID.
// Note: RFC 5545 section 3.6.5 requires every VTIMEZONE to contain at least one
// STANDARD or DAYLIGHT subcomponent (each with DTSTART, TZOFFSETFROM, and
// TZOFFSETTO) to be valid in calendar clients; call AddStandard or AddDaylight
// to populate observance rules.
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

// AddTimezone creates and attaches a VTIMEZONE component with the supplied TZID.
// Callers must populate at least one STANDARD or DAYLIGHT subcomponent (e.g.
// via AddStandard/AddDaylight) with DTSTART, TZOFFSETFROM, and TZOFFSETTO for
// the resulting VTIMEZONE to satisfy RFC 5545 section 3.6.5.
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

// NewDaylight creates an empty DAYLIGHT observance subcomponent for VTIMEZONE.
func NewDaylight() *Daylight {
	return &Daylight{ComponentBase: ComponentBase{}}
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
	fallbackLocation                *time.Location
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
		case FallbackLocationOption:
			if opt.location == nil {
				return cfg, fmt.Errorf("%w %d: nil *time.Location", ErrInvalidOpArg, i)
			}
			cfg.fallbackLocation = opt.location
			cfg.childOptions = append(cfg.childOptions, opt)
		case *time.Location:
			if opt == nil {
				return cfg, fmt.Errorf("%w %d: nil *time.Location", ErrInvalidOpArg, i)
			}
			cfg.fallbackLocation = opt
			cfg.childOptions = append(cfg.childOptions, opt)
		case time.Location:
			loc := opt
			cfg.fallbackLocation = &loc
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
	cb := ComponentBase{
		timezoneMapper:   cfg.timezoneMapper,
		fallbackLocation: cfg.fallbackLocation,
	}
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
