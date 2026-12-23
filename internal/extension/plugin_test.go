package extension

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/config"
)

func pluginManifest(t *testing.T, extra string) (Manifest, error) {
	t.Helper()
	var manifest Manifest
	text := `{"version":1,"id":"weather","name":"Weather","tools":[{"name":"forecast","description":"Forecast.","parameters":{"type":"object","properties":{},"additionalProperties":false},"command":["run.sh"],"cards":true},{"name":"note","description":"Show a card.","cards":true}]` + extra + `}`
	if err := json.Unmarshal([]byte(text), &manifest); err != nil {
		t.Fatal(err)
	}
	return manifest, validateManifest(manifest)
}

func TestPluginManifestDeclaresSettingsCardsAndChecks(t *testing.T) {
	manifest, err := pluginManifest(t, `,"settings":[{"name":"city","label":"City","type":"text","default":"Fixtureville"},{"name":"units","label":"Units","type":"choice","choices":["metric","imperial"],"default":"metric"},{"name":"days","label":"Days","type":"number","minimum":1,"maximum":7,"default":2}],"checks":[{"name":"evening","title":"Tomorrow","tool":"forecast","schedule":"0 19 * * *"}]`)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Tools[0].CardOnly() || !manifest.Tools[1].CardOnly() || !strings.Contains(string(manifest.Tools[1].Parameters), `"until"`) {
		t.Fatalf("%+v", manifest.Tools)
	}
	values := manifest.SettingValues(map[string]json.RawMessage{"units": json.RawMessage(`"imperial"`), "days": json.RawMessage(`99`)})
	if values["city"] != "Fixtureville" || values["units"] != "imperial" || values["days"] != 2.0 {
		t.Fatalf("a value the plugin no longer accepts must fall back: %v", values)
	}
	check := manifest.Checks[0]
	since := time.Date(2026, 12, 22, 18, 0, 0, 0, time.UTC)
	if check.Due(since, since.Add(30*time.Minute)) || !check.Due(since, since.Add(time.Hour)) || !check.Due(since, since.Add(72*time.Hour)) {
		t.Fatal("a check is due at its time, and once after time spent closed")
	}
}

