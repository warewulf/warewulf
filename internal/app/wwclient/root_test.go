package wwclient

import (
	"os"
	"path/filepath"
	"testing"
)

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
