package workapp

import (
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/worksession"
)

func TestStoppedRequestSaysWhereItsWorkIs(t *testing.T) {
	for _, test := range []struct{ state, issue, want string }{
		{"stopped", "context canceled", stoppedNotice},
		{"stopped", "model request: context canceled", stoppedNotice},
		{"stopped", "The session disconnected while stopping this request.", "The session disconnected while stopping this request."},
		{"failed", "context canceled", "context canceled"},
		{"stopped", "", ""},
	} {
		if got := requestIssue(worksession.Request{State: test.state, Issue: test.issue}); got != test.want {
			t.Errorf("%s %q: got %q, want %q", test.state, test.issue, got, test.want)
		}
	}
}
