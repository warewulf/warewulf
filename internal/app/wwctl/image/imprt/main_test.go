package imprt

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/warewulf/warewulf/internal/pkg/image/siftest"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/util"
)

func createDummyDockerArchive(t *testing.T, path string) {
	// 1. Create layer content
	var layerBuf bytes.Buffer
	tw := tar.NewWriter(&layerBuf)

	// Add "." directory
	if err := tw.WriteHeader(&tar.Header{
		Name:     ".",
		Typeflag: tar.TypeDir,
		Mode:     0755,
		Uid:      os.Getuid(),
		Gid:      os.Getgid(),
	}); err != nil {
		t.Fatal(err)
	}

	// Add "bin" directory
	if err := tw.WriteHeader(&tar.Header{
		Name:     "bin",
		Typeflag: tar.TypeDir,
		Mode:     0755,
		Uid:      os.Getuid(),
		Gid:      os.Getgid(),
	}); err != nil {
		t.Fatal(err)
	}

	// Add /bin/sh which is often checked/needed
	hdr := &tar.Header{
		Name: "bin/sh",
		Mode: 0755,
		Size: int64(len("shell")),
		Uid:  os.Getuid(),
		Gid:  os.Getgid(),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("shell")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	layerBytes := layerBuf.Bytes()

	// Calculate DiffID (SHA256 of uncompressed layer)
	layerSHA := sha256.Sum256(layerBytes)
	diffID := fmt.Sprintf("sha256:%x", layerSHA)

	// 2. config.json
	configStruct := struct {
		Architecture string `json:"architecture"`
		OS           string `json:"os"`
		RootFS       struct {
			Type    string   `json:"type"`
			DiffIDs []string `json:"diff_ids"`
		} `json:"rootfs"`
	}{
		Architecture: "amd64",
		OS:           "linux",
	}
	configStruct.RootFS.Type = "layers"
	configStruct.RootFS.DiffIDs = []string{diffID}

	configJSON, err := json.Marshal(configStruct)
	if err != nil {
		t.Fatal(err)
	}

	// 3. manifest.json
	manifestStruct := []struct {
		Config   string   `json:"Config"`
		RepoTags []string `json:"RepoTags"`
		Layers   []string `json:"Layers"`
	}{
		{
			Config:   "config.json",
			RepoTags: []string{"test:latest"},
			Layers:   []string{"layer.tar"},
		},
	}
	manifestJSON, err := json.Marshal(manifestStruct)
	if err != nil {
		t.Fatal(err)
	}

	// 4. Create the tarball
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	archiveTw := tar.NewWriter(f)

	// Write layer.tar
	if err := archiveTw.WriteHeader(&tar.Header{Name: "layer.tar", Size: int64(len(layerBytes))}); err != nil {
		t.Fatal(err)
	}
	if _, err := archiveTw.Write(layerBytes); err != nil {
		t.Fatal(err)
	}

	// Write config.json
	if err := archiveTw.WriteHeader(&tar.Header{Name: "config.json", Size: int64(len(configJSON))}); err != nil {
		t.Fatal(err)
	}
	if _, err := archiveTw.Write(configJSON); err != nil {
		t.Fatal(err)
	}

	// Write manifest.json
	if err := archiveTw.WriteHeader(&tar.Header{Name: "manifest.json", Size: int64(len(manifestJSON))}); err != nil {
		t.Fatal(err)
	}
	if _, err := archiveTw.Write(manifestJSON); err != nil {
		t.Fatal(err)
	}

	if err := archiveTw.Close(); err != nil {
		t.Fatal(err)
	}
}

func resetFlags() {
	SetUpdate = false
	SetForce = false
	SetBuild = false
	SyncUser = false
}

func Test_CobraRunE_Import(t *testing.T) {
	t.Run("Basic Import", func(t *testing.T) {
		resetFlags()
		env := testenv.New(t)
		defer env.RemoveAll()

		archivePath := env.GetPath("test-image.tar")
		createDummyDockerArchive(t, archivePath)

		args := []string{"file://" + archivePath, "test-image"}
		err := CobraRunE(&cobra.Command{}, args)

		if err != nil {
			if strings.Contains(err.Error(), "operation not permitted") || strings.Contains(err.Error(), "chown") {
				t.Logf("Caught expected error in unprivileged environment: %v", err)
				return
			}
			t.Fatalf("Unexpected error: %v", err)
		}

		assert.True(t, util.IsDir(env.GetPath("var/lib/warewulf/chroots/test-image/rootfs")), "rootfs should exist")
	})

	t.Run("Import With Name Arg", func(t *testing.T) {
		resetFlags()
		env := testenv.New(t)
		defer env.RemoveAll()

		archivePath := env.GetPath("test-image.tar")
		createDummyDockerArchive(t, archivePath)

		args := []string{"file://" + archivePath, "custom-name"}
		err := CobraRunE(&cobra.Command{}, args)

		if err != nil {
			if strings.Contains(err.Error(), "operation not permitted") || strings.Contains(err.Error(), "chown") {
				t.Logf("Caught expected error in unprivileged environment: %v", err)
				return
			}
			t.Fatalf("Unexpected error: %v", err)
		}

		assert.True(t, util.IsDir(env.GetPath("var/lib/warewulf/chroots/custom-name/rootfs")), "rootfs with custom name should exist")
	})

	t.Run("Import Existing No Update", func(t *testing.T) {
		resetFlags()
		env := testenv.New(t)
		defer env.RemoveAll()

		archivePath := env.GetPath("test-image.tar")
		createDummyDockerArchive(t, archivePath)

		// Pre-create the chroot directory to simulate existing image
		env.MkdirAll("var/lib/warewulf/chroots/existing-image/rootfs")

		args := []string{"file://" + archivePath, "existing-image"}
		err := CobraRunE(&cobra.Command{}, args)

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "exists")
		assert.Contains(t, err.Error(), "specify --force, --update")
	})
	t.Run("Import Existing force", func(t *testing.T) {
		resetFlags()
		env := testenv.New(t)
		defer env.RemoveAll()

		archivePath := env.GetPath("test-image.tar")
		createDummyDockerArchive(t, archivePath)

		// Pre-create the chroot directory to simulate existing image
		env.MkdirAll("var/lib/warewulf/chroots/existing-image/rootfs")

		args := []string{"file://" + archivePath, "--force", "existing-image"}
		err := CobraRunE(&cobra.Command{}, args)
		if err != nil {
			if strings.Contains(err.Error(), "operation not permitted") || strings.Contains(err.Error(), "chown") {
				t.Logf("Caught expected error in unprivileged environment: %v", err)
				return
			}
			t.Fatalf("Unexpected error: %v", err)
		}

		assert.True(t, util.IsDir(env.GetPath("var/lib/warewulf/chroots/existing-image/rootfs")), "rootfs with custom name should exist")
	})

	t.Run("Import Existing With Update", func(t *testing.T) {
		resetFlags()
		SetUpdate = true

		env := testenv.New(t)
		defer env.RemoveAll()

		archivePath := env.GetPath("test-image.tar")
		createDummyDockerArchive(t, archivePath)

		// Pre-create the chroot directory and files
		rootfsPath := "var/lib/warewulf/chroots/existing-image/rootfs"
		binShPath := rootfsPath + "/bin/sh"
		otherFilePath := rootfsPath + "/file-kept"

		// Create file that should be overwritten
		env.WriteFile(binShPath, "old_shell")
		// Create file that should persist
		env.WriteFile(otherFilePath, "persist")

		args := []string{"file://" + archivePath, "existing-image"}
		err := CobraRunE(&cobra.Command{}, args)

		if err != nil {
			if strings.Contains(err.Error(), "operation not permitted") || strings.Contains(err.Error(), "chown") {
				t.Logf("Caught expected error in unprivileged environment: %v", err)
				return
			}
			t.Fatalf("Unexpected error: %v", err)
		}

		// Checks
		// 1. Image exists (rootfs dir)
		assert.True(t, util.IsDir(env.GetPath(rootfsPath)), "rootfs directory should exist")

		// 2. bin/sh overwritten
		// In unprivileged test, if we return early above, this won't run.
		// If we are privileged (or if the error doesn't happen), this verifies the overwrite.
		if util.IsFile(env.GetPath(binShPath)) {
			content := env.ReadFile(binShPath)
			assert.Equal(t, "shell", content, "bin/sh should be overwritten")
		} else {
			t.Error("bin/sh should exist")
		}

		// 3. other-file persists
		assert.True(t, util.IsFile(env.GetPath(otherFilePath)), "file-kept should still exist")
		content := env.ReadFile(otherFilePath)
		assert.Equal(t, "persist", content, "file-kept content should be preserved")
	})
}

