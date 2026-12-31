package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type point struct{ X, Y int32 }
type rect struct{ L, T, R, B int32 }
type wndclass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	IconSmall                          uintptr
}
type msg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
	Private        uint32
}
type paintstruct struct {
	Hdc                uintptr
	Erase              int32
	Rc                 rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type monitorinfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}
type openfilename struct {
	Size                 uint32
	Owner, Instance      uintptr
	Filter, CustomFilter *uint16
	MaxCust, FilterIndex uint32
	File                 *uint16
	MaxFile              uint32
	FileTitle            *uint16
	MaxFileTitle         uint32
	InitialDir, Title    *uint16
	Flags                uint32
	FileOffset, FileExt  uint16
	DefExt               *uint16
	CustData, Hook       uintptr
	Template             *uint16
	Reserved             uintptr
	Reserved2, FlagsEx   uint32
}
type notifyicon struct {
	Size                uint32
	Hwnd                uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	TimeoutVersion      uint32
	InfoTitle           [64]uint16
	InfoFlags           uint32
	Guid                [16]byte
	BalloonIcon         uintptr
}

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	comdlg32          = syscall.NewLazyDLL("comdlg32.dll")
	pRegister         = user32.NewProc("RegisterClassExW")
	pCreate           = user32.NewProc("CreateWindowExW")
	pDef              = user32.NewProc("DefWindowProcW")
	pShow             = user32.NewProc("ShowWindow")
	pUpdate           = user32.NewProc("UpdateWindow")
	pDestroy          = user32.NewProc("DestroyWindow")
	pQuit             = user32.NewProc("PostQuitMessage")
	pGetMsg           = user32.NewProc("GetMessageW")
	pTranslate        = user32.NewProc("TranslateMessage")
	pDispatch         = user32.NewProc("DispatchMessageW")
	pInvalidate       = user32.NewProc("InvalidateRect")
	pBegin            = user32.NewProc("BeginPaint")
	pEnd              = user32.NewProc("EndPaint")
	pClient           = user32.NewProc("GetClientRect")
	pSetPos           = user32.NewProc("SetWindowPos")
	pCursor           = user32.NewProc("GetCursorPos")
	pScreenClient     = user32.NewProc("ScreenToClient")
	pKey              = user32.NewProc("GetAsyncKeyState")
	pKillTimer        = user32.NewProc("KillTimer")
	pRegisterMessage  = user32.NewProc("RegisterWindowMessageW")
	pIsIconic         = user32.NewProc("IsIconic")
	pSetTimer         = user32.NewProc("SetTimer")
	pPost             = user32.NewProc("PostMessageW")
	pMonitor          = user32.NewProc("MonitorFromPoint")
	pMonitorInfo      = user32.NewProc("GetMonitorInfoW")
	pSetForeground    = user32.NewProc("SetForegroundWindow")
	pFill             = user32.NewProc("FillRect")
	pDrawText         = user32.NewProc("DrawTextW")
	pLoadCursor       = user32.NewProc("LoadCursorW")
	pLoadIcon         = user32.NewProc("LoadIconW")
	pGetDpi           = user32.NewProc("SetProcessDpiAwarenessContext")
	pMessage          = user32.NewProc("MessageBoxW")
	pBeep             = user32.NewProc("MessageBeep")
	pCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pSelect           = gdi32.NewProc("SelectObject")
	pDelete           = gdi32.NewProc("DeleteObject")
	pDeleteDC         = gdi32.NewProc("DeleteDC")
	pBlt              = gdi32.NewProc("BitBlt")
	pBrush            = gdi32.NewProc("CreateSolidBrush")
	pPen              = gdi32.NewProc("CreatePen")
	pRound            = gdi32.NewProc("RoundRect")
	pEllipse          = gdi32.NewProc("Ellipse")
	pPoly             = gdi32.NewProc("Polygon")
	pSetBk            = gdi32.NewProc("SetBkMode")
	pSetText          = gdi32.NewProc("SetTextColor")
	pFont             = gdi32.NewProc("CreateFontW")
	pStock            = gdi32.NewProc("GetStockObject")
	pModule           = kernel32.NewProc("GetModuleHandleW")
	pAlloc            = kernel32.NewProc("GlobalAlloc")
	pLock             = kernel32.NewProc("GlobalLock")
	pUnlock           = kernel32.NewProc("GlobalUnlock")
	pFree             = kernel32.NewProc("GlobalFree")
	pOpenClip         = user32.NewProc("OpenClipboard")
	pEmptyClip        = user32.NewProc("EmptyClipboard")
	pSetClip          = user32.NewProc("SetClipboardData")
	pCloseClip        = user32.NewProc("CloseClipboard")
	pDragFiles        = shell32.NewProc("DragQueryFileW")
	pDragFinish       = shell32.NewProc("DragFinish")
	pDragAccept       = shell32.NewProc("DragAcceptFiles")
	pShellExec        = shell32.NewProc("ShellExecuteW")
	pNotify           = shell32.NewProc("Shell_NotifyIconW")

	pOpenFile                              = comdlg32.NewProc("GetOpenFileNameW")
	pCreateMenu                            = user32.NewProc("CreatePopupMenu")
	pAppendMenu                            = user32.NewProc("AppendMenuW")
	pTrackMenu                             = user32.NewProc("TrackPopupMenu")
	pDestroyMenu                           = user32.NewProc("DestroyMenu")
	instance, mainHwnd, wheelHwnd, appIcon uintptr

	mainStatus                          = "拖入檔案，即可開始轉檔。"
	mainDetail                          = "轉檔全程在這台電腦完成，不上傳。"
	recent                              []string
	busy, gestureEnabled, exitRequested bool
	wheelVisible, dragMode, toolPage    bool
	demoWheel                           bool
	pageIndex                           int
	pageCount                           int
	wheelPageTitle                      string
	wheelPagePaths                      []string
	wheelReasons                        []string
	wheelPaths                          []string
	wheelActions                        []Action
	wheelKind                           string
	dragCanceled                        bool
	selection                           selectionGate
	trayReady                           bool
	taskbarCreated                      uint32
	hover                                     = -1
	wheelSize                           int32 = 560
	wheelShownAt                        time.Time
	prevLeft, prevShift, prevEsc        bool
	downPoint                           point
	releasedAt                          time.Time
	fontCache                           = map[string]uintptr{}
	resultMu                            sync.Mutex
	pendingResult                       *Result
	jobCancel                           context.CancelFunc
	jobCanceling                        bool
	clipPending                         string
)

const (
	wmDestroy          = 0x0002
	wmPaint            = 0x000F
	wmClose            = 0x0010
	wmSize             = 0x0005
	wmTimer            = 0x0113
	wmMouseMove        = 0x0200
	wmLButtonUp        = 0x0202
	wmDropFiles        = 0x0233
	wmKeyDown          = 0x0100
	wmApp              = 0x8000
	trayMsg            = wmApp + 1
	resultMsg          = wmApp + 2
	showMsg            = wmApp + 3
	progressMsg        = wmApp + 4
	wmLButtonDown      = 0x0201
	wsOverlappedWindow = 0x00CF0000
	wsPopup            = 0x80000000
	wsClipChildren     = 0x02000000
	wsExTopmost        = 0x00000008
	wsExToolwindow     = 0x00000080
	wsExNoActivate     = 0x08000000
	wsExLayered        = 0x00080000
)

func ptr(v unsafe.Pointer) uintptr { return uintptr(v) }
func wp(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}
func i32(x int32) uintptr        { return uintptr(int64(x)) }
func rgb(r, g, b uint32) uintptr { return uintptr(r | (g << 8) | (b << 16)) }

