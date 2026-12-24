// Package extension loads Bag of Noids extensions from an explicit user install or a
// trusted repository. Extensions use manifests and a JSON sidecar protocol so
// they are independent of Bag of Noids' implementation language.
package extension

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/gongahkia/bag-of-noids/internal/agent"
	"github.com/gongahkia/bag-of-noids/internal/config"
	"github.com/gongahkia/bag-of-noids/internal/sandbox"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

const (
	manifestName         = "hot-cross-buns-extension.json"
	manifestVersion      = 1
	maxManifestBytes     = 64 * 1024
	maxExtensionBytes    = 8 * 1024 * 1024
	maxInstructionBytes  = 128 * 1024
	maxToolOutputBytes   = 64 * 1024
	defaultToolTimeout   = time.Minute
	maximumToolTimeout   = 2 * time.Minute
	maximumExtensionName = 64
)

var extensionIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
var toolNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,47}$`)

// Manifest declares every extension resource and executable tool. Resource
// paths are exact, relative paths; globs and implicit startup hooks are not
// supported so an extension's effect is inspectable.
type Manifest struct {
	Version     int               `json:"version"`
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Skills      []string          `json:"skills,omitempty"`
	Prompts     []string          `json:"prompts,omitempty"`
	Commands    []CommandManifest `json:"commands,omitempty"`
	UI          []UIManifest      `json:"ui,omitempty"`
	Tools       []ToolManifest    `json:"tools,omitempty"`
	Permissions Permissions       `json:"permissions,omitempty"`
	Settings    []SettingManifest `json:"settings,omitempty"`
	Checks      []CheckManifest   `json:"checks,omitempty"`
	Pages       []PageManifest    `json:"pages,omitempty"`
	Buttons     []ButtonManifest  `json:"buttons,omitempty"`
	// Words and Covers are for the app's own features only (features.go).
	Words  []WordsManifest `json:"words,omitempty"`
	Covers []string        `json:"covers,omitempty"`
}

// CommandManifest exposes a prompt template through the TUI command palette.
// Selecting it only fills the composer; sending remains the developer's
// explicit action.
type CommandManifest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Prompt      string `json:"prompt"`
}

// UIManifest contributes a static, native TUI card. It cannot provide code,
// CSS, JavaScript, subprocesses, or a network endpoint. An optional prompt
// resource turns the card into an explicit composer-fill action only.
type UIManifest struct {
	ID          string `json:"id"`
	Slot        string `json:"slot"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Prompt      string `json:"prompt,omitempty"`
}

// ToolManifest defines one model-callable JSONL sidecar. The command is argv,
// never a shell string.
type ToolManifest struct {
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	Parameters     json.RawMessage `json:"parameters"`
	OutputSchema   json.RawMessage `json:"output_schema,omitempty"`
	Command        []string        `json:"command,omitempty"`
	TimeoutSeconds int             `json:"timeout_seconds,omitempty"`
	// Cards marks a tool whose result the app shows as cards among the
	// follow-ups. Without a command, the tool's arguments are the card.
	Cards bool `json:"cards,omitempty"`
	// Screen marks a tool that draws the plugin's pages and answers its
	// buttons (screen.go). The app calls it; the assistant is not offered it.
	Screen   bool `json:"screen,omitempty"`
	contract toolContract
}

// Installed is a validated manifest tied to its non-symlinked root.
type Installed struct {
	Manifest Manifest
	Root     string
	Project  bool
	Builtin  bool
	Hash     string
}

// Set is the extension surface prepared for one native run.
type Set struct {
	extensions []Installed
}

// ToolPolicy fixes the authority of every executable extension sidecar for a
// single run. Extension tools remain separate from Bag of Noids' native tools, but
// they never get a broader host boundary or a silent model-initiated launch.
type ToolPolicy struct {
	Sandbox sandbox.Policy
	Approve func(context.Context, string, string) error
	// Settings returns the values the person chose for one extension.
	Settings func(id string) map[string]json.RawMessage
	// Protected are the folders a plugin that may use the person's files still
	// cannot open: the app's own data, the Keychain and login items.
	Protected []string
}

// Command is a prepared extension prompt template for the terminal UI.
type Command struct {
	Name        string
	Description string
	Prompt      string
}

// UIContribution is a verified, static extension card prepared for Bag of Noids'
// native UI. Prompt remains data until the developer explicitly selects it.
type UIContribution struct {
	ID          string
	Slot        string
	Title       string
	Description string
	Prompt      string
}

