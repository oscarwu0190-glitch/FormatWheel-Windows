package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

type cue struct {
	start, end int64
	text       string
}

var timeRE = regexp.MustCompile(`^(?:(\d+):)?(\d{1,2}):(\d{2})[.,](\d{3})$`)

func parseStamp(s string) (int64, error) {
	m := timeRE.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, errors.New("字幕時間格式不正確")
	}
	h, _ := strconv.ParseInt(m[1], 10, 64)
	mm, _ := strconv.ParseInt(m[2], 10, 64)
	ss, _ := strconv.ParseInt(m[3], 10, 64)
	ms, _ := strconv.ParseInt(m[4], 10, 64)
	if h > 999 || mm > 59 || ss > 59 {
		return 0, errors.New("字幕時間超出範圍")
	}
	return ((h*60+mm)*60+ss)*1000 + ms, nil
}
func formatStamp(ms int64, vtt bool) string {
	sep := ","
	if vtt {
		sep = "."
	}
	return fmt.Sprintf("%02d:%02d:%02d%s%03d", ms/3600000, (ms/60000)%60, (ms/1000)%60, sep, ms%1000)
}
func readCues(p string) ([]cue, error) {
	f, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, 5*1024*1024+1))
	if e != nil {
		return nil, e
	}
	if len(raw) > 5*1024*1024 {
		return nil, errors.New("字幕超過 5 MB")
	}
	s := strings.TrimPrefix(string(raw), "\ufeff")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	blocks := regexp.MustCompile(`\n[ \t]*\n+`).Split(strings.TrimSpace(s), -1)
	result := []cue{}
	for _, block := range blocks {
		lines := strings.Split(block, "\n")
		if len(lines) == 0 {
			continue
		}
		if strings.HasPrefix(lines[0], "WEBVTT") || strings.HasPrefix(lines[0], "NOTE") || strings.HasPrefix(lines[0], "STYLE") || strings.HasPrefix(lines[0], "REGION") {
			continue
		}
		for i, l := range lines {
			if !strings.Contains(l, "-->") {
				continue
			}
			parts := strings.SplitN(l, "-->", 2)
			fields := strings.Fields(parts[1])
			if len(fields) == 0 {
				return nil, errors.New("字幕缺少結束時間")
			}
			a, e := parseStamp(parts[0])
			b, e2 := parseStamp(fields[0])
			if e != nil || e2 != nil || b < a {
				return nil, errors.New("字幕時間有誤")
			}
			body := strings.Join(lines[i+1:], "\n")
			if strings.TrimSpace(body) != "" {
				result = append(result, cue{a, b, body})
			}
			break
		}
		if len(result) > 100000 {
			return nil, errors.New("字幕片段過多")
		}
	}
	if len(result) == 0 {
		return nil, errors.New("未找到 SRT/VTT 字幕片段")
	}
	return result, nil
}
func subtitleConvert(p, id string) (string, error) {
	if ext(p) != ".srt" && ext(p) != ".vtt" {
		return "", errors.New("目前字幕工具支援 SRT/VTT")
	}
	cues, e := readCues(p)
	if e != nil {
		return "", e
	}
	outputExt := ".srt"
	suffix := ""
	if id == "subvtt" {
		outputExt = ".vtt"
	}
	if id == "subtxt" {
		outputExt = ".txt"
	}
	if id == "subshift" {
		f, e := strconv.ParseFloat(activeJob.Argument, 64)
		if e != nil {
			return "", e
		}
		delta := int64(f * 1000)
		out := cues[:0]
		for _, c := range cues {
			c.start = max(int64(0), c.start+delta)
			c.end = c.end + delta
			if c.end > c.start {
				out = append(out, c)
			}
		}
		cues = out
		outputExt = ext(p)
		suffix = "-shifted"
		if len(cues) == 0 {
			return "", errors.New("偏移後沒有剩餘字幕")
		}
	}
	return output(p, suffix, outputExt, func(w io.Writer) error {
		if outputExt == ".vtt" {
			if _, e := fmt.Fprint(w, "WEBVTT\n\n"); e != nil {
				return e
			}
		}
		for i, c := range cues {
			if e := canceled(); e != nil {
				return e
			}
			if outputExt == ".txt" {
				if _, e := fmt.Fprintln(w, c.text); e != nil {
					return e
				}
				continue
			}
			if outputExt == ".srt" {
				fmt.Fprintln(w, i+1)
			}
			if _, e := fmt.Fprintf(w, "%s --> %s\n%s\n\n", formatStamp(c.start, outputExt == ".vtt"), formatStamp(c.end, outputExt == ".vtt"), c.text); e != nil {
				return e
			}
		}
		return nil
	})
}
