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
	OciNoHttps = false
	OciUsername = ""
	OciPassword = ""
	Platform = ""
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
	sifPath := t.TempDir() + "/local.sif"
	siftest.WriteSIF(t, sifPath, map[string]string{"bin/sh": "shell"})
	uri, pinned := siftest.Registry(t, sifPath, true)
	plain, _ := siftest.Registry(t, sifPath, false)
	t.Setenv("WAREWULF_OCI_USERNAME", "test")
	t.Setenv("WAREWULF_OCI_PASSWORD", "secret")
	t.Setenv("WAREWULF_OCI_NOHTTPS", "false")
	t.Setenv("WAREWULF_OCI_PLATFORM", "")

	cmd := GetCommand()
	run := func(t *testing.T, args ...string) error {
		t.Helper()
		resetFlags()
		t.Cleanup(func() {
			resetFlags()
			cmd.SetArgs(nil)
		})
		cmd.SetArgs(args)
		return cmd.ExecuteContext(t.Context())
	}

	t.Run("untrusted TLS", func(t *testing.T) {
		env := testenv.New(t)
		defer env.RemoveAll()
		assert.ErrorContains(t, run(t, uri), "certificate")
		assert.NoDirExists(t, env.GetPath("var/lib/warewulf/chroots/node"))
	})

	t.Run("update", func(t *testing.T) {
		env := testenv.New(t)
		defer env.RemoveAll()
		path := "var/lib/warewulf/chroots/existing/rootfs/bin/sh"
		env.WriteFile(path, "existing")
		assert.ErrorContains(t, run(t, "--update", uri, "existing"), "--update is not supported for SIF images")
		assert.Equal(t, "existing", env.ReadFile(path))
	})

	for _, tt := range []struct {
		test, source, name, wantErr string
	}{
		{"HTTP", plain, "node", ""},
		{"tag", uri + ":latest", "node:latest", ""},
		{"legacy", uri + ":legacy", "node:legacy", ""},
		{"pinned", pinned, "node", ""},
		{"wrong digest", uri + "@sha256:" + strings.Repeat("0", 64), "node", "does not match"},
		{"index", uri + ":index", "node:index", ""},
		{"child digest", uri + ":badchild", "node:badchild", "does not match"},
		{"child size", uri + ":badsize", "node:badsize", "size mismatch"},
		{"unmatched", uri + ":unmatched", "node:unmatched", "no matching platform"},
		{"other", uri + ":other", "node:other", "unexpected layer media type"},
		{"corrupt", uri + ":corrupt", "node:corrupt", "digest mismatch"},
		{"oversize", uri + ":oversize", "node:oversize", "size mismatch"},
		{"truncated", uri + ":truncated", "node:truncated", "size mismatch"},
		{"multiple layers", uri + ":multiple", "node:multiple", "expected exactly one SIF layer"},
		{"v1", uri + ":v1", "node:v1", "expected an OCI or Docker v2 manifest"},
		{"invalid URI", "oras://bad host/node", "node", "invalid ORAS reference"},
	} {
		t.Run(tt.test, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			// The SIF should be staged on the image filesystem even without a usable TMPDIR.
			t.Setenv("TMPDIR", env.GetPath("missing"))
			if tt.source == plain {
				t.Setenv("WAREWULF_OCI_USERNAME", "")
				t.Setenv("WAREWULF_OCI_PASSWORD", "")
			}
			err := run(t, "--nohttps", tt.source)
			dir := "var/lib/warewulf/chroots/" + tt.name
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				assert.NoDirExists(t, env.GetPath(dir))
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, "shell", env.ReadFile(dir+"/rootfs/bin/sh"))
			entries, err := os.ReadDir(env.GetPath(dir))
			assert.NoError(t, err)
			assert.Len(t, entries, 1, "only rootfs should remain")
		})
	}

	t.Run("platform overrides environment", func(t *testing.T) {
		env := testenv.New(t)
		defer env.RemoveAll()
		t.Setenv("WAREWULF_OCI_PLATFORM", "amd64")
		dir := "var/lib/warewulf/chroots/node:list"
		assert.ErrorContains(t, run(t, "--nohttps", uri+":list"), "no image found")
		assert.NoDirExists(t, env.GetPath(dir))
		assert.NoError(t, run(t, "--nohttps", "--platform", "arm64", uri+":list"))
		assert.Equal(t, "shell", env.ReadFile(dir+"/rootfs/bin/sh"))
	})
}