// Empty reports whether the set has no installed or trusted project extension.
func (s Set) Empty() bool { return len(s.extensions) == 0 }

// Instructions reads only declared skill and prompt files. It labels each
// source so developer-installed guidance is distinguishable from repository
// instructions.
func (s Set) Instructions() (string, error) {
	var sections []string
	total := 0
	for _, installed := range s.extensions {
		if err := verifyInstalled(installed); err != nil {
			return "", err
		}
		resources := append(append([]string(nil), installed.Manifest.Skills...), installed.Manifest.Prompts...)
		for _, resource := range resources {
			contents, err := installed.resource(resource)
			if err != nil {
				return "", fmt.Errorf("load extension %q resource %q: %w", installed.Manifest.ID, resource, err)
			}
			total += len(contents)
			if total > maxInstructionBytes {
				return "", fmt.Errorf("enabled extension instructions exceed the %d-byte limit", maxInstructionBytes)
			}
			sections = append(sections, "Extension "+installed.Manifest.ID+" guidance (developer installed or explicitly trusted):\n"+strings.TrimSpace(string(contents)))
		}
	}
	return strings.Join(sections, "\n\n"), nil
}

// Commands loads declared prompt templates. They are not system instructions:
// the developer sees the text in the composer and chooses whether to send it.
func (s Set) Commands() ([]Command, error) {
	commands := make([]Command, 0)
	for _, installed := range s.extensions {
		if err := verifyInstalled(installed); err != nil {
			return nil, err
		}
		for _, command := range installed.Manifest.Commands {
			contents, err := readResource(installed.Root, command.Prompt)
			if err != nil {
				return nil, fmt.Errorf("load extension %q command %q: %w", installed.Manifest.ID, command.Name, err)
			}
			commands = append(commands, Command{
				Name:        installed.Manifest.ID + ":" + command.Name,
				Description: command.Description,
				Prompt:      strings.TrimSpace(string(contents)),
			})
		}
	}
	return commands, nil
}

// UI loads declarative native-UI contributions. This intentionally exposes no
// executable or browser-rendered extension surface: the host owns layout,
// input, styling, and action boundaries.
func (s Set) UI() ([]UIContribution, error) {
	contributions := make([]UIContribution, 0)
	for _, installed := range s.extensions {
		if err := verifyInstalled(installed); err != nil {
			return nil, err
		}
		for _, item := range installed.Manifest.UI {
			prompt := ""
			if item.Prompt != "" {
				contents, err := readResource(installed.Root, item.Prompt)
				if err != nil {
					return nil, fmt.Errorf("load extension %q UI contribution %q: %w", installed.Manifest.ID, item.ID, err)
				}
				prompt = strings.TrimSpace(string(contents))
			}
			contributions = append(contributions, UIContribution{
				ID: installed.Manifest.ID + ":" + item.ID, Slot: item.Slot, Title: item.Title, Description: item.Description, Prompt: prompt,
			})
		}
	}
	return contributions, nil
}

// Tools exposes extension sidecars only in Execute mode. The sidecar receives
// an explicit JSON request over stdin and one bounded JSON response on stdout.
// Its execution policy comes from the native run rather than the host process.
func (s Set) Tools(root workspace.Root, policy ToolPolicy) []agent.Tool {
	var result []agent.Tool
	for _, installed := range s.extensions {
		for _, specification := range installed.Manifest.Tools {
			result = append(result, SidecarTool{installed: installed, specification: specification, root: root, policy: policy})
		}
	}
	return result
}

// SidecarTool is one manifest-declared extension tool.
type SidecarTool struct {
	installed     Installed
	specification ToolManifest
	root          workspace.Root
	policy        ToolPolicy
}

// MayHaveSideEffects includes calls that can write private state or make
// network requests even if their process fails before returning a result.
func (t SidecarTool) MayHaveSideEffects() bool {
	permissions := t.installed.Manifest.Permissions
	return permissions.Storage || len(permissions.Network) != 0 || permissions.Files == "write"
}

func (t SidecarTool) Definition() agent.ToolDefinition {
	return agent.ToolDefinition{
		Name:        externalToolName(t.installed.Manifest.ID, t.specification.Name),
		Description: "Extension " + t.installed.Manifest.ID + ": " + t.specification.Description + t.specification.contract.outputHint,
		Parameters:  append(json.RawMessage(nil), t.specification.Parameters...),
	}
}

