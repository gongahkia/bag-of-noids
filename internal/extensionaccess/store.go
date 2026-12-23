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

const maxGrants = 256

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
	data, err := root.ReadRegularFile("permissions.json", 128*1024)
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
	return root.WriteRegularFileAtomic("permissions.json", data, 128*1024)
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
	if scope.Extension == "" || scope.Hash == "" || scope.Tool == "" {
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
	if policy.Allows(scope) {
		return nil
	}
	grants := []Scope{}
	for _, grant := range policy.Grants {
		if grant.Extension != scope.Extension || grant.Hash == scope.Hash {
			grants = append(grants, grant)
		}
	}
	if len(grants) >= maxGrants {
		return errors.New("too many saved extension grants")
	}
	policy.Grants = append(grants, scope)
	return s.write(policy)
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
