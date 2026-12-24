package wwclient

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseWWIDFromCmdline(t *testing.T) {
	tests := []struct {
		cmdline     string
		expected    string
		expectError bool
	}{
		{"wwid=123", "123", false},
		{"foo wwid=abc bar", "abc", false},
		{"wwid=", "", true},
		{"foo bar", "", true},
		{"wwid=123 wwid=456", "123", false}, // it takes the first one
	}

	for _, tt := range tests {
		t.Run(tt.cmdline, func(t *testing.T) {
			actual, err := parseWWIDFromCmdline(tt.cmdline)
			if (err != nil) != tt.expectError {
				t.Errorf("parseWWIDFromCmdline(%q) error = %v; expectError %v", tt.cmdline, err, tt.expectError)
				return
			}
			if actual != tt.expected {
				t.Errorf("parseWWIDFromCmdline(%q) = %q; expected %q", tt.cmdline, actual, tt.expected)
			}
		})
	}
}

func TestWWIDFlag(t *testing.T) {
	savedWWID, savedConf := wwid, WarewulfConfArg
	defer func() { wwid, WarewulfConfArg = savedWWID, savedConf }()

	if err := rootCmd.PersistentFlags().Set("wwid", "00:11:22:33:44:55"); err != nil {
		t.Fatal(err)
	}
	if wwid != "00:11:22:33:44:55" {
		t.Errorf("--wwid set wwid = %q", wwid)
	}
	if WarewulfConfArg != savedConf {
		t.Errorf("--wwid changed WarewulfConfArg to %q", WarewulfConfArg)
	}
}

func TestWaitNext(t *testing.T) {
	hup := make(chan struct{}, 1)
	exit := make(chan bool, 1)

	// A SIGHUP that arrived during an update is not lost.
	hup <- struct{}{}
	start := time.Now()
	if waitNext(time.Hour, hup, exit) {
		t.Error("waitNext reported exit for a SIGHUP")
	}
	if time.Since(start) > time.Second {
		t.Error("a pending SIGHUP did not end the wait")
	}

	exit <- true
	if !waitNext(time.Hour, hup, exit) {
		t.Error("waitNext did not report exit")
	}

	start = time.Now()
	if waitNext(10*time.Millisecond, hup, exit) {
		t.Error("waitNext reported exit for the timer")
	}
	if time.Since(start) < 10*time.Millisecond {
		t.Error("waitNext returned before the timer")
	}
}

func TestCopyFileKeepsSetuid(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	if err := os.WriteFile(src, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(src, os.ModeSetuid|0o755); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSetuid == 0 {
		t.Skip("cannot set the setuid bit in the test directory")
	}

	if err := copyFile(src, dst, info); err != nil {
		t.Fatal(err)
	}
	got, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode() != os.ModeSetuid|0o755 {
		t.Errorf("copied mode is %v, want %v", got.Mode(), os.ModeSetuid|0o755)
	}
}

func writeFileTime(t *testing.T, name, content string, mode os.FileMode, mtime time.Time) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(name), 0o755))
	require.NoError(t, os.WriteFile(name, []byte(content), mode))
	require.NoError(t, os.Chmod(name, mode))
	require.NoError(t, os.Chtimes(name, mtime, mtime))
}

func TestFileChanged(t *testing.T) {
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := old.Add(time.Hour)
	tests := map[string]struct {
		dest    *string
		destMod os.FileMode
		destT   time.Time
		changed bool
	}{
		"missing destination":                    {dest: nil, changed: true},
		"identical":                              {dest: ptr("hello\n"), destMod: 0o644, destT: newer, changed: false},
		"same contents, different time":          {dest: ptr("hello\n"), destMod: 0o644, destT: old, changed: true},
		"same size and time, different contents": {dest: ptr("HELLO\n"), destMod: 0o644, destT: newer, changed: false},
		"different size":                         {dest: ptr("hello world\n"), destMod: 0o644, destT: newer, changed: true},
		"different mode":                         {dest: ptr("hello\n"), destMod: 0o600, destT: newer, changed: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "src")
			dest := filepath.Join(dir, "dest")
			writeFileTime(t, src, "hello\n", 0o644, newer)
			if tt.dest != nil {
				writeFileTime(t, dest, *tt.dest, tt.destMod, tt.destT)
			}
			changed, err := fileChanged(src, dest)
			require.NoError(t, err)
			assert.Equal(t, tt.changed, changed)
		})
	}
}

func inode(t *testing.T, name string) uint64 {
	t.Helper()
	info, err := os.Lstat(name)
	require.NoError(t, err)
	return info.Sys().(*syscall.Stat_t).Ino
}

func TestAtomicApplyOverlay(t *testing.T) {
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := old.Add(time.Hour)
	src := t.TempDir()
	dest := t.TempDir()

	// The node has the files from an earlier fetch of the overlay.
	writeFileTime(t, filepath.Join(dest, "etc/same.conf"), "same\n", 0o644, old)
	writeFileTime(t, filepath.Join(dest, "etc/changed.conf"), "before\n", 0o644, old)
	require.NoError(t, os.Symlink("/etc/same.conf", filepath.Join(dest, "etc/same-link")))
	require.NoError(t, os.Symlink("/etc/old-target", filepath.Join(dest, "etc/moved-link")))

	writeFileTime(t, filepath.Join(src, "etc/same.conf"), "same\n", 0o644, old)
	writeFileTime(t, filepath.Join(src, "etc/changed.conf"), "after\n", 0o644, newer)
	require.NoError(t, os.Symlink("/etc/same.conf", filepath.Join(src, "etc/same-link")))
	require.NoError(t, os.Symlink("/etc/new-target", filepath.Join(src, "etc/moved-link")))

	sameIno := inode(t, filepath.Join(dest, "etc/same.conf"))
	changedIno := inode(t, filepath.Join(dest, "etc/changed.conf"))
	sameLinkIno := inode(t, filepath.Join(dest, "etc/same-link"))
	movedLinkIno := inode(t, filepath.Join(dest, "etc/moved-link"))

	require.NoError(t, atomicApplyOverlay(src, dest))

	assert.Equal(t, sameIno, inode(t, filepath.Join(dest, "etc/same.conf")), "unchanged file was replaced")

	content, err := os.ReadFile(filepath.Join(dest, "etc/changed.conf"))
	require.NoError(t, err)
	assert.Equal(t, "after\n", string(content))
	assert.NotEqual(t, changedIno, inode(t, filepath.Join(dest, "etc/changed.conf")))

	assert.Equal(t, sameLinkIno, inode(t, filepath.Join(dest, "etc/same-link")), "unchanged symlink was replaced")
	target, err := os.Readlink(filepath.Join(dest, "etc/moved-link"))
	require.NoError(t, err)
	assert.Equal(t, "/etc/new-target", target)
	assert.NotEqual(t, movedLinkIno, inode(t, filepath.Join(dest, "etc/moved-link")))
}

func ptr[T any](v T) *T { return &v }
