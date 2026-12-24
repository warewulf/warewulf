package imprt

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/overlay"
	"github.com/warewulf/warewulf/internal/pkg/overlaydiff"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/warewulfd"
)

func Test_List(t *testing.T) {
	tmpdir, err := os.MkdirTemp(os.TempDir(), "warewulf")
	if err != nil {
		t.Errorf("Could not create temp folder: %v", err)
		t.FailNow()
	}
	defer func() { _ = os.RemoveAll(tmpdir) }()

	overlayDir := fmt.Sprintf("%s/overlay", tmpdir)
	err = os.MkdirAll(overlayDir, 0o755)
	if err != nil {
		t.Errorf("Could not create target folder: %s, err: %v", overlayDir, err)
		t.FailNow()
	}

	importDir := fmt.Sprintf("%s/test", overlayDir)
	err = os.MkdirAll(importDir, 0o755)
	if err != nil {
		t.Errorf("Could not create target folder: %s, err: %v", importDir, err)
		t.FailNow()
	}

	file, err := os.CreateTemp(tmpdir, "file")
	if err != nil {
		t.Errorf("Could not create tempfile")
		t.FailNow()
	}
	_ = file.Close()
	err = os.Chmod(file.Name(), 0o755)
	if err != nil {
		t.Errorf("Could not change the file %s mode: %v", file.Name(), err)
		t.FailNow()
	}

	inDb := `nodeprofiles:
  default: {}
nodes: {}
`
	conf_yml := ``

	conf := warewulfconf.New()
	err = conf.Parse([]byte(conf_yml), false)
	assert.NoError(t, err)
	warewulfd.SetNoDaemon()
	conf.Paths.WWOverlaydir = overlayDir

	_, err = node.Parse([]byte(inDb))
	assert.NoError(t, err)
	t.Logf("Running test: wwctl overlay import test\n")
	t.Run("wwctl overlay import test", func(t *testing.T) {
		baseCmd := GetCommand()
		baseCmd.SetArgs([]string{"-n", "test", file.Name()})
		baseCmd.SetOut(nil)
		baseCmd.SetErr(nil)
		err = baseCmd.Execute()
		if err == nil {
			t.Errorf("Should recieve error when running command")
			t.FailNow()
		}
		if _, err = os.Stat(importDir + file.Name()); err == nil {
			t.Errorf("Target file %s should not exist", importDir+file.Name())
			t.FailNow()
		}

		baseCmd.SetArgs([]string{"-p", "test", file.Name()})
		baseCmd.SetOut(nil)
		baseCmd.SetErr(nil)
		err = baseCmd.Execute()
		if err != nil {
			t.Errorf("Received error when running command, err: %v\n", err)
			t.FailNow()
		}
		if _, err = os.Stat(importDir + file.Name()); os.IsNotExist(err) {
			t.Errorf("Target file %s should exist", importDir+file.Name())
			t.FailNow()
		}
	})
}

func Test_Import(t *testing.T) {
	tests := map[string]struct {
		initFiles   []string
		initDirs    []string
		args        []string
		errExpected bool
	}{
		"import a file": {
			initFiles: []string{"importfile"},
			initDirs:  []string{"/var/lib/warewulf/overlays/to1/rootfs"},
			args:      []string{"to1", "importfile"},
		},

		"import missing parent": {
			initFiles:   []string{"importfile"},
			initDirs:    []string{"/var/lib/warewulf/overlays/to1/rootfs"},
			args:        []string{"to1", "importfile", "a/b/importfile"},
			errExpected: true,
		},

		"import create parents": {
			initFiles:   []string{"importfile"},
			initDirs:    []string{"/var/lib/warewulf/overlays/to1/rootfs"},
			args:        []string{"to1", "importfile", "a/b/importfile", "--parents"},
			errExpected: false,
		},

		"import fail overwrite": {
			initFiles:   []string{"importfile", "/var/lib/warewulf/overlays/to1/rootfs/importfile"},
			args:        []string{"to1", "importfile"},
			errExpected: true,
		},

		"import overwrite": {
			initFiles:   []string{"importfile", "/var/lib/warewulf/overlays/to1/rootfs/importfile"},
			args:        []string{"to1", "importfile", "--overwrite"},
			errExpected: false,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			{
				wd, err := os.Getwd()
				assert.NoError(t, err)
				defer func() { assert.NoError(t, os.Chdir(wd)) }()
			}
			assert.NoError(t, os.Chdir(env.GetPath(".")))

			OverwriteFile = false
			CreateDirs = false
			ArchiveImport = false

			for _, file := range tt.initFiles {
				env.CreateFile(file)
			}
			for _, dir := range tt.initDirs {
				env.MkdirAll(dir)
			}

			cmd := GetCommand()
			cmd.SetArgs(tt.args)
			stdout := new(bytes.Buffer)
			cmd.SetOut(stdout)
			stderr := new(bytes.Buffer)
			cmd.SetErr(stderr)
			err := cmd.Execute()
			if tt.errExpected {
				assert.Error(t, err, stdout)
			} else {
				assert.NoError(t, err, stderr)
			}
		})
	}
}

