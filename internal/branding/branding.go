// Package branding identifies implemented adapters using a finite local catalog.
package branding

import (
	"embed"
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed catalog.json
var catalogFS embed.FS

type Brand struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	File        string   `json:"file"`
	Providers   []string `json:"providers"`
	Connectors  []string `json:"connectors"`
	Searches    []string `json:"searches"`
	Specialists []string `json:"specialists"`
}

var catalog = func() []Brand {
	data, err := catalogFS.ReadFile("catalog.json")
	if err != nil {
		panic(err)
	}
	var brands []Brand
	if err := json.Unmarshal(data, &brands); err != nil {
		panic(err)
	}
	return brands
}()

// Valid accepts identities, never user-supplied paths, URLs or display names.
func Valid(id string) bool {
	for _, brand := range catalog {
		if brand.ID == id {
			return true
		}
	}
	return false
}
func Connector(kind string) string {
	for _, brand := range catalog {
		for _, value := range brand.Connectors {
			if value == kind {
				return brand.ID
			}
		}
	}
	return ""
}
func Specialist(role string) string {
	for _, brand := range catalog {
		for _, value := range brand.Specialists {
			if value == role {
				return brand.ID
			}
		}
	}
	return ""
}

func Search(provider string) string {
	for _, brand := range catalog {
		for _, value := range brand.Searches {
			if value == provider {
				return brand.ID
			}
		}
	}
	return ""
}

// Service matches typed connector kinds and host-selected search adapters.
func Service(kind string) string {
	if id := Connector(kind); id != "" {
		return id
	}
	return Search(kind)
}

// Mentioned returns the brand whose name a short text names, such as a
// follow-up titled "Check NVIDIA stock next week". Only names spelled in a
// way ordinary words are not (all capitals, inner capitals, or several
// words, as in "NVIDIA", "GitHub" or "Hugging Face") count, matched as whole
// words and with their exact capitals, so "slack time" or "a box" never
// selects a logo. It decorates a card; it never identifies an adapter.
func Mentioned(text string) string {
	for _, brand := range catalog {
		if !distinctive(brand.Label) {
			continue
		}
		for rest := text; ; {
			at := strings.Index(rest, brand.Label)
			if at < 0 {
				break
			}
			end := at + len(brand.Label)
			if !wordRune(rest[:at], true) && !wordRune(rest[end:], false) {
				return brand.ID
			}
			rest = rest[end:]
		}
	}
	return ""
}

func distinctive(label string) bool {
	if strings.ContainsAny(label, "().") {
		return false
	}
	if strings.Contains(label, " ") {
		return true
	}
	if utf8.RuneCountInString(label) < 4 {
		return false
	}
	for _, r := range label[1:] {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// wordRune reports whether the text next to a match continues a word.
func wordRune(side string, before bool) bool {
	if side == "" {
		return false
	}
	var r rune
	if before {
		r, _ = utf8.DecodeLastRuneInString(side)
	} else {
		r, _ = utf8.DecodeRuneInString(side)
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}
