package ui

import (
	"encoding/base64"
	"encoding/xml"
	"os"
	"strings"
	"testing"
)

// The installed HTML is standalone: its logo and favicon cannot depend on a
// separately served file, a font, a CDN, or the current working directory.
func TestBrandingUsesCanonicalOfflineVector(t *testing.T) {
	svg, err := os.ReadFile("assets/logo.svg")
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		XMLName xml.Name
		ViewBox string `xml:"viewBox,attr"`
	}
	if err := xml.Unmarshal(svg, &root); err != nil {
		t.Fatal(err)
	}
	if root.XMLName.Local != "svg" || root.ViewBox != "0 0 64 64" {
		t.Fatal("logo needs a square scalable viewBox")
	}
	for _, bad := range []string{"<text", "<image", "href=", "font", "<script"} {
		if strings.Contains(string(svg), bad) {
			t.Fatalf("logo depends on %q", bad)
		}
	}
	uri := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svg)
	if strings.Count(WebIndex, uri) != 2 {
		t.Fatal("embedded page must share the canonical logo for brand and favicon")
	}
	if !strings.Contains(WebIndex, `class="brand-mark"`) || strings.Contains(WebIndex, `aria-hidden="true">n</span>`) {
		t.Fatal("brand must use vector geometry, not font fallback")
	}
	m := testManager(t)
	if _, err := m.Install(Web); err != nil {
		t.Fatal(err)
	}
	installed, err := os.ReadFile(m.AssetsIndex(Web))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(installed), uri) {
		t.Fatal("installed UI lost its offline logo")
	}
}
