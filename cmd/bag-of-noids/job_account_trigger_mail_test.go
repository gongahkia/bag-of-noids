package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/jobs"
)

func TestWholeInboxWatchQueriesEveryNewMessageOnce(t *testing.T) {
	created := time.Now().Add(-time.Hour)
	var queries []string
	read := func(args map[string]any) (json.RawMessage, error) {
		queries = append(queries, args["query"].(string))
		return json.RawMessage(`{"messages":[{"id":"m1"},{"id":"m2"}]}`), nil
	}
	observation, err := observeAccountTrigger(&jobs.AccountTrigger{Kind: "new_mail", Connection: "gmail"}, created, time.Now(), nil, read)
	if err != nil {
		t.Fatal(err)
	}
	if len(queries) == 0 || strings.Contains(queries[0], "from:") || !strings.HasPrefix(queries[0], "in:inbox after:") {
		t.Fatalf("queries=%q", queries)
	}
	if observation.payload == "" || len(observation.ids) != 2 {
		t.Fatalf("observation=%+v", observation)
	}
}
