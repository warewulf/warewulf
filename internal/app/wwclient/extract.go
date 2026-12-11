package wwclient

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/cavaliergopher/cpio"

	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// extractOverlay extracts a gzip-compressed cpio archive read from r into dir,
// which should be empty. Every file operation goes through an os.Root for dir,
// so neither a member name nor a symbolic link that the archive creates can
// place anything outside dir, whatever cpio the node has. The archive is
// rejected if a member name is absolute or leads outside dir.
//
// Regular files, directories, symbolic links, and hard links are extracted
// with their mode, owner, and modification time. Device nodes, FIFOs, and
// sockets are skipped with a warning.
func extractOverlay(r io.Reader, dir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("failed to decompress overlay: %w", err)
	}
	defer func() { _ = gz.Close() }()

	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	x := extractor{root: root, links: map[[2]int64]string{}}
	reader := cpio.NewReader(gz)
	for {
		hdr, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to read overlay: %w", err)
		}
		if err := x.extract(hdr, reader); err != nil {
			return err
		}
	}
	return x.finishDirs()
}

type extractor struct {
	root *os.Root
	// links maps a hard-linked file's device and inode to the first name it
	// was extracted as.
	links map[[2]int64]string
	// dirs holds directories whose mode and modification time are set once
	// everything inside them has been extracted.
	dirs []*cpio.Header
}

// memberName returns the cleaned, relative form of an archive member name. It
// returns "." for the archive's root directory, and an error for a name that
// is absolute or leads outside the archive's root.
func memberName(name string) (string, error) {
	if filepath.IsAbs(name) {
		return "", fmt.Errorf("overlay member has an absolute path: %q", name)
	}
	clean := filepath.Clean(name)
	if clean == "." {
		return clean, nil
	}
	if !filepath.IsLocal(clean) {
		return "", fmt.Errorf("overlay member leads outside the overlay: %q", name)
	}
	return clean, nil
}

// osMode converts a cpio mode's permission, setuid, setgid, and sticky bits
// to an os.FileMode.
func osMode(mode cpio.FileMode) os.FileMode {
	m := os.FileMode(mode & cpio.ModePerm)
	if mode&cpio.ModeSetuid != 0 {
		m |= os.ModeSetuid
	}
	if mode&cpio.ModeSetgid != 0 {
		m |= os.ModeSetgid
	}
	if mode&cpio.ModeSticky != 0 {
		m |= os.ModeSticky
	}
	return m
}

func (x *extractor) extract(hdr *cpio.Header, data io.Reader) error {
	name, err := memberName(hdr.Name)
	if err != nil {
		return err
	}
	if name == "." {
		return nil
	}
	if dir := filepath.Dir(name); dir != "." {
		if err := x.root.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("failed to create directory for %s: %w", name, err)
		}
	}

	switch hdr.Mode & cpio.ModeType {
	case cpio.TypeDir:
		if err := x.root.Mkdir(name, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("failed to create directory %s: %w", name, err)
		}
		if info, err := x.root.Lstat(name); err != nil {
			return err
		} else if !info.IsDir() {
			return fmt.Errorf("failed to create directory %s: not a directory", name)
		}
		h := *hdr
		h.Name = name
		x.dirs = append(x.dirs, &h)
		return nil

	case cpio.TypeSymlink:
		if err := x.replace(name); err != nil {
			return err
		}
		if err := x.root.Symlink(hdr.Linkname, name); err != nil {
			return fmt.Errorf("failed to create symlink %s: %w", name, err)
		}
		x.chown(name, hdr, true)
		return nil

	case cpio.TypeReg:
		return x.extractFile(name, hdr, data)

	default:
		wwlog.Warn("skipping special file in overlay: %s", name)
		return nil
	}
}

// extractFile extracts a regular file. Members of a hard-link set share an
// inode number; GNU cpio stores the data with the set's last member, so each
// member is linked to the first one extracted, and any member with data
// writes it to the shared file.
func (x *extractor) extractFile(name string, hdr *cpio.Header, data io.Reader) error {
	if err := x.replace(name); err != nil {
		return err
	}
	key := [2]int64{int64(hdr.DeviceID), hdr.Inode}
	first, linked := "", false
	if hdr.Links > 1 {
		first, linked = x.links[key]
	}
	if linked {
		if err := x.root.Link(first, name); err != nil {
			return fmt.Errorf("failed to link %s to %s: %w", name, first, err)
		}
		if hdr.Size == 0 {
			return nil
		}
	} else if hdr.Links > 1 {
		x.links[key] = name
	}

	flag := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if linked {
		flag = os.O_WRONLY | os.O_TRUNC
	}
	f, err := x.root.OpenFile(name, flag, 0o600)
	if err != nil {
		return fmt.Errorf("failed to create %s: %w", name, err)
	}
	_, err = io.Copy(f, data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("failed to write %s: %w", name, err)
	}
	x.chown(name, hdr, false)
	if err := x.root.Chmod(name, osMode(hdr.Mode)); err != nil {
		return fmt.Errorf("failed to set mode of %s: %w", name, err)
	}
	x.chtimes(name, hdr.ModTime)
	return nil
}

// replace removes an existing non-directory at name, so that a later member
// replaces an earlier one of the same name.
func (x *extractor) replace(name string) error {
	info, err := x.root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("overlay member %s would replace a directory", name)
	}
	return x.root.Remove(name)
}

func (x *extractor) chown(name string, hdr *cpio.Header, symlink bool) {
	chown := x.root.Chown
	if symlink {
		chown = x.root.Lchown
	}
	if err := chown(name, hdr.Uid, hdr.Guid); err != nil {
		wwlog.Warn("failed to set owner of %s: %s", name, err)
	}
}

func (x *extractor) chtimes(name string, mtime time.Time) {
	if err := x.root.Chtimes(name, mtime, mtime); err != nil {
		wwlog.Warn("failed to set modification time of %s: %s", name, err)
	}
}

// finishDirs sets each directory's owner, mode, and modification time, deepest
// first, after everything inside them has been extracted.
func (x *extractor) finishDirs() error {
	slices.SortStableFunc(x.dirs, func(a, b *cpio.Header) int {
		return strings.Count(b.Name, "/") - strings.Count(a.Name, "/")
	})
	for _, hdr := range x.dirs {
		x.chown(hdr.Name, hdr, false)
		if err := x.root.Chmod(hdr.Name, osMode(hdr.Mode)); err != nil {
			return fmt.Errorf("failed to set mode of %s: %w", hdr.Name, err)
		}
		x.chtimes(hdr.Name, hdr.ModTime)
	}
	return nil
}
