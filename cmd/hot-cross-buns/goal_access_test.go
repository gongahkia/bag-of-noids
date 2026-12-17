package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gongahkia/hot-cross-buns/internal/auth"
	"github.com/gongahkia/hot-cross-buns/internal/connector"
	"github.com/gongahkia/hot-cross-buns/internal/jobs"
)

func TestGoalAccessDoesNotProbeRevokedReadOrExposeServiceBody(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		calls++
		writer.WriteHeader(http.StatusForbidden)
		_, _ = writer.Write([]byte(`{"private":"secret response"}`))
	}))
	defer server.Close()
	registry, err := connector.NewRegistry([]connector.Descriptor{{Version: connector.DescriptorVersion, ID: "metrics", Name: "Metrics", Kind: connector.KindHTTPJSON, Resource: server.URL, Authentication: connector.AuthNone}})
	if err != nil {
		t.Fatal(err)
	}
	runtime := connector.Runtime{Registry: registry, HTTPClient: server.Client()}
	permissions := connector.PermissionSet{{ConnectorID: "metrics", Operation: "fetch", Read: connector.PermissionDeny}}
	status := probeGoalWatchSource(context.Background(), runtime, registry, permissions, mustGoalAccessCredentials(t), jobs.WatchSource{ConnectorID: "metrics", Operation: "fetch"}, time.Now())
	if calls != 0 || !strings.Contains(status, "permission is missing") {
		t.Fatalf("revoked probe = %q, calls=%d", status, calls)
	}
	status = probeGoalWatchSource(context.Background(), runtime, registry, nil, mustGoalAccessCredentials(t), jobs.WatchSource{ConnectorID: "metrics", Operation: "fetch"}, time.Now())
	if calls != 1 || !strings.Contains(status, "forbidden") || strings.Contains(status, "secret response") {
		t.Fatalf("failed probe = %q, calls=%d", status, calls)
	}
}

func mustGoalAccessCredentials(t *testing.T) auth.Store {
	t.Helper()
	store, err := auth.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return store
}
