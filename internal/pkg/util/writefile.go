package util

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/opencontainers/selinux/go-selinux"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

const accessWrite = 0x2 // W_OK

// WriteFileAtomic replaces the contents of path with data so that readers see
// either the previous contents or the new contents, never a partial file. The
// data is written to a temporary file in the same directory, synced, and
// renamed over path, and the directory is synced after the rename.
//
// If path is a symlink, the file it points to is replaced and the symlink is
// kept; a symlink to a missing file is an error. An existing file keeps its
// permissions, owner, group, and SELinux label; a new file is created with mode
// 0600.
func WriteFileAtomic(path string, data []byte) (err error) {
	target, err := resolveTarget(path)
	if err != nil {
		return err
	}

	exists := false
	var mode os.FileMode
	uid, gid := -1, -1
	label := ""
	if info, statErr := os.Stat(target); statErr == nil {
		exists = true
		mode = info.Mode().Perm()
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			uid, gid = int(st.Uid), int(st.Gid)
		}
		if selinux.GetEnabled() {
			if label, err = selinux.FileLabel(target); err != nil {
				wwlog.Warn("unable to read SELinux label of %s: %s", target, err)
				label = ""
			}
		}
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return statErr
	}

	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(target)+".*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if exists {
		if err = tmp.Chmod(mode); err != nil {
			_ = tmp.Close()
			return err
		}
		if uid >= 0 && (uid != os.Geteuid() || gid != os.Getegid()) {
			if err = tmp.Chown(uid, gid); err != nil {
				_ = tmp.Close()
				return fmt.Errorf("unable to preserve ownership of %s: %w", target, err)
			}
		}
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if label != "" {
		if labelErr := selinux.SetFileLabel(tmpName, label); labelErr != nil {
			wwlog.Warn("unable to preserve SELinux label of %s: %s", target, labelErr)
		}
	}
	if err = os.Rename(tmpName, target); err != nil {
		return err
	}
	return syncDir(dir)
}

// CanWriteFileAtomic reports whether WriteFileAtomic can be expected to
// replace path: the directory that holds the file must be writable and, when
// the file exists, it must be writable and, for a caller other than root,
// owned by the caller.
func CanWriteFileAtomic(path string) bool {
	target, err := resolveTarget(path)
	if err != nil {
		return false
	}
	if syscall.Access(filepath.Dir(target), accessWrite) != nil {
		return false
	}
	info, err := os.Stat(target)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	} else if err != nil {
		return false
	}
	if syscall.Access(target, accessWrite) != nil {
		return false
	}
	if os.Geteuid() == 0 {
		return true
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid()
}

// resolveTarget returns the file that path refers to, following symlinks. A
// path that does not exist is returned as is; a symlink to a missing file is
// an error.
func resolveTarget(path string) (string, error) {
	target, err := filepath.EvalSymlinks(path)
	if err == nil {
		return target, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if info, lerr := os.Lstat(path); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%s is a symlink to a missing file", path)
	}
	return path, nil
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	if err := d.Sync(); err != nil {
		_ = d.Close()
		return err
	}
	return d.Close()
}
