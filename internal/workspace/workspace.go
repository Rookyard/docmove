package workspace

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/Rookyard/docmove/internal/markdown"
)

func IsMarkdown(name string) bool {
	ext := filepath.Ext(name)
	return strings.EqualFold(ext, ".md") || strings.EqualFold(ext, ".markdown")
}

func SkipPath(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor"
}

func DocPath(name string) bool {
	return IsMarkdown(name) && LinkDocPath(name)
}

// Look at each component before using it, so even a symlink inside the root
// doesn't quietly turn a move into an edit of a different document.
func Inspect(root *os.Root, name string) (fs.FileInfo, error) {
	parts := strings.Split(name, "/")
	for i := range parts {
		p := strings.Join(parts[:i+1], "/")
		info, err := root.Lstat(filepath.FromSlash(p))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing symlink %q", p)
		}
		if i == len(parts)-1 {
			return info, nil
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%q is not a directory", p)
		}
	}
	return nil, nil
}

func CheckNew(root *os.Root, dest string) error {
	info, err := Inspect(root, dest)
	if err != nil {
		return err
	}
	if info != nil {
		return fmt.Errorf("destination %q already exists", dest)
	}
	return nil
}

func ReadDocs(root *os.Root) (map[string][]byte, error) {
	return readDocsMatching(root, DocPath)
}

func ReadLinkDocs(root *os.Root) (map[string][]byte, error) {
	return readDocsMatching(root, LinkDocPath)
}

func readDocsMatching(root *os.Root, match func(string) bool) (map[string][]byte, error) {
	files := make(map[string][]byte)
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if SkipPath(d.Name()) && d.IsDir() {
			return fs.SkipDir
		}
		if !d.Type().IsRegular() || !match(name) {
			return nil
		}
		info, err := Inspect(root, name)
		if err != nil {
			return err
		}
		if info == nil || !info.Mode().IsRegular() {
			return fmt.Errorf("%q changed while scanning", name)
		}
		data, err := root.ReadFile(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		files[name] = data
		return nil
	})
	return files, err
}

func LinkDocPath(name string) bool {
	if name == "." || !fs.ValidPath(name) || !filepath.IsLocal(filepath.FromSlash(name)) ||
		(!IsMarkdown(name) && !markdown.IsMDX(name)) || strings.ContainsAny(name, "\\:") || strings.ContainsFunc(name, unicode.IsControl) {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if SkipPath(part) {
			return false
		}
	}
	return true
}

func Unchanged(root *os.Root, name string, old []byte) (fs.FileMode, error) {
	info, err := Inspect(root, name)
	if err != nil {
		return 0, err
	}
	if info == nil || !info.Mode().IsRegular() {
		return 0, fmt.Errorf("%q changed since it was read; rerun docmove", name)
	}
	data, err := root.ReadFile(filepath.FromSlash(name))
	if err != nil {
		return 0, err
	}
	if !bytes.Equal(old, data) {
		return 0, fmt.Errorf("%q changed since it was read; rerun docmove", name)
	}
	return info.Mode().Perm(), nil
}

func Stage(root *os.Root, dir string, data []byte, mode fs.FileMode) (string, error) {
	var nameBytes [12]byte
	if _, err := rand.Read(nameBytes[:]); err != nil {
		return "", err
	}
	temp := filepath.Join(dir, ".docmove-"+hex.EncodeToString(nameBytes[:]))
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return "", err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(mode)
	}
	if err = errors.Join(err, f.Close()); err != nil {
		root.Remove(temp)
		return "", err
	}
	return temp, nil
}