func (t SidecarTool) Execute(ctx context.Context, arguments json.RawMessage) (agent.ToolResult, error) {
	if err := t.ValidateArguments(arguments); err != nil {
		return agent.ToolResult{}, err
	}
	if err := verifyInstalled(t.installed); err != nil {
		return agent.ToolResult{}, err
	}
	if t.policy.Approve == nil {
		return agent.ToolResult{}, fmt.Errorf("extension %q tool %q requires developer approval", t.installed.Manifest.ID, t.specification.Name)
	}
	if err := t.policy.Approve(ctx, t.installed.Manifest.ID, t.specification.Name); err != nil {
		return agent.ToolResult{}, err
	}
	if len(t.specification.Command) == 0 {
		return agent.ToolResult{}, errors.New("this tool has no program to run")
	}
	commandPath, err := commandPath(t.installed.Root, t.specification.Command[0])
	if err != nil {
		return agent.ToolResult{}, err
	}
	timeout := defaultToolTimeout
	if t.specification.TimeoutSeconds > 0 {
		timeout = time.Duration(t.specification.TimeoutSeconds) * time.Second
	}
	if timeout > maximumToolTimeout {
		timeout = maximumToolTimeout
	}
	var saved map[string]json.RawMessage
	if t.policy.Settings != nil {
		saved = t.policy.Settings(t.installed.Manifest.ID)
	}
	settings := t.installed.Manifest.SettingValues(saved)
	request, err := json.Marshal(struct {
		Version    int             `json:"version"`
		Method     string          `json:"method"`
		Extension  string          `json:"extension"`
		Tool       string          `json:"tool"`
		Arguments  json.RawMessage `json:"arguments"`
		Repository string          `json:"repository"`
		Worktree   string          `json:"worktree"`
		DataDir    string          `json:"data_dir,omitempty"`
		Settings   map[string]any  `json:"settings,omitempty"`
	}{
		Version: 1, Method: "tool", Extension: t.installed.Manifest.ID, Tool: t.specification.Name,
		Arguments: arguments, Repository: t.root.Path(), Worktree: t.root.Path(), DataDir: t.dataDirForRequest(), Settings: settings,
	})
	if err != nil {
		return agent.ToolResult{}, fmt.Errorf("encode extension request: %w", err)
	}
	runContext, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	output := &boundedBuffer{limit: maxToolOutputBytes}
	policy := t.policy.Sandbox.Normalize()
	policy.ReadOnlyRoots = append(policy.ReadOnlyRoots, t.installed.Root)
	// macOS Seatbelt matches real paths (/private/var, not /var).
	if resolved, err := filepath.EvalSymlinks(t.installed.Root); err == nil && resolved != t.installed.Root {
		policy.ReadOnlyRoots = append(policy.ReadOnlyRoots, resolved)
	}
	permissions := t.installed.Manifest.Permissions
	var proxy *egressProxy
	if len(permissions.Network) > 0 {
		proxy, err = startEgressProxy(permissions.Network)
		if err != nil {
			return agent.ToolResult{}, err
		}
		defer proxy.Close()
		policy.ProxyPort = proxy.Port()
		// Python urllib and curl read the lowercase names, other clients the
		// uppercase ones; Node's fetch uses them when NODE_USE_ENV_PROXY is set.
		for _, name := range []string{"HTTPS_PROXY", "HTTP_PROXY", "https_proxy", "http_proxy"} {
			policy.Values = append(policy.Values, name+"="+proxy.URL())
		}
		policy.Values = append(policy.Values, "NODE_USE_ENV_PROXY=1")
		// TLS clients read the system certificate bundle and OpenSSL config.
		for _, directory := range []string{"/private/etc/ssl", "/etc/ssl"} {
			if resolved, err := filepath.EvalSymlinks(directory); err == nil && !slices.Contains(policy.ReadOnlyRoots, resolved) {
				policy.ReadOnlyRoots = append(policy.ReadOnlyRoots, resolved)
			}
		}
		roots, err := systemRootsFile()
		if err != nil {
			return agent.ToolResult{}, err
		}
		if roots != "" {
			policy.ReadOnlyRoots = append(policy.ReadOnlyRoots, filepath.Dir(roots))
			for _, name := range []string{"SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS", "REQUESTS_CA_BUNDLE", "CURL_CA_BUNDLE"} {
				policy.Values = append(policy.Values, name+"="+roots)
			}
		}
	}
	dataDir, storage := t.installed.DataDir()
	if permissions.Storage && !storage {
		return agent.ToolResult{}, fmt.Errorf("extension %q declares storage, which only installed extensions have", t.installed.Manifest.ID)
	}
	if storage {
		if err := os.MkdirAll(dataDir, 0o700); err != nil {
			return agent.ToolResult{}, fmt.Errorf("create extension data folder: %w", err)
		}
		if dataDir, err = filepath.EvalSymlinks(dataDir); err != nil {
			return agent.ToolResult{}, err
		}
		policy.WritableRoots = append(policy.WritableRoots, dataDir)
		policy.Values = append(policy.Values, "HCB_EXTENSION_DATA="+dataDir)
	}
	if permissions.Files != "" {
		home, err := os.UserHomeDir()
		if err == nil {
			home, err = filepath.EvalSymlinks(home)
		}
		if err != nil {
			return agent.ToolResult{}, err
		}
		if len(t.policy.Protected) == 0 {
			return agent.ToolResult{}, errors.New("this plugin's file access is not available here")
		}
		own, err := filepath.EvalSymlinks(t.installed.Root)
		if err != nil {
			return agent.ToolResult{}, err
		}
		live := &sandbox.LiveFilesystem{Read: []string{home}, Protected: t.policy.Protected, Readable: []string{own}, Fingerprint: "plugin:" + t.installed.Hash}
		if permissions.Files == "write" {
			live.Write = []string{home}
		}
		policy.LiveFiles = live
		policy.Values = append(policy.Values, "NOIDS_HOME="+home)
	}
	secretEnv, secretValues, err := secretEnvironment(t.installed.Manifest.ID, permissions.Secrets)
	if err != nil {
		return agent.ToolResult{}, err
	}
	policy.Values = append(policy.Values, secretEnv...)
	if err := policy.Validate(); err != nil {
		return agent.ToolResult{}, fmt.Errorf("validate extension sandbox policy: %w", err)
	}
	prepared, err := sandbox.Prepare(runContext, sandbox.Request{
		Dir:    t.root.Path(),
		Argv:   append([]string{commandPath}, t.specification.Command[1:]...),
		Policy: policy,
	})
	if err != nil {
		return agent.ToolResult{}, fmt.Errorf("prepare sandboxed extension %q tool %q: %w", t.installed.Manifest.ID, t.specification.Name, err)
	}
	defer prepared.Cleanup()
	command := prepared.Command
	command.Stdin = bytes.NewReader(request)
	// The response is stdout only; diagnostics on stderr (including platform
	// interpreter shims) are reported on failure and never parsed.
	diagnostics := &boundedBuffer{limit: maxToolOutputBytes}
	command.Stdout = output
	command.Stderr = diagnostics
	failure := func(kind, detail string) *ToolFailure {
		value := &ToolFailure{Extension: t.installed.Manifest.ID, Tool: t.specification.Name, Kind: kind, Detail: redactSecrets(detail, secretValues),
			Stderr: tailLines(withoutShimNoise(redactSecrets(diagnostics.String(), secretValues)), 20, 2000), Stdout: headText(redactSecrets(output.String(), secretValues), 600), Timeout: timeout,
			Network: permissions.Network, Storage: storage}
		if proxy != nil {
			value.Blocked = proxy.Blocked()
		}
		// A failing script can echo an argument without its identifying key.
		// Screen both streams before taking the bounded diagnostic excerpts.
		if privateDiagnostic(string(arguments)) || privateDiagnostic(diagnostics.String()) || privateDiagnostic(output.String()) {
			value.Stderr, value.Stdout = "Diagnostic output withheld because it may contain credentials.", ""
		}
		return value
	}
	runErr := command.Run()
	if storage {
		if size, err := DirectorySize(dataDir); err == nil && size > MaximumStorageBytes {
			return agent.ToolResult{}, failure("storage_full", fmt.Sprintf("data folder holds %d MiB; the limit is %d MiB", size>>20, MaximumStorageBytes>>20))
		}
	}
	if err := runErr; err != nil {
		if errors.Is(runContext.Err(), context.DeadlineExceeded) {
			return agent.ToolResult{}, failure("timeout", "")
		}
		return agent.ToolResult{}, failure("exit", err.Error())
	}
	if output.truncated {
		return agent.ToolResult{}, failure("too_large", fmt.Sprintf("stdout exceeds %d bytes", maxToolOutputBytes))
	}
	content, err := t.response([]byte(redactSecrets(output.String(), secretValues)))
	if err != nil {
		problem := failure("bad_response", err.Error())
		if t.specification.contract.output != nil {
			problem.Stdout = ""
		}
		return agent.ToolResult{}, problem
	}
	return agent.ToolResult{Content: content}, nil
}

