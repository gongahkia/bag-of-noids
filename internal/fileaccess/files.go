package fileaccess

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type Result struct {
	Path      string  `json:"path"`
	Operation string  `json:"operation"`
	NewPath   string  `json:"new_path,omitempty"`
	Text      string  `json:"text,omitempty"`
	SHA256    string  `json:"sha256,omitempty"`
	Entries   []Entry `json:"entries,omitempty"`
	Truncated bool    `json:"truncated,omitempty"`
	StartLine int     `json:"start_line,omitempty"`
	Lines     []Match `json:"matches,omitempty"`
	Previous  string  `json:"previous_sha256,omitempty"`
	Verified  bool    `json:"verified,omitempty"`
	Recovery  string  `json:"recovery,omitempty"`
	Change    *Change `json:"change,omitempty"`
}
type Entry struct {
	Name      string `json:"name"`
	Directory bool   `json:"directory"`
	Symlink   bool   `json:"symlink,omitempty"`
}

func hash(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func (t *Task) open(path string) (*os.Root, string, error) {
	if err := t.Check(); err != nil {
		return nil, "", err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	var selected Grant
	for _, g := range t.grants {
		if contains(g.Root, path) && len(g.Root) > len(selected.Root) {
			selected = g
		}
	}
	if selected.Root == "" {
		return nil, "", errors.New("no current folder grant")
	}
	root, err := os.OpenRoot(selected.Root)
	if err != nil {
		return nil, "", err
	}
	file, err := root.Open(".")
	if err != nil {
		root.Close()
		return nil, "", err
	}
	identity, err := identityFile(file)
	file.Close()
	if err != nil {
		root.Close()
		return nil, "", err
	}
	if identity != selected.Identity {
		root.Close()
		return nil, "", errors.New("approved folder was replaced")
	}
	rel, err := filepath.Rel(selected.Root, path)
	if err != nil {
		root.Close()
		return nil, "", err
	}
	return root, rel, nil
}
func read(root *os.Root, path string) ([]byte, os.FileInfo, error) {
	before, err := root.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !before.Mode().IsRegular() || before.Size() > MaxBytes {
		return nil, nil, errors.New("live reads require a regular file no larger than 1 MiB; symlinks and devices are unavailable")
	}
	file, err := root.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(before, opened) {
		return nil, nil, errors.New("file changed while opening")
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxBytes+1))
	if err != nil {
		return nil, nil, err
	}
	if len(data) > MaxBytes {
		return nil, nil, errors.New("file exceeds 1 MiB")
	}
	return data, opened, nil
}
func (t *Task) Execute(ctx context.Context, operation, path, content, expected, access, reason string) (Result, error) {
	return t.ExecuteObserved(ctx, operation, path, content, expected, access, reason, MutationObservation{})
}

type MutationObservation struct {
	Started   func()
	Prepared  func(path, before, intended string) error
	Committed func(path string, before, after []byte)
}

func (t *Task) ExecuteObserved(ctx context.Context, operation, path, content, expected, access, reason string, observe MutationObservation) (Result, error) {
	return t.ExecuteFile(ctx, operation, path, content, expected, access, reason, FileOptions{}, observe)
}

func (t *Task) ExecuteFile(ctx context.Context, operation, path, content, expected, access, reason string, options FileOptions, observe MutationObservation) (Result, error) {
	var original, replacement []byte
	write := IsMutation(operation)
	if !IsRead(operation) && !write && operation != "request_access" {
		return Result{}, errors.New("unknown filesystem operation")
	}
	if operation != "request_access" {
		access = "read"
		if write {
			access = "write"
		}
	}
	if len(content) > MaxBytes || !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
		return Result{}, errors.New("filesystem text must be UTF-8, contain no NUL and fit within 1 MiB")
	}
	if operation != "write" && content != "" {
		return Result{}, errors.New("only write accepts content")
	}
	if err := options.validate(operation); err != nil {
		return Result{}, err
	}
	target, err := t.Access(ctx, path, access, operation, reason)
	if err != nil {
		return Result{}, err
	}
	out := Result{Path: target, Operation: operation}
	if operation == "move" {
		if out.NewPath, err = t.Access(ctx, options.Destination, access, operation, reason); err != nil {
			return out, err
		}
	}
	if operation == "request_access" {
		return out, nil
	}
	if write {
		release, err := t.store.mutationLock()
		if err != nil {
			return out, err
		}
		defer release()
	}
	if operation == "move" {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if observe.Started != nil {
			observe.Started()
		}
		return out, t.move(target, out.NewPath)
	}
	root, rel, err := t.open(target)
	if err != nil {
		return out, err
	}
	defer root.Close()
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if write && observe.Started != nil {
		observe.Started()
	}
	switch operation {
	case "read", "read_lines", "find", "read_cell", "read_document", "file_version":
		data, _, err := read(root, rel)
		if operation == "file_version" && errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return out, err
		}
		if err := inspectFile(&out, data, options); err != nil {
			return out, err
		}
		out.SHA256 = hash(data)
	case "list":
		if info, err := root.Lstat(rel); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return out, errors.New("listing requires an ordinary directory; symlinks are unavailable")
		}
		file, err := root.Open(rel)
		if err != nil {
			return out, err
		}
		defer file.Close()
		entries, err := file.ReadDir(257)
		if err != nil && !errors.Is(err, io.EOF) {
			return out, err
		}
		if len(entries) > 256 {
			entries = entries[:256]
			out.Truncated = true
		}
		out.Entries = []Entry{}
		for _, e := range entries {
			out.Entries = append(out.Entries, Entry{Name: e.Name(), Directory: e.IsDir(), Symlink: e.Type()&os.ModeSymlink != 0})
		}
	case "write", "edit", "edit_cell", "edit_document":
		mode := os.FileMode(0600)
		before, statErr := root.Lstat(rel)
		if errors.Is(statErr, os.ErrNotExist) {
			if expected != "" || operation != "write" {
				return out, errors.New("file no longer exists")
			}
		} else if statErr != nil {
			return out, statErr
		} else {
			data, info, err := read(root, rel)
			if err != nil {
				return out, err
			}
			if expected == "" || hash(data) != expected {
				return out, errors.New("existing file needs the exact SHA-256 from a fresh read; file was not changed")
			}
			original = data
			mode = info.Mode().Perm()
		}
		if operation == "write" {
			replacement = []byte(content)
		} else {
			replacement, out.Change, err = replaceFile(target, operation, original, options)
			if err != nil {
				return out, err
			}
		}
		out.Previous = expected
		token := make([]byte, 16)
		if _, err := rand.Read(token); err != nil {
			return out, err
		}
		temporary := filepath.Join(filepath.Dir(rel), ".noids-"+hex.EncodeToString(token))
		file, err := root.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return out, err
		}
		defer root.Remove(temporary)
		_, writeErr := file.Write(replacement)
		syncErr := file.Sync()
		closeErr := file.Close()
		if err = errors.Join(writeErr, syncErr, closeErr); err != nil {
			return out, err
		}
		if err = t.Check(); err != nil {
			return out, err
		}
		if err = ctx.Err(); err != nil {
			return out, err
		}
		out.SHA256 = hash(replacement)
		if observe.Prepared != nil {
			if err := observe.Prepared(target, expected, out.SHA256); err != nil {
				return out, err
			}
		}
		current, nowErr := root.Lstat(rel)
		if statErr == nil {
			data, _, err := read(root, rel)
			if err != nil || nowErr != nil || !os.SameFile(before, current) || hash(data) != expected {
				return out, errors.New("file changed before replacement; inspect again")
			}
		} else if !errors.Is(nowErr, os.ErrNotExist) {
			return out, errors.New("a file appeared at the create target; inspect again")
		}
		if err := t.Check(); err != nil {
			return out, err
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if statErr != nil {
			err = root.Link(temporary, rel)
		} else {
			err = root.Rename(temporary, rel)
		}
		if err != nil {
			return out, err
		}
		committed, _, err := read(root, rel)
		if err != nil || hash(committed) != out.SHA256 {
			return out, errors.New("replacement was dispatched but its current contents could not be verified; inspect before retrying")
		}
		out.Verified = true
	case "mkdir":
		if err = t.Check(); err != nil {
			return out, err
		}
		if err = root.Mkdir(rel, 0700); err != nil {
			return out, err
		}
	case "delete":
		if rel == "." {
			return out, errors.New("cannot delete an approved folder root; grant its parent explicitly")
		}
		for _, protected := range t.store.protected {
			if contains(target, protected) {
				return out, errors.New("cannot delete a folder containing Noids control records")
			}
		}
		info, err := root.Lstat(rel)
		if err != nil {
			return out, err
		}
		if info.IsDir() {
			if expected != "" {
				return out, errors.New("directory deletion accepts only an empty expected_sha256 and removes empty folders only")
			}
		} else {
			data, _, err := read(root, rel)
			if err != nil {
				return out, err
			}
			if expected == "" || hash(data) != expected {
				return out, errors.New("deletion needs the exact SHA-256 from a fresh read")
			}
			original = data
		}
		if err = t.Check(); err != nil {
			return out, err
		}
		if err = ctx.Err(); err != nil {
			return out, err
		}
		if err = root.Remove(rel); err != nil {
			return out, err
		}
	}
	if err = t.Check(); err != nil {
		return out, fmt.Errorf("permission changed while operation ran; inspect actual state before retrying: %w", err)
	}
	if observe.Committed != nil {
		switch {
		case replacement != nil:
			observe.Committed(target, original, replacement)
		case operation == "delete" && original != nil:
			observe.Committed(target, original, nil)
		}
	}
	return out, nil
}
