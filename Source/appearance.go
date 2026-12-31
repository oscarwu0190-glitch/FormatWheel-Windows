package main

import (
	"fmt"
	"math"
)

// Native COLORREF palette helpers. Pure Go keeps color and contrast rules testable.
type colorRef uint32

func colorRGB(r, g, b uint32) colorRef { return colorRef(r | g<<8 | b<<16) }

var accents = []struct {
	name  string
	color colorRef
}{
	{"橘色", colorRGB(255, 139, 53)}, {"藍色", colorRGB(85, 161, 255)}, {"綠色", colorRGB(90, 206, 145)}, {"紫色", colorRGB(186, 129, 254)},
	{"珊瑚紅", colorRGB(246, 116, 125)}, {"青色", colorRGB(65, 202, 208)}, {"金黃", colorRGB(239, 196, 80)}, {"銀灰", colorRGB(186, 194, 207)},
}

func blendColor(a, b colorRef, t float64) colorRef {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	var c colorRef
	for _, sh := range []uint{0, 8, 16} {
		x, y := float64(a>>sh&255), float64(b>>sh&255)
		c |= colorRef(math.Round(x+(y-x)*t)) << sh
	}
	return c
}
func relativeLuminance(c colorRef) float64 {
	f := func(v colorRef) float64 {
		x := float64(v&255) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+.055)/1.055, 2.4)
	}
	return .2126*f(c) + .7152*f(c>>8) + .0722*f(c>>16)
}
func contrast(a, b colorRef) float64 {
	x, y := relativeLuminance(a), relativeLuminance(b)
	if x < y {
		x, y = y, x
	}
	return (x + .05) / (y + .05)
}
func contrastText(accent, bg colorRef) colorRef {
	if contrast(accent, bg) >= 4.5 {
		return accent
	}
	black, white := colorRGB(0, 0, 0), colorRGB(255, 255, 255)
	end := black
	if contrast(white, bg) > contrast(black, bg) {
		end = white
	}
	for i := 1; i <= 20; i++ {
		c := blendColor(accent, end, float64(i)/20)
		if contrast(c, bg) >= 4.5 {
			return c
		}
	}
	return end
}
func accentFillInk(c colorRef) colorRef {
	dark, light := colorRGB(0, 0, 0), colorRGB(255, 255, 255)
	if contrast(dark, c) >= contrast(light, c) {
		return dark
	}
	return light
}

type wheelPalette struct {
	base, rim, sector, sectorTop, disabled, ink, faint, disabledInk, accent, accentInk, chip, chipInk colorRef
}

func resolveWheelDark(p Preferences) bool {
	switch p.WheelTheme {
	case 1:
		return false
	case 2:
		return p.Dark
	default:
		return true
	}
}
func chosenAccent(p Preferences) colorRef {
	if p.CustomAccentEnabled && p.CustomAccent <= 0xffffff {
		return colorRef(p.CustomAccent)
	}
	if p.Accent < 0 || p.Accent >= len(accents) {
		return accents[0].color
	}
	return accents[p.Accent].color
}
func accentHex(c colorRef) string {
	return fmt.Sprintf("#%02X%02X%02X", c&255, (c>>8)&255, (c>>16)&255)
}
func wheelColors(p Preferences) wheelPalette {
	a := chosenAccent(p)
	base, rim, sector, top, disabled, ink, faint, di := colorRGB(18, 19, 22), colorRGB(47, 49, 54), colorRGB(31, 33, 37), colorRGB(44, 47, 52), colorRGB(26, 28, 31), colorRGB(245, 246, 248), colorRGB(178, 182, 190), colorRGB(135, 139, 147)
	if !resolveWheelDark(p) {
		base, rim, sector, top, disabled, ink, faint, di = colorRGB(244, 246, 249), colorRGB(212, 218, 226), colorRGB(255, 255, 255), colorRGB(250, 251, 253), colorRGB(234, 237, 242), colorRGB(24, 28, 35), colorRGB(77, 85, 98), colorRGB(105, 113, 125)
	}
	chip := blendColor(sector, a, .16)
	return wheelPalette{base, rim, sector, top, disabled, ink, faint, di, a, contrastText(a, base), chip, contrastText(a, chip)}
}
func resetAppearance(p *Preferences) {
	d := defaultPreferences()
	p.WheelSize, p.Dark, p.Accent, p.Icons = d.WheelSize, d.Dark, d.Accent, d.Icons
	p.CustomAccentEnabled, p.CustomAccent = d.CustomAccentEnabled, d.CustomAccent
	p.WheelTheme, p.WheelStyle, p.WheelHints, p.WheelPlacement, p.ShowRecent = d.WheelTheme, d.WheelStyle, d.WheelHints, d.WheelPlacement, d.ShowRecent
}
func progressFraction(done, total int) float64 {
	if total <= 0 || done <= 0 {
		return 0
	}
	if done >= total {
		return 1
	}
	return float64(done) / float64(total)
}