type boundedBuffer struct {
	buffer    bytes.Buffer
	limit     int
	truncated bool
}

func (b *boundedBuffer) Write(value []byte) (int, error) {
	remaining := b.limit - b.buffer.Len()
	if remaining <= 0 {
		b.truncated = true
		return len(value), nil
	}
	if len(value) > remaining {
		_, _ = b.buffer.Write(value[:remaining])
		b.truncated = true
		return len(value), nil
	}
	_, _ = b.buffer.Write(value)
	return len(value), nil
}

func (b *boundedBuffer) String() string { return b.buffer.String() }

// Resolver determines the enabled global extensions and repository extensions
// trusted by the developer in config.json.
type Resolver struct {
	store   Store
	enabled map[string]bool
	trusted map[string]string
}

// DefaultResolver creates a resolver from one user settings document.
func DefaultResolver(settings config.Settings) (Resolver, error) {
	store, err := DefaultStore()
	if err != nil {
		return Resolver{}, err
	}
	return NewResolver(store, settings), nil
}

// NewResolver is useful for tests and managed installations.
func NewResolver(store Store, settings config.Settings) Resolver {
	enabled := make(map[string]bool, len(settings.Extensions))
	for _, extension := range settings.Extensions {
		enabled[extension.ID] = extension.Enabled
	}
	trusted := make(map[string]string, len(settings.ExtensionTrusts))
	for _, trust := range settings.ExtensionTrusts {
		trusted[trust.Repository] = trust.Hash
	}
	return Resolver{store: store, enabled: enabled, trusted: trusted}
}

