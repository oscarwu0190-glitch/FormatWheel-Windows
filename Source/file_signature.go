package main

import (
	"bytes"
	"io"
	"os"
)

// An informational signature (never a promise that the file is safe; never
// loads the file on the UI thread, executes it, or changes its actual type).
func signatureFromPrefix(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return "PDF"
	case bytes.HasPrefix(b, []byte{0x89, 'P', 'N', 'G', 13, 10, 26, 10}):
		return "PNG"
	case bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}):
		return "JPEG"
	case bytes.HasPrefix(b, []byte("GIF87a")) || bytes.HasPrefix(b, []byte("GIF89a")):
		return "GIF"
	case bytes.HasPrefix(b, []byte{'I', 'I', 42, 0}) || bytes.HasPrefix(b, []byte{'M', 'M', 0, 42}):
		return "TIFF"
	case bytes.HasPrefix(b, []byte{0, 0, 1, 0}):
		return "ICO"
	case bytes.HasPrefix(b, []byte("BM")):
		return "BMP"
	case len(b) >= 12 && string(b[:4]) == "RIFF":
		switch string(b[8:12]) {
		case "WEBP":
			return "WebP"
		case "WAVE":
			return "WAV"
		case "AVI ":
			return "AVI"
		}
		return "RIFF 容器"
	case len(b) >= 12 && string(b[4:8]) == "ftyp":
		brand := string(b[8:12])
		switch brand {
		case "avif", "avis":
			return "AVIF"
		case "heic", "heix", "hevc", "hevx", "mif1", "msf1":
			return "HEIF"
		default:
			return "ISO Base Media (MP4/MOV 等)"
		}
	case bytes.HasPrefix(b, []byte{'P', 'K', 3, 4}) || bytes.HasPrefix(b, []byte{'P', 'K', 5, 6}) || bytes.HasPrefix(b, []byte{'P', 'K', 7, 8}):
		return "ZIP 容器 (DOCX/XLSX/PPTX 等也可能使用)"
	case bytes.HasPrefix(b, []byte{0x1f, 0x8b, 8}):
		return "GZIP"
	case bytes.HasPrefix(b, []byte{0x37, 0x7a, 0xbc, 0xaf, 0x27, 0x1c}):
		return "7z"
	case bytes.HasPrefix(b, []byte("Rar!")):
		return "RAR"
	case bytes.HasPrefix(b, []byte("fLaC")):
		return "FLAC"
	case bytes.HasPrefix(b, []byte("OggS")):
		return "Ogg"
	case bytes.HasPrefix(b, []byte("ID3")):
		return "ID3 / MP3"
	case bytes.HasPrefix(b, []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}):
		return "OLE 複合文件 (舊 Word/Excel/PPT 等)"
	case bytes.HasPrefix(b, []byte("MZ")):
		return "Windows 執行檔容器"
	default:
		return "未識別的簽名，仍以檔案格式解析器為準"
	}
}
func probeSignature(path string) string {
	st, e := os.Stat(path)
	if e != nil || !st.Mode().IsRegular() {
		return "非一般檔案"
	}
	f, e := os.Open(path)
	if e != nil {
		return "無法讀取"
	}
	defer f.Close()
	b := make([]byte, 512)
	n, e := io.ReadFull(f, b)
	if e != nil && e != io.EOF && e != io.ErrUnexpectedEOF {
		return "無法讀取"
	}
	return signatureFromPrefix(b[:n])
}
