package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type Preferences struct {
	CloseToTray         bool             `json:"closeToTray"`
	StartupMinimized    bool             `json:"startupMinimized"`
	Gesture             bool             `json:"gesture"`
	Sound               bool             `json:"sound"`
	Notify              bool             `json:"notify"`
	WheelSize           int              `json:"wheelSize"`
	Dark                bool             `json:"dark"`
	Accent              int              `json:"accent"`
	CustomAccentEnabled bool             `json:"customAccentEnabled"`
	CustomAccent        uint32           `json:"customAccent"`
	WheelTheme          int              `json:"wheelTheme"`
	WheelStyle          int              `json:"wheelStyle"`
	WheelHints          bool             `json:"wheelHints"`
	WheelPlacement      int              `json:"wheelPlacement"`
	ShowRecent          bool             `json:"showRecent"`
	Icons               bool             `json:"icons"`
	Recent              []string         `json:"recent"`
	OutputMode          int              `json:"outputMode"`
	OutputPath          string           `json:"outputPath"`
	Reveal              bool             `json:"reveal"`
	FilenameMode        int              `json:"filenameMode"`
	Media               MediaOptions     `json:"media"`
	JPEGQuality         int              `json:"jpegQuality"`
	Workflows           []SavedWorkflow  `json:"workflows,omitempty"`
	Favorites           []FavoriteAction `json:"favorites,omitempty"`
}

func defaultPreferences() Preferences {
	return Preferences{CloseToTray: true, StartupMinimized: true, Gesture: true, Sound: true, Notify: true, WheelSize: 560, Dark: true, Icons: true, WheelHints: true, ShowRecent: true, WheelStyle: 1, JPEGQuality: 90}
}
func prefPath() (string, error) {
	root := os.Getenv("LOCALAPPDATA")
	if root == "" {
		var e error
		root, e = os.UserConfigDir()
		if e != nil {
			return "", e
		}
	}
	return filepath.Join(root, "FluxFormatWheel", "settings.json"), nil
}
func decodePrefs(data []byte) (Preferences, error) {
	p := defaultPreferences()
	if err := json.Unmarshal(data, &p); err != nil {
		return defaultPreferences(), err
	}
	if p.WheelSize != 460 && p.WheelSize != 560 && p.WheelSize != 680 && p.WheelSize != 800 {
		p.WheelSize = 560
	}
	if p.Accent < 0 || p.Accent >= len(accents) {
		p.Accent = 0
	}
	if p.CustomAccent > 0xffffff {
		p.CustomAccent = 0
		p.CustomAccentEnabled = false
	}
	if p.WheelTheme < 0 || p.WheelTheme > 2 {
		p.WheelTheme = 0
	}
	if p.WheelStyle < 0 || p.WheelStyle > 1 {
		p.WheelStyle = 1
	}
	if p.WheelPlacement < 0 || p.WheelPlacement > 1 {
		p.WheelPlacement = 0
	}
	if p.OutputMode < 0 || p.OutputMode > 2 {
		p.OutputMode = 0
	}
	p.FilenameMode = boundedChoice(p.FilenameMode, len(filenameModeNames))
	p.Media = p.Media.normalized()
	if p.JPEGQuality < 35 || p.JPEGQuality > 100 {
		p.JPEGQuality = 90
	}
	if len(p.Favorites) > 100 {
		p.Favorites = p.Favorites[:100]
	}
	if len(p.Workflows) > 12 {
		p.Workflows = p.Workflows[:12]
	}
	if len(p.Recent) > 8 {
		p.Recent = p.Recent[:8]
	}
	return p, nil
}
func readPrefs(path string) (Preferences, error) {
	b, e := os.ReadFile(path)
	if errors.Is(e, os.ErrNotExist) {
		return defaultPreferences(), nil
	}
	if e != nil {
		return defaultPreferences(), e
	}
	return decodePrefs(b)
}
func writePrefs(path string, p Preferences) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	b, e := json.MarshalIndent(p, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".formatwheel-prefs-")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(tmp, path)
}
func recordRecent(old, newFiles []string) []string {
	result := []string{}
	seen := map[string]bool{}
	for _, list := range [][]string{newFiles, old} {
		for _, p := range list {
			if p != "" && !seen[p] {
				seen[p] = true
				result = append(result, p)
				if len(result) >= 8 {
					return result
				}
			}
		}
	}
	return result
}
