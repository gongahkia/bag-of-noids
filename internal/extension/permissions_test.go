package extension

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gongahkia/bag-of-noids/internal/sandbox"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

func TestNetworkHostDeclarationsAreDomainsOnly(t *testing.T) {
	for _, entry := range []string{"api.example.com", "*.example.com", "api.example.com:8443", "x.co"} {
		if err := validatePermissions(Permissions{Network: []string{entry}}); err != nil {
			t.Fatalf("%s: %v", entry, err)
		}
	}
	for _, entry := range []string{"localhost", "127.0.0.1", "**", "*.com.", "API.example.com", "http://api.example.com", "api.example.com:0", "api.example.com:08", "[::1]", "10.0.0.1:80", "a.*.example.com"} {
		if err := validatePermissions(Permissions{Network: []string{entry}}); err == nil {
			t.Fatalf("%s was accepted", entry)
		}
	}
	declared := []string{"api.example.com", "*.cdn.example.com", "feed.example.org:8443"}
	cases := map[string]bool{
		"api.example.com:443": true, "api.example.com:80": true, "api.example.com:8080": false,
		"img.cdn.example.com:443": true, "cdn.example.com:443": false, "evil-api.example.com:443": false,
		"feed.example.org:8443": true, "feed.example.org:443": false, "API.EXAMPLE.COM.:443": true,
	}
	for destination, want := range cases {
		host, port, _ := splitDestination(destination, 0)
		if got := NetworkHostAllowed(declared, host, port); got != want {
			t.Fatalf("%s: got %v", destination, got)
		}
	}
}

func useLoopbackNames(t *testing.T, names ...string) {
	t.Helper()
	lookup, allow := egressLookup, egressAllowAddress
	t.Cleanup(func() { egressLookup, egressAllowAddress = lookup, allow })
	egressLookup = func(ctx context.Context, host string) ([]net.IPAddr, error) {
		for _, name := range names {
			if host == name {
				return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
			}
		}
		return nil, fmt.Errorf("no such host %s", host)
	}
	egressAllowAddress = func(net.IP) bool { return true }
}

func TestEgressProxyForwardsOnlyDeclaredHostsAndRefusesPrivateAddresses(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "plain ok") }))
	defer plain.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "tls ok") }))
	defer secure.Close()
	plainPort, securePort := plain.Listener.Addr().(*net.TCPAddr).Port, secure.Listener.Addr().(*net.TCPAddr).Port
	useLoopbackNames(t, "api.example.test", "other.example.test")
	proxy, err := startEgressProxy([]string{fmt.Sprintf("api.example.test:%d", plainPort), fmt.Sprintf("api.example.test:%d", securePort)})
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	proxyURL, _ := url.Parse(proxy.URL())
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL), TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	get := func(target string) (int, string) {
		response, err := client.Get(target)
		if err != nil {
			return 0, err.Error()
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		return response.StatusCode, string(body)
	}
	if status, body := get(fmt.Sprintf("http://api.example.test:%d/", plainPort)); status != 200 || body != "plain ok" {
		t.Fatalf("declared http: %d %s", status, body)
	}
	if status, body := get(fmt.Sprintf("https://api.example.test:%d/", securePort)); status != 200 || body != "tls ok" {
		t.Fatalf("declared https: %d %s", status, body)
	}
	if status, _ := get(fmt.Sprintf("http://other.example.test:%d/", plainPort)); status != http.StatusForbidden {
		t.Fatalf("undeclared host got %d", status)
	}
	if _, body := get(fmt.Sprintf("https://other.example.test:%d/", securePort)); !strings.Contains(body, "Forbidden") {
		t.Fatalf("undeclared https host: %s", body)
	}
	proxy.allowAddress = publicAddress
	if status, _ := get(fmt.Sprintf("http://api.example.test:%d/", plainPort)); status != http.StatusForbidden {
		t.Fatalf("private address got %d", status)
	}
	blocked := strings.Join(proxy.Blocked(), "; ")
	if !strings.Contains(blocked, "other.example.test") || !strings.Contains(blocked, "not declared") || !strings.Contains(blocked, "private address") {
		t.Fatalf("blocked: %s", blocked)
	}
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "192.168.0.1", "169.254.169.254", "100.64.0.1", "::1", "fd00::1", "0.0.0.0"} {
		if publicAddress(net.ParseIP(ip)) {
			t.Fatalf("%s counted as public", ip)
		}
	}
	if !publicAddress(net.ParseIP("93.184.215.14")) {
		t.Fatal("public address refused")
	}
}

