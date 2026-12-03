package ics

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// InvalidCharHandler decides how a disallowed RFC 5545 control rune (0x00-0x08,
// 0x0A-0x1F, 0x7F; or CR/LF in non-TEXT values) should be handled during
// serialization or encoding. Returning a non-nil error aborts serialization.
type InvalidCharHandler func(r rune) (string, error)

// PreserveInvalidChars keeps disallowed control characters unchanged.
func PreserveInvalidChars(r rune) (string, error) {
	return string(r), nil
}

// StripInvalidChars removes disallowed control characters.
func StripInvalidChars(rune) (string, error) {
	return "", nil
}

// RejectInvalidChars returns an error wrapping ErrDisallowedControlChar when a
// disallowed control character is encountered.
func RejectInvalidChars(r rune) (string, error) {
	return "", fmt.Errorf("%w: 0x%02x", ErrDisallowedControlChar, r)
}

// ReplaceInvalidChars returns an InvalidCharHandler that substitutes
// disallowed control characters with replacement.
func ReplaceInvalidChars(replacement string) InvalidCharHandler {
	return func(rune) (string, error) {
		return replacement, nil
	}
}

// InvalidCharHandlerOption configures disallowed control character handling.
type InvalidCharHandlerOption struct {
	handler InvalidCharHandler
}

// WithInvalidCharHandler configures how disallowed control characters are
// handled in TEXT, TEXT-list, non-TEXT, and parameter values during serialization.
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
//   - StripInvalidChars for disallowed control characters
//   - CR/CRLF line break normalization in TEXT values
//   - RFC 6868 parameter encoding
//   - CRLF (`WithNewLineWindows`) content-line terminators
func WithStandardsSerialization() SerializationOption {
	return func(c *SerializationConfiguration) error {
		c.invalidCharHandler = StripInvalidChars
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

// LegacyParameterCodec preserves golang-ical's historical parameter quoting and
// backslash escaping behavior.
type LegacyParameterCodec struct{}

func (LegacyParameterCodec) Encode(v string, quoted bool, handler InvalidCharHandler) (string, error) {
	if quoted {
		return quotedValueStringWithHandler(v, handler)
	}
	return escapeValueStringWithHandler(v, handler)
}

func (LegacyParameterCodec) Decode(raw string) (string, error) {
	return FromText(raw), nil
}

// RFC6868ParameterCodec implements RFC 6868 caret encoding for iCalendar
// parameter values (`^n` <-> `\n`, `^^` <-> `^`, `^'` <-> `"`).
type RFC6868ParameterCodec struct{}

func (RFC6868ParameterCodec) Encode(v string, quoted bool, handler InvalidCharHandler) (string, error) {
	var b strings.Builder
	needsQuotes := quoted
	changed := false

	for i := 0; i < len(v); {
		r, size := utf8.DecodeRuneInString(v[i:])
		if r == utf8.RuneError && size == 1 {
			if !changed {
				b.Grow(len(v))
				b.WriteString(v[:i])
				changed = true
			}
			b.WriteByte(v[i])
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
				rep, err := handler(r)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(v))
					b.WriteString(v[:i])
					changed = true
				}
				b.WriteString(rep)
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
		case func(rune) (string, error):
			handler = InvalidCharHandler(v)
		case NormalizeLineBreaksOption:
			normalizeLineBreaks = bool(v)
		default:
			return "", fmt.Errorf("%w: %w %d: %T", ErrInvalidOpArg, ErrorUnsupportedOptionalArgument, i, op)
		}
	}
	return serializeTextValue(s, handler, normalizeLineBreaks)
}

func serializeTextValue(s string, handler InvalidCharHandler, normalizeLineBreaks bool) (string, error) {
	var b strings.Builder
	changed := false

	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			if !changed {
				b.Grow(len(s))
				b.WriteString(s[:i])
				changed = true
			}
			b.WriteByte(s[i])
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
				rep, err := handler(r)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(s))
					b.WriteString(s[:i])
					changed = true
				}
				b.WriteString(rep)
			} else if changed {
				b.WriteByte('\r')
			}
		default:
			if isRFC5545Control(r) && handler != nil {
				rep, err := handler(r)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(s))
					b.WriteString(s[:i])
					changed = true
				}
				b.WriteString(rep)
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

func sanitizeTextListValue(s string, handler InvalidCharHandler, normalizeLineBreaks bool) (string, error) {
	if handler == nil && !normalizeLineBreaks {
		return s, nil
	}
	var b strings.Builder
	changed := false
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			if changed {
				b.WriteByte(s[i])
			}
			i++
			continue
		}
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
				rep, err := handler(r)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(s))
					b.WriteString(s[:i])
					changed = true
				}
				b.WriteString(rep)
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
				rep, err := handler(r)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(s))
					b.WriteString(s[:i])
					changed = true
				}
				b.WriteString(rep)
			} else if changed {
				b.WriteByte('\n')
			}
		default:
			if isRFC5545Control(r) && handler != nil {
				rep, err := handler(r)
				if err != nil {
					return "", err
				}
				if !changed {
					b.Grow(len(s))
					b.WriteString(s[:i])
					changed = true
				}
				b.WriteString(rep)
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

func sanitizeNonTextValue(s string, handler InvalidCharHandler, normalizeLineBreaks bool) (string, error) {
	if handler == nil {
		return s, nil
	}
	var b strings.Builder
	changed := false
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			if changed {
				b.WriteByte(s[i])
			}
			i++
			continue
		}
		if r == '\r' && normalizeLineBreaks && i+1 < len(s) && s[i+1] == '\n' {
			rep, err := handler('\n')
			if err != nil {
				return "", err
			}
			if !changed {
				b.Grow(len(s))
				b.WriteString(s[:i])
				changed = true
			}
			b.WriteString(rep)
			i += 2
			continue
		}
		if isRFC5545Control(r) {
			rep, err := handler(r)
			if err != nil {
				return "", err
			}
			if !changed {
				b.Grow(len(s))
				b.WriteString(s[:i])
				changed = true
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