func TestPluginManifestRefusesUnsafeParts(t *testing.T) {
	for name, extra := range map[string]string{
		"check without a program": `,"checks":[{"name":"a","title":"A","tool":"note","schedule":"0 7 * * *"}]`,
		"check on another tool":   `,"checks":[{"name":"a","title":"A","tool":"missing","schedule":"0 7 * * *"}]`,
		"too often":               `,"checks":[{"name":"a","title":"A","tool":"forecast","schedule":"* * * * *"}]`,
		"bad default":             `,"settings":[{"name":"a","label":"A","type":"number","default":"x"}]`,
		"one choice":              `,"settings":[{"name":"a","label":"A","type":"choice","choices":["x"],"default":"x"}]`,
	} {
		if _, err := pluginManifest(t, extra); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestOwnPluginsAreOnUnlessSwitchedOffAndRunNoProgram(t *testing.T) {
	builtins, err := Builtins()
	if err != nil || len(builtins) == 0 {
		t.Fatal(err)
	}
	text, err := NewSet(builtins...).Instructions()
	if err != nil || !strings.Contains(text, "Calendar clashes are very helpful") {
		t.Fatalf("%q %v", text, err)
	}
	resolver := Resolver{enabled: map[string]bool{}}
	if resolver.LoadBuiltins().Empty() {
		t.Fatal("own plugins start on")
	}
	resolver.enabled["calendar-clashes"] = false
	for _, item := range resolver.LoadBuiltins().Installed() {
		if item.Manifest.ID == "calendar-clashes" {
			t.Fatal("still on after it was switched off")
		}
	}
}

func TestOneDamagedPluginDoesNotStopTheOthers(t *testing.T) {
	data := t.TempDir()
	t.Setenv("BAG_OF_NOIDS_DATA_DIR", data)
	store, err := DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	write := func(id, manifest string) {
		root := filepath.Join(store.Path(), id)
		if err := os.MkdirAll(root, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, manifestName), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("good", `{"version":1,"id":"good","name":"Good","tools":[{"name":"note","description":"Show a card.","cards":true}]}`)
	write("damaged", `{"version":1,`)
	resolver, err := DefaultResolver(config.Settings{Extensions: []config.Extension{{ID: "good", Enabled: true}, {ID: "damaged", Enabled: true}}})
	if err != nil {
		t.Fatal(err)
	}
	set, err := resolver.LoadInstalled()
	if err != nil || len(set.Installed()) != 1 {
		t.Fatalf("%+v %v", set.Installed(), err)
	}
	if _, broken, _ := store.ListUsable(); len(broken) != 1 || broken[0].ID != "damaged" {
		t.Fatalf("%+v", broken)
	}
}

func TestPluginScreensNameTheirOwnToolAndSayWhatTheySee(t *testing.T) {
	parse := func(extra, tool string) (Manifest, error) {
		t.Helper()
		var manifest Manifest
		text := `{"version":1,"id":"packing","name":"Packing","tools":[{"name":"screen","description":"Draws.","command":["run.py"]` + tool + `}]` + extra + `}`
		if err := json.Unmarshal([]byte(text), &manifest); err != nil {
			t.Fatal(err)
		}
		return manifest, validateManifest(manifest)
	}
	page := `,"pages":[{"name":"list","title":"Packing list","icon":"list-checks","tool":"screen"}]`
	button := `,"buttons":[{"name":"keep","label":"Keep this","place":"reply","tool":"screen"}]`
	manifest, err := parse(page+button, `,"screen":true`)
	if err != nil {
		t.Fatal(err)
	}
	if note := manifest.ScreenNote(); !strings.Contains(note, "Packing list") || !strings.Contains(note, "without asking again") || !strings.Contains(note, "given the reply") || strings.Contains(note, "writing") {
		t.Fatal(note)
	}
	if err := manifest.Tools[0].ValidateArguments(json.RawMessage(`{"event":"change","name":"list","item":"a","value":true}`)); err != nil {
		t.Fatal(err)
	}
	for name, parts := range map[string][2]string{
		"not a screen tool": {page, ""},
		"unused screen":     {"", `,"screen":true`},
		"own parameters":    {page, `,"screen":true,"parameters":{"type":"object","properties":{},"additionalProperties":false}`},
		"unknown icon":      {strings.Replace(page, "list-checks", "skull", 1), `,"screen":true`},
		"unknown place":     {strings.Replace(button, "reply", "header", 1), `,"screen":true`},
		"another tool":      {strings.Replace(page, `"tool":"screen"`, `"tool":"other"`, 1), `,"screen":true`},
	} {
		if _, err := parse(parts[0], parts[1]); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestTheAppsOwnFeaturesCanBeRewrittenAndSwitchedOff(t *testing.T) {
	builtins, err := Builtins()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range builtins {
		if item.Manifest.Description == "" {
			t.Errorf("%s has no description", item.Manifest.ID)
		}
		for _, text := range Texts(item.Manifest.ID) {
			if text.Original == "" || len(text.Original) > MaximumWords {
				t.Errorf("%s/%s ships with %d bytes", item.Manifest.ID, text.Name, len(text.Original))
			}
		}
		for _, tool := range []string{"bag_of_noids_app_inspect", "bag_of_noids_app_update", "bag_of_noids_request_access", "discover_tools"} {
			if item.Manifest.covers(tool) {
				t.Errorf("%s can switch off %s, which is how it is switched back on", item.Manifest.ID, tool)
			}
		}
	}
	tweak, err := CleanTweak("reply-style", Tweak{Texts: map[string]string{"style": " Talk like a pirate. ", "outcome": Features{}.Text("reply-style", "outcome")}, Added: "Sign off with a wave."})
	if err != nil || len(tweak.Texts) != 1 || tweak.Texts["style"] != "Talk like a pirate." {
		t.Fatalf("%+v %v", tweak, err)
	}
	features := NewFeatures(func(id string) bool { return id == "web-research" }, map[string]Tweak{"reply-style": tweak, "visuals": {Texts: map[string]string{"visuals": ""}}, "web-research": {Added: "Prefer papers."}})
	if features.Text("reply-style", "style") != "Talk like a pirate." || features.Text("visuals", "visuals") != "" || features.Text("web-research", "research") != "" || features.Text("coding", "working") == "" {
		t.Fatal("the wrong words are used")
	}
	if added := features.Added(); !strings.Contains(added, "Sign off with a wave.") || strings.Contains(added, "Prefer papers.") {
		t.Fatalf("added = %q", added)
	}
	if owner, hidden := features.Hides("web_search"); !hidden || owner != "web-research" {
		t.Fatal("a tool outlives its feature")
	}
	if _, hidden := features.Hides("memory_remember"); hidden {
		t.Fatal("a feature that is on lost its tool")
	}
	for name, tweak := range map[string]Tweak{"unknown text": {Texts: map[string]string{"nope": "x"}}, "control text": {Added: "x\x1b[2J"}, "too long": {Added: strings.Repeat("x", MaximumWords+1)}} {
		if _, err := CleanTweak("reply-style", tweak); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := CleanTweak("someone-elses", Tweak{Added: "x"}); err == nil {
		t.Error("an added plugin was rewritten in place")
	}
	if _, err := pluginManifest(t, `,"covers":["*"]`); err == nil {
		t.Error("an added plugin claims the app's tools")
	}
}
