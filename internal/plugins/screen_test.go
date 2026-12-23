package plugins

import (
	"strings"
	"testing"
	"time"
)

var testIcons = []string{"star"}

func TestScreensAreDrawnOnlyFromKnownParts(t *testing.T) {
	good := `{"message":"Saved.","page":{"note":"Hi","sections":[{"title":"Bag","items":[
		{"type":"switch","id":"a","title":"Socks","on":false},{"type":"choice","id":"b","title":"Bag","choices":["Big","Small"],"value":"Big"},
		{"type":"field","id":"c","title":"Add"},{"type":"button","id":"d","title":"Clear","tone":"danger","confirm":"Clear it all?"},
		{"type":"row","title":"Left","value":"3","icon":"star","status":"warn"},{"type":"progress","title":"Packed","amount":0.5},
		{"type":"table","columns":["Item","Count"],"rows":[["Socks","4"]]},{"type":"card","title":"Tip","body":"**Roll** them"},{"type":"text","body":"Done"}]}]}}`
	screen, err := ParseScreen(good, testIcons, time.Now())
	if err != nil || len(screen.Page.Sections[0].Items) != 9 || *screen.Page.Sections[0].Items[0].On {
		t.Fatal(err)
	}
	page := func(item string) string { return `{"page":{"sections":[{"items":[` + item + `]}]}}` }
	for name, content := range map[string]string{
		"nothing":            `{}`,
		"own HTML":           `{"html":"<b>x</b>"}`,
		"unknown part":       page(`{"type":"iframe","title":"x"}`),
		"unknown field":      page(`{"type":"row","title":"x","style":"color:red"}`),
		"field of another":   page(`{"type":"text","body":"x","on":true}`),
		"no id":              page(`{"type":"switch","title":"x","on":true}`),
		"same id twice":      page(`{"type":"field","id":"a","title":"x"},{"type":"field","id":"a","title":"y"}`),
		"unknown icon":       page(`{"type":"row","title":"x","icon":"skull"}`),
		"value not a choice": page(`{"type":"choice","id":"a","title":"x","choices":["1","2"],"value":"3"}`),
		"uneven table":       page(`{"type":"table","columns":["a","b"],"rows":[["1"]]}`),
		"progress over 1":    page(`{"type":"progress","title":"x","amount":2}`),
		"too long a draft":   `{"draft":"` + strings.Repeat("x", maxDraft+1) + `"}`,
		"too many":           page(strings.Repeat(`{"type":"text","body":"x"},`, maxItems) + `{"type":"text","body":"x"}`),
		"two answers":        `{"message":"a"}{"message":"b"}`,
	} {
		if _, err := ParseScreen(content, testIcons, time.Now()); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	empty, err := ParseScreen(`{"draft":""}`, testIcons, time.Now())
	if err != nil || empty.Draft == nil {
		t.Fatal("a button may clear the draft", err)
	}
}