func Test_ImportParentsMode(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	{
		wd, err := os.Getwd()
		assert.NoError(t, err)
		defer func() { assert.NoError(t, os.Chdir(wd)) }()
	}
	assert.NoError(t, os.Chdir(env.GetPath(".")))

	env.CreateFile("importfile")
	assert.NoError(t, os.Chmod(env.GetPath("importfile"), 0o400))
	env.MkdirAll("/var/lib/warewulf/overlays/to1/rootfs/existing")
	assert.NoError(t, os.Chmod(env.GetPath("/var/lib/warewulf/overlays/to1/rootfs/existing"), 0o700))

	OverwriteFile = false
	CreateDirs = false
	ArchiveImport = false

	cmd := GetCommand()
	cmd.SetArgs([]string{"to1", "importfile", "existing/a/b/importfile", "--parents"})
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetErr(new(bytes.Buffer))
	assert.NoError(t, cmd.Execute())

	rootfs := env.GetPath("/var/lib/warewulf/overlays/to1/rootfs")
	for dir, want := range map[string]os.FileMode{
		"existing":     0o700, // left alone
		"existing/a":   0o755,
		"existing/a/b": 0o755,
	} {
		info, err := os.Stat(filepath.Join(rootfs, dir))
		if assert.NoError(t, err, dir) {
			assert.Equal(t, want, info.Mode().Perm(), dir)
		}
	}
	info, err := os.Stat(filepath.Join(rootfs, "existing/a/b/importfile"))
	if assert.NoError(t, err) {
		assert.Equal(t, os.FileMode(0o400), info.Mode().Perm())
	}
}

func Test_ImportMode(t *testing.T) {
	// The umask is process-wide, so this test must not run in parallel.
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)

	dest := "/var/lib/warewulf/overlays/to1/rootfs/importfile"
	tests := map[string]struct {
		mode     os.FileMode
		existing os.FileMode
		args     []string
	}{
		"new file keeps group and other write": {
			mode: 0o777,
			args: []string{"to1", "importfile"},
		},
		"new file keeps setuid": {
			mode: os.ModeSetuid | 0o755,
			args: []string{"to1", "importfile"},
		},
		"overwritten file takes a wider mode": {
			mode:     0o777,
			existing: 0o600,
			args:     []string{"to1", "importfile", "--overwrite"},
		},
		"overwritten file takes a narrower mode": {
			mode:     0o600,
			existing: 0o644,
			args:     []string{"to1", "importfile", "--overwrite"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			{
				wd, err := os.Getwd()
				assert.NoError(t, err)
				defer func() { assert.NoError(t, os.Chdir(wd)) }()
			}
			assert.NoError(t, os.Chdir(env.GetPath(".")))

			env.CreateFile("importfile")
			assert.NoError(t, os.Chmod(env.GetPath("importfile"), tt.mode))
			source, err := os.Stat(env.GetPath("importfile"))
			if !assert.NoError(t, err) {
				return
			}
			if source.Mode() != tt.mode {
				t.Skipf("cannot set mode %v in the test directory", tt.mode)
			}
			env.MkdirAll(filepath.Dir(dest))
			if tt.existing != 0 {
				env.CreateFile(dest)
				assert.NoError(t, os.Chmod(env.GetPath(dest), tt.existing))
			}

			OverwriteFile = false
			CreateDirs = false
			ArchiveImport = false

			cmd := GetCommand()
			cmd.SetArgs(tt.args)
			cmd.SetOut(new(bytes.Buffer))
			cmd.SetErr(new(bytes.Buffer))
			assert.NoError(t, cmd.Execute())

			info, err := os.Stat(env.GetPath(dest))
			if assert.NoError(t, err) {
				assert.Equal(t, tt.mode, info.Mode())
			}
		})
	}
}

