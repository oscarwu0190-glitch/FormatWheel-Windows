package main

import (
	"reflect"
	"testing"
)

func TestAppearanceMigration(t *testing.T) {
	p, e := decodePrefs([]byte(`{"wheelSize":680,"dark":false,"accent":3,"icons":false}`))
	if e != nil || p.WheelSize != 680 || p.Dark || p.Accent != 3 || p.Icons || !p.WheelHints || !p.ShowRecent || p.WheelTheme != 0 {
		t.Fatal(p, e)
	}
	q, e := decodePrefs([]byte(`{"wheelSize":800,"wheelStyle":0,"wheelPlacement":1,"wheelTheme":2,"customAccentEnabled":true,"customAccent":0,"wheelHints":false,"showRecent":false}`))
	if e != nil || q.WheelSize != 800 || q.WheelStyle != 0 || q.WheelPlacement != 1 || q.WheelHints || q.ShowRecent || chosenAccent(q) != 0 {
		t.Fatal(q, e)
	}
	bad, e := decodePrefs([]byte(`{"wheelTheme":99,"wheelStyle":-1,"wheelPlacement":10,"accent":100,"customAccentEnabled":true,"customAccent":16777216}`))
	if e != nil || bad.WheelTheme != 0 || bad.WheelStyle != 1 || bad.WheelPlacement != 0 || bad.Accent != 0 || bad.CustomAccentEnabled {
		t.Fatal(bad, e)
	}
}
func TestPaletteContrast(t *testing.T) {
	p := defaultPreferences()
	custom := []colorRef{0, 0xffffff, colorRGB(127, 127, 127), colorRGB(50, 50, 50), colorRGB(255, 0, 10)}
	for _, a := range accents {
		custom = append(custom, a.color)
	}
	for _, a := range custom {
		for _, theme := range []int{0, 1, 2} {
			for _, dark := range []bool{false, true} {
				p.Dark = dark
				p.WheelTheme = theme
				p.CustomAccentEnabled = true
				p.CustomAccent = uint32(a)
				q := wheelColors(p)
				for _, pair := range [][2]colorRef{{q.accentInk, q.base}, {q.chipInk, q.chip}, {q.ink, q.sector}, {q.faint, q.sector}, {accentFillInk(a), a}} {
					if c := contrast(pair[0], pair[1]); c < 4.5 {
						t.Fatalf("color %s theme %d dark %t contrast %.2f", accentHex(a), theme, dark, c)
					}
				}
			}
		}
	}
}
func TestAppearanceResetPreservesOtherSettings(t *testing.T) {
	p := defaultPreferences()
	p.OutputPath = "test"
	p.OutputMode = 2
	p.Recent = []string{"a"}
	p.Sound = false
	p.WheelSize = 800
	p.CustomAccentEnabled = true
	p.CustomAccent = 0xff
	p.Dark = false
	p.WheelHints = false
	p.ShowRecent = false
	resetAppearance(&p)
	want := defaultPreferences()
	want.OutputPath = "test"
	want.OutputMode = 2
	want.Recent = []string{"a"}
	want.Sound = false
	if !reflect.DeepEqual(p, want) {
		t.Fatal(p)
	}
}
func TestProgressFraction(t *testing.T) {
	for _, i := range []struct {
		done, total int
		want        float64
	}{{0, 2, 0}, {1, 2, .5}, {2, 2, 1}, {3, 2, 1}, {2, 0, 0}, {-1, 2, 0}} {
		if progressFraction(i.done, i.total) != i.want {
			t.Fatal(i)
		}
	}
}
