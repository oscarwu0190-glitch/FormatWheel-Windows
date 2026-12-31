package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const archiveLimit int64 = 8 * 1024 * 1024 * 1024
const archiveEntryLimit = 20000

func archiveKind(p string) string {
	s := strings.ToLower(filepath.Base(p))
	switch {
	case strings.HasSuffix(s, ".tar.gz") || strings.HasSuffix(s, ".tgz"):
		return "tgz"
	case strings.HasSuffix(s, ".tar"):
		return "tar"
	case strings.HasSuffix(s, ".zip"):
		return "zip"
	case strings.HasSuffix(s, ".gz"):
		return "gz"
	}
	return ""
}
func archiveTar(paths []string, compressed bool) (string, error) {
	if len(paths) == 0 {
		return "", errors.New("沒有來源檔案")
	}
	for _, p := range paths {
		if st, e := os.Stat(p); e == nil && st.IsDir() && inTree(outputFolder(paths[0]), p) {
			return "", errors.New("輸出資料夾不可位於要壓縮的資料夾內")
		}
	}
	extension := ".tar"
	if compressed {
		extension = ".tar.gz"
	}
	return output(paths[0], "-archive", extension, func(w io.Writer) error {
		var gz *gzip.Writer
		if compressed {
			gz = gzip.NewWriter(w)
			w = gz
		}
		tw := tar.NewWriter(w)
		used := map[string]bool{}
		count := 0
		var total int64
		for i, src := range paths {
			if e := canceled(); e != nil {
				return e
			}
			reportProgress(i, len(paths))
			root := filepath.Base(src)
			if root == "." || root == string(os.PathSeparator) {
				return errors.New("不支援整個磁碟")
			}
			name := root
			for j := 2; used[strings.ToLower(name)]; j++ {
				name = fmt.Sprintf("%s-%d", root, j)
			}
			used[strings.ToLower(name)] = true
			e := filepath.WalkDir(src, func(f string, d fs.DirEntry, e error) error {
				if e != nil {
					return e
				}
				if e = canceled(); e != nil {
					return e
				}
				if d.Type()&os.ModeSymlink != 0 {
					return nil
				}
				st, e := d.Info()
				if e != nil {
					return e
				}
				if !st.Mode().IsRegular() && !st.IsDir() {
					return nil
				}
				count++
				total += st.Size()
				if count > archiveEntryLimit || total > archiveLimit {
					return errors.New("壓縮超過 20,000 個項目或 8 GB")
				}
				rel, e := filepath.Rel(src, f)
				if e != nil {
					return e
				}
				h, e := tar.FileInfoHeader(st, "")
				if e != nil {
					return e
				}
				h.Name = name
				if rel != "." {
					h.Name = path.Join(name, filepath.ToSlash(rel))
				}
				if st.IsDir() {
					h.Name += "/"
				}
				if e = tw.WriteHeader(h); e != nil {
					return e
				}
				if st.Mode().IsRegular() {
					in, e := os.Open(f)
					if e != nil {
						return e
					}
					_, e = io.Copy(tw, cancelReader{in})
					in.Close()
					return e
				}
				return nil
			})
			if e != nil {
				return e
			}
		}
		if e := tw.Close(); e != nil {
			return e
		}
		if gz != nil {
			return gz.Close()
		}
		return nil
	})
}
func gzipOne(src string) (string, error) {
	st, e := os.Stat(src)
	if e != nil {
		return "", e
	}
	if !st.Mode().IsRegular() || st.Size() > archiveLimit {
		return "", errors.New("GZIP 只支援單一普通檔案（8 GB 上限）")
	}
	return output(src, filepath.Ext(src), ".gz", func(w io.Writer) error {
		f, e := os.Open(src)
		if e != nil {
			return e
		}
		defer f.Close()
		gz := gzip.NewWriter(w)
		gz.Name = filepath.Base(src)
		_, e = io.Copy(gz, cancelReader{f})
		ce := gz.Close()
		if e != nil {
			return e
		}
		return ce
	})
}

// Validate *before* creating any child. Reject absolute path, drive, traversal,
// Windows alternate streams/devices, ambiguous Windows case/trailing characters.
func archiveRel(s string) (string, error) {
	if s == "" || strings.Contains(s, "\\") || strings.Contains(s, ":") || strings.ContainsRune(s, 0) || strings.HasPrefix(s, "/") {
		return "", errors.New("封存包含不安全路徑")
	}
	s = strings.TrimSuffix(s, "/")
	parts := strings.Split(s, "/")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." || strings.TrimRight(p, " .") != p || strings.ContainsAny(p, "<>|\"?*") {
			return "", errors.New("封存包含不安全路徑")
		}
		for _, c := range p {
			if c < 32 {
				return "", errors.New("封存包含控制字元")
			}
		}
		base := strings.TrimRight(strings.ToUpper(strings.SplitN(p, ".", 2)[0]), " .")
		if base == "COM¹" || base == "COM²" || base == "COM³" || base == "LPT¹" || base == "LPT²" || base == "LPT³" || base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || base == "CONIN$" || base == "CONOUT$" || (len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9') {
			return "", errors.New("封存包含 Windows 保留名稱")
		}
	}
	return filepath.FromSlash(strings.Join(parts, "/")), nil
}