var (
	bg        = rgb(21, 23, 28)
	panel     = rgb(31, 34, 41)
	panel2    = rgb(38, 42, 49)
	line      = rgb(60, 65, 74)
	white     = rgb(237, 241, 247)
	muted     = rgb(154, 166, 179)
	amber     = rgb(255, 170, 86)
	darkAmber = rgb(91, 59, 37)
	green     = rgb(117, 216, 170)
	red       = rgb(248, 120, 117)
	disabled  = rgb(94, 101, 112)
)

func client(hwnd uintptr) rect { var r rect; pClient.Call(hwnd, ptr(unsafe.Pointer(&r))); return r }
func cursor() point            { var p point; pCursor.Call(ptr(unsafe.Pointer(&p))); return p }
func clientCursor(hwnd uintptr) point {
	p := cursor()
	pScreenClient.Call(hwnd, ptr(unsafe.Pointer(&p)))
	return p
}
func keyDown(v int) bool { r, _, _ := pKey.Call(uintptr(v)); return r&0x8000 != 0 }
func invalid(hwnd uintptr) {
	if hwnd != 0 {
		pInvalidate.Call(hwnd, 0, 0)
	}
}
func clampi(x, a, b int32) int32 {
	if b < a {
		return a
	}
	if x < a {
		return a
	}
	if x > b {
		return b
	}
	return x
}
func in(p point, r rect) bool { return p.X >= r.L && p.X < r.R && p.Y >= r.T && p.Y < r.B }
func localPoint(lp uintptr) point {
	return point{int32(int16(lp & 0xffff)), int32(int16((lp >> 16) & 0xffff))}
}
func solid(dc uintptr, r rect, c uintptr) {
	b, _, _ := pBrush.Call(c)
	pFill.Call(dc, ptr(unsafe.Pointer(&r)), b)
	pDelete.Call(b)
}
func shape(dc uintptr, r rect, c, stroke uintptr, rad int32, ellipse bool) {
	b, _, _ := pBrush.Call(c)
	pen, _, _ := pPen.Call(0, 1, stroke)
	ob, _, _ := pSelect.Call(dc, b)
	op, _, _ := pSelect.Call(dc, pen)
	if ellipse {
		pEllipse.Call(dc, i32(r.L), i32(r.T), i32(r.R), i32(r.B))
	} else {
		pRound.Call(dc, i32(r.L), i32(r.T), i32(r.R), i32(r.B), i32(rad), i32(rad))
	}
	pSelect.Call(dc, ob)
	pSelect.Call(dc, op)
	pDelete.Call(b)
	pDelete.Call(pen)
}
func round(dc uintptr, r rect, c, stroke uintptr, rad int32) {
	if !aaRound(dc, r, c, stroke, rad/2) {
		shape(dc, r, c, stroke, rad, false)
	}
}
func ellipse(dc uintptr, r rect, c, stroke uintptr) {
	if !fillEllipseAA(dc, r, stroke) || !fillEllipseAA(dc, rect{r.L + 1, r.T + 1, r.R - 1, r.B - 1}, c) {
		shape(dc, r, c, stroke, 0, true)
	}
}
func polygon(dc uintptr, points []point, c, stroke uintptr) {
	if fillPolyAA(dc, points, c) {
		return
	}
	if len(points) == 0 {
		return
	}
	b, _, _ := pBrush.Call(c)
	pen, _, _ := pPen.Call(0, 1, stroke)
	ob, _, _ := pSelect.Call(dc, b)
	op, _, _ := pSelect.Call(dc, pen)
	pPoly.Call(dc, ptr(unsafe.Pointer(&points[0])), uintptr(len(points)))
	pSelect.Call(dc, ob)
	pSelect.Call(dc, op)
	pDelete.Call(b)
	pDelete.Call(pen)
}
func font(px int, weight int, face string) uintptr {
	k := fmt.Sprintf("%d:%d:%s", px, weight, face)
	if h := fontCache[k]; h != 0 {
		return h
	}
	h, _, _ := pFont.Call(uintptr(int64(-px)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, ptr(unsafe.Pointer(wp(face))))
	fontCache[k] = h
	return h
}
func uiFace(s string) string {
	for _, c := range s {
		if c > 127 {
			return "Microsoft JhengHei UI"
		}
	}
	return "Segoe UI"
}
func textDraw(dc uintptr, s string, r rect, px, weight int, c uintptr, center bool) {
	if s == "" {
		return
	}
	old, _, _ := pSelect.Call(dc, font(px, weight, uiFace(s)))
	pSetBk.Call(dc, 1)
	pSetText.Call(dc, c)
	flags := uintptr(0x20 | 0x4 | 0x8000 | 0x800)
	if center {
		flags |= 1
	}
	pDrawText.Call(dc, ptr(unsafe.Pointer(wp(s))), ^uintptr(0), ptr(unsafe.Pointer(&r)), flags)
	pSelect.Call(dc, old)
}
func rowsDraw(dc uintptr, s string, r rect, px, weight int, c uintptr) {
	old, _, _ := pSelect.Call(dc, font(px, weight, uiFace(s)))
	pSetBk.Call(dc, 1)
	pSetText.Call(dc, c)
	pDrawText.Call(dc, ptr(unsafe.Pointer(wp(s))), ^uintptr(0), ptr(unsafe.Pointer(&r)), 0x10|0x800|0x8000)
	pSelect.Call(dc, old)
}
func drawButton(dc uintptr, r rect, label string, accent bool) {
	glassCard(dc, r, (r.B-r.T)/2, accent)
	tc := white
	if accent {
		tc = uintptr(accentFillInk(colorRef(themeAccent())))
	}
	textDraw(dc, label, r, 15, 610, tc, true)
}
func mainButtons(r rect) (choose, open, shift, quit rect) {
	w, h := r.R, r.B
	return rect{51, 208, 243, 255}, rect{29, h - 59, 209, h - 17}, rect{220, h - 59, w - 124, h - 17}, rect{w - 112, h - 59, w - 29, h - 17}
}
func themeButton(r rect) rect { return rect{r.R - 137, 28, r.R - 29, 62} }

var jobDone, jobTotal int

func paintMain(dc uintptr, r rect) {
	glassCanvas(dc, r)
	w, h := r.R, r.B
	// Quiet branding, crisp monochrome typography, one visually distinct primary action.
	brandDial(dc, rect{30, 26, 77, 73})
	textDraw(dc, "FormatWheel", rect{89, 22, w - 268, 55}, 27, 700, white, false)
	textDraw(dc, "FILE CONVERTER   /   0.11", rect{90, 55, w - 268, 75}, 12, 600, muted, false)
	drawButton(dc, settingsBtn(r), "設定", false)
	drawButton(dc, searchMainButton(r), "搜尋工具", false)
	hero := rect{28, 91, w - 28, 279}
	glassCard(dc, hero, 27, false)
	// More breathing room, editorial text alignment, machined-aluminum dial on the right.
	textDraw(dc, "LOCAL CONVERSION", rect{52, 107, w - 227, 131}, 12, 650, muted, false)
	textDraw(dc, "拖放檔案，輕鬆轉換", rect{50, 131, w - 227, 173}, 27, 700, white, false)
	textDraw(dc, "拖曳時按 Shift，或直接選擇檔案。", rect{52, 173, w - 227, 199}, 14, 450, muted, false)
	choose, open, shift, quit := mainButtons(r)
	drawButton(dc, choose, "＋  選擇檔案", true)
	drawButton(dc, workflowMainButton(r), "連續動作", false)
	brandDial(dc, rect{w - 197, 117, w - 58, 256})
	textDraw(dc, "快速工具", rect{30, 290, w - 30, 313}, 16, 650, white, false)
	gap := int32(12)
	cw := (w - 56 - 2*gap) / 3
	fs := []struct{ title, detail, glyph string }{{"AI 去背", "透明 PNG", "AI"}, {"Office", "Word / Excel / PPT", "DOC"}, {"PDF", "圖片、表格、拆頁", "PDF"}}
	for j, f := range fs {
		x := int32(28) + int32(j)*(cw+gap)
		rr := rect{x, 318, x + cw, 412}
		glassCard(dc, rr, 22, false)
		icon := rect{x + 14, 343, x + 56, 385}
		mattePill(dc, icon, 13, featureColor(""), line)
		textDraw(dc, f.glyph, icon, 12, 700, featureInk(""), true)
		textDraw(dc, f.title, rect{x + 65, 336, x + cw - 9, 365}, 17, 680, white, false)
		// Details sit beside the badge where they fit, not in extra colored capsules.
		textDraw(dc, f.detail, rect{x + 65, 366, x + cw - 8, 389}, 12, 500, muted, false)
	}
	// Status and output are intentionally flat, visually separated with a hairline.
	solid(dc, rect{29, 433, w - 29, 434}, line)
	c := green
	if busy {
		c = accentInk
	}
	if strings.Contains(mainStatus, "失敗") {
		c = red
	}
	ellipse(dc, rect{32, 449, 42, 459}, c, c)
	end := w - 38
	if busy {
		end = w - 141
		label := "取消"
		if jobCanceling {
			label = "取消中"
		}
		drawButton(dc, cancelRect(r), label, false)
	}
	textDraw(dc, mainStatus, rect{51, 438, end, 465}, 16, 650, white, false)
	textDraw(dc, mainDetail, rect{51, 466, end, 490}, 13, 450, muted, false)
	if busy && jobTotal > 0 {
		track := rect{51, 490, end, 496}
		mattePill(dc, track, 3, panel2, line)
		width := int32(progressFraction(jobDone, jobTotal) * float64(track.R-track.L))
		if width >= 3 {
			mattePill(dc, rect{track.L, track.T, track.L + width, track.B}, 3, themeAccent(), themeAccent())
		}
	}
	solid(dc, rect{29, 499, w - 29, 500}, line)
	textDraw(dc, "最近輸出", rect{30, 507, w - 30, 531}, 15, 650, white, false)
	if !prefs.ShowRecent {
		textDraw(dc, "已隱藏最近輸出（可在個人化設定開啟）", rect{30, 535, w - 30, 559}, 13, 450, muted, false)
	} else if len(recent) == 0 {
		textDraw(dc, "尚未有轉檔紀錄", rect{30, 535, w - 30, 559}, 13, 450, muted, false)
	} else {
		maxRows := max(0, int((h-76-533)/24))
		for i := 0; i < min(maxRows, len(recent)); i++ {
			y := int32(533 + i*24)
			textDraw(dc, "✓  "+filepath.Base(recent[i]), rect{30, y, w - 30, y + 24}, 13, 500, muted, false)
		}
	}
	drawButton(dc, open, "開啟輸出位置", false)
	state := "Shift 手勢：關"
	if gestureEnabled {
		state = "Shift 手勢：開"
	}
	drawButton(dc, shift, state, false)
	drawButton(dc, quit, "結束", false)
}
func wheelCenter() (float64, float64, float64, float64) {
	s := float64(wheelSize)
	return s / 2, s / 2, s * .151, s * .443
}
func anglePoint(cx, cy, r, a float64) point {
	return point{int32(math.Round(cx + r*math.Cos(a))), int32(math.Round(cy + r*math.Sin(a)))}
}
func hitWheel(p point, acts []Action) int {
	if len(acts) == 0 {
		return -1
	}
	cx, cy, inner, outer := wheelCenter()
	dx, dy := float64(p.X)-cx, float64(p.Y)-cy
	dist := math.Hypot(dx, dy)
	if dist < inner+5 || dist > outer {
		return -1
	}
	a := math.Atan2(dy, dx) + math.Pi/2
	step := 2 * math.Pi / float64(len(acts))
	i := int(math.Floor((a+step/2+2*math.Pi)/step)) % len(acts)
	return i
}

// Opaque black and orange only. All visible content is inside the native circle.
func paintWheel(dc uintptr, r rect) {
	pal := wheelColors(prefs)
	base, rim, orange, ink, faint := uintptr(pal.base), uintptr(pal.rim), uintptr(pal.accent), uintptr(pal.ink), uintptr(pal.faint)
	accentText := uintptr(pal.accentInk)
	solid(dc, r, base)
	cx, cy, inner, outer := wheelCenter()
	d := float64(wheelSize)
	// Paint the rim inside the clipped circular region. No rectangular plate or window alpha.
	disk := func(rad float64) rect {
		return rect{int32(cx - rad), int32(cy - rad), int32(cx + rad), int32(cy + rad)}
	}
	if !fillEllipseAA(dc, disk(outer+5), rim) {
		ellipse(dc, disk(outer+5), rim, rim)
	}
	if !fillEllipseAA(dc, disk(outer+2), base) {
		ellipse(dc, disk(outer+2), base, base)
	}
	if dragMode {
		iconRadius := d * .115
		q := rect{int32(cx - iconRadius), int32(cy - d*.25 - iconRadius/2), int32(cx + iconRadius), int32(cy - d*.25 + iconRadius*1.5)}
		brandDial(dc, q)
		textDraw(dc, "放入檔案", rect{int32(cx - d*.31), int32(cy - d*.025), int32(cx + d*.31), int32(cy + d*.095)}, max(20, int(d*.070)), 750, ink, true)
		textDraw(dc, "放開後選擇格式", rect{int32(cx - d*.31), int32(cy + d*.105), int32(cx + d*.31), int32(cy + d*.17)}, max(11, int(d*.042)), 500, faint, true)
		textDraw(dc, "Esc 取消", rect{int32(cx - d*.25), int32(cy + d*.20), int32(cx + d*.25), int32(cy + d*.27)}, max(10, int(d*.034)), 600, accentText, true)
		return
	}
	acts := wheelActions
	n := len(acts)
	if n == 0 {
		return
	}
	step := 2 * math.Pi / float64(n)
	for i, a := range acts {
		reason := wheelReason(i)
		disabled := a.Optional || reason != ""
		mid := -math.Pi/2 + float64(i)*step
		lo, hi := mid-step/2+.022, mid+step/2-.022
		pts := make([]point, 0, 98)
		for j := 0; j <= 48; j++ {
			theta := lo + (hi-lo)*float64(j)/48
			pts = append(pts, anglePoint(cx, cy, outer, theta))
		}
		for j := 48; j >= 0; j-- {
			theta := lo + (hi-lo)*float64(j)/48
			pts = append(pts, anglePoint(cx, cy, inner+7, theta))
		}
		fill, tc, hc := uintptr(pal.sector), ink, faint
		chip, chipInk := uintptr(pal.chip), uintptr(pal.chipInk)
		top := uintptr(pal.sectorTop)
		if disabled {
			fill = uintptr(pal.disabled)
			top = fill
			tc = uintptr(pal.disabledInk)
			hc = tc
			chip = uintptr(blendColor(pal.disabled, pal.rim, .3))
			chipInk = uintptr(contrastText(pal.disabledInk, colorRef(chip)))
		}
		if i == hover && !disabled {
			fill = orange
			top = orange
			tc = uintptr(accentFillInk(pal.accent))
			hc = tc
			chip = uintptr(blendColor(pal.accent, colorRef(tc), .13))
			chipInk = uintptr(contrastText(colorRef(tc), colorRef(chip)))
		}
		if prefs.WheelStyle == 1 && !disabled && i != hover {
			if !polyGradient(dc, pts, disk(outer), top, fill, 255, 255) {
				polygon(dc, pts, fill, fill)
			}
		} else if !fillPolyAA(dc, pts, fill) {
			polygon(dc, pts, fill, fill)
		}
		pt := anglePoint(cx, cy, (inner+outer)/2+3, mid)
		ww := int32(d * .235)
		if n <= 4 {
			ww = int32(d * .34)
		}
		chipW := max(int32(34), int32(d*.07))
		chipH := max(int32(19), int32(d*.037))
		off := max(int32(32), int32(d*.062))
		chipRect := rect{pt.X - chipW/2, pt.Y - off, pt.X + chipW/2, pt.Y - off + chipH}
		if prefs.Icons {
			mattePill(dc, chipRect, chipH/2, chip, chip)
			textDraw(dc, actionGlyph(a.ID), chipRect, max(10, int(d*.021)), 750, chipInk, true)
		}
		fontSize := max(12, int(d*.031))
		labelY := pt.Y
		if prefs.Icons && !prefs.WheelHints {
			labelY = pt.Y + 3
		}
		if !prefs.Icons && prefs.WheelHints {
			labelY = pt.Y - 9
		}
		textDraw(dc, a.Label, rect{pt.X - ww/2, labelY - 13, pt.X + ww/2, labelY + 13}, fontSize, 700, tc, true)
		if prefs.WheelHints {
			hint := a.Hint
			if reason != "" {
				hint = reason
			} else if a.Optional {
				hint = unavailableReason(a.ID)
			}
			textDraw(dc, hint, rect{pt.X - ww/2, labelY + 14, pt.X + ww/2, labelY + 31}, max(10, int(d*.020)), 500, hc, true)
		}
	}
	// Center: a thin brand-colored ring and concise instructions inside the circle.
	ellipse(dc, disk(inner+3), accentText, accentText)
	ellipse(dc, disk(inner+1), base, base)
	page := wheelPageTitle
	if page == "" {
		page = "格式轉換"
	}
	detail := fmt.Sprintf("Shift %d/%d · 取消", pageIndex+1, max(pageCount, 1))
	if hover >= 0 && hover < n {
		if why := wheelReason(hover); why != "" {
			page = "未啟用"
			detail = why
		} else if acts[hover].Optional {
			page = "未啟用"
			detail = unavailableReason(acts[hover].ID)
		} else {
			page = acts[hover].Label
			detail = "點選轉換"
		}
	}
	title := fmt.Sprintf("%s · %d 檔", strings.ToUpper(wheelKind), len(wheelPagePaths))
	if len(wheelPagePaths) != len(wheelPaths) && !demoWheel {
		title = fmt.Sprintf("%s %d/%d 檔", kindLabel(wheelKind), len(wheelPagePaths), len(wheelPaths))
	}
	if len(wheelPaths) == 1 && !demoWheel {
		title = filepath.Base(wheelPaths[0])
	}
	if demoWheel {
		title = "示範模式"
		detail = "不會轉換檔案"
	}
	x1, x2 := int32(cx-inner+4), int32(cx+inner-4)
	textDraw(dc, title, rect{x1, int32(cy - d*.088), x2, int32(cy - d*.045)}, max(10, int(d*.018)), 600, faint, true)
	textDraw(dc, page, rect{x1, int32(cy - d*.038), x2, int32(cy + d*.017)}, max(14, int(d*.034)), 750, accentText, true)
	textDraw(dc, detail, rect{x1, int32(cy + d*.021), x2, int32(cy + d*.060)}, max(10, int(d*.021)), 500, ink, true)
	if demoWheel {
		textDraw(dc, fmt.Sprintf("Shift %d/%d", pageIndex+1, max(pageCount, 1)), rect{x1, int32(cy + d*.064), x2, int32(cy + d*.095)}, max(10, int(d*.018)), 500, faint, true)
	} else {
		rr := workflowWheelButton()
		mattePill(dc, rr, max(5, (rr.B-rr.T)/2), uintptr(pal.chip), accentText)
		textDraw(dc, "串接", rr, max(10, int(d*.021)), 700, uintptr(pal.chipInk), true)
		ss := searchWheelButton()
		mattePill(dc, ss, max(5, (ss.B-ss.T)/2), uintptr(pal.chip), accentText)
		textDraw(dc, "搜尋", ss, max(10, int(d*.021)), 700, uintptr(pal.chipInk), true)
	}
}
func paint(hwnd uintptr) {
	var p paintstruct
	dc, _, _ := pBegin.Call(hwnd, ptr(unsafe.Pointer(&p)))
	defer pEnd.Call(hwnd, ptr(unsafe.Pointer(&p)))
	r := client(hwnd)
	if r.R <= 0 || r.B <= 0 {
		return
	}
	mem, _, _ := pCompatibleDC.Call(dc)
	bm, _, _ := pCompatibleBitmap.Call(dc, i32(r.R), i32(r.B))
	if mem == 0 || bm == 0 {
		if bm != 0 {
			pDelete.Call(bm)
		}
		if mem != 0 {
			pDeleteDC.Call(mem)
		}
		if hwnd == wheelHwnd {
			paintWheel(dc, r)
		} else if paramActive {
			paintParameter(dc, r)
		} else if searchActive {
			paintSearch(dc, r)
		} else if workflowActive {
			paintWorkflow(dc, r)
		} else if settingsPage {
			paintSettings(dc, r)
		} else {
			paintMain(dc, r)
		}
		return
	}
	old, _, _ := pSelect.Call(mem, bm)
	if hwnd == wheelHwnd {
		paintWheel(mem, r)
	} else if paramActive {
		paintParameter(mem, r)
	} else if searchActive {
		paintSearch(mem, r)
	} else if workflowActive {
		paintWorkflow(mem, r)
	} else if settingsPage {
		paintSettings(mem, r)
	} else {
		paintMain(mem, r)
	}
	pBlt.Call(dc, 0, 0, i32(r.R), i32(r.B), mem, 0, 0, 0x00CC0020)
	pSelect.Call(mem, old)
	pDelete.Call(bm)
	pDeleteDC.Call(mem)
}
func showMain() {
	if mainHwnd == 0 || exitRequested {
		return
	}
	if icon, _, _ := pIsIconic.Call(mainHwnd); icon != 0 {
		pShow.Call(mainHwnd, 9)
	} else {
		pShow.Call(mainHwnd, 5)
	}
	pSetForeground.Call(mainHwnd)
	invalid(mainHwnd)
}
func hideWheel() {
	if !wheelVisible {
		return
	}
	wheelVisible = false
	demoWheel = false
	wheelPaths = nil
	wheelActions = nil
	wheelReasons = nil
	wheelKind = ""
	selection.reset()
	hover = -1
	toolPage = false
	dragMode = false
	releasedAt = time.Time{}
	pShow.Call(wheelHwnd, 0)
}
func monitorWork(p point) rect {
	packed := uintptr(uint64(uint32(p.X)) | uint64(uint32(p.Y))<<32)
	m, _, _ := pMonitor.Call(packed, 2)
	mi := monitorinfo{Size: uint32(unsafe.Sizeof(monitorinfo{}))}
	if r, _, _ := pMonitorInfo.Call(m, ptr(unsafe.Pointer(&mi))); r != 0 {
		return mi.Work
	}
	return rect{0, 0, 1920, 1080}
}
func showWheel(paths []string, drag bool) {
	if busy || wheelHwnd == 0 || exitRequested {
		return
	}
	p := cursor()
	wr := monitorWork(p)
	targetSize := int32(prefs.WheelSize)
	if drag {
		targetSize = 390
	}
	wheelSize = min(targetSize, min(wr.R-wr.L-16, wr.B-wr.T-16))
	if wheelSize < 300 {
		wheelSize = 300
	}
	// The drag target intentionally follows the cursor; only the final action wheel
	// may be centered on the monitor. Never change the native drop protocol.
	px, py := p.X, p.Y
	if !drag && prefs.WheelPlacement == 1 {
		px = (wr.L + wr.R) / 2
		py = (wr.T + wr.B) / 2
	}
	x, y := clampi(px-wheelSize/2, wr.L, wr.R-wheelSize), clampi(py-wheelSize/2, wr.T, wr.B-wheelSize)
	toolPage = false
	pageIndex = 0
	demoWheel = false
	hover = -1
	dragMode = drag
	wheelPaths = append([]string{}, paths...)
	selection.reset()
	if drag {
		wheelActions = nil
		wheelKind = ""
	} else {
		updateWheelPage()
	}
	wheelVisible = true
	wheelShownAt = time.Now()
	releasedAt = time.Time{}
	setWheelRegion(wheelSize)
	pSetPos.Call(wheelHwnd, ^uintptr(0), i32(x), i32(y), i32(wheelSize), i32(wheelSize), 0x0010|0x0040)
	invalid(wheelHwnd)
}
func wheelHitNow() int { return hitWheel(clientCursor(wheelHwnd), wheelActions) }
func updateWheelPage() {
	wheelKind = uiKind(wheelPaths)
	if demoWheel {
		wheelKind = "image"
	}
	pages := favoriteWheelPages(wheelPaths, prefs.Favorites)
	if demoWheel {
		pages = wheelCatalog("image")
	}
	pageCount = len(pages)
	if pageCount == 0 {
		wheelActions = nil
		wheelReasons = nil
		wheelPageTitle = ""
		return
	}
	if pageIndex >= pageCount || pageIndex < 0 {
		pageIndex = 0
	}
	wheelActions = pages[pageIndex].Actions
	wheelPageTitle = pages[pageIndex].Title
	wheelPagePaths = pages[pageIndex].Paths
	wheelReasons = make([]string, len(wheelActions))
	for i, a := range wheelActions {
		wheelReasons[i] = selectionReason(wheelPagePaths, a.ID)
	}
	wheelKind = pages[pageIndex].Kind
	hover = -1
}
func wheelReason(i int) string {
	if i < 0 || i >= len(wheelReasons) {
		return ""
	}
	return wheelReasons[i]
}
func stepWheelPage(direction int) {
	if pageCount < 2 {
		return
	}
	pageIndex = (pageIndex + direction + pageCount) % pageCount
	updateWheelPage()
	hover = wheelHitNow()
	invalid(wheelHwnd)
}
func unavailableReason(id string) string {
	if id == "imgocr" || id == "pdfocr" {
		return "需 Tesseract OCR"
	}
	if id == "imgheic" {
		return "需 HEIF codec"
	}
	if advancedPython(id) {
		return "需更新 Runtime"
	}
	return "需 FFmpeg"
}
func showDemoWheel() {
	if busy {
		return
	}
	showWheel(nil, false)
	demoWheel = true
	updateWheelPage()
	invalid(wheelHwnd)
}
func dispatchWheel(paths []string, index int) {
	if demoWheel {
		hideWheel()
		return
	}
	acts := wheelActions
	if index < 0 || index >= len(acts) {
		hideWheel()
		return
	}
	act := acts[index]
	paths = append([]string{}, wheelPagePaths...)
	why := selectionReason(paths, act.ID)
	hideWheel()
	if why != "" {
		return
	}
	if act.Optional {
		notify("尚未啟用", unavailableReason(act.ID)+"；請查看更新說明。")
		return
	}
	if openParameter(paths, act.ID, act.Label) {
		return
	}
	startConvert(paths, act.ID, act.Label)
}
func cancelRect(r rect) rect { return rect{r.R - 128, 439, r.R - 30, 480} }
func cancelJob() {
	if busy && jobCancel != nil && !jobCanceling {
		jobCanceling = true
		jobCancel()
		mainStatus = "正在取消轉檔"
		mainDetail = "目前的 Office 檔案可能需等候完成；已完成檔案保留。"
		invalid(mainHwnd)
	}
}
func startConvert(paths []string, id, label string) { startConvertArg(paths, id, label, "") }
func startConvertArg(paths []string, id, label, arg string) {
	if busy || len(paths) == 0 {
		return
	}
	dest, e := preferredDestination()
	if e != nil {
		mainStatus = "輸出位置無法使用"
		mainDetail = e.Error()
		showMain()
		notify(mainStatus, mainDetail)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	jobCancel = cancel
	jobCanceling = false
	busy = true
	jobIsWorkflow = false
	jobDone, jobTotal = 0, len(paths)
	if searchActive {
		closeSearch()
	}
	if workflowActive {
		closeWorkflow()
	}
	settingsPage = false
	mainStatus = "轉換中：" + label
	mainDetail = fmt.Sprintf("處理 %d 個檔案…", len(paths))
	invalid(mainHwnd)
	opts := JobOptions{Destination: dest, JPEGQuality: prefs.JPEGQuality, FilenameMode: prefs.FilenameMode, Media: prefs.Media, Argument: arg, Progress: func(done, total int) { pPost.Call(mainHwnd, progressMsg, uintptr(done), uintptr(total)) }}
	go func() {
		r := runActionWithOptions(ctx, paths, id, opts)
		resultMu.Lock()
		pendingResult = &r
		resultMu.Unlock()
		pPost.Call(mainHwnd, resultMsg, 0, 0)
	}()
}
func setClipboard(s string) bool {
	data, _ := syscall.UTF16FromString(strings.ReplaceAll(s, "\x00", ""))
	if len(data) == 0 {
		return false
	}
	r, _, _ := pOpenClip.Call(mainHwnd)
	if r == 0 {
		return false
	}
	defer pCloseClip.Call()
	pEmptyClip.Call()
	h, _, _ := pAlloc.Call(2, uintptr(2*len(data)))
	if h == 0 {
		return false
	}
	p, _, _ := pLock.Call(h)
	if p == 0 {
		pFree.Call(h)
		return false
	}
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(data)), data)
	pUnlock.Call(h)
	r, _, _ = pSetClip.Call(13, h)
	if r == 0 {
		pFree.Call(h)
		return false
	}
	return true
}
func finishResult() {
	resultMu.Lock()
	r := pendingResult
	pendingResult = nil
	resultMu.Unlock()
	if r == nil {
		return
	}
	if jobCancel != nil {
		jobCancel()
	}
	jobCancel = nil
	jobCanceling = false
	busy = false
	if r.Clip != "" {
		if setClipboard(r.Clip) {
			mainStatus = "已複製至剪貼簿"
			mainDetail = "可以直接貼到其他程式。"
			if prefs.Notify {
				notify("複製成功", mainDetail)
			}
		} else {
			mainStatus = "剪貼簿忙碌"
			mainDetail = "請稍後重試。"
			notify(mainStatus, mainDetail)
		}
	}
	if len(r.Files) > 0 {
		recent = recordRecent(recent, r.Files)
		persistSettings()
		if jobIsWorkflow {
			mainStatus = fmt.Sprintf("連續轉檔成功 · %d 個最終檔案", len(r.Files))
		} else {
			mainStatus = fmt.Sprintf("轉換成功 · %d 個檔案", len(r.Files))
		}
		mainDetail = "輸出：" + filepath.Base(r.Files[0])
		if prefs.Notify {
			notify(mainStatus, mainDetail)
		}
		if prefs.Sound {
			pBeep.Call(0x40)
		}
		if prefs.Reveal {
			revealRecent(r.Files[0])
		}
	}
	if len(r.Errors) > 0 {
		mainStatus = fmt.Sprintf("完成 %d 個 / 失敗 %d 個", len(r.Files), len(r.Errors))
		mainDetail = r.Errors[0]
		if prefs.Notify {
			notify(mainStatus, mainDetail)
		}
		if len(r.Files) == 0 {
			pShow.Call(mainHwnd, 5)
			pSetForeground.Call(mainHwnd)
		}
	}
	invalid(mainHwnd)
	if quitAfterJob {
		quitApp()
	}
}
func browseFiles(force ...string) {
	if busy {
		return
	}
	buf := make([]uint16, 32768)
	filter := []uint16{'A', 'l', 'l', ' ', 'f', 'i', 'l', 'e', 's', 0, '*', '.', '*', 0, 0}
	ofn := openfilename{Size: uint32(unsafe.Sizeof(openfilename{})), Owner: mainHwnd, Filter: &filter[0], FilterIndex: 1, File: &buf[0], MaxFile: uint32(len(buf)), Title: wp("選擇要轉換的檔案（可多選）"), Flags: 0x00080000 | 0x200 | 0x1000 | 0x800 | 0x00000008}
	r, _, _ := pOpenFile.Call(ptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return
	}
	var parts []string
	start := 0
	for i, c := range buf {
		if c == 0 {
			if i == start {
				break
			}
			parts = append(parts, syscall.UTF16ToString(buf[start:i]))
			start = i + 1
		}
	}
	var paths []string
	if len(parts) == 1 {
		paths = parts
	} else if len(parts) > 1 {
		for _, n := range parts[1:] {
			paths = append(paths, filepath.Join(parts[0], n))
		}
	}
	if len(paths) == 0 {
		return
	}
	if len(force) > 0 && force[0] == "search" {
		openSearch(paths)
		return
	}
	if len(force) > 0 && force[0] == "workflow" {
		openWorkflow(paths)
		return
	}
	if len(force) > 0 && force[0] == "removebg" {
		if commonKind(paths) != "image" {
			notify("請選擇圖片", "AI 去背支援圖片，不是文件。")
			return
		}
		startConvert(paths, "removebg", "AI 去背")
		return
	}
	showWheel(paths, false)
}
func openOutput() {
	if len(recent) == 0 {
		notify("沒有輸出", "先轉換一個檔案。")
		return
	}
	pShellExec.Call(mainHwnd, ptr(unsafe.Pointer(wp("open"))), ptr(unsafe.Pointer(wp(filepath.Dir(recent[0])))), 0, 0, 1)
}
func dragPaths(h uintptr) []string {
	n, _, _ := pDragFiles.Call(h, 0xffffffff, 0, 0)
	if n > 2000 {
		n = 2000
	}
	out := make([]string, 0, int(n))
	for i := uintptr(0); i < n; i++ {
		l, _, _ := pDragFiles.Call(h, i, 0, 0)
		if l == 0 || l > 32767 {
			continue
		}
		b := make([]uint16, l+1)
		pDragFiles.Call(h, i, ptr(unsafe.Pointer(&b[0])), l+1)
		if p := syscall.UTF16ToString(b); p != "" {
			out = append(out, p)
		}
	}
	return out
}
func timer() {
	l, shift, esc := keyDown(1), keyDown(0x10), keyDown(0x1b)
	p := cursor()
	if l && !prevLeft {
		downPoint = p
		dragCanceled = false
		// Clicking another app dismisses a manual palette without grabbing input.
		if wheelVisible && !dragMode {
			pp := clientCursor(wheelHwnd)
			if !withinWheelDisc(wheelSize, pp.X, pp.Y) {
				hideWheel()
			}
		}
	}
	if esc && !prevEsc {
		if searchActive {
			fg, _, _ := pGetForeground.Call()
			if fg == mainHwnd {
				closeSearch()
			}
		}
		if workflowActive && !paramActive {
			fg, _, _ := pGetForeground.Call()
			if fg == mainHwnd {
				closeWorkflow()
			}
		}
		if paramActive {
			fg, _, _ := pGetForeground.Call()
			if fg == mainHwnd {
				closeParameter()
			}
		}
		if wheelVisible {
			hideWheel()
		}
		if l {
			dragCanceled = true
		}
	}
	if shift && !prevShift && !esc && !exitRequested {
		if wheelVisible {
			if !dragMode {
				stepWheelPage(1)
			}
		} else if gestureEnabled && l && prevLeft && !dragCanceled && !busy && math.Hypot(float64(p.X-downPoint.X), float64(p.Y-downPoint.Y)) >= 8 {
			// A shell-only drop surface: no COM callback, hooks, capture, or synthetic input.
			showWheel(nil, true)
		}
	}
	if wheelVisible && dragMode {
		if !l {
			if releasedAt.IsZero() {
				releasedAt = time.Now()
			}
			// WM_DROPFILES is posted by Explorer after the button is released.
			if time.Since(releasedAt) > 850*time.Millisecond {
				hideWheel()
			}
		} else {
			releasedAt = time.Time{}
		}
	}
	if !l {
		dragCanceled = false
	}
	prevLeft, prevShift, prevEsc = l, shift, esc
}
func notify(title, detail string) {
	var n notifyicon
	n.Size = uint32(unsafe.Sizeof(n))
	n.Hwnd = mainHwnd
	n.ID = 1
	n.Flags = 0x10
	n.InfoFlags = 1
	if !prefs.Sound {
		n.InfoFlags |= 0x10
	}
	u, _ := syscall.UTF16FromString(title)
	copy(n.InfoTitle[:63], u)
	v, _ := syscall.UTF16FromString(detail)
	copy(n.Info[:255], v)
	pNotify.Call(1, ptr(unsafe.Pointer(&n)))
}
func tray(add bool) {
	var n notifyicon
	n.Size = uint32(unsafe.Sizeof(n))
	n.Hwnd = mainHwnd
	n.ID = 1
	n.Flags = 1 | 2 | 4
	n.Callback = trayMsg
	n.Icon = appIcon
	u, _ := syscall.UTF16FromString("FormatWheel Windows - 點擊開啟")
	copy(n.Tip[:127], u)
	if add {
		v, _, _ := pNotify.Call(0, ptr(unsafe.Pointer(&n)))
		trayReady = v != 0
	} else {
		pNotify.Call(2, ptr(unsafe.Pointer(&n)))
		trayReady = false
	}
}
func trayMenu() {
	m, _, _ := pCreateMenu.Call()
	defer pDestroyMenu.Call(m)
	pAppendMenu.Call(m, 0, 1, ptr(unsafe.Pointer(wp("開啟 FormatWheel"))))
	pAppendMenu.Call(m, 0, 2, ptr(unsafe.Pointer(wp("選擇檔案"))))
	if gestureEnabled {
		pAppendMenu.Call(m, 0x0008, 3, ptr(unsafe.Pointer(wp("Shift 拖曳手勢"))))
	} else {
		pAppendMenu.Call(m, 0, 3, ptr(unsafe.Pointer(wp("Shift 拖曳手勢"))))
	}
	pAppendMenu.Call(m, 0, 5, ptr(unsafe.Pointer(wp("設定"))))
	pAppendMenu.Call(m, 0, 6, ptr(unsafe.Pointer(wp("示範輪盤"))))
	pAppendMenu.Call(m, 0, 8, ptr(unsafe.Pointer(wp("連續動作…"))))
	pAppendMenu.Call(m, 0, 9, ptr(unsafe.Pointer(wp("搜尋工具…"))))
	if busy {
		pAppendMenu.Call(m, 0, 7, ptr(unsafe.Pointer(wp("取消轉檔"))))
	}
	if len(recent) > 0 {
		submenu, _, _ := pCreateMenu.Call()
		if submenu != 0 {
			for i, p := range recent {
				pAppendMenu.Call(submenu, 0, uintptr(100+i), ptr(unsafe.Pointer(wp(strings.ReplaceAll(filepath.Base(p), "&", "&&")))))
			}
			pAppendMenu.Call(m, 0x10, submenu, ptr(unsafe.Pointer(wp("最近轉換"))))
		}
	}
	pAppendMenu.Call(m, 0x0800, 0, 0)
	pAppendMenu.Call(m, 0, 4, ptr(unsafe.Pointer(wp("結束"))))
	p := cursor()
	pSetForeground.Call(mainHwnd)
	r, _, _ := pTrackMenu.Call(m, 0x0100|0x0002, i32(p.X), i32(p.Y), 0, mainHwnd, 0)
	pPost.Call(mainHwnd, 0, 0, 0)
	switch r {
	case 1:
		showMain()
	case 2:
		showMain()
		browseFiles()
	case 3:
		gestureEnabled = !gestureEnabled
		persistSettings()
		if !gestureEnabled && dragMode {
			hideWheel()
		}
		invalid(mainHwnd)
	case 4:
		quitApp()
	case 5:
		openSettings()
	case 6:
		showMain()
		showDemoWheel()
	case 7:
		cancelJob()
	case 8:
		showMain()
		browseFiles("workflow")
	case 9:
		showMain()
		browseFiles("search")
	default:
		if r >= 100 && r < 100+uintptr(len(recent)) {
			revealRecent(recent[r-100])
		}
	}
}