func Test_CobraRunE_ImportSIF(t *testing.T) {
	sifFiles := map[string]string{"bin/sh": "shell"}

	t.Run("Import SIF", func(t *testing.T) {
		resetFlags()
		env := testenv.New(t)
		defer env.RemoveAll()

		sifPath := env.GetPath("test-image.sif")
		siftest.WriteSIF(t, sifPath, sifFiles)

		err := CobraRunE(&cobra.Command{}, []string{sifPath, "custom-name"})
		assert.NoError(t, err)
		assert.Equal(t, "shell", env.ReadFile("var/lib/warewulf/chroots/custom-name/rootfs/bin/sh"))
	})

	t.Run("Import SIF file URI default name", func(t *testing.T) {
		resetFlags()
		env := testenv.New(t)
		defer env.RemoveAll()

		sifPath := env.GetPath("test-image.sif")
		siftest.WriteSIF(t, sifPath, sifFiles)

		err := CobraRunE(&cobra.Command{}, []string{"file://" + sifPath})
		assert.NoError(t, err)
		assert.Equal(t, "shell", env.ReadFile("var/lib/warewulf/chroots/test-image/rootfs/bin/sh"))
	})

	t.Run("Import SIF Without Shell", func(t *testing.T) {
		resetFlags()
		env := testenv.New(t)
		defer env.RemoveAll()

		sifPath := env.GetPath("test-image.sif")
		siftest.WriteSIF(t, sifPath, map[string]string{"etc/hostname": ""})

		err := CobraRunE(&cobra.Command{}, []string{sifPath, "no-shell"})
		assert.ErrorContains(t, err, "has no /bin/sh")
		assert.False(t, util.IsDir(env.GetPath("var/lib/warewulf/chroots/no-shell")), "failed import should be removed")
	})

	t.Run("SIF update is rejected", func(t *testing.T) {
		resetFlags()
		env := testenv.New(t)
		defer env.RemoveAll()
		env.WriteFile("var/lib/warewulf/chroots/existing/rootfs/etc/keep", "keep")

		sifPath := env.GetPath("test-image.sif")
		siftest.WriteSIF(t, sifPath, sifFiles)

		SetUpdate = true
		err := CobraRunE(&cobra.Command{}, []string{sifPath, "existing"})
		assert.ErrorContains(t, err, "--update is not supported for SIF images")
		assert.Equal(t, "keep", env.ReadFile("var/lib/warewulf/chroots/existing/rootfs/etc/keep"))
		assert.False(t, util.IsFile(env.GetPath("var/lib/warewulf/chroots/existing/rootfs/bin/sh")))
	})

	t.Run("SIF update with force replaces image", func(t *testing.T) {
		resetFlags()
		env := testenv.New(t)
		defer env.RemoveAll()
		env.WriteFile("var/lib/warewulf/chroots/existing/rootfs/etc/keep", "keep")

		sifPath := env.GetPath("test-image.sif")
		siftest.WriteSIF(t, sifPath, sifFiles)

		SetUpdate = true
		SetForce = true
		err := CobraRunE(&cobra.Command{}, []string{sifPath, "existing"})
		assert.NoError(t, err)
		assert.Equal(t, "shell", env.ReadFile("var/lib/warewulf/chroots/existing/rootfs/bin/sh"))
		assert.False(t, util.IsFile(env.GetPath("var/lib/warewulf/chroots/existing/rootfs/etc/keep")))
	})

	t.Run("SIF update of a new image imports", func(t *testing.T) {
		resetFlags()
		env := testenv.New(t)
		defer env.RemoveAll()

		sifPath := env.GetPath("test-image.sif")
		siftest.WriteSIF(t, sifPath, sifFiles)

		SetUpdate = true
		err := CobraRunE(&cobra.Command{}, []string{sifPath, "new"})
		assert.NoError(t, err)
		assert.Equal(t, "shell", env.ReadFile("var/lib/warewulf/chroots/new/rootfs/bin/sh"))
	})

	t.Run("SIF file name that names a parent directory", func(t *testing.T) {
		resetFlags()
		env := testenv.New(t)
		defer env.RemoveAll()

		sifPath := env.GetPath("..sif")
		siftest.WriteSIF(t, sifPath, sifFiles)

		err := CobraRunE(&cobra.Command{}, []string{sifPath})
		assert.ErrorContains(t, err, "invalid image name")
	})
}