func Test_ImportFailureLeavesOverlay(t *testing.T) {
	rootfs := "/var/lib/warewulf/overlays/to1/rootfs"
	tests := map[string]struct {
		initFiles   map[string]string
		initDirs    []string
		args        []string
		errExpected bool
		errContains string
		files       map[string]string
	}{
		"directory source": {
			initDirs:    []string{"importdir", rootfs},
			args:        []string{"to1", "importdir"},
			errExpected: true,
			files:       map[string]string{},
		},
		"directory source with --parents": {
			initDirs:    []string{"importdir", rootfs},
			args:        []string{"to1", "importdir", "a/b/importdir", "--parents"},
			errExpected: true,
			files:       map[string]string{},
		},
		"destination outside the overlay": {
			initFiles:   map[string]string{"importfile": "new\n"},
			initDirs:    []string{rootfs},
			args:        []string{"to1", "importfile", "../../../../escape"},
			errExpected: true,
			errContains: "outside the overlay",
			files:       map[string]string{},
		},
		"failed copy keeps the overwritten file": {
			initFiles: map[string]string{rootfs + "/importfile": "old\n"},
			// Reading /proc/self/mem at offset 0 fails (EIO), so the copy
			// fails after the destination has been opened.
			args:        []string{"to1", "/proc/self/mem", "importfile", "--overwrite"},
			errExpected: true,
			files:       map[string]string{"importfile": "old\n"},
		},
		"new file": {
			initFiles: map[string]string{"importfile": "new\n"},
			initDirs:  []string{rootfs},
			args:      []string{"to1", "importfile"},
			files:     map[string]string{"importfile": "new\n"},
		},
		"overwritten file": {
			initFiles: map[string]string{"importfile": "new\n", rootfs + "/importfile": "old\n"},
			args:      []string{"to1", "importfile", "--overwrite"},
			files:     map[string]string{"importfile": "new\n"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			{
				wd, err := os.Getwd()
				assert.NoError(t, err)
				defer func() { assert.NoError(t, os.Chdir(wd)) }()
			}
			assert.NoError(t, os.Chdir(env.GetPath(".")))

			for file, content := range tt.initFiles {
				env.WriteFile(file, content)
			}
			for _, dir := range tt.initDirs {
				env.MkdirAll(dir)
			}

			OverwriteFile = false
			CreateDirs = false
			ArchiveImport = false

			cmd := GetCommand()
			cmd.SetArgs(tt.args)
			cmd.SetOut(new(bytes.Buffer))
			cmd.SetErr(new(bytes.Buffer))
			err := cmd.Execute()
			if tt.errExpected {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			if tt.errContains != "" {
				assert.ErrorContains(t, err, tt.errContains)
			}

			files := map[string]string{}
			for _, file := range env.ReadDir(rootfs) {
				files[file] = env.ReadFile(filepath.Join(rootfs, file))
			}
			assert.Equal(t, tt.files, files)
		})
	}
}

func Test_ImportArchive(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()

	overlayName := "archive-overlay"
	archivePath := env.GetPath("artifact.tar.gz")
	createOverlayArchive(t, archivePath, overlayName, map[string]string{
		"rootfs/etc/config": "hello\n",
	})

	OverwriteFile = false
	CreateDirs = false
	ArchiveImport = false

	cmd := GetCommand()
	cmd.SetArgs([]string{"--archive", overlayName, archivePath})
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetErr(new(bytes.Buffer))
	if !assert.NoError(t, cmd.Execute()) {
		return
	}

	data, err := os.ReadFile(env.GetPath(filepath.Join("var/lib/warewulf/overlays", overlayName, "rootfs/etc/config")))
	if !assert.NoError(t, err) {
		return
	}
	assert.Equal(t, "hello\n", string(data))
	assert.FileExists(t, env.GetPath(filepath.Join("var/lib/warewulf/overlays", overlayName, overlaydiff.ArtifactManifestFileName)))
	assert.Contains(t, overlay.FindOverlays(), overlayName)
}

func Test_ImportArchiveOverwrite(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()

	overlayName := "archive-overlay"
	archivePath := env.GetPath("artifact.tar.gz")
	createOverlayArchive(t, archivePath, overlayName, map[string]string{
		"rootfs/etc/config": "new\n",
	})
	env.WriteFile(filepath.Join("var/lib/warewulf/overlays", overlayName, "rootfs/etc/config"), "old\n")

	OverwriteFile = false
	CreateDirs = false
	ArchiveImport = false

	cmd := GetCommand()
	cmd.SetArgs([]string{"--archive", overlayName, archivePath})
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetErr(new(bytes.Buffer))
	err := cmd.Execute()
	assert.Error(t, err)

	OverwriteFile = false
	CreateDirs = false
	ArchiveImport = false
	cmd = GetCommand()
	cmd.SetArgs([]string{"--archive", "--overwrite", overlayName, archivePath})
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetErr(new(bytes.Buffer))
	if !assert.NoError(t, cmd.Execute()) {
		return
	}
	assert.Equal(t, "new\n", env.ReadFile(filepath.Join("var/lib/warewulf/overlays", overlayName, "rootfs/etc/config")))
}

func Test_ImportArchiveRejectsNameMismatch(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()

	archivePath := env.GetPath("artifact.tar.gz")
	createOverlayArchive(t, archivePath, "manifest-name", map[string]string{
		"rootfs/etc/config": "hello\n",
	})

	OverwriteFile = false
	CreateDirs = false
	ArchiveImport = false

	cmd := GetCommand()
	cmd.SetArgs([]string{"--archive", "requested-name", archivePath})
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetErr(new(bytes.Buffer))
	err := cmd.Execute()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "does not match")
}

