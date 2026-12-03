package color

import (
	"image/color"
	"testing"
)

func TestParseHex(t *testing.T) {
	for _, tt := range []struct {
		input string
		want  color.NRGBA
	}{
		{"#123456", color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 255}},
		{"ABCDEF", color.NRGBA{R: 0xab, G: 0xcd, B: 0xef, A: 255}},
		{"#12345680", color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 0x80}},
		{"#12345600", color.NRGBA{R: 0x12, G: 0x34, B: 0x56}},
	} {
		got, err := ParseHex(tt.input)
		if err != nil || got != tt.want {
			t.Errorf("ParseHex(%q) = %v, %v; want %v", tt.input, got, err, tt.want)
		}
	}
	for _, s := range []string{"", "#", "#abc", "#12345g", "#12 456", "#123456zz", "##123456", "red", "#123456789"} {
		if _, err := ParseHex(s); err == nil {
			t.Errorf("ParseHex(%q) accepted invalid input", s)
		}
	}
}

func TestFormatHex(t *testing.T) {
	for _, tt := range []struct {
		input color.Color
		want  string
	}{
		{color.RGBA{R: 255, A: 255}, "#ff0000"},
		{color.RGBA{R: 128, A: 128}, "#ff000080"},
		{color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 0x80}, "#12345680"},
		{color.NRGBA{R: 0x12, G: 0x34, B: 0x56}, "#12345600"},
		{color.Gray{Y: 128}, "#808080"},
	} {
		got, err := FormatHex(tt.input)
		if err != nil || got != tt.want {
			t.Errorf("FormatHex(%v) = %q, %v; want %q", tt.input, got, err, tt.want)
		}
	}
	if _, err := FormatHex(nil); err == nil {
		t.Fatal("expected nil color error")
	}
}

func TestNames(t *testing.T) {
	aqua := color.RGBA{G: 255, B: 255, A: 255}
	names := map[string]color.RGBA{"cyan": aqua, "aqua": aqua}
	if got, ok := LookupName("CYAN", names); !ok || got != aqua {
		t.Fatalf("LookupName = %v, %v", got, ok)
	}
	if _, ok := LookupName("unknown", names); ok {
		t.Fatal("unexpected unknown color match")
	}
	for i := 0; i < 100; i++ {
		if got, ok := ExactName(aqua, names); !ok || got != "aqua" {
			t.Fatalf("ExactName = %q, %v", got, ok)
		}
	}
	for _, c := range []color.Color{nil, color.RGBA{R: 255, A: 255}, color.NRGBA{G: 255, B: 255, A: 128}, color.RGBA64{G: 65534, B: 65535, A: 65535}} {
		if _, ok := ExactName(c, names); ok {
			t.Errorf("unexpected exact match for %v", c)
		}
	}
	if _, ok := ExactName(aqua, nil); ok {
		t.Fatal("unexpected empty palette match")
	}
}