func Test_CobraRunE_ImportORAS(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	sifPath := env.GetPath("local.sif")
	siftest.WriteSIF(t, sifPath, map[string]string{"bin/sh": "shell"})
	uri := siftest.Registry(t, sifPath)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("WAREWULF_OCI_USERNAME", "test")
	t.Setenv("WAREWULF_OCI_PASSWORD", "secret")
	t.Setenv("WAREWULF_OCI_NOHTTPS", "false")

	cmd := GetCommand()
	resetFlags()
	t.Cleanup(func() {
		resetFlags()
		OciNoHttps = false
		cmd.SetArgs(nil)
	})

	// The registry's self-signed certificate must be rejected by default.
	cmd.SetArgs([]string{uri})
	assert.ErrorContains(t, cmd.ExecuteContext(t.Context()), "certificate")
	assert.NoDirExists(t, env.GetPath("var/lib/warewulf/chroots/node"))

	for _, tt := range []struct {
		tag, wantErr string
	}{
		{"latest", ""},
		{"legacy", ""},
		{"other", "unexpected layer media type"},
		{"corrupt", "digest mismatch"},
		{"short", "size mismatch"},
	} {
		t.Run(tt.tag, func(t *testing.T) {
			cmd.SetArgs([]string{"--nohttps", uri + ":" + tt.tag})
			err := cmd.ExecuteContext(t.Context())
			dir := "var/lib/warewulf/chroots/node:" + tt.tag
			if tt.wantErr == "" {
				assert.NoError(t, err)
				assert.Equal(t, "shell", env.ReadFile(dir+"/rootfs/bin/sh"))
			} else {
				assert.ErrorContains(t, err, tt.wantErr)
				assert.NoDirExists(t, env.GetPath(dir))
			}
			entries, err := os.ReadDir(tmp)
			assert.NoError(t, err)
			assert.Empty(t, entries)
		})
	}

	env.WriteFile("var/lib/warewulf/chroots/existing/rootfs/bin/sh", "existing")
	cmd.SetArgs([]string{"--update", uri, "existing"})
	assert.ErrorContains(t, cmd.ExecuteContext(t.Context()), "--update is not supported for SIF images")
	assert.Equal(t, "existing", env.ReadFile("var/lib/warewulf/chroots/existing/rootfs/bin/sh"))
}
