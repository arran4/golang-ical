// Package color provides small, optional helpers for iCalendar color values.
// It has no color database or third-party dependencies. For CSS/SVG names,
// callers can supply golang.org/x/image/colornames.Map directly.
package color

import (
	"encoding/hex"
	"fmt"
	"image/color"
	"strings"
)

// LookupName looks up a case-insensitive name in a caller-supplied palette
// whose keys are lowercase, such as golang.org/x/image/colornames.Map.
func LookupName(name string, names map[string]color.RGBA) (color.RGBA, bool) {
	c, ok := names[strings.ToLower(name)]
	return c, ok
}

// ExactName returns the lexicographically first matching name from a palette.
// It compares full RGBA values without rounding or approximating colors.
// No name is returned if c is nil or there is no exact match.
func ExactName(c color.Color, names map[string]color.RGBA) (string, bool) {
	if c == nil {
		return "", false
	}
	r, g, b, a := c.RGBA()
	var best string
	found := false
	for name, candidate := range names {
		cr, cg, cb, ca := candidate.RGBA()
		if r == cr && g == cg && b == cb && a == ca && (!found || name < best) {
			best, found = name, true
		}
	}
	return best, found
}

// ParseHex decodes RRGGBB or RRGGBBAA, optionally prefixed with #.
// The result uses non-premultiplied alpha.
func ParseHex(s string) (color.NRGBA, error) {
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 && len(s) != 8 {
		return color.NRGBA{}, fmt.Errorf("invalid hex color length: %q", s)
	}
	v, err := hex.DecodeString(s)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("invalid hex color: %w", err)
	}
	c := color.NRGBA{R: v[0], G: v[1], B: v[2], A: 255}
	if len(v) == 4 {
		c.A = v[3]
	}
	return c, nil
}

// FormatHex encodes a color as #rrggbb (opaque) or #rrggbbaa.
// Colors are converted to 8-bit non-premultiplied channels using the
// standard library's NRGBA model. Higher precision colors are quantized.
func FormatHex(c color.Color) (string, error) {
	if c == nil {
		return "", fmt.Errorf("cannot format a nil color")
	}
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	if n.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", n.R, n.G, n.B), nil
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", n.R, n.G, n.B, n.A), nil
}
