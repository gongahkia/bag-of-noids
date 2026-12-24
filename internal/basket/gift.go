package basket

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxGift      = 9 << 10 // packed; a letter encodes it three times over
	maxGiftFiles = 64
	maxGiftSize  = 512 << 10 // unpacked
)

// GiftFile is one file of a plugin.
type GiftFile struct {
	Path string `json:"path"`
	Run  bool   `json:"run,omitempty"`
	Data []byte `json:"data"`
}

// PackPlugin packs a plugin's own files, and nothing it has saved.
func PackPlugin(root string) ([]byte, error) {
	var files []GiftFile
	total := 0
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("this plugin holds a link, which cannot be sent")
		}
		total += int(min(info.Size(), maxGiftSize+1))
		if len(files) >= maxGiftFiles || total > maxGiftSize {
			return errGiftSize
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, GiftFile{Path: filepath.ToSlash(relative), Run: info.Mode()&0o100 != 0, Data: data})
		return nil
	})
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(files)
	if err != nil {
		return nil, err
	}
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	if _, err := writer.Write(raw); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if packed.Len() > maxGift {
		return nil, errGiftSize
	}
	return packed.Bytes(), nil
}

var errGiftSize = errors.New("this plugin is too large to send to a friend's bag")

func openGift(packed []byte) ([]GiftFile, error) {
	bad := errors.New("this plugin arrived damaged")
	if len(packed) == 0 || len(packed) > maxGift {
		return nil, bad
	}
	reader, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, bad
	}
	raw, err := io.ReadAll(io.LimitReader(reader, 2*maxGiftSize+1))
	var files []GiftFile
	if err != nil || len(raw) > 2*maxGiftSize || json.Unmarshal(raw, &files) != nil || len(files) == 0 || len(files) > maxGiftFiles {
		return nil, bad
	}
	for _, file := range files {
		if !filepath.IsLocal(filepath.FromSlash(file.Path)) || file.Path != filepath.ToSlash(filepath.Clean(file.Path)) || !cleanText(file.Path, 200) || strings.ContainsAny(file.Path, "\\\n\t") {
			return nil, bad
		}
	}
	return files, nil
}

// UnpackPlugin writes a friend's plugin into an empty folder, to be checked
// like any other before it can be added. It runs nothing.
func UnpackPlugin(packed []byte, directory string) error {
	files, err := openGift(packed)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, file := range files {
		path := filepath.FromSlash(file.Path)
		if err := root.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		mode := os.FileMode(0o600)
		if file.Run {
			mode = 0o700
		}
		target, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return err
		}
		_, err = target.Write(file.Data)
		if err := errors.Join(err, target.Close()); err != nil {
			return err
		}
	}
	return nil
}