// Load resolves extensions for repository. Installed extensions are enabled
// only when config says so; repository extensions require explicit trust.
func (r Resolver) Load(repository string) (Set, error) {
	return r.LoadCaptured(repository, "")
}

// LoadCaptured reads frozen bytes while matching original canonical trust identity.
func (r Resolver) LoadCaptured(repository, identity string) (Set, error) {
	if r.store.path == "" {
		return Set{}, nil
	}
	var loaded []Installed
	global, err := r.store.List()
	if err != nil {
		return Set{}, err
	}
	for _, installed := range global {
		if r.enabled[installed.Manifest.ID] {
			loaded = append(loaded, installed)
		}
	}
	canonical, err := CanonicalRepository(repository)
	if err != nil {
		return Set{}, err
	}
	trustIdentity := canonical
	if identity != "" {
		trustIdentity = identity
	}
	expectedHash := r.trusted[trustIdentity]
	if expectedHash == "" {
		return Set{extensions: loaded}, nil
	}
	actualHash, err := BundleHash(canonical)
	if err != nil || actualHash == "" || actualHash != expectedHash {
		return Set{extensions: loaded}, nil
	}
	project, err := loadProjectExtensions(canonical)
	if err != nil {
		return Set{}, err
	}
	ids := make(map[string]struct{}, len(loaded))
	for _, installed := range loaded {
		ids[installed.Manifest.ID] = struct{}{}
	}
	for _, installed := range project {
		if _, exists := ids[installed.Manifest.ID]; exists {
			return Set{}, fmt.Errorf("project extension %q conflicts with an enabled global extension", installed.Manifest.ID)
		}
		ids[installed.Manifest.ID] = struct{}{}
		loaded = append(loaded, installed)
	}
	return Set{extensions: loaded}, nil
}

func externalToolName(extensionID, toolName string) string {
	return ToolName(extensionID, toolName)
}

// ToolName is the name the model sees for one extension tool.
func ToolName(extensionID, toolName string) string {
	return "extension_" + strings.ReplaceAll(extensionID, "-", "_") + "_" + toolName
}

