package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

type Action struct {
	ID, Label, Hint string
	Optional        bool
}
type Result struct {
	Files  []string
	Errors []string
	Clip   string
}

func a(id, label, hint string) Action { return Action{id, label, hint, false} }
func ext(p string) string             { return strings.ToLower(filepath.Ext(p)) }
func kind(p string) string {
	if st, e := os.Stat(p); e == nil && st.IsDir() {
		return "other"
	}
	return extensionKind(p)
}
func extensionKind(p string) string {
	if archiveKind(p) != "" {
		return "archive"
	}
	switch ext(p) {
	case ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".tif", ".tiff", ".webp", ".ico", ".heic", ".heif", ".avif":
		return "image"
	case ".mp4", ".mov", ".mkv", ".avi", ".webm", ".m4v", ".wmv", ".mpeg", ".mpg", ".ts":
		return "video"
	case ".mp3", ".m4a", ".aac", ".wav", ".flac", ".ogg", ".opus", ".aiff", ".aif", ".wma", ".m4r":
		return "audio"
	case ".srt", ".vtt":
		return "subtitle"
	case ".tsv":
		return "data"
	case ".json", ".yaml", ".yml", ".toml", ".xml":
		return "structured"
	case ".txt", ".md", ".markdown", ".log", ".html", ".htm":
		return "text"
	case ".doc", ".docx", ".docm", ".rtf", ".odt":
		return "word"
	case ".xls", ".xlsx", ".xlsm", ".xlsb", ".csv", ".ods":
		return "excel"
	case ".ppt", ".pptx", ".pptm", ".pps", ".ppsx":
		return "ppt"
	case ".pdf":
		return "pdf"
	}
	return "other"
}
func commonKind(paths []string) string {
	if len(paths) == 0 {
		return "unknown"
	}
	k := kind(paths[0])
	for _, p := range paths[1:] {
		if kind(p) != k {
			return "other"
		}
	}
	return k
}

// UI-only classification never touches the disk. Network drives and shell drag cannot block the message pump.
func uiKind(paths []string) string {
	if len(paths) == 0 {
		return "unknown"
	}
	k := extensionKind(paths[0])
	for _, p := range paths[1:] {
		if extensionKind(p) != k {
			return "other"
		}
	}
	return k
}

var ffmpegOnce sync.Once
var ffmpegLocation string

