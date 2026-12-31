package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

var ocrOnce sync.Once
var ocrLocation string

func ocrPath() string {
	ocrOnce.Do(func() {
		if e, er := os.Executable(); er == nil {
			for _, p := range []string{filepath.Join(filepath.Dir(e), "tesseract.exe"), filepath.Join(filepath.Dir(e), "Runtime", "tesseract.exe"), filepath.Join(os.Getenv("ProgramFiles"), "Tesseract-OCR", "tesseract.exe")} {
				if st, e := os.Stat(p); e == nil && !st.IsDir() {
					ocrLocation = p
					return
				}
			}
		}
		if p, e := exec.LookPath("tesseract"); e == nil {
			ocrLocation = p
		}
	})
	return ocrLocation
}
func v07RuntimeAvailable() bool {
	d, ok := bundledRuntime()
	if !ok {
		return false
	}
	_, e := os.Stat(filepath.Join(d, "v07_helper.py"))
	return e == nil
}
func extendedRuntimeAvailable() bool {
	d, ok := bundledRuntime()
	if !ok {
		return false
	}
	_, e := os.Stat(filepath.Join(d, "more_helper.py"))
	return e == nil
}
func heifAvailable() bool {
	d, ok := bundledRuntime()
	if !ok {
		return false
	}
	_, e := os.Stat(filepath.Join(d, "Lib", "site-packages", "pillow_heif", "__init__.py"))
	return e == nil
}
func pypdfAvailable() bool {
	d, ok := bundledRuntime()
	if !ok {
		return false
	}
	_, e := os.Stat(filepath.Join(d, "Lib", "site-packages", "pypdf", "__init__.py"))
	return e == nil
}
func v09RuntimeAvailable() bool {
	d, ok := bundledRuntime()
	if !ok {
		return false
	}
	_, e := os.Stat(filepath.Join(d, "v09_helper.py"))
	return e == nil
}
func extraActions(k string, tools bool) []Action {
	py := func(id, label, hint string) Action { return Action{id, label, hint, !extendedRuntimeAvailable()} }
	pdfedit := func(id, label, hint string) Action { return Action{id, label, hint, !pypdfAvailable()} }
	v07 := func(id, label, hint string) Action { return Action{id, label, hint, !v07RuntimeAvailable()} }
	v09 := func(id, label, hint string) Action { return Action{id, label, hint, !v09RuntimeAvailable()} }
	media := func(id, label, hint string) Action { return Action{id, label, hint, ffmpegPath() == ""} }
	ocr := func(id string) Action {
		return Action{id, "OCR", "辨識文字", !extendedRuntimeAvailable() || ocrPath() == ""}
	}
	heic := Action{"imgheic", "HEIC", "需 HEIF codec", !heifAvailable()}
	switch k {
	case "archive":
		if tools {
			return []Action{a("tar", "TAR", "保留檔案結構"), a("tgz", "TAR.GZ", "壓縮備份")}
		}
		return []Action{a("extract", "解壓縮", "安全新資料夾")}
	case "other":
		if tools {
			return []Action{a("tar", "TAR", "封存"), a("tgz", "TAR.GZ", "壓縮備份"), a("gzip", "GZIP", "單一檔案")}
		}
	case "image":
		if tools {
			return []Action{py("imgstrip", "去隱私", "移除常見中繼資料"), py("imgbg", "加背景", "白底 PNG"), v09("imgbgcolor", "背景顏色", "自訂 HEX"), v09("imgpalette", "擷取色票", "主要 HEX 色碼"), ocr("imgocr"), v07("imgresize", "自訂尺寸", "輸入寬高"), v07("imgbarcode", "條碼辨識", "QR / 條碼 TXT"), v07("imgmeta", "中繼資料", "檢視照片資訊"), v07("imgwatermark", "浮水印", "自訂文字"), v07("imgflip", "左右翻轉", "保持透明"), v07("imgflipv", "上下翻轉", "保持透明"), v07("imgsharpen", "銳化", "細節強調"), v07("imgup2", "放大 2×", "Lanczos"), v07("imgtarget500", "500 KB", "目標大小"), v07("imgtarget200", "200 KB", "目標大小"), v07("imgtarget1000", "1 MB", "目標大小"), v07("imgstitchh", "橫向拼接", "多張圖片"), v07("imgstitchv", "縱向拼接", "多張圖片"), v07("imggif", "製作 GIF", "多張圖片"), v07("imgpptx", "PPTX", "一張一頁")}
		}
		return []Action{py("imgavif", "AVIF", "高效率"), heic, v07("imgico", "ICO", "Windows 圖示"), v07("imgtga", "TGA", "圖形格式")}
	case "pdf":
		if tools {
			return []Action{pdfedit("pdfrotate", "旋轉 90°", "不重繪"), pdfedit("pdfcompress", "PDF 壓縮", "無損資料流"), py("pdfgray", "黑白 PDF", "影像化"), pdfedit("pdfstrip", "去隱私", "移除文件資訊"), ocr("pdfocr"), v07("pdfpages", "擷取頁面", "自訂頁碼"), v07("pdfmeta", "中繼資料", "PDF 文件資訊"), v07("pdfextractimages", "內嵌圖片", "不截圖")}
		}
		return []Action{py("pdflong", "長圖 PNG", "垂直合併"), py("pdfmd", "Markdown", "擷取純文字"), py("pdfrtf", "RTF", "文字版"), py("pdfhtml", "HTML", "文字版")}
	case "video":
		if tools {
			return []Action{media("vfast", "2 倍速", "影片加速"), media("vslow", "0.5 倍速", "影片慢放"), media("vstrip", "去隱私", "影音流複製"), media("vtrim", "裁切影片", "輸入起訖秒數")}
		}
		return []Action{media("hevc", "HEVC", "H.265 / MP4"), media("mkv", "MKV", "影音容器"), media("avi", "AVI", "舊式影音"), media("wmv", "WMV", "Windows 影音")}
	case "audio":
		if tools {
			return []Action{media("atrim", "裁切音訊", "輸入起訖秒數")}
		}
		return []Action{media("alac", "ALAC", "Apple 無損"), media("m4r", "iPhone 鈴聲", "最多 40 秒")}
	case "subtitle":
		if tools {
			return []Action{a("subshift", "時間偏移", "輸入正負秒數")}
		}
		return []Action{a("subsrt", "SRT", "SubRip"), a("subvtt", "VTT", "WebVTT"), a("subtxt", "TXT", "僅字幕文字")}
	case "structured":
		if tools {
			return []Action{v09("recordjson", "JSON 物件列", "首列作欄名"), v09("structmin", "JSON 壓縮", "純資料"), a("textcount", "字數統計", "字元與詞數"), a("textcopy", "複製全文", "到剪貼簿"), v07("qrmake", "製作 QR Code", "文字產生 QR")}
		}
		return []Action{v09("structjson", "JSON", "格式化資料"), v09("structyaml", "YAML", "安全資料"), v09("structtoml", "TOML", "物件資料"), v09("structxml", "XML", "樹狀結構"), v09("structcsv", "CSV", "列陣列資料"), v09("structtsv", "TSV", "列陣列資料"), v09("dataxlsx", "XLSX", "表格值"), a("worddocx", "DOCX", "需 Word"), a("wordpdf", "PDF", "需 Word"), a("wordrtf", "RTF", "需 Word"), a("wordodt", "ODT", "需 Word"), a("worddoc", "DOC", "需 Word")}
	case "excel", "data":
		if tools {
			return []Action{v07("datajson", "JSON", "工作表資料"), v07("datatsv", "TSV", "Tab 分隔"), v07("datahtml", "HTML", "資料表格"), v07("datamd", "Markdown", "資料表格"), v07("datacsv", "CSV", "表格資料"), v09("recordjson", "JSON 物件列", "首列作欄名"), v09("dataxlsx", "XLSX", "不用 Office")}
		}
		if k == "excel" {
			return []Action{a("excelods", "ODS", "需 Office Excel")}
		}
		return []Action{v07("datacsv", "CSV", "表格資料"), v07("datajson", "JSON", "表格資料"), v09("dataxlsx", "XLSX", "不用 Office")}
	case "word":
		if tools {
			return []Action{a("wordcount", "字數統計", "DOCX 文字"), a("wordcopy", "複製全文", "DOCX 文字"), py("wordstrip", "去隱私", "DOCX 文件屬性"), v07("wordmeta", "中繼資料", "DOCX 文件資訊")}
		}
		return []Action{a("wordhtml", "HTML", "文字版"), a("wordmd", "Markdown", "純文字版"), a("wordodt", "ODT", "OpenDocument"), a("worddoc", "DOC", "Word 97–2003")}
	case "text":
		if tools {
			return []Action{a("textcount", "字數統計", "文字與字元數"), a("textcopy", "複製全文", "到剪貼簿"), v07("qrmake", "製作 QR Code", "文字產生 QR"), v07("datacsv", "JSON→CSV", "陣列資料"), v07("datatsv", "JSON→TSV", "陣列資料")}
		}
		return []Action{a("worddocx", "DOCX", "需 Word"), a("wordpdf", "PDF", "需 Word"), a("wordrtf", "RTF", "需 Word"), a("wordodt", "ODT", "需 Word"), a("worddoc", "DOC", "需 Word")}
	}
	return nil
}
func actionsForKind(k string, tools bool) []Action {
	list := append(legacyActionsForKind(k, tools), extraActions(k, tools)...)
	if tools {
		list = append(list, a("fileinfo", "檔案資訊", "大小與日期"))
	}
	if tools && k != "archive" && k != "other" {
		list = append(list, a("tar", "TAR", "封存"), a("tgz", "TAR.GZ", "壓縮備份"), a("gzip", "GZIP", "單一檔案"))
	}
	return list
}

