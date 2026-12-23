// Package names decides which folder and variable names the app uses. It was
// called Hot Cross Buns before it was Bag of Noids. Saved work holds absolute
// paths and digests of them, so a folder made under the old name stays where it
// is and stays in use. docs/RENAME.md lists what else keeps the old name.
package names

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	current = "bag-of-noids"
	former  = "hot-cross-buns"
)

// Data names the app's folder below a state, configuration or data root.
func Data(root string) string {
	if isFolder(filepath.Join(root, former)) {
		return former
	}
	return current
}

// App names the folder below a system's own application folder.
func App(root string) string {
	const title, formerTitle = "Bag of Noids", "Hot Cross Buns"
	if isFolder(filepath.Join(root, formerTitle)) {
		return formerTitle
	}
	return title
}

// Project names the folder a project keeps its own settings in.
func Project(root string) string {
	if !isFolder(filepath.Join(root, "."+current)) && isFolder(filepath.Join(root, "."+former)) {
		return "." + former
	}
	return "." + current
}

// ProjectFile is the project-relative, slash-separated path of a settings file.
func ProjectFile(root, name string) string { return Project(root) + "/" + name }

// Runs is the folder beside a project that holds its coding checkouts. Work
// paused before the rename has its checkout in the old one.
func Runs(repository string) string {
	if old := repository + "-" + former + "-runs"; isFolder(old) {
		return old
	}
	return repository + "-" + current + "-runs"
}

// InProject reports whether a clean slash-separated path is a project's
// settings folder or lies in it, under either name.
func InProject(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return first == "."+current || first == "."+former
}

// IgnoreFiles are the names of the file listing paths to leave out of a snapshot.
func IgnoreFiles() []string { return []string{"." + current + "ignore", "." + former + "ignore"} }

// AdoptEnvironment copies settings made under the former prefix, for example by
// an installed background service, unless the current one is set.
func AdoptEnvironment() {
	const old, prefix = "HOT_CROSS_BUNS_", "BAG_OF_NOIDS_"
	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		if name, found := strings.CutPrefix(key, old); found {
			if _, set := os.LookupEnv(prefix + name); !set {
				_ = os.Setenv(prefix+name, value)
			}
		}
	}
}

func isFolder(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}
