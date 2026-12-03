package ics

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// EncodingContext identifies the iCalendar grammatical context in which a
// disallowed or structurally invalid character was encountered.
type EncodingContext string

const (
	EncodingContextText           EncodingContext = "TEXT"
	EncodingContextTextList       EncodingContext = "TEXT_LIST"
	EncodingContextNonText        EncodingContext = "NON_TEXT"
	EncodingContextParameterValue EncodingContext = "PARAMETER_VALUE"
	EncodingContextPropertyName   EncodingContext = "PROPERTY_NAME"
	EncodingContextParameterName  EncodingContext = "PARAMETER_NAME"
)

// InvalidCharContext describes the surrounding property, parameter, value type,
// position, and encoding context passed to an InvalidCharHandler callback.
type InvalidCharContext struct {
	Property      *BaseProperty
	PropertyName  string
	ParameterName string
	ValueIndex    int
	ValueType     ValueDataType
	Context       EncodingContext
	Rune          rune
	Byte          byte
	Offset        int
}

func (c InvalidCharContext) originalString() string {
	if c.Rune == utf8.RuneError {
		return string([]byte{c.Byte})
	}
	return string(c.Rune)
}

func (c InvalidCharContext) formatLocation() string {
	prop := c.PropertyName
	if prop == "" && c.Property != nil {
		prop = c.Property.IANAToken
	}
	switch {
	case c.ParameterName != "" && prop != "":
		return fmt.Sprintf("%s on %s.%s[%d] at byte %d", c.Context, prop, c.ParameterName, c.ValueIndex, c.Offset)
	case prop != "":
		return fmt.Sprintf("%s on %s at byte %d", c.Context, prop, c.Offset)
	default:
		return fmt.Sprintf("%s at byte %d", c.Context, c.Offset)
	}
}

// InvalidCharHandler decides how a disallowed RFC 5545 control rune or invalid
// structural byte should be handled during serialization or encoding. Returning
// a non-nil error aborts serialization.
type InvalidCharHandler func(ctx InvalidCharContext) (string, error)

// RuneInvalidCharHandler adapts a simple rune-only callback into an
// InvalidCharHandler.
func RuneInvalidCharHandler(fn func(rune) (string, error)) InvalidCharHandler {
	if fn == nil {
		return nil
	}
	return func(ctx InvalidCharContext) (string, error) {
		return fn(ctx.Rune)
	}
}

// PreserveInvalidChars keeps disallowed characters unchanged.
func PreserveInvalidChars(ctx InvalidCharContext) (string, error) {
	return ctx.originalString(), nil
}

// StripInvalidChars removes disallowed control characters.
func StripInvalidChars(InvalidCharContext) (string, error) {
	return "", nil
}

// RejectInvalidChars returns an error wrapping ErrDisallowedControlChar with
// contextual location details when a disallowed control or structural character
// is encountered.
func RejectInvalidChars(ctx InvalidCharContext) (string, error) {
	return "", fmt.Errorf("%w: 0x%02x in %s", ErrDisallowedControlChar, ctx.Byte, ctx.formatLocation())
}

// ReplaceInvalidChars returns an InvalidCharHandler that substitutes
// disallowed characters with replacement (which is subsequently encoded using
// the active grammar rules).
func ReplaceInvalidChars(replacement string) InvalidCharHandler {
	return func(InvalidCharContext) (string, error) {
		return replacement, nil
	}
}

// InvalidCharHandlerOption configures disallowed control character handling.
type InvalidCharHandlerOption struct {
	handler InvalidCharHandler
}

// WithInvalidCharHandler configures how disallowed control characters are
// handled across TEXT, TEXT-list, non-TEXT, parameter, and structural identifier
// contexts during serialization.
func WithInvalidCharHandler(h InvalidCharHandler) InvalidCharHandlerOption {
	return InvalidCharHandlerOption{handler: h}
}

