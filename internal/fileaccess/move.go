package fileaccess

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// move renames one file or folder without ever replacing another. Both ends
// already have write access; their parent folders are checked again through
// the approved folders, so a swapped link cannot send the file elsewhere.
func (t *Task) move(from, to string) error {
	for _, protected := range t.store.protected {
		if contains(from, protected) {
			return errors.New("cannot move a folder containing Noids control records")
		}
	}
	t.mu.Lock()
	for _, g := range t.grants {
		if contains(from, g.Root) {
			t.mu.Unlock()
			return errors.New("cannot move an approved folder itself; move what is inside it")
		}
	}
	t.mu.Unlock()
	base := filepath.Dir(from)
	for !contains(base, to) {
		if base == filepath.Dir(base) {
			return errors.New("cannot move to another drive")
		}
		base = filepath.Dir(base)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return err
	}
	defer root.Close()
	source, err := t.relative(root, base, from)
	if err != nil {
		return err
	}
	destination, err := t.relative(root, base, to)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("the destination folder does not exist; create it with mkdir first")
	}
	if err != nil {
		return err
	}
	before, err := root.Lstat(source)
	if err != nil {
		return err
	}
	if !before.Mode().IsRegular() && !before.IsDir() {
		return errors.New("only ordinary files and folders can be moved")
	}
	// The same file under a new name is a change of capitals on this disk.
	if there, err := root.Lstat(destination); err == nil && !os.SameFile(before, there) {
		return errors.New("something with that name is already there; nothing was moved. Choose another name")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := t.Check(); err != nil {
		return err
	}
	if err := root.Rename(source, destination); err != nil {
		if errors.Is(err, syscall.EXDEV) {
			return errors.New("cannot move to another drive; nothing was moved")
		}
		return err
	}
	after, err := root.Lstat(destination)
	if err != nil || !os.SameFile(before, after) {
		return errors.New("the move ran but could not be confirmed; list both folders before retrying")
	}
	if err := t.Check(); err != nil {
		return fmt.Errorf("permission changed while the file moved; inspect actual state before retrying: %w", err)
	}
	return nil
}

// relative gives path under root, once its parent folder is the same one the
// approved folder reaches.
func (t *Task) relative(root *os.Root, base, path string) (string, error) {
	approved, inside, err := t.open(path)
	if err != nil {
		return "", err
	}
	defer approved.Close()
	allowed, err := approved.Stat(filepath.Dir(inside))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(base, path)
	if err != nil {
		return "", err
	}
	actual, err := root.Stat(filepath.Dir(rel))
	if err != nil {
		return "", err
	}
	if !os.SameFile(allowed, actual) {
		return "", errors.New("the folder changed while moving; inspect it again")
	}
	return rel, nil
}
