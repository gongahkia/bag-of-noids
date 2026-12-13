package browser

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func checkManagedFormReview(t *testing.T, client *Client, session, tab string) {
	edit, changed := make(chan struct{}, 2), make(chan struct{}, 2)
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/next":
			select {
			case <-edit:
			case <-r.Context().Done():
			}
		case "/changed":
			changed <- struct{}{}
		case "/editor":
			_, _ = w.Write([]byte(`<!doctype html><form method=post><div aria-label="Notes" contenteditable>Initial-471</div>
			<button>Save notes</button></form><output>Ready</output>
			<script>
			let posts=0;
			document.forms[0].onsubmit=e=>{e.preventDefault();document.querySelector('output').textContent='Posts: '+(++posts)};
			async function step(i, change) {
				await fetch('/next?i='+i);
				change();
				await fetch('/changed?i='+i);
			}
			(async()=>{
				await step(1,()=>document.querySelector('div').textContent='Amended-229');
				await step(2,()=>document.querySelector('button').formMethod='get');
			})()
			</script>`))
		case "/links":
			_, _ = w.Write([]byte(`<!doctype html><base target="_blank"><a href="/copy">Copy link</a>
			<a href="/read" target="_self">Read now</a><output>Ready</output>
			<script>document.onclick=e=>{e.preventDefault();document.querySelector('output').textContent='Clicked '+e.target.textContent}</script>`))
		case "/regions":
			_, _ = w.Write([]byte(`<!doctype html>
			<div aria-label="Summary" contenteditable>Initial-541<span role="button">Child-635</span></div>
			<div contenteditable="plaintext-only" aria-label="Footer">Initial-863</div>
			<div contenteditable="true" aria-disabled="true" aria-label="Closed">Untouched-567</div>
			<output>Ready</output><script>
			let edits=0
			document.oninput=()=>{
				const [summary,footer,closed] = document.querySelectorAll('[contenteditable]')
				const good = summary.textContent==='Today <b>only</b>' && !summary.querySelector('b') &&
					footer.textContent==='By A & B' && closed.textContent==='Untouched-567'
				document.querySelector('output').textContent = (++edits===2 && good) ? 'Editors matched' : 'Changed'
			}</script>`))
		case "/private-region":
			_, _ = w.Write([]byte(`<!doctype html><div contenteditable="plaintext-only" data-private>Protected-602</div>`))
		case "/field":
			_, _ = w.Write([]byte(`<!doctype html><input aria-label="Roster"><output>Ready</output>
			<script>let n=0;document.querySelector('input').oninput=function(){
				document.querySelector('output').textContent='Edits: '+(++n);
				setTimeout(()=>{this.value='Reverted-466'},30)
			}</script>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer service.Close()
	defer close(edit)
	ctx := t.Context()
	if _, err := client.AddOrigin(ctx, service.URL); err != nil {
		t.Fatal(err)
	}
	get := func(path string) Snapshot {
		t.Helper()
		view, err := client.Navigate(ctx, session, tab, service.URL+path)
		if err != nil {
			t.Fatal(err)
		}
		return view
	}
	ref := func(view Snapshot, name string) string {
		t.Helper()
		for _, element := range view.Elements {
			if element.Name == name {
				return element.Ref
			}
		}
		t.Fatalf("missing element %s", name)
		return ""
	}
	editor := get("/editor")
	for _, feature := range []string{"rich text", "submit method"} {
		target := ref(editor, "Save notes")
		edit <- struct{}{}
		select {
		case <-changed:
		case <-time.After(8 * time.Second):
			t.Fatal("page did not change")
		}
		if _, err := client.Click(ctx, session, tab, target); err == nil || !strings.Contains(err.Error(), "stale") {
			t.Errorf("review survived change to %s: %v", feature, err)
		}
		var err error
		editor, err = client.Snapshot(ctx, session, tab)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(editor)
		if err != nil || strings.Contains(string(raw), "Amended-229") || !strings.Contains(editor.Text, "Ready") {
			t.Error("edited notes exposed or form submitted")
		}
	}
	result, err := client.Click(ctx, session, tab, ref(editor, "Save notes"))
	if err != nil || !strings.Contains(result.Text, "Posts: 1") {
		t.Errorf("fresh form review should submit once: %v", err)
	}

	links := get("/links")
	if _, err := client.Click(ctx, session, tab, ref(links, "Copy link")); err == nil {
		t.Error("accepted inherited target outside the shared tab")
	}
	links, err = client.Snapshot(ctx, session, tab)
	if err != nil || !strings.Contains(links.Text, "Ready") {
		t.Error("link handler ran before checking the target")
	}
	followed, err := client.Click(ctx, session, tab, ref(links, "Read now"))
	if err != nil || !strings.Contains(followed.Text, "Clicked Read now") {
		t.Errorf("explicit same-tab target rejected: %v", err)
	}

	fields := get("/field")
	if _, err := client.Fill(ctx, session, tab, ref(fields, "Roster"), "Morning"); err == nil || !strings.Contains(err.Error(), "uncertain") {
		t.Errorf("site reset was not reported: %v", err)
	}
	result, err = client.Snapshot(ctx, session, tab)
	if err != nil || !strings.Contains(result.Text, "Edits: 1") || strings.Contains(result.Text, "Reverted-466") {
		t.Error("expected one entry without exposing field content")
	}
	regions := get("/regions")
	hidden := func(view Snapshot) {
		t.Helper()
		raw, err := json.Marshal(view)
		if err != nil || strings.Contains(string(raw), "Initial-") || strings.Contains(string(raw), "Child-635") ||
			strings.Contains(string(raw), "Untouched-567") {
			t.Fatal("editor contents or child controls reached the model")
		}
	}
	hidden(regions)
	for _, field := range [][2]string{{"Summary", "Today <b>only</b>"}, {"Footer", "By A & B"}} {
		regions, err = client.Fill(ctx, session, tab, ref(regions, field[0]), field[1])
		if err != nil {
			t.Fatal(err)
		}
		hidden(regions)
	}
	if !strings.Contains(regions.Text, "Editors matched") || strings.Contains(regions.Text, "By A & B") {
		t.Error("plain text did not settle in both editors")
	}
	for _, item := range regions.Elements {
		if item.Name == "Closed" && !item.Disabled {
			t.Error("disabled editor was actionable")
		}
	}
	if _, err := client.Navigate(ctx, session, tab, service.URL+"/private-region"); err == nil || !strings.Contains(err.Error(), "private") {
		t.Errorf("private editor visible: %v", err)
	}
}