// NormalizeLineBreaksOption controls whether raw CR and CRLF line breaks in
// TEXT and TEXT-list values are normalized to the RFC 5545 `\n` escape.
type NormalizeLineBreaksOption bool

// WithNormalizeLineBreaks enables or disables CR/CRLF to `\n` escape normalization.
func WithNormalizeLineBreaks(normalize bool) NormalizeLineBreaksOption {
	return NormalizeLineBreaksOption(normalize)
}

// ParameterValueCodec encodes and decodes iCalendar parameter values.
type ParameterValueCodec interface {
	Encode(value string, quoted bool, handler InvalidCharHandler) (string, error)
	Decode(raw string) (string, error)
}

// ParameterCodecOption selects the ParameterValueCodec used for calendar parsing
// and serialization.
type ParameterCodecOption struct {
	codec ParameterValueCodec
}

// WithParameterCodec configures an explicit ParameterValueCodec for parsing or serialization.
func WithParameterCodec(codec ParameterValueCodec) ParameterCodecOption {
	return ParameterCodecOption{codec: codec}
}

// WithRFC6868Parameters enables or disables RFC 6868 caret encoding (`^n`, `^^`, `^'`)
// for parameter values during parsing and serialization.
func WithRFC6868Parameters(enabled bool) ParameterCodecOption {
	if enabled {
		return ParameterCodecOption{codec: RFC6868ParameterCodec{}}
	}
	return ParameterCodecOption{codec: LegacyParameterCodec{}}
}

// WithStandardsSerialization configures standards-oriented serialization:
//   - RejectInvalidChars for otherwise unrepresentable control or structural characters
//   - CR/CRLF line break normalization in TEXT values (and ^n via RFC 6868 in parameters)
//   - RFC 6868 parameter encoding
//   - CRLF (`WithNewLineWindows`) content-line terminators
func WithStandardsSerialization() SerializationOption {
	return func(c *SerializationConfiguration) error {
		c.invalidCharHandler = RejectInvalidChars
		c.normalizeLineBreaks = true
		c.parameterCodec = RFC6868ParameterCodec{}
		c.NewLine = string(WithNewLineWindows)
		return nil
	}
}

// isRFC5545Control reports whether r is a CONTROL byte in RFC 5545 §3.1/§3.3.11
// (0x00-0x08, 0x0A-0x1F, 0x7F; HTAB 0x09 is permitted WSP).
func isRFC5545Control(r rune) bool {
	return (r >= 0x00 && r <= 0x08) || (r >= 0x0A && r <= 0x1F) || r == 0x7F
}

func isValidIANATokenByte(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '-'
}

func isValidIANAToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isValidIANATokenByte(s[i]) {
			return false
		}
	}
	return true
}

// LegacyParameterCodec preserves golang-ical's historical parameter quoting and
// backslash escaping behavior.
type LegacyParameterCodec struct{}

func (LegacyParameterCodec) Encode(v string, quoted bool, handler InvalidCharHandler) (string, error) {
	if handler == nil {
		if quoted {
			return quotedValueString(v), nil
		}
		return escapeValueString(v), nil
	}
	return encodeLegacyParamValue(v, quoted, InvalidCharContext{Context: EncodingContextParameterValue}, handler)
}

func (LegacyParameterCodec) Decode(raw string) (string, error) {
	return FromText(raw), nil
}

func encodeLegacyParamValue(v string, quoted bool, baseCtx InvalidCharContext, handler InvalidCharHandler) (string, error) {
	if quoted {
		return quotedValueStringWithContext(v, baseCtx, handler)
	}
	return escapeValueStringWithContext(v, baseCtx, handler)
}

// RFC6868ParameterCodec implements RFC 6868 caret encoding for iCalendar
// parameter values (`^n` <-> `\n`, `^^` <-> `^`, `^'` <-> `"`).
type RFC6868ParameterCodec struct{}

func (RFC6868ParameterCodec) Encode(v string, quoted bool, handler InvalidCharHandler) (string, error) {
	return encodeRFC6868ParamValue(v, quoted, InvalidCharContext{Context: EncodingContextParameterValue}, handler)
}

