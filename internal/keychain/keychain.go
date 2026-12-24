// Package keychain keeps secrets for connections made in Bag of Noids (for
// example a key for a connector built in the chat) in the macOS Keychain.
// Writes go to `security -i` on standard input, so a secret never appears in
// a process list. Tests use Directory, never the real Keychain.
package keychain

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// Backend stores one secret string per name.
type Backend interface {
	Get(name string) (string, bool, error)
	Set(name, value string) error
	Delete(name string) error
}

const service = "hot-cross-buns-connector"

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

func check(name, value string, setting bool) error {
	if !validName.MatchString(name) {
		return errors.New("secret name is not valid")
	}
	if setting && (value == "" || len(value) > 16384 || strings.ContainsAny(value, "\x00\r\n")) {
		return errors.New("secret must be one non-empty line")
	}
	return nil
}

type system struct{}

// System is the macOS Keychain.
// System is the real Keychain, or a stand-in inside a test.
func System() Backend {
	if underTest() {
		return Directory(standIn())
	}
	return system{}
}

// underTest is true in a Go test and in anything a Node test starts. Neither
// may reach the person's own Keychain, even when a test forgets to say where
// its secrets go.
func underTest() bool { return testing.Testing() || os.Getenv("NODE_TEST_CONTEXT") != "" }

// standIn is an empty folder of this process's own.
var standIn = sync.OnceValue(func() string {
	root, err := os.MkdirTemp("", "noids-test-secrets-")
	if err != nil {
		panic(err)
	}
	return root
})

func quote(value string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(value, `\`, `\\`), `"`, `\"`) + `"`
}

func (system) Get(name string) (string, bool, error) {
	if err := check(name, "", false); err != nil {
		return "", false, err
	}
	output, err := exec.Command("/usr/bin/security", "find-generic-password", "-s", service, "-a", name, "-w").Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", false, nil
		}
		return "", false, err
	}
	return strings.TrimSuffix(string(output), "\n"), true, nil
}

func (system) Set(name, value string) error {
	if err := check(name, value, true); err != nil {
		return err
	}
	command := exec.Command("/usr/bin/security", "-i")
	command.Stdin = strings.NewReader("add-generic-password -U -s " + quote(service) + " -a " + quote(name) + " -l " + quote("Bag of Noids connection") + " -w " + quote(value) + "\n")
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return errors.New("the Keychain refused to save the connection's secret")
	}
	return nil
}

func (system) Delete(name string) error {
	if err := check(name, "", false); err != nil {
		return err
	}
	_ = exec.Command("/usr/bin/security", "delete-generic-password", "-s", service, "-a", name).Run()
	return nil
}

type directory string

// Directory keeps secrets as private files, for tests.
func Directory(root string) Backend { return directory(root) }

func (d directory) Get(name string) (string, bool, error) {
	if err := check(name, "", false); err != nil {
		return "", false, err
	}
	data, err := os.ReadFile(filepath.Join(string(d), name))
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	return string(data), err == nil, err
}

func (d directory) Set(name, value string) error {
	if err := check(name, value, true); err != nil {
		return err
	}
	if err := os.MkdirAll(string(d), 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(string(d), name), []byte(value), 0o600)
}

func (d directory) Delete(name string) error {
	if err := check(name, "", false); err != nil {
		return err
	}
	err := os.Remove(filepath.Join(string(d), name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// ForProcess picks the backend for this process: a test folder when
// NOIDS_TEST_SECRETS_DIR is set, the Keychain on macOS, otherwise none.
func ForProcess() Backend {
	if root := os.Getenv("NOIDS_TEST_SECRETS_DIR"); root != "" {
		return Directory(root)
	}
	if underTest() {
		return System()
	}
	if _, err := os.Stat("/usr/bin/security"); err == nil {
		return System()
	}
	return nil
}

// Clear deletes every secret Bag of Noids saved for its connections (the
// factory reset): each Keychain item under this service, or each file of a
// test folder. Subfolders of a test folder belong to other stores and stay.
func Clear(backend Backend) error {
	switch b := backend.(type) {
	case system:
		// Each call deletes one matching item; stop when none is left.
		for range 10000 {
			if exec.Command("/usr/bin/security", "delete-generic-password", "-s", service).Run() != nil {
				return nil
			}
		}
		return errors.New("could not clear saved connection keys")
	case directory:
		entries, err := os.ReadDir(string(b))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.Type().IsRegular() {
				if err := os.Remove(filepath.Join(string(b), entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
		}
		return nil
	case nil:
		return nil
	}
	return errors.New("unknown secret store")
}
