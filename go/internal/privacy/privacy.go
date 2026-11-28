// Package privacy keeps personal data private on disk (privacy.py):
// directories get mode 700, files mode 600. On Windows the helpers do
// not change modes, like the Python version.
package privacy

import (
	"os"
	"path/filepath"
	"runtime"
)

// Modes for private directories and files.
const (
	PrivateDir  os.FileMode = 0o700
	PrivateFile os.FileMode = 0o600
)

func posix() bool { return runtime.GOOS != "windows" }

// EnsurePrivateDir creates path (and parents) and makes it owner-only.
func EnsurePrivateDir(path string) error {
	if err := os.MkdirAll(path, 0o777); err != nil {
		return err
	}
	if posix() {
		return os.Chmod(path, PrivateDir)
	}
	return nil
}

// MakePrivate chmods an existing regular file to 600 (missing: ignored).
func MakePrivate(path string) error {
	if !posix() {
		return nil
	}
	if fi, err := os.Stat(path); err == nil && fi.Mode().IsRegular() {
		return os.Chmod(path, PrivateFile)
	}
	return nil
}

// TightenDir makes every regular file directly in path private and
// returns how many were changed.
func TightenDir(path string) (int, error) {
	if !posix() {
		return 0, nil
	}
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
		return 0, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, e := range entries {
		p := filepath.Join(path, e.Name())
		fi, err := os.Stat(p)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		if fi.Mode().Perm() != PrivateFile {
			if err := os.Chmod(p, PrivateFile); err != nil {
				return changed, err
			}
			changed++
		}
	}
	return changed, nil
}

// WritePrivateText atomically writes text with mode 600 from the start
// (via "<name>.tmp" and a rename).
func WritePrivateText(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, PrivateFile)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// IsReadableByOthers reports whether group or others may read path.
func IsReadableByOthers(path string) bool {
	if !posix() {
		return false
	}
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	return fi.Mode().Perm()&0o077 != 0
}
