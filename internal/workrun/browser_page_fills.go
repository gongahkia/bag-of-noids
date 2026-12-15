package workrun

import "sync"

const browserPageFillLabel = "Fill in and choose other fields on this page without asking"

// browserPageFills lets one review cover the rest of a form. After a person
// chooses it on a fill or option review, further fills and option choices on
// that shared tab run without asking, for this run only. Any other change on
// the tab (a click, key press, navigation, upload or download) always asks
// and ends the grant, since it can submit the form or change the page.
type browserPageFills struct {
	mu   sync.Mutex
	tabs map[string]bool
}

// classify returns the tab key for a browser mutation and whether it is a
// field fill or option choice. Other mutations on the tab end its grant.
func (p *browserPageFills) classify(argv []string) (string, bool) {
	if len(argv) != 5 || argv[0] != "browser" || argv[2] == "" || argv[3] == "" {
		return "", false
	}
	key := argv[2] + "\x00" + argv[3]
	if argv[1] == "fill" || argv[1] == "select" {
		return key, true
	}
	if argv[1] != "screenshot" {
		p.mu.Lock()
		delete(p.tabs, key)
		p.mu.Unlock()
	}
	return key, false
}

func (p *browserPageFills) allows(key string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.tabs[key]
}

func (p *browserPageFills) grant(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tabs == nil {
		p.tabs = map[string]bool{}
	}
	p.tabs[key] = true
}