func Test_ImportArchiveRejectsTraversal(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()

	overlayName := "archive-overlay"
	archivePath := env.GetPath("artifact.tar.gz")
	createOverlayArchive(t, archivePath, overlayName, map[string]string{
		"../escape":       "bad",
		"rootfs/etc/file": "ok",
	})

	OverwriteFile = false
	CreateDirs = false
	ArchiveImport = false

	cmd := GetCommand()
	cmd.SetArgs([]string{"--archive", overlayName, archivePath})
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetErr(new(bytes.Buffer))
	err := cmd.Execute()
	assert.Error(t, err)
	assert.NoDirExists(t, env.GetPath(filepath.Join("var/lib/warewulf/overlays", overlayName)))
}

func Test_ImportArchiveSymlink(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()

	overlayName := "archive-overlay"
	archivePath := env.GetPath("artifact.tar.gz")
	writeOverlayArchive(t, archivePath, overlayName, overlaydiff.ArtifactSchemaVersion,
		map[string]string{"rootfs/etc/config": "hello\n"},
		[][2]string{
			{"rootfs/etc/link", "config"},
			{"rootfs/etc/sub/up", "../../etc"},
		})

	OverwriteFile = false
	CreateDirs = false
	ArchiveImport = false

	cmd := GetCommand()
	cmd.SetArgs([]string{"--archive", overlayName, archivePath})
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetErr(new(bytes.Buffer))
	if !assert.NoError(t, cmd.Execute()) {
		return
	}

	target, err := os.Readlink(env.GetPath(filepath.Join("var/lib/warewulf/overlays", overlayName, "rootfs/etc/link")))
	assert.NoError(t, err)
	assert.Equal(t, "config", target)
}

