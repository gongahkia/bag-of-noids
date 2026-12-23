package worksession

import (
	"encoding/json"
	"testing"
)

func TestResumesWithOnlyTheOptionsThatWereRebound(t *testing.T) {
	before, after := json.RawMessage(`{"BrowserSession":"old"}`), json.RawMessage(`{"BrowserSession":"new"}`)
	request := Request{State: "interrupted", Options: after, ExecutionBoundary: &PlanBinding{OptionsSHA256: optionsHash(before)}}
	if err := request.RebindOptions(); err != nil {
		t.Fatal(err)
	}
	if request.ResumesWith(after) {
		t.Fatal("a request that is not running was accepted")
	}
	request.State = "running"
	if !request.ResumesWith(after) || request.ResumesWith(before) {
		t.Fatal("the request is not bound to the newly reviewed access")
	}
	request.StopRequested = true
	if request.ResumesWith(after) {
		t.Fatal("a stopped request was accepted")
	}
	if err := request.RebindOptions(); err == nil {
		t.Fatal("a running request took new access")
	}
}
