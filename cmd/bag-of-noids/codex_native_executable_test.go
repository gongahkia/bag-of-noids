package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNpmCodexLauncherResolvesToNativeProgram(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "lib", "node_modules", "@openai", "codex")
	launcher := filepath.Join(pkg, "bin", "codex.js")
	native := filepath.Join(pkg, "node_modules", "@openai", "codex-darwin-arm64", "vendor", "aarch64-apple-darwin", "bin", "codex")
	for path, mode := range map[string]os.FileMode{launcher: 0o755, native: 0o755} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), mode); err != nil {
			t.Fatal(err)
		}
	}
	resolvedNative, _ := filepath.EvalSymlinks(native)
	if got := nativeCodexExecutable(launcher, "darwin", "arm64"); got != resolvedNative {
		t.Fatalf("got %q, want the native program", got)
	}
	// A hoisted platform package beside the main package is found too.
	hoisted := filepath.Join(root, "lib", "node_modules", "@openai", "codex-linux-x64", "vendor", "x86_64-unknown-linux-musl", "bin", "codex")
	if err := os.MkdirAll(filepath.Dir(hoisted), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hoisted, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	resolvedHoisted, _ := filepath.EvalSymlinks(hoisted)
	if got := nativeCodexExecutable(launcher, "linux", "amd64"); got != resolvedHoisted {
		t.Fatalf("got %q, want the hoisted native program", got)
	}
	// No native build, a Windows host, or a native install stay unchanged.
	if got := nativeCodexExecutable(launcher, "darwin", "amd64"); got != launcher {
		t.Fatalf("missing build: got %q", got)
	}
	if got := nativeCodexExecutable(launcher, "windows", "amd64"); got != launcher {
		t.Fatalf("windows: got %q", got)
	}
	if got := nativeCodexExecutable("/opt/homebrew/bin/codex", "darwin", "arm64"); got != "/opt/homebrew/bin/codex" {
		t.Fatalf("native install: got %q", got)
	}
}