func encodeRFC6868ParamValue(v string, quoted bool, baseCtx InvalidCharContext, handler InvalidCharHandler) (string, error) {
	var b strings.Builder
	needsQuotes := quoted
	changed := false

	for i := 0; i < len(v); {
		r, size := utf8.DecodeRuneInString(v[i:])
		if r == utf8.RuneError && size == 1 {
			if handler != nil {
				ctx := baseCtx
				ctx.Context = EncodingContextParameterValue
				ctx.Rune = utf8.RuneError
				ctx.Byte = v[i]
				ctx.Offset = i
				rep, err := handler(ctx)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(v))
					b.WriteString(v[:i])
					changed = true
				}
				if rep == string([]byte{v[i]}) {
					b.WriteByte(v[i])
				} else {
					encRep, repQuoted, err := sanitizeAndEncodeParamReplacement(rep, true, ctx)
					if err != nil {
						return "", err
					}
					if repQuoted {
						needsQuotes = true
					}
					b.WriteString(encRep)
				}
			} else if changed {
				b.WriteByte(v[i])
			}
			i++
			continue
		}

		switch r {
		case '^':
			if !changed {
				b.Grow(len(v) + 4)
				b.WriteString(v[:i])
				changed = true
			}
			b.WriteString("^^")
		case '"':
			if !changed {
				b.Grow(len(v) + 4)
				b.WriteString(v[:i])
				changed = true
			}
			b.WriteString("^'")
		case '\r':
			if !changed {
				b.Grow(len(v) + 4)
				b.WriteString(v[:i])
				changed = true
			}
			if i+1 < len(v) && v[i+1] == '\n' {
				i++
			}
			b.WriteString("^n")
		case '\n':
			if !changed {
				b.Grow(len(v) + 4)
				b.WriteString(v[:i])
				changed = true
			}
			b.WriteString("^n")
		case ';', ':', ',':
			needsQuotes = true
			if changed {
				b.WriteString(v[i : i+size])
			}
		default:
			if isRFC5545Control(r) && handler != nil {
				ctx := baseCtx
				ctx.Context = EncodingContextParameterValue
				ctx.Rune = r
				ctx.Byte = byte(r)
				ctx.Offset = i
				rep, err := handler(ctx)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(v))
					b.WriteString(v[:i])
					changed = true
				}
				if rep == string(r) {
					b.WriteRune(r)
				} else {
					encRep, repQuoted, err := sanitizeAndEncodeParamReplacement(rep, true, ctx)
					if err != nil {
						return "", err
					}
					if repQuoted {
						needsQuotes = true
					}
					b.WriteString(encRep)
				}
			} else if changed {
				b.WriteString(v[i : i+size])
			}
		}
		i += size
	}

	out := v
	if changed {
		out = b.String()
	}
	if needsQuotes {
		return `"` + out + `"`, nil
	}
	return out, nil
}

func encodeParamValueWithContext(v string, prop *BaseProperty, paramName string, valIdx int, vt ValueDataType, quoted bool, codec ParameterValueCodec, handler InvalidCharHandler) (string, error) {
	baseCtx := InvalidCharContext{
		Property:      prop,
		PropertyName:  "",
		ParameterName: paramName,
		ValueIndex:    valIdx,
		ValueType:     vt,
		Context:       EncodingContextParameterValue,
	}
	if prop != nil {
		baseCtx.PropertyName = prop.IANAToken
	}
	switch c := codec.(type) {
	case nil, LegacyParameterCodec:
		if handler == nil {
			if quoted {
				return quotedValueString(v), nil
			}
			return escapeValueString(v), nil
		}
		return encodeLegacyParamValue(v, quoted, baseCtx, handler)
	case RFC6868ParameterCodec:
		return encodeRFC6868ParamValue(v, quoted, baseCtx, handler)
	default:
		var scoped InvalidCharHandler
		if handler != nil {
			scoped = func(ctx InvalidCharContext) (string, error) {
				if ctx.Property == nil {
					ctx.Property = baseCtx.Property
				}
				if ctx.PropertyName == "" {
					ctx.PropertyName = baseCtx.PropertyName
				}
				if ctx.ParameterName == "" {
					ctx.ParameterName = baseCtx.ParameterName
					ctx.ValueIndex = baseCtx.ValueIndex
				}
				if ctx.ValueType == "" {
					ctx.ValueType = baseCtx.ValueType
				}
				if ctx.Context == "" {
					ctx.Context = EncodingContextParameterValue
				}
				return handler(ctx)
			}
		}
		return c.Encode(v, quoted, scoped)
	}
}