func Test_ImportArchiveRejectsSymlinkEscapeThroughSymlink(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()

	// rootfs/a/b/up resolves to rootfs, so rootfs/x really resolves two
	// levels above rootfs even though its target cleans to rootfs/a.
	overlayName := "archive-overlay"
	archivePath := env.GetPath("artifact.tar.gz")
	writeOverlayArchive(t, archivePath, overlayName, overlaydiff.ArtifactSchemaVersion,
		map[string]string{"rootfs/etc/config": "hello\n"},
		[][2]string{
			{"rootfs/a/b/up", "../.."},
			{"rootfs/x", "a/b/up/../.."},
		})

	OverwriteFile = false
	CreateDirs = false
	ArchiveImport = false

	cmd := GetCommand()
	cmd.SetArgs([]string{"--archive", overlayName, archivePath})
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetErr(new(bytes.Buffer))
	err := cmd.Execute()
	assert.ErrorContains(t, err, "artifact symlink target")
	assert.NoDirExists(t, env.GetPath(filepath.Join("var/lib/warewulf/overlays", overlayName)))
}

func Test_ImportArchiveRejectsUnsupportedSchemaVersion(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()

	overlayName := "archive-overlay"
	archivePath := env.GetPath("artifact.tar.gz")
	createOverlayArchiveWithSchemaVersion(t, archivePath, overlayName, "v2", map[string]string{
		"rootfs/etc/config": "hello\n",
	})

	OverwriteFile = false
	CreateDirs = false
	ArchiveImport = false

	cmd := GetCommand()
	cmd.SetArgs([]string{"--archive", overlayName, archivePath})
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetErr(new(bytes.Buffer))
	err := cmd.Execute()
	assert.ErrorContains(t, err, "unsupported artifact schema version")
	assert.NoDirExists(t, env.GetPath(filepath.Join("var/lib/warewulf/overlays", overlayName)))
}

func createOverlayArchive(t *testing.T, archivePath string, overlayName string, files map[string]string) {
	createOverlayArchiveWithSchemaVersion(t, archivePath, overlayName, overlaydiff.ArtifactSchemaVersion, files)
}

func createOverlayArchiveWithSchemaVersion(t *testing.T, archivePath string, overlayName string, schemaVersion string, files map[string]string) {
	writeOverlayArchive(t, archivePath, overlayName, schemaVersion, files, nil)
}

// writeOverlayArchive writes the given files, then the given symlinks in
// order, each as {name, target}.
func writeOverlayArchive(t *testing.T, archivePath string, overlayName string, schemaVersion string, files map[string]string, symlinks [][2]string) {
	t.Helper()
	archiveFile, err := os.Create(archivePath)
	assert.NoError(t, err)
	defer func() { assert.NoError(t, archiveFile.Close()) }()

	gzipWriter := gzip.NewWriter(archiveFile)
	defer func() { assert.NoError(t, gzipWriter.Close()) }()

	tarWriter := tar.NewWriter(gzipWriter)
	defer func() { assert.NoError(t, tarWriter.Close()) }()

	writeTarDir(t, tarWriter, "rootfs")
	manifest := overlaydiff.BuildArtifactManifest(overlayName, "/", "", []string{"/etc/config"}, overlaydiff.DecisionSummary{Selected: 1})
	manifest.SchemaVersion = schemaVersion
	manifestFile, err := os.CreateTemp(t.TempDir(), "manifest-*.json")
	assert.NoError(t, err)
	manifestPath := manifestFile.Name()
	assert.NoError(t, manifestFile.Close())
	assert.NoError(t, overlaydiff.SaveArtifactManifest(manifestPath, manifest))
	writeTarFileFromDisk(t, tarWriter, overlaydiff.ArtifactManifestFileName, manifestPath)

	for name, content := range files {
		writeTarFile(t, tarWriter, name, content)
	}
	for _, link := range symlinks {
		assert.NoError(t, tarWriter.WriteHeader(&tar.Header{Name: link[0], Typeflag: tar.TypeSymlink, Linkname: link[1]}))
	}
}

func writeTarDir(t *testing.T, writer *tar.Writer, name string) {
	t.Helper()
	assert.NoError(t, writer.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeDir, Mode: 0o755}))
}

func writeTarFile(t *testing.T, writer *tar.Writer, name string, content string) {
	t.Helper()
	header := &tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(content))}
	assert.NoError(t, writer.WriteHeader(header))
	_, err := io.WriteString(writer, content)
	assert.NoError(t, err)
}

func writeTarFileFromDisk(t *testing.T, writer *tar.Writer, name string, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	assert.NoError(t, err)
	writeTarFile(t, writer, name, string(data))
}
