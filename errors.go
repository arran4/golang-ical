package ics

import (
	"errors"
	"fmt"
)

// MalformedError reports a parse failure with optional line and character context.
type MalformedError struct {
	Err       error
	Line      int
	Character int
	HasLine   bool
	HasChar   bool
}

func (e *MalformedError) Error() string {
	switch {
	case e == nil:
		return "malformed error"
	case e.HasLine && e.HasChar:
		return fmt.Sprintf("line %d character %d: %v", e.Line, e.Character, e.Err)
	case e.HasLine:
		return fmt.Sprintf("line %d: %v", e.Line, e.Err)
	case e.Err != nil:
		return e.Err.Error()
	default:
		return "malformed error"
	}
}

func (e *MalformedError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// NewMalformedError wraps err with line and character context when err is non-nil.
func NewMalformedError(line, character int, err error) error {
	if err == nil {
		return nil
	}
	return &MalformedError{
		Err:       err,
		Line:      line,
		Character: character,
		HasLine:   line > 0,
		HasChar:   character > 0,
	}
}

var (
	ErrorUnsupportedOptionalArgument = errors.New("unsupported time property type")
	// ErrStartAndEndDateNotDefined reports a missing start and end time.
	ErrStartAndEndDateNotDefined = errors.New("start time and end time not defined")

	// ErrUnexpectedParamValueLength reports a truncated parameter value.
	ErrUnexpectedParamValueLength = errors.New("unexpected end of param value")

	// ErrExpectedVCalendar reports a VCALENDAR token appearing where another token was expected.
	ErrExpectedVCalendar = errors.New("expected a vcalendar")
	// ErrExpectedBegin reports a missing BEGIN token.
	ErrExpectedBegin = errors.New("expected begin")
	// ErrExpectedEnd reports a missing END token.
	ErrExpectedEnd = errors.New("expected a end")
	// ErrExpectedBeginOrEnd reports a token where either BEGIN or END was expected.
	ErrExpectedBeginOrEnd = errors.New("expected begin or end")
	// ErrUnexpectedCalendarEnd reports an END token that appears after the calendar has already ended.
	ErrUnexpectedCalendarEnd = errors.New("unexpected end")
	// ErrBadCalendarState reports an invalid parser state.
	ErrBadCalendarState = errors.New("bad state")
	// ErrVCalendarNotWhereExpected reports a nested VCALENDAR token.
	ErrVCalendarNotWhereExpected = errors.New("vcalendar not where expected")

	// ErrMissingPropertyParamOperator reports a property parameter missing its `=` separator.
	ErrMissingPropertyParamOperator = errors.New("missing property param operator")
	// ErrUnexpectedEndOfProperty reports a property line that ends before the value is complete.
	ErrUnexpectedEndOfProperty = errors.New("unexpected end of property")

	// ErrStartOrEndNotYetDefined reports a missing start or end time.
	ErrStartOrEndNotYetDefined = errors.New("start or end not yet defined")
	// ErrPropertyNotFound reports that a requested property was not set.
	ErrPropertyNotFound = errors.New("property not found")
	// ErrExpectedOneTZID reports an invalid number of TZID parameters.
	ErrExpectedOneTZID = errors.New("expected one TZID")

	// ErrTimeValueNotMatched reports a timestamp that does not match the parser's supported formats.
	ErrTimeValueNotMatched = errors.New("time value not matched")
	// ErrTimeValueMatchedButUnsupportedAllDayTimeStamp reports an all-day timestamp shape that is not supported.
	ErrTimeValueMatchedButUnsupportedAllDayTimeStamp = errors.New("time value matched but unsupported all-day timestamp")
	// ErrTimeValueMatchedButNotSupported reports a recognized timestamp shape that still cannot be parsed.
	ErrTimeValueMatchedButNotSupported = errors.New("time value matched but not supported")

	// ErrParsingComponentProperty reports a failure while parsing a component property.
	ErrParsingComponentProperty = errors.New("parsing component property")
	// ErrParsingComponentLine reports a failure while parsing a component line.
	ErrParsingComponentLine = errors.New("parsing component line")
	// ErrParsingLine reports a failure while parsing a calendar content line.
	ErrParsingLine = errors.New("parsing line")
	// ErrParsingCalendarLine reports a failure while parsing a calendar line.
	ErrParsingCalendarLine = errors.New("parsing calendar line")
	// ErrParsingProperty reports a failure while parsing a property.
	ErrParsingProperty = errors.New("parsing property")
	// ErrParse reports a generic parse failure.
	ErrParse = errors.New("parse error")

	// ErrMissingPropertyValue reports a property parameter missing its value.
	ErrMissingPropertyValue = errors.New("missing property value")

	// ErrUnexpectedASCIIChar reports a disallowed ASCII control character.
	ErrUnexpectedASCIIChar = errors.New("unexpected char ascii")
	// ErrUnexpectedDoubleQuoteInPropertyParamValue reports an invalid quote in a parameter value.
	ErrUnexpectedDoubleQuoteInPropertyParamValue = errors.New("unexpected double quote in property param value")

	// ErrUnbalancedEnd reports a closing token that does not match the current component.
	ErrUnbalancedEnd = errors.New("unbalanced end")
	// ErrOutOfLines reports that the parser ran out of content lines.
	ErrOutOfLines = errors.New("ran out of lines")
	// ErrComponentNestingTooDeep reports that nested components exceeded the maximum allowed depth.
	ErrComponentNestingTooDeep = errors.New("component nesting too deep")
	// ErrUnsupportedVTimezone reports a VTIMEZONE that cannot be converted to a
	// *time.Location, for example because its observance rules have no POSIX TZ
	// equivalent or a required property is missing.
	ErrUnsupportedVTimezone = errors.New("unsupported VTIMEZONE")
	// ErrorPropertyNotFound is retained for compatibility with older callers.
	ErrorPropertyNotFound = ErrPropertyNotFound

	ErrorInvalidICalDuration                                      = errors.New("invalid iCal duration")
	ErrorInvalidICalDurationMissingDesignator                     = errors.New("missing designator")
	ErrorInvalidICalDurationMissingTimeComponent                  = errors.New("missing time component")
	ErrorInvalidICalDurationMissingValue                          = errors.New("missing value")
	ErrorInvalidICalDurationDuplicateTimeDesignator               = errors.New("duplicate time designator")
	ErrorInvalidICalDurationExpectedDigits                        = errors.New("expected digits")
	ErrorInvalidICalDurationMissingUnit                           = errors.New("missing unit")
	ErrorInvalidICalDurationWeeksOnlyDateComponent                = errors.New("weeks must be the only date component")
	ErrorInvalidICalDurationWeeksOnlyComponent                    = errors.New("weeks must be the only component")
	ErrorInvalidICalDurationDuplicateDayDesignator                = errors.New("duplicate day designator")
	ErrorInvalidICalDurationHoursRequireTimeSection               = errors.New("hours require a time section")
	ErrorInvalidICalDurationMinutesRequireTimeSection             = errors.New("minutes require a time section")
	ErrorInvalidICalDurationSecondsRequireTimeSection             = errors.New("seconds require a time section")
	ErrorInvalidICalDurationDuplicateOrOutOfOrderHoursComponent   = errors.New("duplicate or out-of-order hours component")
	ErrorInvalidICalDurationDuplicateOrOutOfOrderMinutesComponent = errors.New("duplicate or out-of-order minutes component")
	ErrorInvalidICalDurationDuplicateOrOutOfOrderSecondsComponent = errors.New("duplicate or out-of-order seconds component")
	ErrorInvalidICalDurationUnknownUnit                           = errors.New("unknown unit")
	// ErrInvalidOpArg marks an invalid variadic option argument.
	ErrInvalidOpArg = errors.New("invalid option argument")
	// ErrNilStartLine reports that a parser was called without a starting line.
	ErrNilStartLine = errors.New("nil start line")

	// ErrPropertySkipped marks a parser decision to skip a malformed line and continue.
	ErrPropertySkipped = errors.New("property skipped")

	// ErrAmbiguousParameter reports conflicting or duplicate case-folded parameter names.
	ErrAmbiguousParameter = errors.New("ambiguous parameter")
	// ErrInvalidValueType reports a malformed or empty VALUE parameter declaration.
	ErrInvalidValueType = errors.New("invalid VALUE parameter")

	// ErrUnknownCalendarProperty reports an unrecognized calendar-level property.
	ErrUnknownCalendarProperty = errors.New("unknown calendar property")
	// ErrUnknownComponentProperty reports an unrecognized component-level property.
	ErrUnknownComponentProperty = errors.New("unknown component property")
	// ErrUnknownComponent reports an unrecognized component type.
	ErrUnknownComponent = errors.New("unknown component")

	// ErrInvalidDuration aliases ErrorInvalidICalDuration for unified duration errors.
	ErrInvalidDuration = ErrorInvalidICalDuration
	// ErrDurationOverflow reports a duration whose elapsed time exceeds time.Duration range.
	ErrDurationOverflow = errors.New("duration overflows time.Duration")
	// ErrConflictingDurationAndEnd reports a component specifying both DTEND and DURATION.
	ErrConflictingDurationAndEnd = errors.New("component specifies both DTEND and DURATION")
	// ErrRecurrenceEvaluationUnsupported reports a recurring event without an evaluator or BaseOccurrenceOnly.
	ErrRecurrenceEvaluationUnsupported = errors.New("recurrence evaluation is unsupported without a RecurrenceEvaluator")
	// ErrInvalidEventInterval reports a malformed or non-positive VEVENT interval.
	ErrInvalidEventInterval = errors.New("invalid event interval")
	// ErrDisallowedControlChar reports a prohibited RFC 5545 control character.
	ErrDisallowedControlChar = errors.New("disallowed control character")

	// ErrInvalidRecurrenceRule reports a syntactically or contextually invalid recurrence rule.
	ErrInvalidRecurrenceRule = errors.New("invalid recurrence rule")
	// ErrUnsupportedRecurrenceRule reports recurrence semantics or extensions (such as RFC 7529 RSCALE/SKIP) that are not implemented.
	ErrUnsupportedRecurrenceRule = errors.New("unsupported recurrence rule")
)
