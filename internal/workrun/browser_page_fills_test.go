package workrun

import "testing"

func TestBrowserPageFillGrantCoversOnlyFieldsUntilThePageChanges(t *testing.T) {
	var p browserPageFills
	fill := []string{"browser", "fill", "s1", "tab-1", "e3 value=Ada"}
	key, isFill := p.classify(fill)
	if !isFill || p.allows(key) {
		t.Fatal("the first fill asks")
	}
	p.grant(key)
	if k, ok := p.classify([]string{"browser", "select", "s1", "tab-1", "e4 value=UK"}); !ok || !p.allows(k) {
		t.Fatal("a later option choice on the same tab is covered")
	}
	if k, _ := p.classify([]string{"browser", "fill", "s1", "tab-2", "e1 value=x"}); p.allows(k) {
		t.Fatal("another tab is not covered")
	}
	if _, ok := p.classify([]string{"browser", "screenshot", "s1", "tab-1", ""}); ok || !p.allows(key) {
		t.Fatal("a screenshot neither counts as a fill nor ends the grant")
	}
	if _, ok := p.classify([]string{"browser", "click", "s1", "tab-1", "e9"}); ok {
		t.Fatal("a click is never covered")
	}
	if p.allows(key) {
		t.Fatal("a click ends the grant, so fields after a submit ask again")
	}
	if _, ok := p.classify([]string{"browser", "fill"}); ok {
		t.Fatal("malformed requests are not fills")
	}
}
