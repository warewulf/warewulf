package util_test

import (
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/cavaliergopher/cpio"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/warewulf/warewulf/internal/pkg/util"
)

// cpioNames returns the member names of the cpio archive read from r.
func cpioNames(t *testing.T, r io.Reader) []string {
	t.Helper()
	var names []string
	reader := cpio.NewReader(r)
	for {
		hdr, err := reader.Next()
		if err == io.EOF {
			return names
		}
		require.NoError(t, err)
		names = append(names, hdr.Name)
	}
}

// assertOnlyFiles asserts that dir contains exactly the named entries, so no
// temporary files are left behind.
func assertOnlyFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var found []string
	for _, e := range entries {
		found = append(found, e.Name())
	}
	assert.ElementsMatch(t, names, found)
}

// readGzCpioNames returns the member names of the gzip-compressed cpio archive
// at name.
func readGzCpioNames(t *testing.T, name string) []string {
	t.Helper()
	f, err := os.Open(name)
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	require.NoError(t, err)
	return cpioNames(t, gz)
}

// defaultMode returns the mode of a new file created with 0666, after the
// umask.
func defaultMode(t *testing.T) os.FileMode {
	t.Helper()
	probe := filepath.Join(t.TempDir(), "probe")
	f, err := os.OpenFile(probe, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	require.NoError(t, err)
	require.NoError(t, f.Close())
	info, err := os.Stat(probe)
	require.NoError(t, err)
	return info.Mode().Perm()
}

func assertMode(t *testing.T, mode os.FileMode, names ...string) {
	t.Helper()
	for _, name := range names {
		info, err := os.Stat(name)
		require.NoError(t, err)
		assert.Equal(t, mode, info.Mode().Perm(), name)
	}
}

func Test_BuildFsImage(t *testing.T) {
	rootfs := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(rootfs, "new"), []byte("new"), 0o644))

	t.Run("new image", func(t *testing.T) {
		out := t.TempDir()
		image := filepath.Join(out, "image.img")

		require.NoError(t, util.BuildFsImage("test", rootfs, image, []string{"*"}, nil, false, false, "newc"))

		f, err := os.Open(image)
		require.NoError(t, err)
		defer func() { _ = f.Close() }()
		assert.Contains(t, cpioNames(t, f), "new")
		assert.Contains(t, readGzCpioNames(t, image+".gz"), "new")
		assertMode(t, defaultMode(t), image, image+".gz")
		assertOnlyFiles(t, out, "image.img", "image.img.gz")
	})

	t.Run("replaces an existing image and keeps its mode", func(t *testing.T) {
		out := t.TempDir()
		image := filepath.Join(out, "image.img")
		require.NoError(t, os.WriteFile(image, []byte("old image"), 0o600))
		require.NoError(t, os.WriteFile(image+".gz", []byte("old compressed image"), 0o644))

		require.NoError(t, util.BuildFsImage("test", rootfs, image, []string{"*"}, nil, false, false, "newc"))

		f, err := os.Open(image)
		require.NoError(t, err)
		defer func() { _ = f.Close() }()
		assert.Contains(t, cpioNames(t, f), "new")
		assert.Contains(t, readGzCpioNames(t, image+".gz"), "new")
		assertMode(t, 0o600, image, image+".gz")
		assertOnlyFiles(t, out, "image.img", "image.img.gz")
	})
}

func Test_BuildFsImage_FailureKeepsExisting(t *testing.T) {
	cpioPath, err := exec.LookPath("cpio")
	require.NoError(t, err)
	bin := t.TempDir()
	require.NoError(t, os.Symlink(cpioPath, filepath.Join(bin, "cpio")))
	// With only cpio on PATH, the image builds but compression fails.
	t.Setenv("PATH", bin)

	rootfs := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(rootfs, "new"), []byte("new"), 0o644))
	out := t.TempDir()
	image := filepath.Join(out, "image.img")
	require.NoError(t, os.WriteFile(image, []byte("old image"), 0o644))
	require.NoError(t, os.WriteFile(image+".gz", []byte("old compressed image"), 0o644))

	err = util.BuildFsImage("test", rootfs, image, []string{"*"}, nil, false, false, "newc")
	assert.ErrorContains(t, err, "failed to compress image")

	data, err := os.ReadFile(image)
	require.NoError(t, err)
	assert.Equal(t, "old image", string(data))
	data, err = os.ReadFile(image + ".gz")
	require.NoError(t, err)
	assert.Equal(t, "old compressed image", string(data))
	assertOnlyFiles(t, out, "image.img", "image.img.gz")
}

func Test_BuildFsImage_Zstd(t *testing.T) {
	zstd, err := exec.LookPath("zstd")
	if err != nil {
		t.Skip("zstd is not installed")
	}
	rootfs := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(rootfs, "new"), []byte("new"), 0o644))
	out := t.TempDir()
	image := filepath.Join(out, "image.img")

	require.NoError(t, util.BuildFsImage("test", rootfs, image, []string{"*"}, nil, false, true, "newc"))
	assertOnlyFiles(t, out, "image.img", "image.img.gz", "image.img.zst")
	assertMode(t, defaultMode(t), image+".zst")

	want, err := os.ReadFile(image)
	require.NoError(t, err)
	got, err := exec.Command(zstd, "-dc", image+".zst").Output()
	require.NoError(t, err)
	assert.Equal(t, want, got)

	// building without zstd must not leave the old copy to be served
	require.NoError(t, util.BuildFsImage("test", rootfs, image, []string{"*"}, nil, false, false, "newc"))
	assertOnlyFiles(t, out, "image.img", "image.img.gz")
}