func checkEncodedValueParameterConsistency(orig string, encoded string, codec ParameterValueCodec, resolvedVT ValueDataType) error {
	decoded, _, err := parsePropertyParamValueWithCodec(encoded, 0, codec)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidValueType, err)
	}
	if decoded == "" {
		return fmt.Errorf("%w: %w: empty VALUE parameter declaration", ErrInvalidValueType, ErrDisallowedControlChar)
	}
	if canonicalValueDataType(decoded) != canonicalValueDataType(orig) {
		return fmt.Errorf("%w: %w: VALUE parameter %q cannot change type %q during serialization", ErrInvalidValueType, ErrDisallowedControlChar, orig, resolvedVT)
	}
	return nil
}

func (RFC6868ParameterCodec) Decode(raw string) (string, error) {
	if !strings.ContainsRune(raw, '^') {
		return raw, nil
	}
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); i++ {
		if raw[i] == '^' && i+1 < len(raw) {
			switch raw[i+1] {
			case '^':
				b.WriteByte('^')
				i++
				continue
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case '\'':
				b.WriteByte('"')
				i++
				continue
			}
		}
		b.WriteByte(raw[i])
	}
	return b.String(), nil
}

// sanitizeAndEncodeParamReplacement validates and encodes handler replacement
// strings in PARAMETER_VALUE context so replacements cannot introduce raw quotes,
// unescaped delimiters, or prohibited control bytes.
func sanitizeAndEncodeParamReplacement(rep string, useRFC6868 bool, ctx InvalidCharContext) (encoded string, needsQuotes bool, err error) {
	var b strings.Builder
	for i := 0; i < len(rep); {
		r, size := utf8.DecodeRuneInString(rep[i:])
		if r == utf8.RuneError && size == 1 {
			return "", false, fmt.Errorf("%w: invalid UTF-8 byte 0x%02x in replacement for %s", ErrDisallowedControlChar, rep[i], ctx.formatLocation())
		}
		if useRFC6868 {
			switch r {
			case '^':
				b.WriteString("^^")
			case '"':
				b.WriteString("^'")
			case '\r':
				if i+1 < len(rep) && rep[i+1] == '\n' {
					i++
				}
				b.WriteString("^n")
			case '\n':
				b.WriteString("^n")
			case ';', ':', ',':
				needsQuotes = true
				b.WriteRune(r)
			default:
				if isRFC5545Control(r) {
					return "", false, fmt.Errorf("%w: replacement contains disallowed control 0x%02x in %s", ErrDisallowedControlChar, byte(r), ctx.formatLocation())
				}
				b.WriteString(rep[i : i+size])
			}
		} else {
			if isRFC5545Control(r) {
				return "", false, fmt.Errorf("%w: replacement contains disallowed control 0x%02x in %s", ErrDisallowedControlChar, byte(r), ctx.formatLocation())
			}
			b.WriteString(rep[i : i+size])
		}
		i += size
	}
	if !useRFC6868 {
		return escapeValueString(b.String()), false, nil
	}
	return b.String(), needsQuotes, nil
}

