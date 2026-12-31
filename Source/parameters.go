package main

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type ParamSpec struct{ Title, Hint, Default string }

func parameterSpec(id string) (ParamSpec, bool) {
	switch id {
	case "imgresize":
		return ParamSpec{"自訂縮放", "最大寬 × 高（像素），保留原比例；例如 1280x720", "1280x720"}, true
	case "imgbgcolor":
		return ParamSpec{"自訂背景色", "輸入 HEX 色碼，例如 #FF8B35、#FFFFFF 或 #000000", "#FFFFFF"}, true
	case "imgwatermark":
		return ParamSpec{"圖片浮水印", "輸入要加在圖片右下角的文字", "Sample"}, true
	case "pdfpages":
		return ParamSpec{"擷取 PDF 指定頁面", "以 1 起算，用逗號與減號表示範圍；例如 1-3,5", "1"}, true
	case "vtrim", "atrim":
		return ParamSpec{"裁切影音片段", "開始秒數,結束秒數，例如 5,20", "0,10"}, true
	case "subshift":
		return ParamSpec{"調整字幕時間", "輸入偏移秒數，負數表示提早，例如 -1.5", "1"}, true
	}
	return ParamSpec{}, false
}

var resizePattern = regexp.MustCompile(`^(\d{1,5})\s*[xX×]\s*(\d{1,5})$`)
var pagesPattern = regexp.MustCompile(`^\d+(?:\s*-\s*\d+)?(?:\s*,\s*\d+(?:\s*-\s*\d+)?)*$`)

func normalizeArgument(id, raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	switch id {
	case "imgresize":
		m := resizePattern.FindStringSubmatch(raw)
		if m == nil {
			return "", errors.New("請使用 1280x720 形式")
		}
		w, _ := strconv.Atoi(m[1])
		h, _ := strconv.Atoi(m[2])
		if w < 1 || h < 1 || w > 16000 || h > 16000 || int64(w)*int64(h) > 80_000_000 {
			return "", errors.New("圖片尺寸必須介於 1–16000，總像素不超過 8000 萬")
		}
		return fmt.Sprintf("%dx%d", w, h), nil
	case "imgbgcolor":
		raw = strings.TrimPrefix(raw, "#")
		if len(raw) != 6 {
			return "", errors.New("請輸入六位十六進位色碼，例如 #FF8B35")
		}
		if _, e := strconv.ParseUint(raw, 16, 24); e != nil {
			return "", errors.New("色碼只能是 0–9 與 A–F")
		}
		return "#" + strings.ToUpper(raw), nil
	case "imgwatermark":
		if len([]rune(raw)) < 1 || len([]rune(raw)) > 80 || strings.ContainsAny(raw, "\r\n\x00") {
			return "", errors.New("請輸入 1–80 個字元")
		}
		return raw, nil
	case "pdfpages":
		if !pagesPattern.MatchString(raw) || len(raw) > 1200 {
			return "", errors.New("頁碼格式不正確")
		}
		for _, v := range strings.Split(raw, ",") {
			pair := strings.Split(v, "-")
			first, e := strconv.Atoi(strings.TrimSpace(pair[0]))
			if e != nil || first < 1 || first > 100000 {
				return "", errors.New("頁碼必須大於 0")
			}
			if len(pair) == 2 {
				last, e := strconv.Atoi(strings.TrimSpace(pair[1]))
				if e != nil || last < first || last > 100000 {
					return "", errors.New("頁面範圍不正確")
				}
			}
		}
		return raw, nil
	case "vtrim", "atrim":
		s := strings.Split(raw, ",")
		if len(s) != 2 {
			return "", errors.New("請輸入開始秒數,結束秒數")
		}
		start, e := strconv.ParseFloat(strings.TrimSpace(s[0]), 64)
		end, e2 := strconv.ParseFloat(strings.TrimSpace(s[1]), 64)
		if e != nil || e2 != nil || !(start >= 0 && end > start && end < 86400) {
			return "", errors.New("結束時間必須大於開始時間且小於 24 小時")
		}
		return fmt.Sprintf("%.3f,%.3f", start, end), nil
	case "subshift":
		v, e := strconv.ParseFloat(raw, 64)
		if e != nil || !(v >= -3600 && v <= 3600) {
			return "", errors.New("偏移量需介於 -3600 至 3600 秒")
		}
		return fmt.Sprintf("%.3f", v), nil
	}
	return "", nil
}