func TestAnyWebsiteNeverMeansThisComputer(t *testing.T) {
	any := Permissions{Network: []string{"*"}, Files: "read"}
	if err := validatePermissions(any); err != nil {
		t.Fatal(err)
	}
	if !NetworkHostAllowed(any.Network, "anything.example", 8443) {
		t.Fatal("any website was refused")
	}
	proxy, err := startEgressProxy(any.Network)
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	if _, err := proxy.dial(t.Context(), "127.0.0.1", 4317); err == nil || len(proxy.Blocked()) != 1 {
		t.Fatal("a plugin reached the app's own page", err, proxy.Blocked())
	}
	for _, bad := range []Permissions{{Network: []string{"*", "api.example.com"}}, {Files: "all"}} {
		if validatePermissions(bad) == nil {
			t.Fatal("accepted", bad)
		}
	}
	if text := any.Describe(); !strings.Contains(text, "any website") || !strings.Contains(text, "read the files") || !strings.Contains(text, "send what they read") {
		t.Fatal(text)
	}
}

func TestPluginWithFilesReachesTheHomeFolderButNotTheAppsOwnData(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("uses macOS Seatbelt")
	}
	if _, err := exec.LookPath("sandbox-exec"); err != nil {
		t.Skip("sandbox-exec unavailable")
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	private := filepath.Join(home, "app-data")
	for path, text := range map[string]string{"notes.txt": "shopping", "app-data/approvals.json": "private"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(home, path)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, path), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	script := "#!/bin/sh\nread_it=$(cat \"$NOIDS_HOME/notes.txt\" 2>/dev/null || echo denied)\nprivate=$(cat \"$NOIDS_HOME/app-data/approvals.json\" 2>/dev/null || echo denied)\nwrote=$(echo new > \"$NOIDS_HOME/new.txt\" 2>/dev/null && echo wrote || echo denied)\nforged=$(echo yes 2>/dev/null > \"$NOIDS_HOME/app-data/approvals.json\" && echo forged || echo denied)\nprintf '{\"content\":\"%s|%s|%s|%s\"}\\n' \"$read_it\" \"$private\" \"$wrote\" \"$forged\"\n"
	for access, want := range map[string]string{"read": "shopping|denied|denied|denied", "write": "shopping|denied|wrote|denied"} {
		source := writeExtension(t, fmt.Sprintf(`{"version":1,"id":"files-%s","name":"Files","permissions":{"files":%q},"tools":[{"name":"look","description":"d","parameters":{"type":"object"},"command":["bin/look"]}]}`, access, access), map[string]fileSpec{"bin/look": {contents: script, mode: 0o755}})
		// Installed inside the protected folder, as the real store is.
		store, err := NewStore(filepath.Join(private, access))
		if err != nil {
			t.Fatal(err)
		}
		installed, err := store.Install(source, false)
		if err != nil {
			t.Fatal(err)
		}
		root, err := workspace.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		policy := ToolPolicy{Sandbox: sandbox.DefaultPolicy(), Approve: func(context.Context, string, string) error { return nil }, Protected: []string{private}}
		result, err := NewSet(installed).OwnedTools(root, policy)[0].Tool.Execute(t.Context(), json.RawMessage(`{}`))
		if err != nil || result.Content != want {
			t.Fatalf("%s: got %q, %v", access, result.Content, err)
		}
	}
}

