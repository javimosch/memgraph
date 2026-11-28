package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Files that people or memgraph keep are never written in place: a process
// that dies, or a full disk, would leave part of a file. They are written
// whole under another name, which then takes the real one.

// writeTemp writes data to a new file beside path. The name cannot be mistaken
// for a memory. The umask applies to perm, as for any new file.
func writeTemp(path string, data []byte, perm os.FileMode) (name string, err error) {
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	name = filepath.Join(filepath.Dir(path), ".tmp-"+hex.EncodeToString(random))
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

// followLinks returns the file that path leads to, which may not exist yet.
func followLinks(path string) (string, error) {
	for range 40 {
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return path, nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return path, nil
		}
		next, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(next) {
			// Relative to the real folder of the link, which may itself be linked.
			dir, err := filepath.EvalSymlinks(filepath.Dir(path))
			if err != nil {
				return "", err
			}
			next = filepath.Join(dir, next)
		}
		path = next
	}
	return "", fmt.Errorf("%s: too many levels of links", path)
}

// replaceFile gives path the content data in one step. A link stays a link, and
// the file it leads to is replaced. An existing file keeps its permissions, and
// a read-only one is left alone; perm is for a new file.
func replaceFile(path string, data []byte, perm os.FileMode) error {
	target, err := followLinks(path)
	if err != nil {
		return err
	}
	var keep os.FileMode
	switch info, err := os.Stat(target); {
	case err == nil:
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file, so it is left as it is", path)
		}
		if keep = info.Mode().Perm(); keep&0222 == 0 {
			return fmt.Errorf("%s is read-only, so it is left as it is", path)
		}
		perm = keep
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	name, err := writeTemp(target, data, perm)
	if err != nil {
		return err
	}
	if keep != 0 {
		err = os.Chmod(name, keep) // whatever the umask says
	}
	if err == nil {
		err = os.Rename(name, target)
	}
	if err != nil {
		_ = os.Remove(name)
	}
	return err
}

// createFile makes a new file that appears whole or not at all. It fails with
// fs.ErrExist when anything, a link included, is already at path.
func createFile(path string, data []byte, perm os.FileMode) error {
	name, err := writeTemp(path, data, perm)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(name) }()
	err = os.Link(name, path) // unlike a rename, never replaces
	if err == nil || errors.Is(err, fs.ErrExist) {
		return err
	}
	// Without hard links, a rename after a check is the nearest thing.
	if _, statErr := os.Lstat(path); statErr == nil {
		return &os.PathError{Op: "create", Path: path, Err: fs.ErrExist}
	}
	return os.Rename(name, path)
}