var quitAfterJob bool

func closeMain() {
	if paramActive {
		closeParameter()
	}
	if !prefs.CloseToTray {
		quitApp()
		return
	}
	hideWheel()
	if trayReady {
		pShow.Call(mainHwnd, 0)
		if prefs.Notify {
			notify("FormatWheel 仍在背景", "在右下角系統匣點圖示可重新開啟。")
		}
	} else {
		pShow.Call(mainHwnd, 6)
	}
}

func quitApp() {
	if exitRequested {
		return
	}
	if busy {
		quitAfterJob = true
		mainStatus = "正在轉檔 · 結束排程"
		mainDetail = "這次轉換完成後，FormatWheel 將關閉。"
		showMain()
		notify("這次轉換完成後結束", "目前的輸出檔案會保留。")
		return
	}
	exitRequested = true
	hideWheel()
	pKillTimer.Call(mainHwnd, 1)
	// Remove legacy acceptance before closing either window. All exit work runs on the UI thread.
	pDragAccept.Call(mainHwnd, 0)
	pDragAccept.Call(wheelHwnd, 0)
	tray(false)
	pDestroy.Call(wheelHwnd)
	pDestroy.Call(mainHwnd)
}
func wndproc(hwnd, message, wparam, lparam uintptr) uintptr {
	if taskbarCreated != 0 && uint32(message) == taskbarCreated && hwnd == mainHwnd && !exitRequested {
		tray(true)
		if !trayReady {
			showMain()
		}
		return 0
	}
	switch uint32(message) {
	case showMsg:
		if hwnd == mainHwnd {
			showMain()
		}
		return 0
	case wmPaint:
		paint(hwnd)
		return 0
	case 0x0024: // WM_GETMINMAXINFO
		if hwnd == mainHwnd && lparam != 0 {
			m := (*[5]point)(unsafe.Pointer(lparam))
			m[3] = point{650, 705}
			return 0
		}
	case 0x0111:
		if hwnd == mainHwnd && searchActive && lparam == searchEdit && (wparam>>16)&0xffff == 0x0300 {
			rebuildSearch(true)
			return 0
		}
	case wmSize:
		if hwnd == mainHwnd && searchActive {
			moveSearchEdit(client(hwnd))
		}
		if hwnd == mainHwnd && paramActive {
			moveParamEdit(client(hwnd))
		}
		invalid(hwnd)
		return 0
	case wmTimer:
		if hwnd == mainHwnd {
			timer()
		}
		return 0
	case wmMouseMove:
		if hwnd == wheelHwnd && wheelVisible && !dragMode {
			h := hitWheel(localPoint(lparam), wheelActions)
			if h != hover {
				hover = h
				invalid(hwnd)
			}
		}
		return 0
	case wmLButtonDown:
		if hwnd == wheelHwnd && wheelVisible && !dragMode {
			selection.press()
			return 0
		}
	case wmLButtonUp:
		p := localPoint(lparam)
		if hwnd == wheelHwnd && wheelVisible && !dragMode {
			if !selection.release() {
				return 0
			}
			if !demoWheel && in(p, searchWheelButton()) {
				paths := append([]string{}, wheelPaths...)
				openSearch(paths)
				return 0
			}
			if !demoWheel && in(p, workflowWheelButton()) {
				paths := append([]string{}, wheelPagePaths...)
				openWorkflow(paths)
				return 0
			}
			paths := append([]string{}, wheelPaths...)
			dispatchWheel(paths, hitWheel(p, wheelActions))
			return 0
		}
		if hwnd == mainHwnd {
			rr := client(hwnd)
			if paramActive {
				parameterClick(p, rr)
				return 0
			}
			if searchActive {
				searchClick(p, rr)
				return 0
			}
			if workflowActive {
				workflowClick(p, rr)
				return 0
			}
			if settingsPage {
				settingsClick(p, rr)
				return 0
			}
			c, o, s, q := mainButtons(rr)
			switch {
			case busy && in(p, cancelRect(rr)):
				cancelJob()
			case in(p, settingsBtn(rr)):
				openSettings()
			case in(p, searchMainButton(rr)):
				browseFiles("search")
			case p.Y >= 318 && p.Y < 412 && p.X >= 28 && p.X < rr.R-28:
				if p.X < 28+(rr.R-56-24)/3 {
					browseFiles("removebg")
				} else {
					browseFiles()
				}
			case in(p, c):
				browseFiles()
			case in(p, workflowMainButton(rr)):
				browseFiles("workflow")
			case in(p, o):
				openOutput()
			case in(p, s):
				gestureEnabled = !gestureEnabled
				persistSettings()
				if !gestureEnabled && dragMode {
					hideWheel()
				}
				invalid(hwnd)
			case in(p, q):
				quitApp()
			case prefs.ShowRecent && p.Y >= 533 && p.Y < rr.B-76:
				idx := int((p.Y - 533) / 24)
				if idx >= 0 && idx < len(recent) {
					revealRecent(recent[idx])
				}
			}
			return 0
		}
	case wmDropFiles:
		// Always release HDROP immediately, including cancelled or busy drops.
		paths := dragPaths(wparam)
		pDragFinish.Call(wparam)
		if exitRequested || busy || len(paths) == 0 {
			if dragMode {
				hideWheel()
			}
			return 0
		}
		// A real shell drop has completed. Now present the correct formats; do not act on
		// the original mouse-up, and do not let an Escape-cancelled drop start a conversion.
		if keyDown(0x1b) || dragCanceled {
			hideWheel()
			return 0
		}
		showWheel(paths, false)
		return 0
	case 0x020A:
		if hwnd == wheelHwnd && wheelVisible && !dragMode {
			if int16(wparam>>16) > 0 {
				stepWheelPage(-1)
			} else {
				stepWheelPage(1)
			}
			return 0
		}
	case wmKeyDown:
		if hwnd == wheelHwnd && wheelVisible {
			if wparam == 0x1b {
				hideWheel()
				return 0
			}
			if wparam == 9 && !dragMode {
				stepWheelPage(1)
				return 0
			}
		}
	case wmClose:
		if hwnd == wheelHwnd {
			hideWheel()
		} else {
			closeMain()
		}
		return 0
	case wmDestroy:
		if hwnd == mainHwnd {
			pQuit.Call(0)
		}
		return 0
	case trayMsg:
		switch lparam & 0xffff {
		case 0x0202, 0x0203:
			showMain()
		case 0x0205, 0x007b:
			trayMenu()
		}
		return 0
	case progressMsg:
		if busy && !jobCanceling {
			jobDone, jobTotal = int(wparam), int(lparam)
			if jobIsWorkflow {
				mainDetail = fmt.Sprintf("進度：步驟 %d/%d", wparam, lparam)
			} else {
				mainDetail = fmt.Sprintf("進度 %d/%d 個檔案", wparam, lparam)
			}
			invalid(mainHwnd)
		}
		return 0
	case resultMsg:
		finishResult()
		return 0
	}
	r, _, _ := pDef.Call(hwnd, message, wparam, lparam)
	return r
}

