package main

import (
	"fmt"
	"os"
	"strings"
	"unsafe"
)

var prefs = defaultPreferences()
var settingsPage bool
var settingsTab int
var startupEnabled bool
var startupError string

func loadSettings() {
	p, e := prefPath()
	if e == nil {
		if _, err := os.Stat(p); os.IsNotExist(err) {
			loadTheme()
			prefs.Dark = darkTheme
		} else if got, er := readPrefs(p); er == nil {
			prefs = got
		}
	}
	gestureEnabled = prefs.Gesture
	darkTheme = prefs.Dark
	recent = append([]string{}, prefs.Recent...)
	refreshStartup()
}
func persistSettings() {
	prefs.Gesture = gestureEnabled
	prefs.Dark = darkTheme
	prefs.Recent = append([]string{}, recent...)
	if p, e := prefPath(); e == nil {
		if e = writePrefs(p, prefs); e != nil {
			mainDetail = "設定尚未儲存：" + e.Error()
		}
	}
}
func refreshStartup() {
	on, e := startupRegistration()
	startupEnabled = on
	startupError = ""
	if e != nil {
		startupError = e.Error()
	}
}
func themeAccent() uintptr { return uintptr(chosenAccent(prefs)) }
func openSettings() {
	refreshStartup()
	if searchActive {
		closeSearch()
	}
	if workflowActive {
		closeWorkflow()
	}
	settingsPage = true
	settingsTab = 0
	showMain()
	invalid(mainHwnd)
}
func settingsBtn(r rect) rect { return rect{r.R - 137, 28, r.R - 29, 62} }
func settingsTabRect(r rect, idx int) rect {
	// Five tabs remain visible even at the supported minimum window width.
	w := (r.R - 58 - 4*8) / 5
	x := int32(29) + int32(idx)*(w+8)
	return rect{x, 81, x + w, 119}
}
func settingsRow(r rect, i int) rect {
	top := int32(136 + i*66)
	return rect{29, top, r.R - 29, top + 61}
}
func drawToggle(dc uintptr, r rect, on bool) {
	x := rect{r.R - 68, r.T + 17, r.R - 17, r.T + 44}
	fill := line
	if on {
		fill = themeAccent()
	}
	mattePill(dc, x, 14, fill, fill)
	knob := rect{x.L + 3, x.T + 3, x.L + 24, x.B - 3}
	if on {
		knob.L = x.R - 24
		knob.R = x.R - 3
	}
	ellipse(dc, knob, rgb(255, 255, 255), rgb(255, 255, 255))
}
func settingsRows() []struct {
	title, sub string
	typ        int
	on         bool
	value      string
} {
	if settingsTab == 0 {
		startupSub := "登入 Windows 時啟動，需自己開啟"
		if startupError != "" {
			startupSub = "無法讀取啟動項：" + startupError
		}
		return []struct {
			title, sub string
			typ        int
			on         bool
			value      string
		}{
			{"關閉視窗後仍在系統匣", "按 X 會隱藏；系統匣的結束才會退出", 0, prefs.CloseToTray, ""},
			{"開機啟動", startupSub, 0, startupEnabled, ""},
			{"登入時在背景啟動", "開機啟動時不顯示主視窗", 0, prefs.StartupMinimized, ""},
			{"Shift 拖曳手勢", "拖住檔案時按 Shift 開啟轉換輪盤", 0, gestureEnabled, ""},
			{"轉換音效", "成功時播放 Windows 系統提示音", 0, prefs.Sound, ""},
			{"完成通知", "顯示轉換成功或失敗的系統通知", 0, prefs.Notify, ""},
		}
	}
	if settingsTab == 3 {
		return []struct {
			title, sub string
			typ        int
			on         bool
			value      string
		}{
			{"介面質感", "柔光輪盤及卡片，或極簡平面，操作方式不變", 1, false, []string{"極簡", "柔光"}[prefs.WheelStyle]},
			{"輪盤出現位置", "放開檔案後，輪盤出現在滑鼠處或目前螢幕中央", 1, false, []string{"滑鼠旁", "螢幕中央"}[prefs.WheelPlacement]},
			{"顯示最近輸出", "主畫面可隱藏檔名紀錄，原有紀錄不會刪除", 0, prefs.ShowRecent, ""},
			{"自訂強調色", "用 Windows 色彩選擇器挑選任何顏色", 1, false, accentHex(chosenAccent(prefs))},
			{"還原外觀", "只還原外觀選項，不清除常用、流程或其他設定", 1, false, "還原"},
		}
	}
	if settingsTab == 4 {
		m := prefs.Media.normalized()
		return []struct {
			title, sub string
			typ        int
			on         bool
			value      string
		}{
			{"影音品質", "高品質、平衡或較小檔案（有損格式）", 1, false, mediaQualityNames[m.Quality]},
			{"影片最大尺寸", "保留長寬比，不放大影片；不影響指定工具", 1, false, mediaSizeNames[m.Size]},
			{"影片幀率", "保留原始，或固定 30 / 60 幀", 1, false, mediaFPSNames[m.FPS]},
		}
	}
	if settingsTab == 2 {
		mode := []string{"原檔旁", "下載資料夾", "自訂位置"}[prefs.OutputMode]
		custom := prefs.OutputPath
		if custom == "" {
			custom = "尚未選擇"
		}
		return []struct {
			title, sub string
			typ        int
			on         bool
			value      string
		}{
			{"輸出位置", "所有新增檔案均保留原始檔，檔名衝突自動編號", 1, false, mode},
			{"選擇自訂資料夾", custom, 1, false, "瀏覽…"},
			{"轉換後顯示檔案", "成功後在檔案總管中定位輸出", 0, prefs.Reveal, ""},
			{"JPG 品質", "一般 JPG 轉換品質，不影響壓縮工具", 1, false, fmt.Sprintf("%d%%", prefs.JPEGQuality)},
			{"輸出檔名", "保留動作名稱，依規則加前綴、後綴或日期", 1, false, filenameModeNames[prefs.FilenameMode]},
		}
	}
	size := "中"
	if prefs.WheelSize == 460 {
		size = "小"
	} else if prefs.WheelSize == 680 {
		size = "大"
	} else if prefs.WheelSize == 800 {
		size = "特大"
	}
	theme := "深色"
	if !darkTheme {
		theme = "淺色"
	}
	wheelTheme := []string{"深色", "淺色", "跟隨主視窗"}[prefs.WheelTheme]
	accentName := accents[prefs.Accent].name
	if prefs.CustomAccentEnabled {
		accentName = "自訂"
	}
	glyph := "格式圖示"
	if !prefs.Icons {
		glyph = "純文字"
	}
	return []struct {
		title, sub string
		typ        int
		on         bool
		value      string
	}{
		{"輪盤大小", "460 / 560 / 680 / 800 px（自動符合螢幕）", 1, false, size},
		{"主視窗主題", "主視窗獨立使用深色或淺色", 1, false, theme},
		{"強調色", "8 種配色，主視窗與輪盤同步", 1, false, accentName},
		{"格子圖示", "選擇格式標籤或更乾淨的純文字", 1, false, glyph},
		{"輪盤主題", "獨立深淺色，也可以跟隨主視窗", 1, false, wheelTheme},
		{"顯示格式說明", "關閉後仍可在中心查看選取的工具", 0, prefs.WheelHints, ""},
	}
}
func paintSettings(dc uintptr, r rect) {
	glassCanvas(dc, r)
	textDraw(dc, "設定", rect{30, 22, r.R - 145, 58}, 29, 750, white, false)
	textDraw(dc, "FormatWheel / Windows 0.11", rect{30, 57, r.R - 148, 77}, 12, 500, muted, false)
	drawButton(dc, settingsBtn(r), "返回", false)
	for i, label := range []string{"一般", "輪盤外觀", "輸出", "個人化", "影音"} {
		drawButton(dc, settingsTabRect(r, i), label, settingsTab == i)
	}
	for i, row := range settingsRows() {
		rr := settingsRow(r, i)
		glassCard(dc, rr, 15, false)
		textDraw(dc, row.title, rect{rr.L + 15, rr.T + 7, rr.R - 128, rr.T + 30}, 16, 650, white, false)
		textDraw(dc, row.sub, rect{rr.L + 15, rr.T + 31, rr.R - 92, rr.B - 7}, 12, 450, muted, false)
		if row.typ == 0 {
			drawToggle(dc, rr, row.on)
		} else {
			value := rect{rr.R - 109, rr.T + 12, rr.R - 15, rr.B - 12}
			mattePill(dc, value, 15, panel2, line)
			if (settingsTab == 1 && i == 2) || (settingsTab == 3 && i == 3) {
				sw := rect{value.L + 6, value.T + 8, value.L + 22, value.B - 8}
				mattePill(dc, sw, 7, themeAccent(), line)
				value.L += 22
			}
			textDraw(dc, row.value, value, 13, 650, white, true)
		}
	}
	dy := int32(136 + len(settingsRows())*66 + 5)
	if settingsTab == 0 {
		f := "未安裝"
		if ffmpegPath() != "" {
			f = "已找到"
		}
		p := "缺少"
		if pythonAvailable() {
			p = "可用"
		}
		textDraw(dc, "本機工具狀態", rect{29, dy, r.R - 29, dy + 22}, 14, 650, white, false)
		ocr := "未安裝"
		if ocrPath() != "" {
			ocr = "可用"
		}
		heic := "未安裝"
		if heifAvailable() {
			heic = "可用"
		}
		textDraw(dc, fmt.Sprintf("FFmpeg：%s  Runtime：%s  OCR：%s  HEIC：%s", f, p, ocr, heic), rect{29, dy + 24, r.R - 29, dy + 48}, 12, 450, muted, false)
		textDraw(dc, "設定儲存在本機。", rect{29, dy + 49, r.R - 170, dy + 86}, 12, 450, muted, false)
		drawButton(dc, rect{r.R - 162, dy + 49, r.R - 29, dy + 86}, "清除最近紀錄", false)
	} else if settingsTab == 4 {
		textDraw(dc, "僅一般有損影音轉檔；壓縮、無損、指定 720p 和 GIF 保持專用設定。", rect{29, dy, r.R - 29, dy + 40}, 13, 500, muted, false)
		textDraw(dc, "需要本機 FFmpeg。使用 CPU 編碼，無須額外 GPU 驅動。", rect{29, dy + 45, r.R - 29, dy + 75}, 12, 450, muted, false)
		textDraw(dc, "目前："+mediaOptionsDescription(prefs.Media), rect{29, dy + 85, r.R - 29, dy + 112}, 14, 650, white, false)
	} else if settingsTab == 1 || settingsTab == 3 {
		textDraw(dc, "輪盤預覽", rect{29, dy, r.R - 29, dy + 25}, 15, 650, white, false)
		drawButton(dc, rect{29, dy + 31, 177, dy + 70}, "開啟示範", false)
		textDraw(dc, "示範不讀取或轉換任何檔案", rect{190, dy + 32, r.R - 29, dy + 69}, 12, 450, muted, false)
	}
}
func settingsClick(p point, r rect) {
	if in(p, settingsBtn(r)) {
		settingsPage = false
		invalid(mainHwnd)
		return
	}
	for i := 0; i < 5; i++ {
		if in(p, settingsTabRect(r, i)) {
			settingsTab = i
			invalid(mainHwnd)
			return
		}
	}
	for i := range settingsRows() {
		if in(p, settingsRow(r, i)) {
			if settingsTab == 0 {
				switch i {
				case 0:
					prefs.CloseToTray = !prefs.CloseToTray
				case 1:
					if e := setStartupRegistration(!startupEnabled); e != nil {
						pMessage.Call(mainHwnd, ptr(unsafe.Pointer(wp("設定失敗："+e.Error()))), ptr(unsafe.Pointer(wp("開機啟動"))), 0x30)
					}
					refreshStartup()
				case 2:
					prefs.StartupMinimized = !prefs.StartupMinimized
				case 3:
					gestureEnabled = !gestureEnabled
					if !gestureEnabled && dragMode {
						hideWheel()
					}
				case 4:
					prefs.Sound = !prefs.Sound
				case 5:
					prefs.Notify = !prefs.Notify
				}
			} else if settingsTab == 3 {
				switch i {
				case 0:
					prefs.WheelStyle = (prefs.WheelStyle + 1) % 2
				case 1:
					prefs.WheelPlacement = (prefs.WheelPlacement + 1) % 2
				case 2:
					prefs.ShowRecent = !prefs.ShowRecent
				case 3:
					selectCustomAccent()
				case 4:
					resetAppearance(&prefs)
					darkTheme = prefs.Dark
					applyTheme()
				}
			} else if settingsTab == 4 {
				switch i {
				case 0:
					prefs.Media.Quality = (prefs.Media.Quality + 1) % len(mediaQualityNames)
				case 1:
					prefs.Media.Size = (prefs.Media.Size + 1) % len(mediaSizeNames)
				case 2:
					prefs.Media.FPS = (prefs.Media.FPS + 1) % len(mediaFPSNames)
				}
			} else if settingsTab == 2 {
				switch i {
				case 0:
					prefs.OutputMode = (prefs.OutputMode + 1) % 3
				case 1:
					p, e := pickFolder("選擇 FormatWheel 輸出資料夾")
					if e != nil {
						pMessage.Call(mainHwnd, ptr(unsafe.Pointer(wp(e.Error()))), ptr(unsafe.Pointer(wp("輸出設定"))), 0x30)
					} else if p != "" {
						prefs.OutputPath = p
						prefs.OutputMode = 2
					}
				case 2:
					prefs.Reveal = !prefs.Reveal
				case 3:
					choices := []int{70, 85, 90, 95, 100}
					idx := 0
					for j, v := range choices {
						if v == prefs.JPEGQuality {
							idx = (j + 1) % len(choices)
							break
						}
					}
					prefs.JPEGQuality = choices[idx]
				case 4:
					prefs.FilenameMode = (prefs.FilenameMode + 1) % len(filenameModeNames)
				}
			} else {
				switch i {
				case 0:
					switch prefs.WheelSize {
					case 460:
						prefs.WheelSize = 560
					case 560:
						prefs.WheelSize = 680
					case 680:
						prefs.WheelSize = 800
					default:
						prefs.WheelSize = 460
					}
				case 1:
					darkTheme = !darkTheme
					prefs.Dark = darkTheme
					applyTheme()
				case 2:
					prefs.CustomAccentEnabled = false
					prefs.Accent = (prefs.Accent + 1) % len(accents)
					applyTheme()
				case 3:
					prefs.Icons = !prefs.Icons
				case 4:
					prefs.WheelTheme = (prefs.WheelTheme + 1) % 3
				case 5:
					prefs.WheelHints = !prefs.WheelHints
				}
			}
			persistSettings()
			invalid(mainHwnd)
			invalid(wheelHwnd)
			return
		}
	}
	if settingsTab == 0 {
		dy := int32(136 + len(settingsRows())*66 + 5)
		if in(p, rect{r.R - 162, dy + 49, r.R - 29, dy + 86}) {
			r, _, _ := pMessage.Call(mainHwnd, ptr(unsafe.Pointer(wp("清除最近轉檔的清單？這不會刪除任何檔案。"))), ptr(unsafe.Pointer(wp("清除紀錄"))), 0x24)
			if r == 6 {
				recent = nil
				persistSettings()
				invalid(mainHwnd)
			}
			return
		}
	}
	if settingsTab == 1 || settingsTab == 3 {
		dy := int32(136 + len(settingsRows())*66 + 5)
		if in(p, rect{29, dy + 31, 177, dy + 70}) {
			showDemoWheel()
		}
	}
}
func revealRecent(p string) {
	if strings.Contains(p, "\"") {
		return
	}
	if _, e := os.Stat(p); e != nil {
		pMessage.Call(mainHwnd, ptr(unsafe.Pointer(wp("檔案已移動或不存在。"))), ptr(unsafe.Pointer(wp("最近轉換"))), 0x30)
		return
	}
	pShellExec.Call(mainHwnd, ptr(unsafe.Pointer(wp("open"))), ptr(unsafe.Pointer(wp("explorer.exe"))), ptr(unsafe.Pointer(wp("/select,\""+p+"\""))), 0, 1)
}