func ffmpegPath() string {
	ffmpegOnce.Do(func() { ffmpegLocation = findFFmpeg() })
	return ffmpegLocation
}
func findFFmpeg() string {
	// Only use a user-installed executable in the application folder or PATH; no download at runtime.
	if exe, e := os.Executable(); e == nil {
		p := filepath.Join(filepath.Dir(exe), "ffmpeg.exe")
		if info, e := os.Stat(p); e == nil && !info.IsDir() {
			return p
		}
	}
	p, e := exec.LookPath("ffmpeg")
	if e == nil {
		return p
	}
	return ""
}
func actions(paths []string, tools bool) []Action { return actionsForKind(commonKind(paths), tools) }
func legacyActionsForKind(k string, tools bool) []Action {
	f := ffmpegPath() != ""
	media := func(id, label, hint string) Action { return Action{id, label, hint, !f} }
	advanced := func(id, label, hint string) Action { return Action{id, label, hint, !pythonAvailable()} }
	baseTools := []Action{a("zip", "ZIP", "壓縮備份"), a("sha", "SHA-256", "檔案校驗"), a("path", "複製路徑", "到剪貼簿"), a("name", "複製檔名", "到剪貼簿")}
	if tools {
		switch k {
		case "image":
			return []Action{a("half", "縮小一半", "保留比例"), a("gray", "黑白", "轉為灰階"), a("rotate", "旋轉 90°", "順時針"), a("compress", "JPEG 壓縮", "品質 70"), baseTools[0], baseTools[1], baseTools[2], baseTools[3]}
		case "pdf":
			return []Action{advanced("pdfsplit", "拆分 PDF", "逐頁輸出"), advanced("pdfmerge", "合併 PDF", "多檔合併"), baseTools[0], baseTools[1], baseTools[2], baseTools[3]}
		case "video":
			return []Action{media("720p", "720P", "縮小影片"), media("mute", "靜音", "移除音軌"), media("cover", "封面 JPG", "擷取第一幀"), media("vcompress", "影片壓縮", "MP4 · CRF 28"), baseTools[0], baseTools[1], baseTools[2], baseTools[3]}
		case "audio":
			return []Action{media("mono", "單聲道", "轉成 WAV"), media("acomp", "音訊壓縮", "MP3 · 96k"), media("loud", "音量標準化", "轉成 WAV"), media("fast", "1.5 倍速", "轉成 MP3"), baseTools[0], baseTools[1], baseTools[2], baseTools[3]}
		default:
			return baseTools
		}
	}
	switch k {
	case "image":
		return []Action{a("png", "PNG", "保留透明"), a("jpg", "JPG", "依輸出設定"), media("webp", "WebP", "需 FFmpeg"), a("pdf", "PDF", "多張合併"), advanced("removebg", "AI 去背", "透明 PNG"), a("bmp", "BMP", "點陣圖"), a("tiff", "TIFF", "無損"), a("gif", "GIF", "單幀")}
	case "video":
		return []Action{media("mp4", "MP4", "H.264"), media("mov", "MOV", "H.264"), media("webm", "WebM", "VP9"), media("gifv", "GIF", "動畫預覽"), media("mp3", "MP3", "擷取音訊"), media("m4a", "M4A", "AAC"), media("wav", "WAV", "PCM"), a("zip", "ZIP", "原始檔")}
	case "audio":
		return []Action{media("mp3", "MP3", "依影音設定"), media("m4a", "M4A", "AAC"), media("wav", "WAV", "PCM"), media("flac", "FLAC", "無損"), media("aiff", "AIFF", "PCM"), media("opus", "Opus", "高效率"), media("ogg", "OGG", "Vorbis"), a("zip", "ZIP", "原始檔")}
	case "text", "structured":
		return []Action{a("txt", "TXT", "純文字"), a("html", "HTML", "純文字網頁"), a("md", "Markdown", "純文字"), a("zip", "ZIP", "原始檔"), a("sha", "SHA-256", "檔案校驗"), a("path", "複製路徑", "剪貼簿"), a("name", "複製檔名", "剪貼簿")}
	case "word":
		return []Action{a("wordpdf", "PDF", "Office 排版"), a("worddocx", "DOCX", "Word 文件"), a("wordrtf", "RTF", "Rich Text"), a("wordtxt", "TXT", "純文字"), a("txt", "擷取文字", "DOCX 免 Office"), baseTools[0], baseTools[1], baseTools[2]}
	case "excel":
		return []Action{a("excelpdf", "PDF", "保留列印設定"), a("excelxlsx", "XLSX", "Excel 活頁簿"), a("excelcsv", "CSV", "每張工作表"), baseTools[0], baseTools[1], baseTools[2], baseTools[3]}
	case "ppt":
		return []Action{a("pptpdf", "PDF", "簡報轉 PDF"), a("pptxmodern", "PPTX", "PowerPoint"), a("pptpng", "PNG", "每張投影片"), a("pptjpg", "JPG", "每張投影片"), baseTools[0], baseTools[1], baseTools[2], baseTools[3]}
	case "pdf":
		return []Action{advanced("pdfpng", "PNG", "逐頁圖片"), advanced("pdfjpg", "JPG", "逐頁圖片"), a("pdfdocx", "Word", "需 Word 2013+"), advanced("pdfxlsx", "Excel", "擷取表格"), advanced("pdfpptx", "PPTX", "逐頁投影片"), advanced("pdftxt", "TXT", "提取文字"), advanced("pdfmerge", "合併", "多檔 PDF"), advanced("pdfsplit", "拆頁", "逐頁 PDF")}
	case "unknown":
		return []Action{a("png", "PNG", "影像"), a("jpg", "JPG", "影像"), media("mp4", "MP4", "影片"), a("pdf", "PDF", "圖片轉 PDF"), media("mp3", "MP3", "音訊"), a("zip", "ZIP", "原始檔"), a("path", "複製路徑", "剪貼簿"), a("sha", "SHA-256", "校驗")}
	default:
		return baseTools
	}
}
func allowed(paths []string, id string) bool {
	for _, tool := range []bool{false, true} {
		for _, a := range actions(paths, tool) {
			if a.ID == id && !a.Optional {
				return true
			}
		}
	}
	return false
}
func output(src, suffix, extension string, write func(io.Writer) error) (string, error) {
	return stagedOutput(src, suffix, extension, write)
}
func decodeImage(p string) (image.Image, error) {
	f, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	config, _, e := image.DecodeConfig(f)
	if e != nil {
		return nil, fmt.Errorf("無法讀取圖片（HEIC/AVIF/ICO 輸入需其他工具）：%w", e)
	}
	if config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 100_000_000 {
		return nil, errors.New("圖片超過 1 億像素，第一版暫不處理")
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return nil, e
	}
	im, _, e := image.Decode(f)
	return im, e
}
func flatten(im image.Image) image.Image {
	b := im.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), im, b.Min, draw.Over)
	return dst
}
func resizeHalf(im image.Image) image.Image {
	b := im.Bounds()
	w, h := max(1, b.Dx()/2), max(1, b.Dy()/2)
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), im, b, draw.Src, nil)
	return dst
}
func grayscale(im image.Image) image.Image {
	b := im.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := color.NRGBAModel.Convert(im.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			g := uint8((int(c.R)*299 + int(c.G)*587 + int(c.B)*114) / 1000)
			dst.SetNRGBA(x, y, color.NRGBA{g, g, g, c.A})
		}
	}
	return dst
}
func rotate(im image.Image) image.Image {
	b := im.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dy(), b.Dx()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.Set(b.Dy()-1-y, x, im.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}
func convertImage(p, id string) (string, error) {
	im, e := decodeImage(p)
	if e != nil {
		return "", e
	}
	switch id {
	case "png":
		return output(p, "", ".png", func(w io.Writer) error { return png.Encode(w, im) })
	case "jpg":
		return output(p, "", ".jpg", func(w io.Writer) error {
			return jpeg.Encode(w, flatten(im), &jpeg.Options{Quality: getJPEGQuality(90)})
		})
	case "bmp":
		return output(p, "", ".bmp", func(w io.Writer) error { return bmp.Encode(w, flatten(im)) })
	case "tiff":
		return output(p, "", ".tiff", func(w io.Writer) error { return tiff.Encode(w, im, &tiff.Options{Compression: tiff.Deflate}) })
	case "gif":
		return output(p, "", ".gif", func(w io.Writer) error { return gif.Encode(w, im, nil) })
	case "half":
		return output(p, "-half", ".png", func(w io.Writer) error { return png.Encode(w, resizeHalf(im)) })
	case "gray":
		return output(p, "-gray", ".png", func(w io.Writer) error { return png.Encode(w, grayscale(im)) })
	case "rotate":
		return output(p, "-rotated", ".png", func(w io.Writer) error { return png.Encode(w, rotate(im)) })
	case "compress":
		return output(p, "-compressed", ".jpg", func(w io.Writer) error { return jpeg.Encode(w, flatten(im), &jpeg.Options{Quality: 70}) })
	}
	return "", errors.New("不支援的圖片動作")
}
func imagePDF(paths []string) (string, error) {
	if len(paths) == 0 {
		return "", errors.New("沒有圖片")
	}
	// Write each original image to a white-backed JPEG page. The PDF uses correct page placement and cross-reference offsets.
	return output(paths[0], func() string {
		if len(paths) > 1 {
			return "-combined"
		}
		return ""
	}(), ".pdf", func(w io.Writer) error {
		bw := bufio.NewWriter(w)
		offset := 0
		offsets := make([]int, 3+len(paths)*3)
		put := func(s string) error { n, e := bw.WriteString(s); offset += n; return e }
		raw := func(b []byte) error { n, e := bw.Write(b); offset += n; return e }
		obj := func(id int, body string) error {
			offsets[id] = offset
			return put(fmt.Sprintf("%d 0 obj\n%s\nendobj\n", id, body))
		}
		if e := put("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n"); e != nil {
			return e
		}
		if e := obj(1, "<< /Type /Catalog /Pages 2 0 R >>"); e != nil {
			return e
		}
		var kids []string
		for i := range paths {
			kids = append(kids, fmt.Sprintf("%d 0 R", 3+i*3))
		}
		if e := obj(2, fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(paths), strings.Join(kids, " "))); e != nil {
			return e
		}
		for i, p := range paths {
			if e := canceled(); e != nil {
				return e
			}
			reportProgress(i, len(paths))
			im, e := decodeImage(p)
			if e != nil {
				return e
			}
			b := im.Bounds()
			iw, ih := b.Dx(), b.Dy()
			var jpg bytes.Buffer
			if e = jpeg.Encode(&jpg, flatten(im), &jpeg.Options{Quality: 92}); e != nil {
				return e
			}
			pw, ph := 595., 842.
			if iw > ih {
				pw, ph = 842., 595.
			}
			scale := min((pw-32)/float64(iw), (ph-32)/float64(ih))
			dw, dh := float64(iw)*scale, float64(ih)*scale
			px, py := (pw-dw)/2, (ph-dh)/2
			id := 3 + i*3
			if e = obj(id, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /XObject << /Im0 %d 0 R >> >> /Contents %d 0 R >>", pw, ph, id+1, id+2)); e != nil {
				return e
			}
			offsets[id+1] = offset
			if e = put(fmt.Sprintf("%d 0 obj\n<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n", id+1, iw, ih, jpg.Len())); e != nil {
				return e
			}
			if e = raw(jpg.Bytes()); e != nil {
				return e
			}
			if e = put("\nendstream\nendobj\n"); e != nil {
				return e
			}
			content := fmt.Sprintf("q %.3f 0 0 %.3f %.3f %.3f cm /Im0 Do Q\n", dw, dh, px, py)
			offsets[id+2] = offset
			if e = put(fmt.Sprintf("%d 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", id+2, len(content), content)); e != nil {
				return e
			}
		}
		xref := offset
		if e := put(fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(offsets))); e != nil {
			return e
		}
		for _, off := range offsets[1:] {
			if e := put(fmt.Sprintf("%010d 00000 n \n", off)); e != nil {
				return e
			}
		}
		if e := put(fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), xref)); e != nil {
			return e
		}
		return bw.Flush()
	})
}
func zipInputs(paths []string) (string, error) {
	if len(paths) == 0 {
		return "", errors.New("未選擇檔案")
	}
	// Avoid recursing into another selected input that contains our output.
	selected := make([]string, 0, len(paths))
	for _, p := range paths {
		nested := false
		for _, q := range paths {
			if p == q {
				continue
			}
			if st, e := os.Stat(q); e == nil && st.IsDir() {
				if rel, e := filepath.Rel(q, p); e == nil && rel != "." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && rel != ".." {
					nested = true
					break
				}
			}
		}
		if !nested {
			selected = append(selected, p)
		}
	}
	paths = selected
	for _, p := range paths {
		if st, e := os.Stat(p); e == nil && st.IsDir() && inTree(outputFolder(paths[0]), p) {
			return "", errors.New("輸出資料夾不可位於要壓縮的資料夾內")
		}
	}
	if len(paths) == 0 {
		return "", errors.New("無法辨識選取項目")
	}
	return output(paths[0], "-archive", ".zip", func(w io.Writer) error {
		zw := zip.NewWriter(w)
		used := map[string]bool{}
		count := 0
		for _, p := range paths {
			root := filepath.Base(p)
			if root == "." || root == string(os.PathSeparator) {
				_ = zw.Close()
				return errors.New("不支援整個磁碟")
			}
			name := root
			for i := 2; used[strings.ToLower(name)]; i++ {
				name = fmt.Sprintf("%s-%d", root, i)
			}
			used[strings.ToLower(name)] = true
			e := filepath.WalkDir(p, func(path string, d fs.DirEntry, e error) error {
				if er := canceled(); er != nil {
					return er
				}
				if e != nil {
					return e
				}
				if d.Type()&os.ModeSymlink != 0 {
					return nil
				}
				count++
				if count > 10000 {
					return errors.New("ZIP 第一版最多 10,000 個項目")
				}
				info, e := d.Info()
				if e != nil {
					return e
				}
				rel, e := filepath.Rel(p, path)
				if e != nil {
					return e
				}
				n := name
				if rel != "." {
					n = filepath.ToSlash(filepath.Join(name, rel))
				}
				if !info.IsDir() && !info.Mode().IsRegular() {
					return nil
				}
				h, e := zip.FileInfoHeader(info)
				if e != nil {
					return e
				}
				h.Name = n
				if d.IsDir() {
					h.Name += "/"
					_, e = zw.CreateHeader(h)
					return e
				}
				h.Method = zip.Deflate
				dest, e := zw.CreateHeader(h)
				if e != nil {
					return e
				}
				f, e := os.Open(path)
				if e != nil {
					return e
				}
				defer f.Close()
				_, e = io.Copy(dest, f)
				return e
			})
			if e != nil {
				_ = zw.Close()
				return e
			}
		}
		return zw.Close()
	})
}
func readText(p string) (string, error) {
	if ext(p) == ".docx" || ext(p) == ".docm" {
		zr, e := zip.OpenReader(p)
		if e != nil {
			return "", e
		}
		defer zr.Close()
		for _, f := range zr.File {
			if f.Name != "word/document.xml" {
				continue
			}
			if f.UncompressedSize64 > 32*1024*1024 {
				return "", errors.New("Word 文字過大")
			}
			r, e := f.Open()
			if e != nil {
				return "", e
			}
			defer r.Close()
			dec := xml.NewDecoder(io.LimitReader(r, 32*1024*1024))
			var out strings.Builder
			insideText := false
			for {
				t, e := dec.Token()
				if e == io.EOF {
					break
				}
				if e != nil {
					return "", e
				}
				switch v := t.(type) {
				case xml.StartElement:
					if v.Name.Local == "t" {
						insideText = true
					}
					if v.Name.Local == "tab" {
						out.WriteByte('\t')
					}
					if v.Name.Local == "br" {
						out.WriteByte('\n')
					}
				case xml.EndElement:
					if v.Name.Local == "t" {
						insideText = false
					}
					if v.Name.Local == "p" {
						out.WriteByte('\n')
					}
				case xml.CharData:
					if insideText {
						out.Write([]byte(v))
					}
				}
			}
			return out.String(), nil
		}
		return "", errors.New("缺少 Word 主文件")
	}
	f, e := os.Open(p)
	if e != nil {
		return "", e
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, 32*1024*1024+1))
	if e != nil {
		return "", e
	}
	if len(data) > 32*1024*1024 {
		return "", errors.New("文字檔超過 32 MB")
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(data) {
		return "", errors.New("目前只支援 UTF-8 文字或 DOCX")
	}
	return string(data), nil
}
func textConvert(p, id string) (string, error) {
	t, e := readText(p)
	if e != nil {
		return "", e
	}
	if id == "html" {
		t = "<!doctype html><html lang=\"zh-Hant\"><meta charset=\"utf-8\"><title>" + html.EscapeString(filepath.Base(p)) + "</title><body><pre style=\"white-space:pre-wrap;font:16px/1.6 sans-serif\">" + html.EscapeString(t) + "</pre></body></html>"
	}
	return output(p, "", "."+id, func(w io.Writer) error { _, e := io.WriteString(w, t); return e })
}
func hashFile(p string) (string, error) {
	f, e := os.Open(p)
	if e != nil {
		return "", e
	}
	defer f.Close()
	hash := sha256.New()
	if _, e = io.Copy(hash, f); e != nil {
		return "", e
	}
	return output(p, "", ".sha256", func(w io.Writer) error {
		_, e := fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(hash.Sum(nil)), filepath.Base(p))
		return e
	})
}
func mediaConvert(p, id string) (string, error) {
	exe := ffmpegPath()
	if exe == "" {
		return "", errors.New("請先安裝 FFmpeg 或把 ffmpeg.exe 放在本程式旁邊")
	}
	if err := checkMediaExecutable(jobCtx, exe); err != nil {
		return "", err
	}
	extension := id
	suffix := ""
	var args []string
	switch id {
	case "webp":
		args = []string{"-frames:v", "1", "-c:v", "libwebp", "-quality", "90"}
	case "mp4", "mov":
		args = []string{"-c:v", "libx264", "-preset", "medium", "-crf", "23", "-c:a", "aac", "-b:a", "192k", "-pix_fmt", "yuv420p"}
	case "webm":
		args = []string{"-c:v", "libvpx-vp9", "-crf", "33", "-b:v", "0", "-c:a", "libopus"}
	case "gifv":
		extension = "gif"
		args = []string{"-vf", "fps=12,scale=640:-1:flags=lanczos", "-t", "60", "-an"}
	case "mp3":
		args = []string{"-vn", "-c:a", "libmp3lame", "-b:a", "192k"}
	case "m4a":
		args = []string{"-vn", "-c:a", "aac", "-b:a", "192k"}
	case "wav":
		args = []string{"-vn", "-c:a", "pcm_s16le"}
	case "flac":
		args = []string{"-vn", "-c:a", "flac"}
	case "aiff":
		args = []string{"-vn", "-c:a", "pcm_s16be"}
	case "opus":
		args = []string{"-vn", "-c:a", "libopus", "-b:a", "128k"}
	case "ogg":
		args = []string{"-vn", "-c:a", "libvorbis", "-q:a", "5"}
	case "720p":
		extension = "mp4"
		suffix = "-720p"
		args = []string{"-vf", "scale=-2:trunc(min(ih\\,720)/2)*2", "-c:v", "libx264", "-c:a", "aac", "-crf", "23", "-pix_fmt", "yuv420p"}
	case "mute":
		extension = "mp4"
		suffix = "-muted"
		args = []string{"-c:v", "libx264", "-crf", "23", "-pix_fmt", "yuv420p", "-an"}
	case "cover":
		extension = "jpg"
		suffix = "-cover"
		args = []string{"-frames:v", "1", "-q:v", "2"}
	case "vcompress":
		extension = "mp4"
		suffix = "-compressed"
		args = []string{"-c:v", "libx264", "-crf", "28", "-c:a", "aac", "-b:a", "128k", "-pix_fmt", "yuv420p"}
	case "mono":
		extension = "wav"
		suffix = "-mono"
		args = []string{"-vn", "-ac", "1", "-c:a", "pcm_s16le"}
	case "acomp":
		extension = "mp3"
		suffix = "-compressed"
		args = []string{"-vn", "-c:a", "libmp3lame", "-b:a", "96k"}
	case "loud":
		extension = "wav"
		suffix = "-normalized"
		args = []string{"-vn", "-af", "loudnorm", "-c:a", "pcm_s16le"}
	case "fast":
		extension = "mp3"
		suffix = "-fast"
		args = []string{"-vn", "-af", "atempo=1.5", "-c:a", "libmp3lame", "-b:a", "192k"}
	case "mkv":
		extension = "mkv"
		args = []string{"-c:v", "libx264", "-c:a", "aac", "-crf", "23", "-pix_fmt", "yuv420p"}
	case "avi":
		extension = "avi"
		args = []string{"-c:v", "mpeg4", "-q:v", "4", "-c:a", "libmp3lame", "-b:a", "192k"}
	case "wmv":
		extension = "wmv"
		args = []string{"-c:v", "wmv2", "-b:v", "2500k", "-c:a", "wmav2"}
	case "vtrim", "atrim":
		pair := strings.Split(activeJob.Argument, ",")
		if len(pair) != 2 {
			return "", errors.New("需裁切起訖時間")
		}
		start, e := strconv.ParseFloat(pair[0], 64)
		end, e2 := strconv.ParseFloat(pair[1], 64)
		if e != nil || e2 != nil || end <= start {
			return "", errors.New("時間錯誤")
		}
		suffix = "-trimmed"
		args = []string{"-ss", fmt.Sprintf("%.3f", start), "-t", fmt.Sprintf("%.3f", end-start)}
		if id == "vtrim" {
			extension = "mp4"
			args = append(args, "-c:v", "libx264", "-c:a", "aac", "-pix_fmt", "yuv420p")
		} else {
			extension = "wav"
			args = append(args, "-vn", "-c:a", "pcm_s16le")
		}
	case "hevc":
		extension = "mp4"
		suffix = "-hevc"
		args = []string{"-c:v", "libx265", "-preset", "medium", "-crf", "25", "-x265-params", "pools=2:frame-threads=2:log-level=error", "-tag:v", "hvc1", "-c:a", "aac", "-pix_fmt", "yuv420p"}
	case "vfast":
		extension = "mp4"
		suffix = "-2x"
		args = []string{"-vf", "setpts=0.5*PTS", "-af", "atempo=2.0", "-c:v", "libx264", "-c:a", "aac", "-pix_fmt", "yuv420p"}
	case "vslow":
		extension = "mp4"
		suffix = "-0.5x"
		args = []string{"-vf", "setpts=2.0*PTS", "-af", "atempo=0.5", "-c:v", "libx264", "-c:a", "aac", "-pix_fmt", "yuv420p"}
	case "vstrip":
		extension = strings.TrimPrefix(ext(p), ".")
		suffix = "-metadata-removed"
		args = []string{"-map", "0:v?", "-map", "0:a?", "-c", "copy", "-map_metadata", "-1", "-map_chapters", "-1"}
	case "alac":
		extension = "m4a"
		suffix = "-alac"
		args = []string{"-vn", "-c:a", "alac"}
	case "m4r":
		extension = "m4r"
		suffix = "-ringtone"
		args = []string{"-vn", "-t", "40", "-c:a", "aac", "-b:a", "192k", "-f", "ipod"}
	default:
		return "", errors.New("不支援的 FFmpeg 動作")
	}
	args = mediaArgsForOptions(id, args, activeJob.Media)
	dir, e := os.MkdirTemp(outputFolder(p), ".formatwheel-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "output."+extension)
	ctx, cancel := context.WithTimeout(jobCtx, 30*time.Minute)
	defer cancel()
	argv := append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-n", "-i", p}, args...)
	argv = append(argv, tmp)
	cmd := exec.CommandContext(ctx, exe, argv...)
	hideCommand(cmd)
	data, e := cmd.CombinedOutput()
	if e != nil {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 800 {
			msg = msg[:800]
		}
		return "", fmt.Errorf("FFmpeg 轉檔失敗：%s %w", msg, e)
	}
	return output(p, suffix, "."+extension, func(w io.Writer) error {
		f, e := os.Open(tmp)
		if e != nil {
			return e
		}
		defer f.Close()
		_, e = io.Copy(w, f)
		return e
	})
}
func runAction(paths []string, id string) Result {
	return runActionWithOptions(context.Background(), paths, id, JobOptions{})
}
func runActionInner(paths []string, id string) Result {
	r := Result{}
	if len(paths) == 0 {
		return Result{Errors: []string{"請先選擇檔案"}}
	}
	var normalized []string
	seen := map[string]bool{}
	for _, p := range paths {
		if abs, e := filepath.Abs(p); e == nil && !seen[strings.ToLower(abs)] {
			normalized = append(normalized, abs)
			seen[strings.ToLower(abs)] = true
		}
	}
	paths = normalized
	reportProgress(0, len(paths))
	if e := canceled(); e != nil {
		return Result{Errors: []string{e.Error()}}
	}
	if len(paths) == 0 {
		return Result{Errors: []string{"無法讀取檔案路徑"}}
	}
	if !allowed(paths, id) {
		return Result{Errors: []string{"這個動作不支援目前選取的格式，或缺少 FFmpeg"}}
	}
	if id == "wordcount" || id == "wordcopy" || id == "textcount" || id == "textcopy" {
		return textSummary(paths, id)
	}
	if advancedOffice(id) || advancedPython(id) {
		return runAdvanced(paths, id)
	}
	if id == "path" || id == "name" {
		if id == "name" {
			var list []string
			for _, p := range paths {
				list = append(list, filepath.Base(p))
			}
			r.Clip = strings.Join(list, "\r\n")
		} else {
			r.Clip = strings.Join(paths, "\r\n")
		}
		return r
	}
	if id == "pdf" && pythonAvailable() {
		for _, p := range paths {
			if ext(p) == ".heic" || ext(p) == ".heif" || ext(p) == ".avif" || ext(p) == ".ico" {
				return runAdvanced(paths, "imgpdf")
			}
		}
	}
	if id == "tar" || id == "tgz" {
		p, e := archiveTar(paths, id == "tgz")
		if e != nil {
			r.Errors = append(r.Errors, e.Error())
		} else {
			r.Files = append(r.Files, p)
		}
		return r
	}
	if id == "pdf" || id == "zip" {
		var p string
		var e error
		if id == "pdf" {
			p, e = imagePDF(paths)
		} else {
			p, e = zipInputs(paths)
		}
		if e != nil {
			r.Errors = append(r.Errors, e.Error())
		} else {
			r.Files = append(r.Files, p)
		}
		return r
	}
	for i, p := range paths {
		if e := canceled(); e != nil {
			r.Errors = append(r.Errors, e.Error())
			break
		}
		reportProgress(i, len(paths))
		var o string
		var e error
		k := kind(p)
		switch {
		case id == "sha":
			o, e = hashFile(p)
		case id == "fileinfo":
			o, e = fileInfoReport(p)
		case id == "extract":
			o, e = extractArchive(p)
		case k == "subtitle":
			o, e = subtitleConvert(p, id)
		case id == "gzip":
			o, e = gzipOne(p)
		case k == "image" && id != "webp":
			if ext(p) == ".heic" || ext(p) == ".heif" || ext(p) == ".avif" || ext(p) == ".ico" {
				if !pythonAvailable() {
					e = errors.New("需要 Runtime 才能讀取此圖片")
				} else {
					files, err := advancedGroup([]string{p}, "imgbasic-"+id)
					e = err
					if len(files) > 0 {
						o = files[0]
					}
				}
			} else {
				o, e = convertImage(p, id)
			}
		case k == "text" || k == "structured" || (k == "word" && id == "txt"):
			o, e = textConvert(p, id)
		default:
			o, e = mediaConvert(p, id)
		}
		if e != nil {
			r.Errors = append(r.Errors, filepath.Base(p)+": "+e.Error())
		} else {
			r.Files = append(r.Files, o)
		}
		reportProgress(i+1, len(paths))
	}
	return r
}

func fileInfoReport(src string) (string, error) {
	st, e := os.Stat(src)
	if e != nil {
		return "", e
	}
	return output(src, "-info", ".txt", func(w io.Writer) error {
		_, e := fmt.Fprintf(w, "Name: %s\nPath: %s\nKind: %s\nSize: %d bytes\nModified: %s\nContent signature: %s\n", st.Name(), src, kind(src), st.Size(), st.ModTime().Format(time.RFC3339), probeSignature(src))
		return e
	})
}
