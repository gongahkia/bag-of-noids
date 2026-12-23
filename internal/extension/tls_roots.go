package extension

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/gongahkia/bag-of-noids/internal/names"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// macOS TLS clients verify certificates through the system trust daemon,
// which a sandboxed tool cannot reach, and /etc/ssl/cert.pem lags the system
// store. Network tools therefore get the system roots, plus roots an
// administrator added, as one PEM file refreshed daily.
var systemRootKeychains = []string{
	"/System/Library/Keychains/SystemRootCertificates.keychain",
	"/Library/Keychains/System.keychain",
}

func systemRootsFile() (string, error) {
	if runtime.GOOS != "darwin" {
		return "", nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	directory := filepath.Join(cache, names.Data(cache), "extension-tls")
	path := filepath.Join(directory, "roots.pem")
	if info, err := os.Stat(path); err == nil && info.Size() > 0 && time.Since(info.ModTime()) < 24*time.Hour {
		return filepath.EvalSymlinks(path)
	}
	var bundle bytes.Buffer
	for _, keychain := range systemRootKeychains {
		output, err := exec.Command("/usr/bin/security", "find-certificate", "-a", "-p", keychain).Output()
		if err == nil {
			bundle.Write(output)
		}
	}
	if !bytes.Contains(bundle.Bytes(), []byte("BEGIN CERTIFICATE")) {
		return "", errors.New("could not read the system root certificates")
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", err
	}
	temporary, err := os.CreateTemp(directory, ".roots-*.pem")
	if err != nil {
		return "", err
	}
	defer os.Remove(temporary.Name())
	if _, err := temporary.Write(bundle.Bytes()); err != nil {
		temporary.Close()
		return "", err
	}
	if err := temporary.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(temporary.Name(), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(temporary.Name(), path); err != nil {
		return "", fmt.Errorf("save system root certificates: %w", err)
	}
	return filepath.EvalSymlinks(path)
}