func commandPath(root, value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", errors.New("extension tool command is required")
	}
	if filepath.IsAbs(value) {
		return "", errors.New("extension tool command must be relative to its extension")
	}
	path, err := safePath(root, value)
	if err != nil {
		return "", fmt.Errorf("resolve extension tool command: %w", err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("stat extension tool command: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return "", errors.New("extension tool command must be an executable regular file")
	}
	return path, nil
}

func readResource(root, resource string) ([]byte, error) {
	path, err := safePath(root, resource)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("resource must be a regular file")
	}
	if info.Size() > maxInstructionBytes {
		return nil, fmt.Errorf("resource exceeds %d bytes", maxInstructionBytes)
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(resource, ".md") && !strings.HasSuffix(resource, ".txt") {
		return nil, errors.New("resource must be a .md or .txt file")
	}
	return contents, nil
}

func safePath(root, value string) (string, error) {
	if strings.TrimSpace(value) == "" || filepath.IsAbs(value) {
		return "", errors.New("path must be a non-empty relative path")
	}
	clean := filepath.Clean(value)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errors.New("path escapes the extension root")
	}
	return filepath.Join(root, clean), nil
}

// CanonicalRepository returns the identity used for repository trust records.
func CanonicalRepository(repository string) (string, error) {
	abs, err := filepath.Abs(repository)
	if err != nil {
		return "", fmt.Errorf("resolve repository: %w", err)
	}
	canonical, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("canonicalize repository: %w", err)
	}
	return canonical, nil
}

