package fileaccess

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMoveRenamesWithoutReplacingAnything(t *testing.T) {
	s, folder := fixture(t)
	v := task(t, s, "once")
	big := make([]byte, MaxBytes+10)
	write := func(name string, data []byte) string {
		path := filepath.Join(folder, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	move := func(from, to string) error {
		result, err := v.ExecuteFile(t.Context(), "move", from, "", "", "", "tidy", FileOptions{Destination: to}, MutationObservation{})
		if err == nil && (result.Path != from || result.NewPath != to) {
			t.Fatal("wrong receipt", result)
		}
		return err
	}
	photo, taken := write("IMG_1.jpg", big), write("taken.txt", []byte("keep"))
	if err := move(photo, taken); err == nil {
		t.Fatal("a move replaced another file")
	}
	if data, _ := os.ReadFile(taken); string(data) != "keep" {
		t.Fatal("the other file changed")
	}
	if err := move(photo, filepath.Join(folder, "Trips", "osaka.jpg")); err == nil {
		t.Fatal("moved into a folder that does not exist")
	}
	if err := os.Mkdir(filepath.Join(folder, "Trips"), 0700); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(folder, "Trips", "osaka.jpg")
	if err := move(photo, moved); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(moved); err != nil || info.Size() != int64(len(big)) {
		t.Fatal("the file did not arrive whole", err)
	}
	if err := move(taken, filepath.Join(folder, "Taken.txt")); err != nil {
		t.Fatal("changing capitals was refused", err)
	}
	if err := move(filepath.Join(folder, "Trips"), filepath.Join(folder, "Travel")); err != nil {
		t.Fatal("a folder could not be renamed", err)
	}
	if err := move(folder, folder+"-elsewhere"); err == nil {
		t.Fatal("the approved folder itself moved")
	}
}

func TestMoveNeedsBothFoldersAndStaysOutOfPrivateRecords(t *testing.T) {
	s, folder := fixture(t)
	other, _ := filepath.EvalSymlinks(t.TempDir())
	if err := os.WriteFile(filepath.Join(folder, "a.txt"), []byte("a"), 0600); err != nil {
		t.Fatal(err)
	}
	options := func(to string) FileOptions { return FileOptions{Destination: to} }
	v := task(t, s, "once")
	if _, err := v.ExecuteFile(t.Context(), "move", filepath.Join(folder, "a.txt"), "", "", "", "", options(filepath.Join(s.directory, "a.txt")), MutationObservation{}); err == nil {
		t.Fatal("moved into the control records")
	}
	if _, err := v.ExecuteFile(t.Context(), "move", filepath.Join(folder, "a.txt"), "", "", "", "", options(filepath.Join(other, "b.txt")), MutationObservation{}); err != nil {
		t.Fatal(err)
	}
	if len(v.grants) != 2 {
		t.Fatal("the second folder was not reviewed", v.grants)
	}
	if err := os.Symlink(filepath.Join(other, "b.txt"), filepath.Join(folder, "link")); err != nil {
		t.Skip(err)
	}
	if _, err := v.ExecuteFile(t.Context(), "move", filepath.Join(folder, "link"), "", "", "", "", options(filepath.Join(folder, "c")), MutationObservation{}); err == nil {
		t.Fatal("a link was moved")
	}
	readonly, _ := NewTask(s, true, nil)
	if _, err := readonly.ExecuteFile(t.Context(), "move", filepath.Join(other, "b.txt"), "", "", "", "", options(filepath.Join(other, "d.txt")), MutationObservation{}); err == nil {
		t.Fatal("a read-only task moved a file")
	}
}