type extractState struct {
	root    string
	entries int
	total   int64
	seen    map[string]bool
}

func (s *extractState) entry(name string, dir bool, size int64, reader io.Reader) error {
	if e := canceled(); e != nil {
		return e
	}
	s.entries++
	if s.entries > archiveEntryLimit || size < 0 || size > archiveLimit-s.total {
		return errors.New("解壓縮超過 20,000 個項目或 8 GB")
	}
	s.total += size
	rel, e := archiveRel(name)
	if e != nil {
		return e
	}
	key := strings.ToLower(filepath.ToSlash(rel))
	if s.seen[key] {
		return errors.New("封存包含重複檔名或大小寫衝突：" + name)
	}
	s.seen[key] = true
	dest := filepath.Join(s.root, rel)
	if !inTree(dest, s.root) {
		return errors.New("封存路徑超出輸出資料夾")
	}
	if dir {
		return os.MkdirAll(dest, 0755)
	}
	if e = os.MkdirAll(filepath.Dir(dest), 0755); e != nil {
		return e
	}
	f, e := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if e != nil {
		return e
	}
	n, e := io.Copy(f, io.LimitReader(cancelReader{reader}, size+1))
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if n != size {
		return errors.New("解壓縮檔案長度不符")
	}
	return nil
}
func extractArchive(src string) (string, error) {
	k := archiveKind(src)
	if k == "" {
		return "", errors.New("不支援此壓縮格式")
	}
	if k == "gz" {
		// Derive the filename from the source, not the untrusted gzip header.
		base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
		if _, e := archiveRel(base); e != nil {
			return "", e
		}
		return output(filepath.Join(filepath.Dir(src), base), "", filepath.Ext(base), func(w io.Writer) error {
			f, e := os.Open(src)
			if e != nil {
				return e
			}
			defer f.Close()
			gz, e := gzip.NewReader(f)
			if e != nil {
				return e
			}
			defer gz.Close()
			n, e := io.Copy(w, io.LimitReader(cancelReader{gz}, archiveLimit+1))
			if e != nil {
				return e
			}
			if n > archiveLimit {
				return errors.New("解壓縮超過 8 GB")
			}
			return nil
		})
	}
	root, e := os.MkdirTemp(outputFolder(src), ".formatwheel-extract-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(root)
	s := extractState{root: root, seen: map[string]bool{}}
	if k == "zip" {
		z, e := zip.OpenReader(src)
		if e != nil {
			return "", e
		}
		defer z.Close()
		for _, f := range z.File {
			mode := f.Mode()
			dir := f.FileInfo().IsDir()
			if mode&os.ModeSymlink != 0 || (!dir && !mode.IsRegular()) {
				return "", errors.New("封存含符號連結或特殊檔案，已拒絕")
			}
			if f.UncompressedSize64 > uint64(archiveLimit) {
				return "", errors.New("單一項目超過安全大小上限")
			}
			if dir {
				e = s.entry(f.Name, true, 0, nil)
			} else {
				r, e2 := f.Open()
				if e2 != nil {
					return "", e2
				}
				e = s.entry(f.Name, false, int64(f.UncompressedSize64), r)
				r.Close()
			}
			if e != nil {
				return "", e
			}
		}
	} else {
		f, e := os.Open(src)
		if e != nil {
			return "", e
		}
		defer f.Close()
		var in io.Reader = f
		if k == "tgz" {
			g, e := gzip.NewReader(f)
			if e != nil {
				return "", e
			}
			defer g.Close()
			in = g
		}
		tr := tar.NewReader(in)
		for {
			h, e := tr.Next()
			if e == io.EOF {
				break
			}
			if e != nil {
				return "", e
			}
			switch h.Typeflag {
			case tar.TypeDir:
				e = s.entry(h.Name, true, 0, nil)
			case tar.TypeReg, tar.TypeRegA:
				e = s.entry(h.Name, false, h.Size, tr)
			default:
				return "", errors.New("封存含連結或特殊檔案，已拒絕")
			}
			if e != nil {
				return "", e
			}
		}
	}
	if s.entries == 0 {
		return "", errors.New("壓縮檔沒有可解壓縮的項目")
	}
	if e = verifyInputStamps(); e != nil {
		return "", e
	}
	for i := 0; i < 10000; i++ {
		p := outputCandidate(src, "-extracted", "", i)
		e = commitNoReplace(root, p)
		if e == nil {
			return p, nil
		}
		if _, er := os.Lstat(p); er == nil {
			continue
		}
		return "", e
	}
	return "", errors.New("無法建立解壓縮輸出")
}
