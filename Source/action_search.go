package main

import (
	"sort"
	"strings"
)

type FavoriteAction struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}
type SearchItem struct {
	Action Action
	Kind   string
	Paths  []string
}

func favoriteKey(kind, id string) string { return kind + "\x00" + id }
func favoriteIndex(pins []FavoriteAction, kind, id string) int {
	for i, p := range pins {
		if p.Kind == kind && p.ID == id {
			return i
		}
	}
	return -1
}
func toggleFavorite(pins []FavoriteAction, kind, id string) []FavoriteAction {
	if i := favoriteIndex(pins, kind, id); i >= 0 {
		out := append([]FavoriteAction{}, pins[:i]...)
		return append(out, pins[i+1:]...)
	}
	out := append([]FavoriteAction{}, pins...)
	if len(out) >= 100 {
		return out
	}
	return append(out, FavoriteAction{Kind: kind, ID: id})
}
func availableSearchItems(paths []string) []SearchItem {
	seen := map[string]bool{}
	items := []SearchItem{}
	for _, page := range catalogForSelection(paths) {
		for _, a := range page.Actions {
			key := favoriteKey(page.Kind, a.ID)
			if !seen[key] {
				seen[key] = true
				items = append(items, SearchItem{a, page.Kind, append([]string{}, page.Paths...)})
			}
		}
	}
	return items
}

var actionAliases = map[string]string{
	"removebg":      "remove background bg transparency mask 背景移除 背景去除 去背 抠图 透明背景",
	"imgbarcode":    "barcode qr code qr碼 qr code 掃碼 二維碼 條碼",
	"qrmake":        "qr code 二維碼 條碼",
	"ocr":           "ocr recognition 文字辨識",
	"imgocr":        "ocr recognition 文字辨識 文字擷取 圖片辨識",
	"pdfocr":        "ocr recognition 掃描文字 文字辨識",
	"compress":      "image compression compress jpg 圖片壓縮 縮小檔案 照片壓縮",
	"imgtarget500":  "image compression compress 500kb 圖片壓縮 限制大小 指定大小",
	"imgtarget200":  "image compression compress 200kb 圖片壓縮 限制大小 指定大小",
	"imgtarget1000": "image compression compress 1mb 圖片壓縮 限制大小 指定大小",
	"pdfcompress":   "pdf compression compress 壓縮PDF PDF壓縮 文件壓縮 縮小pdf",
	"pdfpages":      "pdf extract pages range 指定頁面 擷取頁面 刪頁",
	"pdfsplit":      "pdf split 分割 拆分 分頁",
	"pdfmerge":      "pdf merge 合併 結合",
	"imgresize":     "image resize resolution dimension 解析度 調整大小 寬高 縮放",
	"imgwatermark":  "watermark 浮水印 加字",
	"imgstrip":      "metadata privacy exif 隱私 中繼資料 去定位",
	"pdfstrip":      "metadata privacy 隱私 中繼資料",
	"dataxlsx":      "excel xlsx spreadsheet 工作表 表格 不用office",
	"recordjson":    "json records object 物件列 首列欄名 表格",
	"structjson":    "json yaml toml xml 結構資料 資料互轉",
	"structyaml":    "yaml yml 結構資料",
	"structtoml":    "toml 結構資料",
	"structxml":     "xml 結構資料",
	"wordpdf":       "word docx doc to pdf 文件轉PDF",
	"excelpdf":      "excel xlsx xls to pdf 試算表轉PDF",
	"pptpdf":        "powerpoint pptx ppt to pdf 簡報轉PDF",
	"vtrim":         "trim cut clip 剪片 裁切影片 影片裁切",
	"atrim":         "audio trim cut 音樂裁切 聲音裁切",
	"subshift":      "subtitle shift sync 字幕時間 位移",
	"extract":       "unzip extract tar zip tgz gzip 解壓 解壓縮",
	"fileinfo":      "file info size type 檔案大小 內容辨識 ",
}

func normalizeSearch(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	r := strings.NewReplacer("jpeg", "jpg", "轉檔", "", "轉換", "", "转档", "", "转换", "", "轉成", " ", "轉為", " ", "轉", " ", "转", " ", "→", " ", " to ", " ")
	return r.Replace(s)
}
func matchesSearch(item SearchItem, query string) bool {
	words := strings.Fields(normalizeSearch(query))
	if len(words) == 0 {
		return true
	}
	a := item.Action
	k := kindLabel(item.Kind)
	hay := normalizeSearch(strings.Join([]string{a.ID, a.Label, a.Hint, item.Kind, k, k + a.Label, a.Label + k, actionAliases[a.ID]}, " "))
	for _, w := range words {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}
func filterActionSearch(items []SearchItem, query string, pins []FavoriteAction, onlyFavorites bool) []SearchItem {
	out := []SearchItem{}
	for _, item := range items {
		f := favoriteIndex(pins, item.Kind, item.Action.ID) >= 0
		if onlyFavorites && !f {
			continue
		}
		if matchesSearch(item, query) {
			out = append(out, item)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := favoriteIndex(pins, out[i].Kind, out[i].Action.ID), favoriteIndex(pins, out[j].Kind, out[j].Action.ID)
		if a >= 0 && b >= 0 {
			return a < b
		}
		return a >= 0 && b < 0
	})
	return out
}
func favoriteWheelPages(paths []string, pins []FavoriteAction) []CatalogPage {
	standard := catalogForSelection(paths)
	if len(pins) == 0 || len(paths) == 0 {
		return standard
	}
	items := availableSearchItems(paths)
	groups := map[string][]Action{}
	groupPaths := map[string][]string{}
	var order []string
	for _, pin := range pins {
		for _, item := range items {
			if pin.Kind == item.Kind && pin.ID == item.Action.ID {
				if _, ok := groups[item.Kind]; !ok {
					order = append(order, item.Kind)
				}
				groups[item.Kind] = append(groups[item.Kind], item.Action)
				groupPaths[item.Kind] = item.Paths
				break
			}
		}
	}
	var result []CatalogPage
	for _, k := range order {
		actions := groups[k]
		for i := 0; i < len(actions); i += 8 {
			result = append(result, CatalogPage{Title: "常用 · " + kindLabel(k), Kind: k, Actions: actions[i:min(i+8, len(actions))], Paths: groupPaths[k]})
		}
	}
	return append(result, standard...)
}
