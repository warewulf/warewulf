//go:build linux
// +build linux

package child

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/warewulf/warewulf/internal/pkg/image"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/util"
)

func Test_checkMountPoints(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	env.MkdirAll("/var/lib/warewulf/chroots/test/rootfs/usr/lib/dracut/modules.d")
	env.MkdirAll("/var/lib/warewulf/chroots/test/rootfs/etc")
	env.CreateFile("/var/lib/warewulf/chroots/test/rootfs/etc/existing")
	env.MkdirAll("/srv/source/dir")
	env.CreateFile("/srv/source/file")

	binds := image.InitMountPnts([]string{
		// a missing nested directory: the host has no such destination path,
		// so the source decides that it is a directory
		env.GetPath("/srv/source/dir") + ":/usr/lib/dracut/modules.d/90wwinit:ro",
		// a missing file
		env.GetPath("/srv/source/file") + ":/etc/missing",
		// an existing mount point needs nothing
		env.GetPath("/srv/source/file") + ":/etc/existing",
		// a missing source is not mounted
		env.GetPath("/srv/source/none") + ":/etc/none",
		// copies are not mounted
		env.GetPath("/srv/source/file") + ":/etc/copy:copy",
	})
	objects := checkMountPoints("test", binds)
	assert.Equal(t, []string{"/usr/lib/dracut/modules.d/90wwinit/", "/etc/missing"}, objects)

	lowerDir := env.GetPath("/lower")
	env.MkdirAll("/lower")
	createLowerObjects(lowerDir, objects)
	assert.True(t, util.IsDir(filepath.Join(lowerDir, "usr/lib/dracut/modules.d/90wwinit")))
	assert.True(t, util.IsFile(filepath.Join(lowerDir, "etc/missing")))
}
