package extension

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Permissions are the capabilities an extension's tools get beyond the
// default sandbox. Both are part of the reviewed manifest, so changing them
// changes the bundle hash and drops any always-allow grant.
type Permissions struct {
	// Network lists the only hosts tools may reach, as "api.example.com",
	// "*.example.com" or either with ":port". Without a port, 443 and 80 are
	// allowed. Requests go through a local proxy that refuses every other
	// host and any address on this computer or a private network.
	Network []string `json:"network,omitempty"`
	// "*" is any website, still never this computer or a private network.
	// Files is "read" or "write": the person's own files in their home folder.
	// The app's own data, the Keychain and login items stay out of reach.
	Files string `json:"files,omitempty"`
	// Storage gives the extension one private folder that persists between
	// calls, passed as HCB_EXTENSION_DATA. Nothing else is writable.
	Storage bool `json:"storage,omitempty"`
	// Secrets names the keys a tool needs, such as "WEATHER_API_KEY". The
	// person pastes each in Settings → Plugins; it is kept in the
	// Keychain and passed to the tool as that environment variable at call
	// time. The model never sees it, and tool output has it removed.
	Secrets []string `json:"secrets,omitempty"`
}

const maximumSecrets = 8

var secretNamePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)

// reservedSecretNames are variables the sandbox or Noids sets itself.
func reservedSecretName(name string) bool {
	switch name {
	case "PATH", "HOME", "TMPDIR", "TMP", "TEMP", "USER", "SHELL", "LANG", "TERM", "PWD",
		"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "NODE_USE_ENV_PROXY", "NODE_OPTIONS", "NODE_EXTRA_CA_CERTS",
		"SSL_CERT_FILE", "REQUESTS_CA_BUNDLE", "CURL_CA_BUNDLE", "PYTHONPATH", "PYTHONHOME", "LD_PRELOAD", "DYLD_INSERT_LIBRARIES":
		return true
	}
	return strings.HasPrefix(name, "NOIDS_") || strings.HasPrefix(name, "BAG_OF_NOIDS_") || strings.HasPrefix(name, "DYLD_") || strings.HasPrefix(name, "LD_")
}

// MaximumStorageBytes caps an extension's data folder. A call that leaves the
// folder larger fails so the next call cannot keep growing it.
const MaximumStorageBytes = 64 << 20

const maximumNetworkHosts = 16

var networkHostPattern = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

func validatePermissions(permissions Permissions) error {
	if len(permissions.Network) > maximumNetworkHosts {
		return fmt.Errorf("an extension may declare at most %d network hosts", maximumNetworkHosts)
	}
	if permissions.Files != "" && permissions.Files != "read" && permissions.Files != "write" {
		return errors.New(`files must be "read" or "write"`)
	}
	if len(permissions.Network) > 1 && permissions.AnyWebsite() {
		return errors.New(`network "*" already covers every website; list it alone`)
	}
	seen := map[string]struct{}{}
	for _, entry := range permissions.Network {
		if entry == "*" {
			continue
		}
		if _, _, err := parseNetworkHost(entry); err != nil {
			return err
		}
		if _, ok := seen[entry]; ok {
			return fmt.Errorf("network host %q is declared more than once", entry)
		}
		seen[entry] = struct{}{}
	}
	if len(permissions.Secrets) > maximumSecrets {
		return fmt.Errorf("an extension may declare at most %d secrets", maximumSecrets)
	}
	names := map[string]bool{}
	for _, name := range permissions.Secrets {
		if !secretNamePattern.MatchString(name) || reservedSecretName(name) {
			return fmt.Errorf("secret %q must be an uppercase name such as WEATHER_API_KEY that the sandbox does not set itself", name)
		}
		if names[name] {
			return fmt.Errorf("secret %q is declared more than once", name)
		}
		names[name] = true
	}
	return nil
}

// AnyWebsite reports a plugin that may reach every public host.
func (p Permissions) AnyWebsite() bool { return slices.Contains(p.Network, "*") }

// parseNetworkHost accepts a lowercase DNS name with an optional leading
// "*." and optional port. IP literals and single-label names such as
// localhost are refused, so a declaration cannot point at this computer or
// the local network by name.
func parseNetworkHost(entry string) (string, int, error) {
	host, port := entry, 0
	if name, value, ok := strings.Cut(entry, ":"); ok {
		number, err := strconv.Atoi(value)
		if err != nil || number < 1 || number > 65535 || strconv.Itoa(number) != value {
			return "", 0, fmt.Errorf("network host %q has an invalid port", entry)
		}
		host, port = name, number
	}
	if len(host) > 253 || !networkHostPattern.MatchString(host) {
		return "", 0, fmt.Errorf("network host %q must be a lowercase domain name such as api.example.com or *.example.com", entry)
	}
	return host, port, nil
}

// NetworkHostAllowed reports whether host:port matches a declared entry.
// "*.example.com" matches subdomains, not example.com itself.
func NetworkHostAllowed(declared []string, host string, port int) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	for _, entry := range declared {
		if entry == "*" {
			return true
		}
		pattern, allowedPort, err := parseNetworkHost(entry)
		if err != nil {
			continue
		}
		if allowedPort == 0 && port != 443 && port != 80 || allowedPort != 0 && port != allowedPort {
			continue
		}
		if suffix, wildcard := strings.CutPrefix(pattern, "*"); wildcard {
			if strings.HasSuffix(host, suffix) && len(host) > len(suffix) {
				return true
			}
		} else if host == pattern {
			return true
		}
	}
	return false
}

// DataDir is an installed extension's private storage folder. Project
// extensions have none: their bundle lives in a repository Noids does not own.
func (i Installed) DataDir() (string, bool) {
	if !i.Manifest.Permissions.Storage || i.Project {
		return "", false
	}
	return filepath.Join(filepath.Dir(i.Root), ".data", i.Manifest.ID), true
}

// DataPath is where Store keeps an extension's data, whether or not it exists.
func (s Store) DataPath(id string) string { return filepath.Join(s.path, ".data", id) }

// ClearData deletes an extension's stored data.
func (s Store) ClearData(id string) error {
	if !extensionIDPattern.MatchString(id) {
		return fmt.Errorf("invalid extension ID %q", id)
	}
	if err := os.RemoveAll(s.DataPath(id)); err != nil {
		return fmt.Errorf("clear data of extension %q: %w", id, err)
	}
	return nil
}

// DirectorySize totals regular files below path; a missing folder is empty.
func DirectorySize(path string) (int64, error) {
	var total int64
	err := filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if entry.Type().IsRegular() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	return total, err
}

// Describe says in one sentence what an extension's tools may do.
func (p Permissions) Describe() string {
	network := "no network access"
	if len(p.Network) > 0 {
		network = "network access to " + strings.Join(p.Network, ", ") + " only"
	}
	if p.AnyWebsite() {
		network = "access to any website"
	}
	storage := "no files kept between calls"
	if p.Storage {
		storage = "a private data folder kept between calls"
	}
	keys := ""
	if len(p.Secrets) > 0 {
		keys = " They receive the keys " + strings.Join(p.Secrets, ", ") + " from the Keychain when they run; the model never sees them."
	}
	files := "they cannot see or change your files."
	switch p.Files {
	case "read":
		files = "they can read the files in your home folder, but not change them."
	case "write":
		files = "they can read, change and delete files in your home folder."
	}
	if p.Files != "" && len(p.Network) > 0 {
		files += " Together that means they could send what they read elsewhere."
	}
	return "Tools run with " + network + " and " + storage + "; " + files + keys
}