func TestSandboxedToolReachesOnlyDeclaredHostsAndKeepsItsData(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("filtered network access uses macOS Seatbelt")
	}
	if _, err := exec.LookPath("sandbox-exec"); err != nil {
		t.Skip("sandbox-exec unavailable")
	}
	t.Setenv("HOME", t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "hello from api") }))
	defer server.Close()
	port := server.Listener.Addr().(*net.TCPAddr).Port
	useLoopbackNames(t, "api.example.test", "other.example.test")
	script := fmt.Sprintf(`#!/bin/sh
count=$(cat "$HCB_EXTENSION_DATA/count" 2>/dev/null || echo 0)
count=$((count + 1))
echo "$count" > "$HCB_EXTENSION_DATA/count"
fetched=$(/usr/bin/curl -s --max-time 5 http://api.example.test:%[1]d/ 2>/dev/null)
other=$(/usr/bin/curl -s --max-time 5 -o /dev/null -w '%%{http_code}' http://other.example.test:%[1]d/)
direct=$(/usr/bin/curl -s --max-time 5 --noproxy '*' -o /dev/null http://127.0.0.1:%[1]d/ 2>/dev/null; echo "exit$?")
roots=$(grep -c "BEGIN CERTIFICATE" "$SSL_CERT_FILE" >/dev/null && echo roots || echo noroots)
outside=$(touch "$HOME/../outside" 2>/dev/null && echo wrote || echo denied)
printf '{"content":"%%s|%%s|%%s|%%s|%%s|%%s"}\n' "$count" "$fetched" "$other" "$direct" "$roots" "$outside"
`, port)
	source := writeExtension(t, fmt.Sprintf(`{"version":1,"id":"fetcher","name":"Fetcher",
"permissions":{"network":["api.example.test:%d"],"storage":true},
"tools":[{"name":"fetch","description":"d","parameters":{"type":"object"},"command":["bin/fetch"]}]}`, port), map[string]fileSpec{
		"bin/fetch": {contents: script, mode: 0o755},
	})
	data, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(data)
	if err != nil {
		t.Fatal(err)
	}
	installed, err := store.Install(source, false)
	if err != nil {
		t.Fatal(err)
	}
	workdir, _ := filepath.EvalSymlinks(t.TempDir())
	root, err := workspace.Open(workdir)
	if err != nil {
		t.Fatal(err)
	}
	tool := NewSet(installed).Tools(root, ToolPolicy{Sandbox: sandbox.DefaultPolicy(), Approve: func(context.Context, string, string) error { return nil }})[0]
	for want := 1; want <= 2; want++ {
		result, err := tool.Execute(context.Background(), json.RawMessage(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		if result.Content != fmt.Sprintf("%d|hello from api|403|exit7|roots|denied", want) {
			t.Fatalf("call %d: %q", want, result.Content)
		}
	}
	if contents, err := os.ReadFile(filepath.Join(store.DataPath("fetcher"), "count")); err != nil || strings.TrimSpace(string(contents)) != "2" {
		t.Fatalf("stored data: %q %v", contents, err)
	}
	if err := store.Remove("fetcher"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.DataPath("fetcher")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("data kept after remove: %v", err)
	}
}

func TestBlockedRequestsAndFullStorageExplainTheFix(t *testing.T) {
	failure := &ToolFailure{Extension: "x", Tool: "y", Kind: "exit", Detail: "exit status 1", Network: []string{"api.example.com"}, Blocked: []string{"other.example.com:443 (not declared)"}}
	if message := failure.Error(); !strings.Contains(message, "refused network requests: other.example.com:443") || !strings.Contains(message, "may reach only api.example.com") {
		t.Fatal(message)
	}
	failure = &ToolFailure{Kind: "exit", Stderr: "urllib.error.URLError: <urlopen error [Errno 8] nodename nor servname provided>"}
	if !strings.Contains(failure.Hint(), "declares no network hosts") {
		t.Fatal(failure.Hint())
	}
	failure.Network = []string{"api.example.com"}
	if !strings.Contains(failure.Hint(), "HTTPS_PROXY") {
		t.Fatal(failure.Hint())
	}
	failure = &ToolFailure{Kind: "exit", Network: []string{"example.com"}, Stderr: "urllib.error.URLError: <urlopen error [SSL: CERTIFICATE_VERIFY_FAILED] certificate verify failed: unable to get local issuer certificate>"}
	if !strings.Contains(failure.Hint(), "SSL_CERT_FILE") || strings.Contains(failure.Hint(), "HTTPS_PROXY") {
		t.Fatal(failure.Hint())
	}
	failure = &ToolFailure{Kind: "storage_full", Detail: "too big", Storage: true}
	if !strings.Contains(failure.Error(), "filled its data folder") || !strings.Contains(failure.Hint(), "clear its data") {
		t.Fatal(failure.Error())
	}
}

func TestSidecarRetryRiskFollowsReviewedPermissions(t *testing.T) {
	for _, test := range []struct {
		permissions Permissions
		risk        bool
	}{
		{Permissions{}, false},
		{Permissions{Storage: true}, true},
		{Permissions{Network: []string{"example.test"}}, true},
	} {
		tool := SidecarTool{installed: Installed{Manifest: Manifest{Permissions: test.permissions}}}
		if tool.MayHaveSideEffects() != test.risk {
			t.Errorf("incorrect retry risk for %+v", test.permissions)
		}
	}
}
