package delete

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

func TestDeleteMissingNodeDB(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	source := filepath.Join(testenv.WWChrootdir, "test/rootfs/file")
	image := filepath.Join(testenv.WWProvisiondir, "images/test.img")
	env.WriteFile(source, "source")
	env.WriteFile(image, "image")
	nodesConf := env.GetPath("etc/warewulf/nodes.conf")
	require.NoError(t, os.Remove(nodesConf))

	cmd := GetCommand()
	yes, silenceErrors, silenceUsage := SetYes, cmd.SilenceErrors, cmd.SilenceUsage
	t.Cleanup(func() {
		SetYes = yes
		cmd.SilenceErrors = silenceErrors
		cmd.SilenceUsage = silenceUsage
		cmd.SetArgs(nil)
	})
	// Skip confirmation without marking the shared --yes flag as changed.
	SetYes = true
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"test"})
	err := cmd.Execute()

	assert.Equal(t, "source", env.ReadFile(source))
	assert.Equal(t, "image", env.ReadFile(image))
	assert.ErrorIs(t, err, fs.ErrNotExist)
	var pathErr *fs.PathError
	require.ErrorAs(t, err, &pathErr)
	assert.Equal(t, nodesConf, pathErr.Path)
	assert.EqualError(t, err, "error deleting image test: could not open nodeDB: "+pathErr.Error())
}
