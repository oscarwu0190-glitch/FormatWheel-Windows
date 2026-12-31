package main

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestPreferencesRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	p, e := readPrefs(path)
	if e != nil || !p.CloseToTray || !p.StartupMinimized || p.WheelSize != 560 {
		t.Fatal(p, e)
	}
	p.CloseToTray = false
	p.WheelSize = 680
	p.Recent = []string{"report.pdf"}
	p.Sound = false
	if e = writePrefs(path, p); e != nil {
		t.Fatal(e)
	}
	got, e := readPrefs(path)
	if e != nil || !reflect.DeepEqual(got, p) {
		t.Fatal(got, e)
	}
	p.Sound = true
	if e = writePrefs(path, p); e != nil {
		t.Fatal(e)
	}
	got, e = readPrefs(path)
	if e != nil || !got.Sound {
		t.Fatal(got, e)
	}
}
func TestPreferencesDefaults(t *testing.T) {
	p, e := decodePrefs([]byte(`{"wheelSize":123,"accent":888,"sound":false}`))
	if e != nil || p.WheelSize != 560 || p.Accent != 0 || !p.CloseToTray || p.Sound {
		t.Fatal(p, e)
	}
}
func TestRecentDedup(t *testing.T) {
	got := recordRecent([]string{"a", "b", "c"}, []string{"b", "d", "b"})
	if !reflect.DeepEqual(got, []string{"b", "d", "a", "c"}) {
		t.Fatal(got)
	}
}