// ToTextWithOptions formats a TEXT property value with optional
// InvalidCharHandler and NormalizeLineBreaksOption controls.
func ToTextWithOptions(s string, ops ...any) (string, error) {
	var handler InvalidCharHandler
	normalizeLineBreaks := false
	for i, op := range ops {
		switch v := op.(type) {
		case InvalidCharHandlerOption:
			handler = v.handler
		case InvalidCharHandler:
			handler = v
		case func(InvalidCharContext) (string, error):
			handler = InvalidCharHandler(v)
		case NormalizeLineBreaksOption:
			normalizeLineBreaks = bool(v)
		default:
			return "", fmt.Errorf("%w: %w %d: %T", ErrInvalidOpArg, ErrorUnsupportedOptionalArgument, i, op)
		}
	}
	return serializeTextValueWithContext(s, InvalidCharContext{
		Context:   EncodingContextText,
		ValueType: ValueDataTypeText,
	}, handler, normalizeLineBreaks)
}

func encodeTextReplacement(rep string, normalizeLineBreaks bool, ctx InvalidCharContext) (string, error) {
	var b strings.Builder
	for i := 0; i < len(rep); {
		r, size := utf8.DecodeRuneInString(rep[i:])
		if r == utf8.RuneError && size == 1 {
			return "", fmt.Errorf("%w: invalid UTF-8 byte 0x%02x in replacement for %s", ErrDisallowedControlChar, rep[i], ctx.formatLocation())
		}
		switch r {
		case '\\', ';', ',':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			if !normalizeLineBreaks {
				return "", fmt.Errorf("%w: replacement contains raw CR in %s", ErrDisallowedControlChar, ctx.formatLocation())
			}
			if i+1 < len(rep) && rep[i+1] == '\n' {
				i++
			}
			b.WriteString(`\n`)
		default:
			if isRFC5545Control(r) {
				return "", fmt.Errorf("%w: replacement contains disallowed control 0x%02x in %s", ErrDisallowedControlChar, byte(r), ctx.formatLocation())
			}
			b.WriteString(rep[i : i+size])
		}
		i += size
	}
	return b.String(), nil
}

func serializeTextValueWithContext(s string, baseCtx InvalidCharContext, handler InvalidCharHandler, normalizeLineBreaks bool) (string, error) {
	var b strings.Builder
	changed := false

	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			if handler != nil {
				ctx := baseCtx
				ctx.Context = EncodingContextText
				ctx.Rune = utf8.RuneError
				ctx.Byte = s[i]
				ctx.Offset = i
				rep, err := handler(ctx)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(s))
					b.WriteString(s[:i])
					changed = true
				}
				if rep == string([]byte{s[i]}) {
					b.WriteByte(s[i])
				} else {
					encRep, err := encodeTextReplacement(rep, normalizeLineBreaks, ctx)
					if err != nil {
						return "", err
					}
					b.WriteString(encRep)
				}
			} else if changed {
				b.WriteByte(s[i])
			}
			i++
			continue
		}

		switch r {
		case '\\', ';', ',':
			if !changed {
				b.Grow(len(s) + 8)
				b.WriteString(s[:i])
				changed = true
			}
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			if !changed {
				b.Grow(len(s) + 8)
				b.WriteString(s[:i])
				changed = true
			}
			b.WriteString(`\n`)
		case '\r':
			if normalizeLineBreaks {
				if !changed {
					b.Grow(len(s) + 8)
					b.WriteString(s[:i])
					changed = true
				}
				if i+1 < len(s) && s[i+1] == '\n' {
					i++
				}
				b.WriteString(`\n`)
			} else if handler != nil {
				ctx := baseCtx
				ctx.Context = EncodingContextText
				ctx.Rune = r
				ctx.Byte = byte(r)
				ctx.Offset = i
				rep, err := handler(ctx)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(s))
					b.WriteString(s[:i])
					changed = true
				}
				if rep == string(r) {
					b.WriteByte('\r')
				} else {
					encRep, err := encodeTextReplacement(rep, normalizeLineBreaks, ctx)
					if err != nil {
						return "", err
					}
					b.WriteString(encRep)
				}
			} else if changed {
				b.WriteByte('\r')
			}
		default:
			if isRFC5545Control(r) && handler != nil {
				ctx := baseCtx
				ctx.Context = EncodingContextText
				ctx.Rune = r
				ctx.Byte = byte(r)
				ctx.Offset = i
				rep, err := handler(ctx)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(s))
					b.WriteString(s[:i])
					changed = true
				}
				if rep == string(r) {
					b.WriteRune(r)
				} else {
					encRep, err := encodeTextReplacement(rep, normalizeLineBreaks, ctx)
					if err != nil {
						return "", err
					}
					b.WriteString(encRep)
				}
			} else if changed {
				b.WriteString(s[i : i+size])
			}
		}
		i += size
	}

	if !changed {
		return s, nil
	}
	return b.String(), nil
}

