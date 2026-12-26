package configure

import (
	"os"
	"path"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/overlay"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

// TestTFTPDirectoryMode covers #1991: a host overlay build that writes
// grub.cfg before `wwctl configure tftp` runs creates $tftproot/warewulf with
// the mode of the overlay's rootfs, packaged 0750, which a TFTP server that
// drops privileges, such as dnsmasq, cannot read.
func TestTFTPDirectoryMode(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	conf := env.Configure()

	env.WriteFile("var/lib/warewulf/overlays/tftproot/rootfs/grub.cfg.ww",
		`{{ file (print .Tftp.TftpRoot "/warewulf/grub.cfg") }}`)
	env.Chmod("var/lib/warewulf/overlays/tftproot/rootfs", 0o750)
	// The build anchors an absolute file() path under its output directory,
	// which is / for a host overlay.
	conf.TFTP.TftpRoot = "/" + testenv.Tftpdir
	require.NoError(t, overlay.BuildOverlayIndir(node.Node{}, []node.Node{}, []string{"tftproot"}, env.BaseDir))

	conf.TFTP.TftpRoot = env.GetPath(testenv.Tftpdir)
	disabled := false
	conf.Warewulf.EnableHostOverlayP = &disabled
	conf.TFTP.EnabledP = &disabled
	conf.TFTP.IpxeBinaries = map[string]string{}
	require.NoError(t, TFTP())

	info, err := os.Stat(env.GetPath(path.Join(testenv.Tftpdir, "warewulf")))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), info.Mode().Perm())
}
