package inbox

import (
	"strings"
	"testing"
)

func TestImageRefAcceptsCatalogLogosAndHTTPSPicturesOnly(t *testing.T) {
	for value, want := range map[string]string{
		"brand:nvidia":                        "brand:nvidia",
		" brand:github ":                      "brand:github",
		"brand:../../etc/passwd":              "",
		"brand:unknown":                       "",
		"https://example.com/logo.png":        "https://example.com/logo.png",
		"https://example.com:443/a.png":       "https://example.com:443/a.png",
		"https://example.com:8443/a.png":      "",
		"http://example.com/logo.png":         "",
		"https://user:pass@example.com/a.png": "",
		"https://example.com/a.png#x":         "",
		"javascript:alert(1)":                 "",
		"data:image/png;base64,AAAA":          "",
		"/brands/nvidia-color.png":            "",
		"https://example.com/a b.png":         "",
		"https://" + strings.Repeat("a", 600): "",
	} {
		if got := ImageRef(value); got != want {
			t.Errorf("ImageRef(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestTakeImageRemovesTheLineFromTheResult(t *testing.T) {
	image, rest := TakeImage("Image: brand:nvidia\nNVIDIA closed **up 3%** today.\nMore detail")
	if image != "brand:nvidia" || rest != "NVIDIA closed **up 3%** today.\nMore detail" {
		t.Fatalf("got %q, %q", image, rest)
	}
	image, rest = TakeImage("Shares rose.\n- **Image:** <https://example.com/logo.png>\n")
	if image != "https://example.com/logo.png" || rest != "Shares rose." {
		t.Fatalf("got %q, %q", image, rest)
	}
	// An unusable reference is dropped, and never shown as text.
	image, rest = TakeImage("Image: http://tracker.example/pixel.gif\nShares rose.")
	if image != "" || rest != "Shares rose." {
		t.Fatalf("got %q, %q", image, rest)
	}
	if image, rest = TakeImage("No picture here."); image != "" || rest != "No picture here." {
		t.Fatalf("got %q, %q", image, rest)
	}
}

func TestAddKeepsOnlyAcceptableImages(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.Add(Entry{Kind: "job", Title: "Check NVIDIA stock", Summary: "Up 3%", Status: "completed", Image: "brand:nvidia"})
	if err != nil || saved.Image != "brand:nvidia" {
		t.Fatal(saved, err)
	}
	if loaded, err := store.Load(saved.ID); err != nil || loaded.Image != "brand:nvidia" {
		t.Fatal(loaded, err)
	}
	if _, err := store.Add(Entry{Kind: "job", Title: "Bad", Summary: "x", Status: "completed", Image: "http://example.com/a.png"}); err == nil {
		t.Fatal("an http image was accepted")
	}
}