func sanitizeTextListValueWithContext(s string, baseCtx InvalidCharContext, handler InvalidCharHandler, normalizeLineBreaks bool) (string, error) {
	if handler == nil && !normalizeLineBreaks {
		return s, nil
	}
	var b strings.Builder
	changed := false
	valIdx := 0
	escaped := false

	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			escaped = false
			if handler != nil {
				ctx := baseCtx
				ctx.Context = EncodingContextTextList
				ctx.ValueIndex = valIdx
				ctx.Rune = utf8.RuneError
				ctx.Byte = s[i]
				ctx.Offset = i
				rep, err := handler(ctx)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(s))
					b.WriteString(s[:i])
					changed = true
				}
				if rep == string([]byte{s[i]}) {
					b.WriteByte(s[i])
				} else {
					encRep, err := encodeTextReplacement(rep, normalizeLineBreaks, ctx)
					if err != nil {
						return "", err
					}
					b.WriteString(encRep)
				}
			} else if changed {
				b.WriteByte(s[i])
			}
			i++
			continue
		}

		if r == '\\' {
			escaped = !escaped
			if changed {
				b.WriteByte('\\')
			}
			i += size
			continue
		}

		if r == ',' && !escaped {
			valIdx++
			if changed {
				b.WriteByte(',')
			}
			i += size
			continue
		}
		escaped = false

		switch r {
		case '\r':
			if normalizeLineBreaks {
				if !changed {
					b.Grow(len(s) + 4)
					b.WriteString(s[:i])
					changed = true
				}
				if i+1 < len(s) && s[i+1] == '\n' {
					i++
				}
				b.WriteString(`\n`)
			} else if handler != nil {
				ctx := baseCtx
				ctx.Context = EncodingContextTextList
				ctx.ValueIndex = valIdx
				ctx.Rune = r
				ctx.Byte = byte(r)
				ctx.Offset = i
				rep, err := handler(ctx)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(s))
					b.WriteString(s[:i])
					changed = true
				}
				if rep == string(r) {
					b.WriteByte('\r')
				} else {
					encRep, err := encodeTextReplacement(rep, normalizeLineBreaks, ctx)
					if err != nil {
						return "", err
					}
					b.WriteString(encRep)
				}
			} else if changed {
				b.WriteByte('\r')
			}
		case '\n':
			if normalizeLineBreaks {
				if !changed {
					b.Grow(len(s) + 4)
					b.WriteString(s[:i])
					changed = true
				}
				b.WriteString(`\n`)
			} else if handler != nil {
				ctx := baseCtx
				ctx.Context = EncodingContextTextList
				ctx.ValueIndex = valIdx
				ctx.Rune = r
				ctx.Byte = byte(r)
				ctx.Offset = i
				rep, err := handler(ctx)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(s))
					b.WriteString(s[:i])
					changed = true
				}
				if rep == string(r) {
					b.WriteByte('\n')
				} else {
					encRep, err := encodeTextReplacement(rep, normalizeLineBreaks, ctx)
					if err != nil {
						return "", err
					}
					b.WriteString(encRep)
				}
			} else if changed {
				b.WriteByte('\n')
			}
		default:
			if isRFC5545Control(r) && handler != nil {
				ctx := baseCtx
				ctx.Context = EncodingContextTextList
				ctx.ValueIndex = valIdx
				ctx.Rune = r
				ctx.Byte = byte(r)
				ctx.Offset = i
				rep, err := handler(ctx)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(s))
					b.WriteString(s[:i])
					changed = true
				}
				if rep == string(r) {
					b.WriteRune(r)
				} else {
					encRep, err := encodeTextReplacement(rep, normalizeLineBreaks, ctx)
					if err != nil {
						return "", err
					}
					b.WriteString(encRep)
				}
			} else if changed {
				b.WriteString(s[i : i+size])
			}
		}
		i += size
	}
	if !changed {
		return s, nil
	}
	return b.String(), nil
}

