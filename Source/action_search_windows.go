package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

var searchActive bool
var searchEdit uintptr
var searchPaths []string
var searchItems []SearchItem
var searchResults []SearchItem
var searchPage int
var searchOnlyFavorites bool

func searchMainButton(r rect) rect { return rect{r.R - 257, 28, r.R - 145, 62} }
func searchWheelButton() rect {
	cx, cy, _, _ := wheelCenter()
	s := float64(wheelSize)
	return rect{int32(cx - s*.115), int32(cy + s*.055), int32(cx - s*.008), int32(cy + s*.096)}
}
func searchBack(r rect) rect      { return rect{r.R - 135, 27, r.R - 28, 64} }
func searchField(r rect) rect     { return rect{30, 95, r.R - 31, 137} }
func searchFavFilter(r rect) rect { return rect{r.R - 148, 148, r.R - 30, 181} }
func searchCard(r rect, i int) rect {
	col, row := i%2, i/2
	cw := (r.R - 68) / 2
	x := int32(28) + int32(col)*(cw+12)
	y := int32(190 + row*95)
	return rect{x, y, x + cw, y + 83}
}
func searchStar(rr rect) rect { return rect{rr.R - 47, rr.T + 11, rr.R - 10, rr.T + 49} }
func searchPrev(r rect) rect  { return rect{28, r.B - 62, 133, r.B - 17} }
func searchNext(r rect) rect  { return rect{r.R - 133, r.B - 62, r.R - 28, r.B - 17} }
func moveSearchEdit(r rect) {
	if searchEdit == 0 {
		return
	}
	q := searchField(r)
	pSetPos.Call(searchEdit, 0, i32(q.L), i32(q.T), i32(q.R-q.L), i32(q.B-q.T), 0x0004|0x0010)
}
func searchQuery() string {
	if searchEdit == 0 {
		return ""
	}
	buf := make([]uint16, 513)
	n, _, _ := pGetText.Call(searchEdit, ptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:int(n)])
}
func rebuildSearch(reset bool) {
	if !searchActive {
		return
	}
	searchResults = filterActionSearch(searchItems, searchQuery(), prefs.Favorites, searchOnlyFavorites)
	if reset {
		searchPage = 0
	}
	maxPage := max(0, (len(searchResults)-1)/8)
	if searchPage > maxPage {
		searchPage = maxPage
	}
	invalid(mainHwnd)
}
func openSearch(paths []string) {
	if busy || len(paths) == 0 {
		return
	}
	hideWheel()
	closeParameter()
	closeWorkflow()
	closeSearch()
	settingsPage = false
	searchActive = true
	searchOnlyFavorites = false
	searchPage = 0
	searchPaths = append([]string{}, paths...)
	searchItems = availableSearchItems(paths)
	showMain()
	r := searchField(client(mainHwnd))
	searchEdit, _, _ = pCreate.Call(0, ptr(unsafe.Pointer(wp("EDIT"))), ptr(unsafe.Pointer(wp(""))), 0x40000000|0x10000000|0x00800000|0x80, i32(r.L), i32(r.T), i32(r.R-r.L), i32(r.B-r.T), mainHwnd, 986, instance, 0)
	if searchEdit == 0 {
		closeSearch()
		notify("無法開啟搜尋", "請重新開啟 FormatWheel 後再試。")
		return
	}
	send := user32.NewProc("SendMessageW")
	send.Call(searchEdit, 0x0030, font(19, 500, "Microsoft JhengHei UI"), 1)
	send.Call(searchEdit, 0x00C5, 512, 0)
	// Native edit cue banner disappears when typing; no synthetic keystrokes.
	send.Call(searchEdit, 0x1501, 1, ptr(unsafe.Pointer(wp("輸入名稱或英文，例如：去背、jpg、PDF 壓縮"))))
	rebuildSearch(true)
	pSetFocus.Call(searchEdit)
	invalid(mainHwnd)
}
func closeSearch() {
	if searchEdit != 0 {
		pDestroy.Call(searchEdit)
		searchEdit = 0
	}
	searchActive = false
	searchItems = nil
	searchResults = nil
	searchPaths = nil
	searchPage = 0
	if mainHwnd != 0 {
		invalid(mainHwnd)
	}
}
func paintSearch(dc uintptr, r rect) {
	glassCanvas(dc, r)
	w := r.R
	textDraw(dc, "搜尋工具", rect{28, 23, w - 145, 59}, 28, 750, white, false)
	textDraw(dc, fmt.Sprintf("依所選 %d 個檔案顯示可用功能；☆ 加入常用", len(searchPaths)), rect{30, 60, w - 147, 83}, 13, 500, muted, false)
	drawButton(dc, searchBack(r), "返回", false)
	textDraw(dc, fmt.Sprintf("找到 %d 個功能", len(searchResults)), rect{30, 148, w - 155, 181}, 16, 650, white, false)
	l := "☆ 只顯示常用"
	if searchOnlyFavorites {
		l = "★ 顯示全部"
	}
	drawButton(dc, searchFavFilter(r), l, searchOnlyFavorites)
	if len(searchResults) == 0 {
		textDraw(dc, "沒有符合的功能，請換個關鍵字或關閉常用篩選。", rect{30, 210, w - 30, 255}, 15, 500, muted, false)
	}
	for i := 0; i < 8; i++ {
		j := searchPage*8 + i
		if j >= len(searchResults) {
			break
		}
		item := searchResults[j]
		rr := searchCard(r, i)
		glassCard(dc, rr, 16, false)
		why := selectionReason(item.Paths, item.Action.ID)
		if why == "" && item.Action.Optional {
			why = unavailableReason(item.Action.ID)
		}
		titleColor := white
		hint := item.Action.Hint
		if why != "" {
			titleColor = disabled
			hint = why
		}
		textDraw(dc, item.Action.Label, rect{rr.L + 14, rr.T + 8, rr.R - 55, rr.T + 38}, 17, 650, titleColor, false)
		textDraw(dc, hint, rect{rr.L + 14, rr.T + 39, rr.R - 12, rr.T + 62}, 13, 500, muted, false)
		textDraw(dc, fmt.Sprintf("%s · %d 檔", kindLabel(item.Kind), len(item.Paths)), rect{rr.L + 14, rr.T + 60, rr.R - 12, rr.B - 5}, 11, 500, muted, false)
		star := searchStar(rr)
		fav := favoriteIndex(prefs.Favorites, item.Kind, item.Action.ID) >= 0
		mark, c := "☆", muted
		if fav {
			mark, c = "★", accentInk
		}
		mattePill(dc, star, 10, panel2, line)
		textDraw(dc, mark, star, 20, 650, c, true)
	}
	pages := max(1, (len(searchResults)+7)/8)
	drawButton(dc, searchPrev(r), "上一頁", false)
	drawButton(dc, searchNext(r), "下一頁", false)
	textDraw(dc, fmt.Sprintf("第 %d / %d 頁", searchPage+1, pages), rect{139, r.B - 62, w - 139, r.B - 17}, 14, 650, muted, true)
}
func chooseSearchItem(item SearchItem) {
	if why := selectionReason(item.Paths, item.Action.ID); why != "" {
		notify("目前無法執行", why)
		return
	}
	if item.Action.Optional {
		notify("尚未啟用", unavailableReason(item.Action.ID))
		return
	}
	closeSearch()
	if openParameter(item.Paths, item.Action.ID, item.Action.Label) {
		return
	}
	startConvert(item.Paths, item.Action.ID, item.Action.Label)
}
func searchClick(p point, r rect) {
	if in(p, searchBack(r)) {
		closeSearch()
		return
	}
	if in(p, searchFavFilter(r)) {
		searchOnlyFavorites = !searchOnlyFavorites
		rebuildSearch(true)
		return
	}
	pages := max(1, (len(searchResults)+7)/8)
	if in(p, searchPrev(r)) {
		searchPage = (searchPage + pages - 1) % pages
		invalid(mainHwnd)
		return
	}
	if in(p, searchNext(r)) {
		searchPage = (searchPage + 1) % pages
		invalid(mainHwnd)
		return
	}
	for i := 0; i < 8; i++ {
		j := searchPage*8 + i
		if j >= len(searchResults) {
			break
		}
		rr := searchCard(r, i)
		if !in(p, rr) {
			continue
		}
		item := searchResults[j]
		if in(p, searchStar(rr)) {
			prefs.Favorites = toggleFavorite(prefs.Favorites, item.Kind, item.Action.ID)
			persistSettings()
			rebuildSearch(false)
			return
		}
		chooseSearchItem(item)
		return
	}
}