// BundleHash returns the content identity of all repository-local extensions.
// It rejects symlinks and non-regular files, so a path-only repository trust
// cannot be turned into authority for a different executable after review.
func BundleHash(repository string) (string, error) {
	canonical, err := CanonicalRepository(repository)
	if err != nil {
		return "", err
	}
	installed, err := loadProjectExtensions(canonical)
	if err != nil {
		return "", err
	}
	if len(installed) == 0 {
		return "", nil
	}
	digest := sha256.New()
	_, _ = digest.Write([]byte("hot-cross-buns-project-extensions-v1\x00"))
	for _, extension := range installed {
		_, _ = digest.Write([]byte(extension.Manifest.ID + "\x00" + extension.Hash + "\x00"))
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func verifyInstalled(installed Installed) error {
	if installed.Builtin {
		return nil // part of the program itself
	}
	digest, err := extensionHash(installed.Root)
	if err != nil {
		return fmt.Errorf("verify extension %q bundle: %w", installed.Manifest.ID, err)
	}
	if digest != installed.Hash {
		return fmt.Errorf("extension %q changed after it was loaded; reload and explicitly trust or reinstall the reviewed bundle", installed.Manifest.ID)
	}
	return nil
}

func extensionHash(root string) (string, error) {
	info, err := os.Lstat(root)
	if err != nil {
		return "", fmt.Errorf("stat extension root: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("extension root must be a real directory")
	}
	var files []string
	total := int64(0)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		entryInfo, err := entry.Info()
		if err != nil {
			return err
		}
		if entryInfo.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("extension contains symlink %q", filepath.ToSlash(relative))
		}
		if entry.IsDir() {
			return nil
		}
		if !entryInfo.Mode().IsRegular() {
			return fmt.Errorf("extension contains unsupported file %q", filepath.ToSlash(relative))
		}
		total += entryInfo.Size()
		if total > maxExtensionBytes {
			return fmt.Errorf("extension exceeds the %d-byte limit", maxExtensionBytes)
		}
		files = append(files, filepath.ToSlash(relative))
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	digest := sha256.New()
	for _, relative := range files {
		path := filepath.Join(root, filepath.FromSlash(relative))
		entryInfo, err := os.Lstat(path)
		if err != nil {
			return "", err
		}
		if !entryInfo.Mode().IsRegular() {
			return "", fmt.Errorf("extension file %q changed while hashing", relative)
		}
		_, _ = fmt.Fprintf(digest, "%s\x00%o\x00", relative, entryInfo.Mode().Perm())
		input, err := os.Open(path)
		if err != nil {
			return "", err
		}
		_, copyErr := io.Copy(digest, input)
		closeErr := input.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		_, _ = digest.Write([]byte{'\x00'})
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func loadProjectExtensions(repository string) ([]Installed, error) {
	directory, found, err := projectExtensionDirectory(repository)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("list project extensions: %w", err)
	}
	var installed []Installed
	for _, entry := range entries {
		info, err := os.Lstat(filepath.Join(directory, entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("inspect project extension %q: %w", entry.Name(), err)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("project extension %q must be a real directory", entry.Name())
		}
		candidate, err := load(filepath.Join(directory, entry.Name()), true)
		if err != nil {
			return nil, err
		}
		installed = append(installed, candidate)
	}
	sort.Slice(installed, func(first, second int) bool { return installed[first].Manifest.ID < installed[second].Manifest.ID })
	return installed, nil
}

func projectExtensionDirectory(repository string) (string, bool, error) {
	metadata := filepath.Join(repository, names.Project(repository))
	info, err := os.Lstat(metadata)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("inspect project extension metadata: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", false, errors.New("project extension metadata directory must be a real directory")
	}
	directory := filepath.Join(metadata, "extensions")
	info, err = os.Lstat(directory)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("inspect project extensions directory: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", false, errors.New("project extensions directory must be a real directory")
	}
	return directory, true, nil
}

// LoadInstalled resolves only the user's enabled, installed extensions. Chat
// has no repository, so project extensions and their trust never apply.
func (r Resolver) LoadInstalled() (Set, error) {
	if r.store.path == "" {
		return Set{}, nil
	}
	global, _, err := r.store.ListUsable()
	if err != nil {
		return Set{}, err
	}
	var loaded []Installed
	for _, installed := range global {
		if r.enabled[installed.Manifest.ID] {
			loaded = append(loaded, installed)
		}
	}
	return Set{extensions: loaded}, nil
}

// LoadBuiltins returns the app's own plugins that are not switched off.
func (r Resolver) LoadBuiltins() Set {
	builtins, err := Builtins()
	if err != nil {
		return Set{}
	}
	return Set{extensions: slices.DeleteFunc(builtins, func(item Installed) bool {
		on, chosen := r.enabled[item.Manifest.ID]
		return chosen && !on
	})}
}

// Installed lists the bundles in the set.
func (s Set) Installed() []Installed { return slices.Clone(s.extensions) }

// With joins two sets.
func (s Set) With(other Set) Set {
	return Set{extensions: append(slices.Clone(s.extensions), other.extensions...)}
}

func (t SidecarTool) dataDirForRequest() string {
	if dir, ok := t.installed.DataDir(); ok {
		if canonical, err := filepath.EvalSymlinks(dir); err == nil {
			return canonical
		}
		return dir
	}
	return ""
}

// OwnedTool pairs a sidecar tool with the extension that declares it.
type OwnedTool struct {
	Extension   string
	Hash        string
	Permissions Permissions
	Tool        agent.Tool
	// Cards marks a tool that shows cards; CardOnly one without a program.
	// Screen marks one the app calls for a page or button.
	Cards, CardOnly, Screen bool
}

// OwnedTools is Tools with each tool's declaring extension.
func (s Set) OwnedTools(root workspace.Root, policy ToolPolicy) []OwnedTool {
	var result []OwnedTool
	for _, installed := range s.extensions {
		for _, specification := range installed.Manifest.Tools {
			result = append(result, OwnedTool{Extension: installed.Manifest.ID, Hash: installed.Hash, Permissions: installed.Manifest.Permissions, Cards: specification.Cards, Screen: specification.Screen, CardOnly: specification.CardOnly(), Tool: SidecarTool{installed: installed, specification: specification, root: root, policy: policy}})
		}
	}
	return result
}

// ToolFailure describes why an extension tool call failed, with the script's
// own diagnostics and a hint for whoever fixes it.
type ToolFailure struct {
	Extension, Tool string
	// Kind is timeout, exit, bad_response or too_large.
	Kind    string
	Detail  string
	Stderr  string
	Stdout  string
	Timeout time.Duration
	// Network and Storage are the extension's declared permissions; Blocked
	// lists network requests the proxy refused during the call.
	Network []string
	Storage bool
	Blocked []string
}

func (f *ToolFailure) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "extension %q tool %q ", f.Extension, f.Tool)
	switch f.Kind {
	case "timeout":
		fmt.Fprintf(&b, "timed out after %s", f.Timeout)
	case "exit":
		b.WriteString("failed (" + f.Detail + ")")
	case "bad_response":
		b.WriteString("returned an invalid response (" + f.Detail + ")")
	case "storage_full":
		b.WriteString("filled its data folder (" + f.Detail + ")")
	default:
		b.WriteString("returned too much output (" + f.Detail + ")")
	}
	if len(f.Blocked) > 0 {
		b.WriteString("\nrefused network requests: " + strings.Join(f.Blocked, ", "))
	}
	if f.Stderr != "" {
		b.WriteString("\nstderr:\n" + f.Stderr)
	}
	if f.Stdout != "" && f.Kind != "too_large" {
		b.WriteString("\nstdout:\n" + f.Stdout)
	}
	if hint := f.Hint(); hint != "" {
		b.WriteString("\nhint: " + hint)
	}
	return b.String()
}

// Hint names the most likely fix.
func (f *ToolFailure) Hint() string {
	// macOS interpreter shims warn about their cache on every sandboxed run;
	// that is noise, not the cause.
	var meaningful []string
	for _, line := range strings.Split(f.Stderr, "\n") {
		if !strings.Contains(line, "xcrun_db") {
			meaningful = append(meaningful, line)
		}
	}
	lower := strings.ToLower(strings.Join(meaningful, "\n"))
	allowed := "no hosts"
	if len(f.Network) > 0 {
		allowed = strings.Join(f.Network, ", ")
	}
	networkError := strings.Contains(lower, "nodename nor servname") || strings.Contains(lower, "name or service not known") || strings.Contains(lower, "network is unreachable") || strings.Contains(lower, "urlopen error") || strings.Contains(lower, "403 forbidden") || strings.Contains(lower, "tunnel connection failed") || strings.Contains(lower, "econnrefused") || strings.Contains(lower, "fetch failed")
	switch {
	case len(f.Blocked) > 0:
		return "this extension may reach only " + allowed + "; add the hosts it needs to network and send the extension for review again (addresses on this computer or a private network are never allowed)"
	case f.Kind == "storage_full":
		return "delete files the extension no longer needs from HCB_EXTENSION_DATA, or clear its data in Settings → Plugins"
	case f.Kind == "timeout" && len(f.Network) == 0:
		return "the script ran too long; this extension declares no network hosts, so a network call waits until the timeout"
	case f.Kind == "timeout":
		return "the script ran too long; slow network requests count toward the timeout, so raise timeout_seconds or request less"
	case f.Kind == "bad_response" && strings.Contains(f.Detail, "output_schema"):
		return "validate the JSON encoded inside content against output_schema before passing it to another step"
	case f.Kind == "bad_response":
		return `print exactly one JSON object such as {"content": "..."} on stdout, and write any logging to stderr`
	case strings.Contains(lower, "modulenotfounderror") || strings.Contains(lower, "cannot find module") || strings.Contains(lower, "no module named"):
		return "only the language's standard library is available; packages cannot be installed"
	case strings.Contains(lower, "certificate verify failed") || strings.Contains(lower, "unable to get local issuer") || strings.Contains(lower, "self signed certificate") || strings.Contains(lower, "unable_to_get_issuer_cert"):
		return "the server's TLS certificate was not trusted; the system's root certificates are in the file named by SSL_CERT_FILE, so load that file explicitly if the client ignores the variable, and never turn verification off"
	case networkError && len(f.Network) == 0:
		return "this extension declares no network hosts; add the hosts it needs to network and send it for review again"
	case networkError:
		return "connect through the proxy in HTTPS_PROXY (Python urllib, curl and Node fetch use it automatically); raw sockets and direct DNS lookups are blocked"
	case (strings.Contains(lower, "operation not permitted") || strings.Contains(lower, "permission denied") || strings.Contains(lower, "read-only file system")) && f.Storage:
		return "writes are allowed only in HCB_EXTENSION_DATA and the temporary directory"
	case strings.Contains(lower, "operation not permitted") || strings.Contains(lower, "permission denied") || strings.Contains(lower, "read-only file system"):
		return "the sandbox blocks file writes outside its temporary directory; declare storage to keep files between calls"
	}
	return ""
}

func tailLines(value string, lines, limit int) string {
	value = strings.TrimSpace(value)
	parts := strings.Split(value, "\n")
	if len(parts) > lines {
		value = "…\n" + strings.Join(parts[len(parts)-lines:], "\n")
	}
	if len(value) > limit {
		value = "…" + value[len(value)-limit:]
	}
	return value
}

func headText(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) > limit {
		value = value[:limit] + "…"
	}
	return value
}

// NewSet builds a tool surface from already validated bundles, such as a
// staged bundle whose example calls run before it is installed.
func NewSet(installed ...Installed) Set {
	return Set{extensions: installed}
}

// withoutShimNoise drops macOS interpreter-shim cache warnings, which every
// sandboxed python3 or node run may print and which never explain a failure.
func withoutShimNoise(value string) string {
	var kept []string
	for _, line := range strings.Split(value, "\n") {
		if !strings.Contains(line, "xcrun_db") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}