// Split large catalogs into actual usable radial pages, with stable index mapping
// and no duplicate actions within a group. Preserve different categories.
type CatalogPage struct {
	Title   string
	Actions []Action
	Kind    string
	Paths   []string
}

func wheelCatalog(k string) []CatalogPage {
	result := []CatalogPage{}
	seen := map[string]bool{}
	for _, tools := range []bool{false, true} {
		label := "格式轉換"
		if tools {
			label = "實用工具"
		}
		list := []Action{}
		for _, a := range visibleWheelActions(actionsForKind(k, tools)) {
			if seen[a.ID] {
				continue
			}
			seen[a.ID] = true
			list = append(list, a)
		}
		for i := 0; i < len(list); i += 8 {
			title := label
			if i > 0 {
				title = label + " " + fmt.Sprint(i/8+1)
			}
			result = append(result, CatalogPage{Title: title, Actions: list[i:min(i+8, len(list))], Kind: k})
		}
	}
	return result
}
func textSummary(paths []string, id string) Result {
	r := Result{}
	var lines []string
	for _, p := range paths {
		if id == "wordcount" || id == "wordcopy" {
			if ext(p) != ".docx" && ext(p) != ".docm" {
				r.Errors = append(r.Errors, filepath.Base(p)+": 這項文字工具目前支援 DOCX/DOCM")
				continue
			}
		}
		t, e := readText(p)
		if e != nil {
			r.Errors = append(r.Errors, filepath.Base(p)+": "+e.Error())
			continue
		}
		if strings.HasSuffix(id, "count") {
			lines = append(lines, fmt.Sprintf("%s：%d 個字元（含空白），%d 個空白分隔詞", filepath.Base(p), utf8.RuneCountInString(t), len(strings.Fields(t))))
		} else {
			lines = append(lines, t)
		}
	}
	// Limit clipboard material rather than allocating huge blocks or silently truncating.
	r.Clip = strings.Join(lines, "\r\n\r\n")
	if len(r.Clip) > 8*1024*1024 {
		r.Clip = ""
		r.Errors = append(r.Errors, "剪貼簿內容超過 8 MB")
	}
	return r
}

