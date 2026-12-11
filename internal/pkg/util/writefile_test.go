package util_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/opencontainers/selinux/go-selinux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/warewulf/warewulf/internal/pkg/util"
)

var (
	previous = []byte("previous\n")
	updated  = []byte("updated\n")
)

func Test_WriteFileAtomic(t *testing.T) {
	t.Run("new file is 0600 whatever the umask", func(t *testing.T) {
		oldMask := syscall.Umask(0o022)
		t.Cleanup(func() { syscall.Umask(oldMask) })
		dir := t.TempDir()
		path := filepath.Join(dir, "nodes.conf")

		require.NoError(t, util.WriteFileAtomic(path, updated))

		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
		assertContents(t, path, updated)
		assertNoTempFiles(t, dir)
	})

	t.Run("existing file is replaced and keeps its mode", func(t *testing.T) {
		dir := t.TempDir()
		path := writePrevious(t, dir, 0o640)
		before := statT(t, path)

		require.NoError(t, util.WriteFileAtomic(path, updated))

		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
		after := statT(t, path)
		assert.NotEqual(t, before.Ino, after.Ino, "file should be replaced, not rewritten in place")
		assert.Equal(t, before.Uid, after.Uid)
		assert.Equal(t, before.Gid, after.Gid)
		assertContents(t, path, updated)
		assertNoTempFiles(t, dir)
	})

	t.Run("existing file keeps a supplementary group", func(t *testing.T) {
		gid := supplementaryGroup(t)
		dir := t.TempDir()
		path := writePrevious(t, dir, 0o640)
		require.NoError(t, os.Chown(path, -1, gid))
		before := statT(t, path)

		require.NoError(t, util.WriteFileAtomic(path, updated))

		after := statT(t, path)
		assert.NotEqual(t, before.Ino, after.Ino)
		assert.Equal(t, uint32(gid), after.Gid)
		assertContents(t, path, updated)
	})

	t.Run("existing file keeps setgid with a supplementary group", func(t *testing.T) {
		// chown clears setgid on a group-executable file, so the owner must be
		// set before the mode.
		gid := supplementaryGroup(t)
		dir := t.TempDir()
		path := writePrevious(t, dir, 0o750)
		require.NoError(t, os.Chown(path, -1, gid))
		require.NoError(t, os.Chmod(path, 0o750|os.ModeSetgid))

		require.NoError(t, util.WriteFileAtomic(path, updated))

		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o750)|os.ModeSetgid, info.Mode()&(os.ModePerm|os.ModeSetgid))
		assert.Equal(t, uint32(gid), statT(t, path).Gid)
		assertContents(t, path, updated)
	})

	t.Run("existing file keeps its group in a setgid directory", func(t *testing.T) {
		// A new file in a setgid directory takes the directory's group, so
		// the temporary file must be given the old file's group.
		gid := supplementaryGroup(t)
		dir := t.TempDir()
		require.NoError(t, os.Chown(dir, -1, gid))
		require.NoError(t, os.Chmod(dir, os.ModeSetgid|0o775))
		path := writePrevious(t, dir, 0o640)
		require.NoError(t, os.Chown(path, -1, os.Getegid()))

		require.NoError(t, util.WriteFileAtomic(path, updated))

		assert.Equal(t, uint32(os.Getegid()), statT(t, path).Gid)
		assertContents(t, path, updated)
		assertNoTempFiles(t, dir)
	})

	t.Run("existing file keeps its SELinux label", func(t *testing.T) {
		if !selinux.GetEnabled() {
			t.Skip("SELinux is not enabled")
		}
		dir := t.TempDir()
		path := writePrevious(t, dir, 0o644)
		label, err := selinux.FileLabel(path)
		require.NoError(t, err)

		require.NoError(t, util.WriteFileAtomic(path, updated))

		after, err := selinux.FileLabel(path)
		require.NoError(t, err)
		assert.Equal(t, label, after)
	})

	t.Run("symlink is kept and its target is replaced", func(t *testing.T) {
		dir := t.TempDir()
		realDir := filepath.Join(dir, "real")
		require.NoError(t, os.Mkdir(realDir, 0o755))
		realPath := writePrevious(t, realDir, 0o600)
		before := statT(t, realPath)
		link := filepath.Join(dir, "nodes.conf")
		require.NoError(t, os.Symlink(realPath, link))

		require.NoError(t, util.WriteFileAtomic(link, updated))

		assertSymlink(t, link, realPath)
		after := statT(t, realPath)
		assert.NotEqual(t, before.Ino, after.Ino)
		assertContents(t, realPath, updated)
		assertNoTempFiles(t, realDir)
	})

	t.Run("symlink to a missing file is an error", func(t *testing.T) {
		dir := t.TempDir()
		missing := filepath.Join(dir, "missing", "nodes.conf")
		link := filepath.Join(dir, "nodes.conf")
		require.NoError(t, os.Symlink(missing, link))

		assert.Error(t, util.WriteFileAtomic(link, updated))

		assertSymlink(t, link, missing)
		assertNoTempFiles(t, dir)
	})

	t.Run("failed rename leaves the target and no temporary file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "nodes.conf")
		require.NoError(t, os.Mkdir(path, 0o755))

		assert.Error(t, util.WriteFileAtomic(path, updated))

		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.True(t, info.IsDir())
		assertNoTempFiles(t, dir)
	})

	t.Run("unwritable directory leaves the previous file", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can write to a read-only directory")
		}
		dir := t.TempDir()
		path := writePrevious(t, dir, 0o644)
		require.NoError(t, os.Chmod(dir, 0o555))
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

		assert.Error(t, util.WriteFileAtomic(path, updated))

		assertContents(t, path, previous)
		assertNoTempFiles(t, dir)
	})
}

func writePrevious(t *testing.T, dir string, mode os.FileMode) string {
	path := filepath.Join(dir, "nodes.conf")
	require.NoError(t, os.WriteFile(path, previous, mode))
	require.NoError(t, os.Chmod(path, mode))
	return path
}

func supplementaryGroup(t *testing.T) int {
	groups, err := os.Getgroups()
	require.NoError(t, err)
	for _, gid := range groups {
		if gid != os.Getegid() {
			return gid
		}
	}
	t.Skip("no supplementary group to test with")
	return -1
}

func statT(t *testing.T, path string) *syscall.Stat_t {
	info, err := os.Stat(path)
	require.NoError(t, err)
	st, ok := info.Sys().(*syscall.Stat_t)
	require.True(t, ok)
	return st
}

func assertContents(t *testing.T, path string, want []byte) {
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func assertSymlink(t *testing.T, link, want string) {
	got, err := os.Readlink(link)
	require.NoError(t, err, "%s should still be a symlink", link)
	assert.Equal(t, want, got)
}

func assertNoTempFiles(t *testing.T, dir string) {
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, entry := range entries {
		assert.NotRegexp(t, `^\.nodes\.conf\.`, entry.Name(), "temporary file left behind")
	}
}
