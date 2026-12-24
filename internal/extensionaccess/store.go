// Package extensionaccess owns the user's "always allow" grants for tools of
// user-installed extensions. A grant names one tool of one exact bundle, so
// any change to the extension's files needs a fresh review.
package extensionaccess

import (
	"encoding/json"
	"errors"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"path/filepath"
	"slices"

	"github.com/gongahkia/bag-of-noids/internal/filelock"
	"github.com/gongahkia/bag-of-noids/internal/privatefs"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

// Scope is one tool of one exact extension bundle.
type Scope struct {
	Extension string `json:"extension"`
	Hash      string `json:"bundle_sha256"`
	Tool      string `json:"tool"`
}

// Policy is the saved set of grants.
type Policy struct {
	Version int     `json:"version"`
	Grants  []Scope `json:"grants"`
}

func (p Policy) Allows(scope Scope) bool {
	for _, grant := range p.Grants {
		if grant == scope {
			return true
		}
	}
	return false
}

// ValidChoice reports whether a review answer names a supported scope.
func ValidChoice(choice string) bool { return choice == "once" || choice == "always" }

const (
	maxGrants      = 1024
	maxPolicyBytes = 512 * 1024
)

type Store struct{ directory string }

func Open(state string) (Store, error) {
	if !filepath.IsAbs(state) {
		return Store{}, errors.New("extension permission storage must be absolute")
	}
	store := Store{filepath.Join(state, names.Data(state), "extension-permissions")}
	return store, privatefs.MkdirAll(store.directory)
}

func (s Store) lock() (func(), error) {
	root, err := os.OpenRoot(s.directory)
	if err != nil {
		return nil, err
	}
	file, err := filelock.OpenRootFile(root, ".lock", os.O_CREATE|os.O_RDWR, 0o600)
	root.Close()
	if err != nil {
		return nil, err
	}
	if err = filelock.Lock(file, filelock.Exclusive); err != nil {
		file.Close()
		return nil, err
	}
	return func() { filelock.Unlock(file); file.Close() }, nil
}

func (s Store) load() (Policy, error) {
	root, err := workspace.Open(s.directory)
	if err != nil {
		return Policy{}, err
	}
	data, err := root.ReadRegularFile("permissions.json", maxPolicyBytes)
	if errors.Is(err, os.ErrNotExist) {
		return Policy{Version: 1}, nil
	}
	if err != nil {
		return Policy{}, err
	}
	var policy Policy
	if json.Unmarshal(data, &policy) != nil || policy.Version != 1 || len(policy.Grants) > maxGrants {
		return Policy{}, errors.New("invalid extension permission policy")
	}
	return policy, nil
}

func (s Store) write(policy Policy) error {
	root, err := workspace.Open(s.directory)
	if err != nil {
		return err
	}
	data, err := json.Marshal(policy)
	if err != nil {
		return err
	}
	return root.WriteRegularFileAtomic("permissions.json", data, maxPolicyBytes)
}

// Get returns the saved grants.
func (s Store) Get() (Policy, error) {
	release, err := s.lock()
	if err != nil {
		return Policy{}, err
	}
	defer release()
	return s.load()
}

// Grant saves one exact scope. Grants for older bundles of the same
// extension are dropped: they can never match again.
func (s Store) Grant(scope Scope) error {
	return s.GrantTools(scope.Extension, scope.Hash, scope.Tool)
}

// GrantTools saves several tools of one exact bundle at once, as when the
// person installs a plugin or switches one on.
func (s Store) GrantTools(extension, hash string, tools ...string) error {
	if extension == "" || hash == "" || len(tools) == 0 || slices.Contains(tools, "") {
		return errors.New("invalid extension permission scope")
	}
	release, err := s.lock()
	if err != nil {
		return err
	}
	defer release()
	policy, err := s.load()
	if err != nil {
		return err
	}
	next := Policy{Version: policy.Version, Grants: []Scope{}}
	for _, grant := range policy.Grants {
		if grant.Extension != extension || grant.Hash == hash {
			next.Grants = append(next.Grants, grant)
		}
	}
	for _, tool := range tools {
		if scope := (Scope{Extension: extension, Hash: hash, Tool: tool}); !next.Allows(scope) {
			next.Grants = append(next.Grants, scope)
		}
	}
	if len(next.Grants) > maxGrants {
		return errors.New("too many saved extension grants")
	}
	return s.write(next)
}

// RevokeExtension drops every grant for one extension.
func (s Store) RevokeExtension(extension string) error {
	release, err := s.lock()
	if err != nil {
		return err
	}
	defer release()
	policy, err := s.load()
	if err != nil {
		return err
	}
	grants := []Scope{}
	for _, grant := range policy.Grants {
		if grant.Extension != extension {
			grants = append(grants, grant)
		}
	}
	if len(grants) == len(policy.Grants) {
		return nil
	}
	policy.Grants = grants
	return s.write(policy)
}
