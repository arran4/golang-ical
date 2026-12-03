package color_test

import (
	"fmt"
	"image/color"

	icalcolor "github.com/arran4/golang-ical/helpers/color"
)

func ExampleExactName() {
	// Supply colornames.Map from golang.org/x/image/colornames in applications.
	names := map[string]color.RGBA{"red": {R: 255, A: 255}}
	name, ok := icalcolor.ExactName(color.RGBA{R: 255, A: 255}, names)
	fmt.Println(name, ok)
	// Output: red true
}

func ExampleFormatHex() {
	value, err := icalcolor.FormatHex(color.NRGBA{R: 0x12, G: 0x34, B: 0x56, A: 255})
	fmt.Println(value, err)
	// Output: #123456 <nil>
}