func sanitizeNonTextValueWithContext(s string, baseCtx InvalidCharContext, handler InvalidCharHandler) (string, error) {
	if handler == nil {
		return s, nil
	}
	var b strings.Builder
	changed := false
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			ctx := baseCtx
			ctx.Context = EncodingContextNonText
			ctx.Rune = utf8.RuneError
			ctx.Byte = s[i]
			ctx.Offset = i
			rep, err := handler(ctx)
			if err != nil {
				return "", err
			}
			if !changed {
				b.Grow(len(s))
				b.WriteString(s[:i])
				changed = true
			}
			if rep != string([]byte{s[i]}) {
				if err := validateNoDisallowedControls(rep, ctx); err != nil {
					return "", err
				}
			}
			b.WriteString(rep)
			i++
			continue
		}
		if isRFC5545Control(r) {
			ctx := baseCtx
			ctx.Context = EncodingContextNonText
			ctx.Rune = r
			ctx.Byte = byte(r)
			ctx.Offset = i
			rep, err := handler(ctx)
			if err != nil {
				return "", err
			}
			if !changed {
				b.Grow(len(s))
				b.WriteString(s[:i])
				changed = true
			}
			if rep != string(r) {
				if err := validateNoDisallowedControls(rep, ctx); err != nil {
					return "", err
				}
			}
			b.WriteString(rep)
		} else if changed {
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	if !changed {
		return s, nil
	}
	return b.String(), nil
}

func validateNoDisallowedControls(s string, ctx InvalidCharContext) error {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			return fmt.Errorf("%w: replacement contains invalid UTF-8 byte 0x%02x in %s", ErrDisallowedControlChar, s[i], ctx.formatLocation())
		}
		if isRFC5545Control(r) {
			return fmt.Errorf("%w: replacement contains disallowed control 0x%02x in %s", ErrDisallowedControlChar, byte(r), ctx.formatLocation())
		}
		i += size
	}
	return nil
}

func sanitizeStructuralIdentifier(token string, baseCtx InvalidCharContext, handler InvalidCharHandler) (string, error) {
	if handler == nil {
		return token, nil
	}
	if token == "" {
		return "", fmt.Errorf("%w: empty identifier in %s", ErrDisallowedControlChar, baseCtx.Context)
	}
	var b strings.Builder
	changed := false
	for i := 0; i < len(token); {
		r, size := utf8.DecodeRuneInString(token[i:])
		valid := size == 1 && isValidIANATokenByte(token[i])
		if !valid {
			ctx := baseCtx
			ctx.Rune = r
			if r == utf8.RuneError && size == 1 {
				ctx.Byte = token[i]
			} else if r < 128 {
				ctx.Byte = byte(r)
			}
			ctx.Offset = i
			rep, err := handler(ctx)
			if err != nil {
				return "", err
			}
			if !changed {
				b.Grow(len(token))
				b.WriteString(token[:i])
				changed = true
			}
			b.WriteString(rep)
		} else if changed {
			b.WriteByte(token[i])
		}
		i += size
	}
	out := token
	if changed {
		out = b.String()
	}
	if !isValidIANAToken(out) {
		return "", fmt.Errorf("%w: invalid %s identifier %q", ErrDisallowedControlChar, baseCtx.Context, out)
	}
	return out, nil
}
