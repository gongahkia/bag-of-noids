package main

import (
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/extension"
)

func TestEveryBuiltinPluginHasItsOwnNoidThatCanBeDrawn(t *testing.T) {
	items, err := extension.Builtins()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, item := range items {
		id := item.Manifest.ID
		look := builtinPluginLooks[id]
		if look == nil || look["color"] == "" || look["reason"] == "" {
			t.Fatalf("%s has no noid of its own", id)
		}
		if look["line"] == "" {
			if err := checkLine(lookOptions{MostPoints: 90, PointsLength: 900}, look["points"]); err != nil {
				t.Errorf("%s: %v", id, err)
			}
		}
		drawing := look["line"] + look["points"]
		if seen[drawing] != "" {
			t.Errorf("%s and %s look the same", id, seen[drawing])
		}
		seen[drawing] = id
	}
}

func TestPluginWordsReadBackAsTheyWereShown(t *testing.T) {
	items, err := extension.Builtins()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		texts := extension.Texts(item.Manifest.ID)
		if len(texts) == 0 {
			continue
		}
		now, added := splitWords(item, joinWords(item, extension.Tweak{Added: "Keep it brief."}))
		if added != "Keep it brief." {
			t.Errorf("%s: added = %q", item.Manifest.ID, added)
		}
		for _, text := range texts {
			if now[text.Name] != strings.TrimSpace(text.Original) {
				t.Errorf("%s: %s changed on the way", item.Manifest.ID, text.Name)
			}
		}
		now, added = splitWords(item, "Always rhyme.\n\n## "+texts[0].Title+"\n\nShort.\n\n## Something else\n\nStays here.")
		if added != "Always rhyme." || now[texts[0].Name] != "Short.\n\n## Something else\n\nStays here." {
			t.Errorf("%s: %q %q", item.Manifest.ID, added, now[texts[0].Name])
		}
	}
}
