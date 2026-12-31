package main

import (
	"strings"
	"testing"
)

func TestSearchActionsAndAliases(t *testing.T) {
	items := availableSearchItems([]string{"a.png"})
	for _, query := range []string{"去背", "remove background", "圖片壓縮", "resize", "jpeg"} {
		found := filterActionSearch(items, query, nil, false)
		if len(found) == 0 {
			t.Fatal("missing search:", query)
		}
		for _, it := range found {
			if it.Action.ID == "sha" {
				t.Fatal("SHA wheel regression")
			}
		}
	}
	pdf := filterActionSearch(availableSearchItems([]string{"a.pdf"}), "PDF壓縮", nil, false)
	if len(pdf) == 0 || pdf[0].Action.ID != "pdfcompress" {
		t.Fatal(pdf)
	}
	excel := filterActionSearch(availableSearchItems([]string{"a.xlsx"}), "Excel轉PDF", nil, false)
	if len(excel) == 0 || excel[0].Action.ID != "excelpdf" {
		t.Fatal(excel)
	}
}
func TestFavoritesKeepTypeAndSelection(t *testing.T) {
	pins := toggleFavorite(nil, "image", "jpg")
	pins = toggleFavorite(pins, "pdf", "pdfcompress")
	paths := []string{"a.png", "b.pdf"}
	items := filterActionSearch(availableSearchItems(paths), "", pins, true)
	if len(items) != 2 || items[0].Action.ID != "jpg" || items[0].Paths[0] != "a.png" || items[1].Paths[0] != "b.pdf" {
		t.Fatal(items)
	}
	pages := favoriteWheelPages(paths, pins)
	if len(pages) < 3 || !strings.HasPrefix(pages[0].Title, "常用") || pages[0].Paths[0] != "a.png" || pages[1].Paths[0] != "b.pdf" {
		t.Fatal(pages)
	}
	pins = toggleFavorite(pins, "image", "jpg")
	if favoriteIndex(pins, "image", "jpg") >= 0 || favoriteIndex(pins, "pdf", "pdfcompress") < 0 {
		t.Fatal(pins)
	}
}
func TestStructuredCatalogAndWorkflowCompatibility(t *testing.T) {
	for _, p := range []string{"a.json", "b.yaml", "c.toml", "d.xml"} {
		if extensionKind(p) != "structured" {
			t.Fatal(p)
		}
	}
	ids := map[string]bool{}
	for _, a := range availableSearchItems([]string{"a.json"}) {
		ids[a.Action.ID] = true
	}
	for _, id := range []string{"structyaml", "structxml", "structtoml", "structjson", "dataxlsx", "recordjson", "wordpdf"} {
		if !ids[id] {
			t.Fatal("missing", id)
		}
	}
	if o, ok := workflowOption("structured", "datacsv"); !ok || o.Action.ID != "structcsv" {
		t.Fatal("legacy JSON workflow", o, ok)
	}
	if got := workflowOutputs["datajson"]; got != "structured" {
		t.Fatal(got)
	}
}
func TestSignatureInformational(t *testing.T) {
	if got := signatureFromPrefix([]byte("%PDF-1.7")); got != "PDF" {
		t.Fatal(got)
	}
	if got := signatureFromPrefix([]byte{0x89, 'P', 'N', 'G', 13, 10, 26, 10}); got != "PNG" {
		t.Fatal(got)
	}
	if !strings.Contains(signatureFromPrefix([]byte{'P', 'K', 3, 4}), "ZIP") {
		t.Fatal("zip signature")
	}
	if got := signatureFromPrefix([]byte("MZ")); !strings.Contains(got, "Windows") {
		t.Fatal(got)
	}
}
func TestBackgroundParameter(t *testing.T) {
	got, e := normalizeArgument("imgbgcolor", "#ff8b35")
	if e != nil || got != "#FF8B35" {
		t.Fatal(got, e)
	}
	if _, e := normalizeArgument("imgbgcolor", "red;evil"); e == nil {
		t.Fatal("accepted invalid color")
	}
}
