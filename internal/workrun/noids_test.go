package workrun

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/noids"
	"github.com/gongahkia/bag-of-noids/internal/orchestrator"
)

func noidRequest() ConversationRequest {
	return ConversationRequest{Text: "Ask Scout to look into heat pumps", CanWork: true, CanStart: true,
		Noids: []ConversationNoid{{ID: "noid_scout", Name: "Scout", Purpose: "Looks things up."}}}
}

type noidRouter struct {
	answer string
	seen   agent.TurnRequest
}

func (m *noidRouter) Complete(_ context.Context, request agent.TurnRequest) (agent.Turn, error) {
	m.seen = request
	return agent.Turn{Text: m.answer}, nil
}

func TestTheModelGivesWorkToOneOfThePersonsNoids(t *testing.T) {
	for _, test := range []struct{ name, kind, text, title, noid, want string }{
		{"named", "task", "", "Heat pump research", "noid_scout", "noid_scout"},
		{"quick work", "work", "", "", "noid_scout", "noid_scout"},
		{"nobody", "task", "", "Heat pump research", "", ""},
		{"unknown noid is dropped, not the message", "task", "", "Heat pump research", "noid_gone", ""},
		{"a reply is nobody's task", "reply", "They move heat.", "", "noid_scout", ""},
	} {
		quote := func(v string) string { b, _ := json.Marshal(v); return string(b) }
		answer := strings.NewReplacer("KIND", quote(test.kind), "TEXT", quote(test.text), "TITLE", quote(test.title), "NOID", quote(test.noid)).
			Replace(`{"kind":KIND,"text":TEXT,"title":TITLE,"reaction":"","target":"","instruction":"","tool":"","noid":NOID}`)
		model := &noidRouter{answer: answer}
		decision, err := RouteConversation(t.Context(), model, noidRequest())
		if err != nil || decision.Kind != test.kind || decision.Noid != test.want {
			t.Errorf("%s: %+v %v", test.name, decision, err)
		}
	}
}

func TestNoidsAppearInRoutingOnlyWhenThereAreSome(t *testing.T) {
	with := noidRequest()
	without := with
	without.Noids = nil
	turn, output := conversationTurn(agent.ContextPolicy{}, with)
	if !strings.Contains(turn.System, "noids lists the helpers") || !strings.Contains(string(output.Schema), `"enum":["","noid_scout"]`) || !strings.Contains(string(output.Schema), `"tool","noid"]`) || !json.Valid(output.Schema) {
		t.Fatalf("noids are not offered: %s", output.Schema)
	}
	turn, output = conversationTurn(agent.ContextPolicy{}, without)
	if strings.Contains(turn.System, "noids lists the helpers") || strings.Contains(string(output.Schema), "noid\"") || strings.Contains(turn.Messages[0].Content, `"noids"`) {
		t.Fatal("a bag without noids changed the routing prompt")
	}
	for _, contract := range []agent.OutputContract{compactConversationOutput, compactTaskConversationOutput, conversationOutputWithoutReactions} {
		if schema := with.withNoids(contract).Schema; !json.Valid(schema) || !strings.Contains(string(schema), "noid_scout") {
			t.Fatalf("schema = %s", schema)
		}
	}
	if (ConversationDecision{Kind: "task", Noid: "noid_other"}).Validate(with) == nil {
		t.Fatal("a retained decision may name an unknown noid")
	}
}

func TestATaskCarriesItsNoidsWordsAndCanBringInTheOthers(t *testing.T) {
	state := t.TempDir()
	store, _ := noids.Open(state)
	scout, _ := store.Add(noids.Noid{Name: "Scout", Purpose: "Looks things up.", Instructions: "Compare two sources."})
	audit, _ := store.Add(noids.Noid{Name: "Audit", Purpose: "Finds mistakes."})
	request := Request{StateDir: state, NoidID: scout.ID}
	if prompt := noidPrompt(request); !strings.Contains(prompt, "Compare two sources.") || !strings.Contains(prompt, `"Scout"`) {
		t.Fatalf("prompt = %q", prompt)
	}
	if noidPrompt(Request{StateDir: state}) != "" || noidPrompt(Request{StateDir: state, NoidID: "noid_gone"}) != "" {
		t.Fatal("work without a noid, or for a removed one, gained a persona")
	}
	helpers := noidHelpers(request, nil)
	if len(helpers) != 1 || helpers[0].Name != audit.ID || helpers[0].Base != "source_researcher" || helpers[0].Instructions != audit.Purpose || helpers[0].Validate() != nil {
		t.Fatalf("helpers = %+v", helpers)
	}
	if again := noidHelpers(request, []orchestrator.AgentDefinition{{Name: audit.ID}}); len(again) != 0 {
		t.Fatal("a noid replaced a saved specialist of the same name")
	}
}
