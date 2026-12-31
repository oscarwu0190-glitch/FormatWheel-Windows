package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeArchives(t *testing.T) {
	d := t.TempDir()
	src := filepath.Join(d, "hello.txt")
	os.WriteFile(src, []byte("hello"), 0644)
	for _, id := range []string{"tar", "tgz", "gzip"} {
		r := runAction([]string{src}, id)
		if len(r.Errors) > 0 || len(r.Files) != 1 {
			t.Fatal(id, r)
		}
		q := runAction(r.Files, "extract")
		if len(q.Errors) > 0 || len(q.Files) != 1 {
			t.Fatal(id, q)
		}
		b, e := os.ReadFile(q.Files[0])
		if id != "gzip" {
			b, e = os.ReadFile(filepath.Join(q.Files[0], "hello.txt"))
		}
		if e != nil || string(b) != "hello" {
			t.Fatal(id, string(b), e)
		}
	}
}
func TestZipRejectTraversalAndLinks(t *testing.T) {
	for _, bad := range []string{"../escape.txt", "/abs.txt", "C:/evil.txt", "a/../../evil", "CON.txt", "bad. ", "a\\b", "abc:stream"} {
		if _, e := archiveRel(bad); e == nil {
			t.Fatal(bad)
		}
	}
	d := t.TempDir()
	p := filepath.Join(d, "bad.zip")
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	w, _ := z.Create("../escape.txt")
	w.Write([]byte("bad"))
	z.Close()
	f.Close()
	r := runAction([]string{p}, "extract")
	if len(r.Errors) == 0 || len(r.Files) > 0 {
		t.Fatal(r)
	}
	if _, e := os.Stat(filepath.Join(d, "escape.txt")); !os.IsNotExist(e) {
		t.Fatal("traversal succeeded")
	}
	entries, _ := os.ReadDir(d)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".formatwheel-extract-") {
			t.Fatal("temporary output leaked")
		}
	}
}