var wndCallback = syscall.NewCallback(wndproc)

func acquireInstance() uintptr {
	create := kernel32.NewProc("CreateMutexW")
	closeHandle := kernel32.NewProc("CloseHandle")
	find := user32.NewProc("FindWindowW")
	for attempt := 0; attempt < 25; attempt++ {
		mutex, _, last := create.Call(0, 0, ptr(unsafe.Pointer(wp("Local\\FluxFormatWheelWindows02"))))
		if mutex == 0 {
			pMessage.Call(0, ptr(unsafe.Pointer(wp("無法取得單一執行個體鎖。請重新啟動。"))), ptr(unsafe.Pointer(wp("FormatWheel"))), 0x10)
			return 0
		}
		if last != syscall.Errno(183) {
			return mutex
		}
		// Do not retain a stale mutex handle while the other process exits.
		closeHandle.Call(mutex)
		w, _, _ := find.Call(ptr(unsafe.Pointer(wp("FluxFormatWheelNativeV3"))), ptr(unsafe.Pointer(wp("FormatWheel Windows 0.11"))))
		if w != 0 {
			// Send to the main window, never to the other window sharing this class.
			if posted, _, _ := pPost.Call(w, showMsg, 0, 0); posted != 0 {
				pSetForeground.Call(w)
				return 0
			}
		}
		old, _, _ := find.Call(ptr(unsafe.Pointer(wp("FluxFormatWheelNativeV1"))), ptr(unsafe.Pointer(wp("FormatWheel Windows 0.2"))))
		if old == 0 {
			old, _, _ = find.Call(ptr(unsafe.Pointer(wp("FluxFormatWheelNativeV3"))), ptr(unsafe.Pointer(wp("FormatWheel Windows 0.3"))))
			if old == 0 {
				old, _, _ = find.Call(ptr(unsafe.Pointer(wp("FluxFormatWheelNativeV3"))), ptr(unsafe.Pointer(wp("FormatWheel Windows 0.4"))))
				if old == 0 {
					old, _, _ = find.Call(ptr(unsafe.Pointer(wp("FluxFormatWheelNativeV3"))), ptr(unsafe.Pointer(wp("FormatWheel Windows 0.5"))))
					if old == 0 {
						old, _, _ = find.Call(ptr(unsafe.Pointer(wp("FluxFormatWheelNativeV3"))), ptr(unsafe.Pointer(wp("FormatWheel Windows 0.6"))))
						if old == 0 {
							old, _, _ = find.Call(ptr(unsafe.Pointer(wp("FluxFormatWheelNativeV3"))), ptr(unsafe.Pointer(wp("FormatWheel Windows 0.7"))))
							if old == 0 {
								old, _, _ = find.Call(ptr(unsafe.Pointer(wp("FluxFormatWheelNativeV3"))), ptr(unsafe.Pointer(wp("FormatWheel Windows 0.8"))))
							}
						}
					}
				}
			}
		}
		if old == 0 {
			old, _, _ = find.Call(ptr(unsafe.Pointer(wp("FluxFormatWheelNativeV3"))), ptr(unsafe.Pointer(wp("FormatWheel Windows 0.9"))))
		}
		if old == 0 {
			old, _, _ = find.Call(ptr(unsafe.Pointer(wp("FluxFormatWheelNativeV3"))), ptr(unsafe.Pointer(wp("FormatWheel Windows 0.10"))))
		}
		if old != 0 {
			pMessage.Call(0, ptr(unsafe.Pointer(wp("舊版 FormatWheel 仍在背景。請先在工作管理員結束舊版，再開啟 0.11。"))), ptr(unsafe.Pointer(wp("FormatWheel"))), 0x30)
			return 0
		}
		time.Sleep(80 * time.Millisecond)
	}
	pMessage.Call(0, ptr(unsafe.Pointer(wp("FormatWheel 仍在啟動或結束中。請稍後再試；若持續發生，請在工作管理員結束舊程序。"))), ptr(unsafe.Pointer(wp("FormatWheel"))), 0x30)
	return 0
}

