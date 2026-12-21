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

// WriteFileAtomic replaces the contents of path with data so that readers see
// either the previous contents or the new contents, never a partial file. The
// data is written to a temporary file in the same directory, synced, and
// renamed over path, and the directory is synced after the rename. Once path
// has been replaced, a failure to sync the directory is logged, not returned.
//
// If path is a symlink, the file it points to is replaced and the symlink is
// kept; a symlink to a missing file is an error. An existing file keeps its
// permissions (including setuid, setgid, and sticky), owner, group, and SELinux
// label; a new file is created with mode 0600.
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
		mode = info.Mode() & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			uid, gid = int(st.Uid), int(st.Gid)
		}
		if selinux.GetEnabled() {
			var labelErr error
			if label, labelErr = selinux.FileLabel(target); labelErr != nil {
				wwlog.Warn("unable to read SELinux label of %s: %s", target, labelErr)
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
		// Set the owner before the mode: a chown clears the setuid and setgid
		// bits.
		if err = tmp.Chown(uid, gid); err != nil {
			_ = tmp.Close()
			return fmt.Errorf("unable to preserve ownership of %s: %w", target, err)
		}
		if err = tmp.Chmod(mode); err != nil {
			_ = tmp.Close()
			return err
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
	// The file has been replaced, so a failure to sync the directory is not a
	// failure to write it: the change might not survive a power loss.
	if syncErr := syncDir(dir); syncErr != nil {
		wwlog.Warn("%s was replaced, but syncing %s failed: %s", target, dir, syncErr)
	}
	return nil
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