// Mixed files can be converted by kind without silently discarding the rest.
// First page contains all-file utilities, then each format group is explicit.
func catalogForSelection(paths []string) []CatalogPage {
	if len(paths) == 0 {
		return wheelCatalog("image")
	}
	groups := map[string][]string{}
	order := []string{}
	for _, p := range paths {
		k := extensionKind(p)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], p)
	}
	if len(order) == 1 {
		pages := wheelCatalog(order[0])
		for i := range pages {
			pages[i].Paths = append([]string{}, paths...)
		}
		return pages
	}
	sort.SliceStable(order, func(i, j int) bool { return len(groups[order[i]]) > len(groups[order[j]]) })
	result := []CatalogPage{{Title: "全部檔案", Kind: "mixed", Paths: append([]string{}, paths...), Actions: []Action{a("zip", "ZIP", "全部檔案"), a("tar", "TAR", "全部檔案"), a("tgz", "TAR.GZ", "全部檔案"), a("path", "複製路徑", "全部檔案"), a("name", "複製檔名", "全部檔案")}}}
	for _, k := range order {
		if k == "other" {
			continue
		}
		pages := wheelCatalog(k)
		for _, p := range pages {
			p.Paths = append([]string{}, groups[k]...)
			p.Title = kindLabel(k) + " · " + p.Title
			result = append(result, p)
		}
	}
	return result
}
func kindLabel(k string) string {
	switch k {
	case "archive":
		return "壓縮檔"
	case "subtitle":
		return "字幕"
	case "data":
		return "資料"
	case "structured":
		return "結構資料"
	case "image":
		return "圖片"
	case "pdf":
		return "PDF"
	case "video":
		return "影片"
	case "audio":
		return "音訊"
	case "word":
		return "Word"
	case "excel":
		return "Excel"
	case "ppt":
		return "PPT"
	case "text":
		return "文字"
	default:
		return "檔案"
	}
}
func selectionReason(paths []string, id string) string {
	if len(paths) == 0 {
		return ""
	}
	if (id == "imgstitchh" || id == "imgstitchv" || id == "imggif") && len(paths) < 2 {
		return "至少兩張圖片"
	}
	if strings.HasPrefix(id, "data") {
		for _, p := range paths {
			switch ext(p) {
			case ".xlsx", ".xlsm", ".csv", ".tsv", ".json":
			default:
				if id == "dataxlsx" && (ext(p) == ".yaml" || ext(p) == ".yml" || ext(p) == ".toml") {
					continue
				}
				return "需表格或 JSON"
			}
		}
	}
	if id == "pdfmerge" && len(paths) < 2 {
		return "至少兩個 PDF"
	}
	if id == "wordcount" || id == "wordcopy" || id == "wordstrip" || id == "wordmeta" {
		for _, p := range paths {
			if ext(p) != ".docx" && (id == "wordstrip" || id == "wordmeta" || ext(p) != ".docm") {
				return "僅支援 DOCX"
			}
		}
	}
	target := map[string]string{"subsrt": ".srt", "subvtt": ".vtt", "imgico": ".ico", "imgtga": ".tga", "excelods": ".ods", "png": ".png", "jpg": ".jpg", "bmp": ".bmp", "tiff": ".tiff", "gif": ".gif", "webp": ".webp", "imgavif": ".avif", "imgheic": ".heic", "mp4": ".mp4", "mov": ".mov", "webm": ".webm", "mp3": ".mp3", "m4a": ".m4a", "wav": ".wav", "flac": ".flac", "aiff": ".aiff", "opus": ".opus", "ogg": ".ogg", "worddocx": ".docx", "worddoc": ".doc", "wordodt": ".odt", "wordrtf": ".rtf", "excelxlsx": ".xlsx", "pptxmodern": ".pptx"}[id]
	if target != "" {
		same := true
		for _, p := range paths {
			e := ext(p)
			switch e {
			case ".jpeg":
				e = ".jpg"
			case ".tif":
				e = ".tiff"
			case ".heif":
				e = ".heic"
			case ".aif":
				e = ".aiff"
			}
			if e != target {
				same = false
				break
			}
		}
		if same {
			return "目前格式"
		}
	}
	return ""
}