func main() {
	if len(os.Args) > 2 && os.Args[1] == "--convert" && len(os.Args) > 3 {
		r := runAction(os.Args[3:], os.Args[2])
		b, _ := json.MarshalIndent(r, "", "  ")
		fmt.Println(string(b))
		if len(r.Errors) > 0 {
			os.Exit(1)
		}
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mutex := acquireInstance()
	if mutex == 0 {
		return
	}
	defer kernel32.NewProc("CloseHandle").Call(mutex)
	if pGetDpi.Find() == nil {
		pGetDpi.Call(^uintptr(3))
	}
	startFluent()
	defer stopFluent()

	instance, _, _ = pModule.Call(0)
	appIcon, _, _ = pLoadIcon.Call(instance, 1)
	if appIcon == 0 {
		appIcon, _, _ = pLoadIcon.Call(0, 32512)
	}
	cursorHandle, _, _ := pLoadCursor.Call(0, 32512)
	cls := wp("FluxFormatWheelNativeV3")
	wc := wndclass{Size: uint32(unsafe.Sizeof(wndclass{})), Proc: wndCallback, Instance: instance, Icon: appIcon, IconSmall: appIcon, Cursor: cursorHandle, Name: cls}
	if r, _, _ := pRegister.Call(ptr(unsafe.Pointer(&wc))); r == 0 {
		pMessage.Call(0, ptr(unsafe.Pointer(wp("無法建立 Windows 視窗。"))), ptr(unsafe.Pointer(wp("FormatWheel"))), 0x10)
		return
	}
	mainHwnd, _, _ = pCreate.Call(0, ptr(unsafe.Pointer(cls)), ptr(unsafe.Pointer(wp("FormatWheel Windows 0.11"))), wsOverlappedWindow|wsClipChildren, 0x80000000, 0x80000000, 820, 765, 0, 0, instance, 0)
	wheelHwnd, _, _ = pCreate.Call(wsExTopmost|wsExToolwindow|wsExNoActivate, ptr(unsafe.Pointer(cls)), ptr(unsafe.Pointer(wp("FormatWheel · 轉檔輪盤"))), wsPopup, 0, 0, 580, 580, 0, 0, instance, 0)
	if mainHwnd == 0 || wheelHwnd == 0 {
		pMessage.Call(0, ptr(unsafe.Pointer(wp("無法開啟 FormatWheel。"))), ptr(unsafe.Pointer(wp("FormatWheel"))), 0x10)
		return
	}
	loadSettings()
	applyTheme()
	pDragAccept.Call(mainHwnd, 1)
	pDragAccept.Call(wheelHwnd, 1)
	tm, _, _ := pRegisterMessage.Call(ptr(unsafe.Pointer(wp("TaskbarCreated"))))
	taskbarCreated = uint32(tm)
	tray(true)
	pSetTimer.Call(mainHwnd, 1, 30, 0)
	startupLaunch := len(os.Args) > 1 && os.Args[1] == "--startup"
	if !(startupLaunch && prefs.StartupMinimized && trayReady) {
		showMain()
		pUpdate.Call(mainHwnd)
	}
	var message msg
	for {
		v, _, _ := pGetMsg.Call(ptr(unsafe.Pointer(&message)), 0, 0, 0)
		if int32(v) <= 0 {
			break
		}
		pTranslate.Call(ptr(unsafe.Pointer(&message)))
		pDispatch.Call(ptr(unsafe.Pointer(&message)))
	}
	for _, h := range fontCache {
		pDelete.Call(h)
	}
}
