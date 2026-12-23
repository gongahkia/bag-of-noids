package workchange

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gongahkia/bag-of-noids/internal/hostproc"
	"github.com/gongahkia/bag-of-noids/internal/workspace"
)

// Read distinguishes verified absence from a file we could not capture.
func Read(root workspace.Root, path string) ([]byte, bool) {
	limit := Limit(path)
	if limit == 0 {
		return nil, false
	}
	data, err := root.ReadRegularFile(path, limit)
	if errors.Is(err, os.ErrNotExist) {
		return nil, true
	}
	return data, err == nil
}

// Snapshot contains only private checkout files enumerated by Git. An omitted
// path remains present in the map so it can never look like a new file.
type Snapshot map[string]file
type file struct {
	bytes    []byte
	verified bool
}

func Checkout(ctx context.Context, root workspace.Root) Snapshot {
	return checkout(ctx, root, "")
}

func checkout(ctx context.Context, root workspace.Root, gitDir string) Snapshot {
	args := []string{"ls-files", "-z", "--cached", "--others", "--exclude-standard"}
	if gitDir != "" {
		args = append([]string{"--git-dir=" + gitDir}, args...)
	}
	cmd := hostproc.CommandContext(ctx, "git", args...)
	cmd.Dir = root.Path()
	stdout, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	const maxNames = 512 << 10
	data, err := io.ReadAll(io.LimitReader(stdout, maxNames+1))
	if len(data) > maxNames {
		_ = stdout.Close()
	}
	if waitErr := cmd.Wait(); err != nil || waitErr != nil || len(data) > maxNames {
		return nil
	}
	snapshot := make(Snapshot)
	const maxScan = 4 << 20
	readBytes := 0
	for _, path := range strings.Split(string(data), "\x00") {
		if path == "" {
			continue
		}
		if len(snapshot) >= 8192 {
			return nil
		}
		if _, seen := snapshot[path]; seen {
			continue
		}
		if readBytes >= maxScan || filepath.ToSlash(filepath.Clean(path)) != path {
			snapshot[path] = file{}
			continue
		}
		if Limit(path) == 0 {
			continue
		}
		item := checkoutFile(root, path)
		readBytes += len(item.bytes)
		snapshot[path] = item
	}
	return snapshot
}

func Paths(root workspace.Root, paths []string) Snapshot {
	result := make(Snapshot, len(paths))
	for _, path := range paths {
		result[path] = checkoutFile(root, path)
	}
	return result
}

func checkoutFile(root workspace.Root, path string) file {
	relative := filepath.FromSlash(path)
	resolved, err := root.ResolveFile(relative)
	if err != nil || resolved != filepath.Join(root.Path(), relative) {
		return file{}
	}
	contents, ok := Read(root, relative)
	return file{contents, ok}
}

func Compare(before, after Snapshot, secret string) ([]Change, bool) {
	if before == nil || after == nil {
		return nil, true
	}
	keys := make([]string, 0, len(before)+len(after))
	for path := range before {
		keys = append(keys, path)
	}
	for path := range after {
		if _, seen := before[path]; !seen {
			keys = append(keys, path)
		}
	}
	slices.Sort(keys)
	var changes []Change
	omitted := false
	captured := 0
	for _, path := range keys {
		a, seenA := before[path]
		b, seenB := after[path]
		if (seenA && !a.verified) || (seenB && !b.verified) {
			omitted = true
			continue
		}
		if bytes.Equal(a.bytes, b.bytes) && (a.bytes == nil) == (b.bytes == nil) {
			continue
		}
		size := len(a.bytes) + len(b.bytes)
		change, ok := Verified(path, a.bytes, b.bytes)
		if !ok || len(changes) >= 24 || captured+size > 512<<10 || secret != "" && (bytes.Contains(a.bytes, []byte(secret)) || bytes.Contains(b.bytes, []byte(secret))) {
			omitted = true
			continue
		}
		captured += size
		changes = append(changes, change)
	}
	// move-like pairs appear as removal followed by insertion across the resources
	slices.SortStableFunc(changes, func(a, b Change) int {
		if (a.After == nil) == (b.After == nil) {
			return 0
		}
		if a.After == nil {
			return -1
		}
		return 1
	})
	return changes, omitted
}

func FromRoot(ctx context.Context, path, gitDir string) Snapshot {
	root, err := workspace.Open(path)
	if err != nil {
		return nil
	}
	return checkout(ctx, root, gitDir)
}
