//go:build linux
// +build linux

package child

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateLowerObjectsCreatesNestedMountPaths(t *testing.T) {
	runDir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(runDir, "lower"), 0o755))

	createLowerObjects(runDir, []string{
		"/etc/yum.repos.d/epel.repo",
		"/var/lib/",
	})

	assert.DirExists(t, filepath.Join(runDir, "lower", "etc", "yum.repos.d"))
	assert.FileExists(t, filepath.Join(runDir, "lower", "etc", "yum.repos.d", "epel.repo"))
	assert.DirExists(t, filepath.Join(runDir, "lower", "var", "lib"))
}
