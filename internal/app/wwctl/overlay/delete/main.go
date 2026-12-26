package delete

import (
	"slices"

	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/overlay"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func CobraRunE(cmd *cobra.Command, args []string) error {
	name := args[0]
	myOverlay, err := overlay.Get(name)
	if err != nil {
		return err
	}
	if len(args) == 2 {
		return myOverlay.DeleteFile(args[1], Force, Parents)
	}
	if !myOverlay.IsDistributionOverlay() {
		warnIfInUse(name)
	}
	return myOverlay.Delete(Force)
}

func warnIfInUse(name string) {
	conf := config.Get()
	if (conf.DHCP != nil && slices.Contains(conf.DHCP.Overlays, name)) ||
		(conf.TFTP != nil && slices.Contains(conf.TFTP.Overlays, name)) ||
		(conf.NFS != nil && slices.Contains(conf.NFS.Overlays, name)) ||
		(conf.SSH != nil && slices.Contains(conf.SSH.Overlays, name)) ||
		(conf.Hostfile != nil && slices.Contains(conf.Hostfile.Overlays, name)) {
		wwlog.Warn("overlay %q is configured as a host overlay in warewulf.conf", name)
	}

	db, err := node.New()
	if err != nil {
		wwlog.Warn("could not check references to overlay %q: %v", name, err)
		return
	}
	excluded := func(p *node.Profile) bool {
		return !node.HasReference(p.SystemOverlay, name) && !node.HasReference(p.RuntimeOverlay, name)
	}
	nodes := slices.DeleteFunc(db.ListNodesUsingOverlay(name), func(id string) bool {
		return excluded(&db.Nodes[id].Profile)
	})
	profiles := slices.DeleteFunc(db.ListProfilesUsingOverlay(name), func(id string) bool {
		return excluded(db.NodeProfiles[id])
	})
	if users := node.FormatReferences(nodes, profiles); users != "" {
		wwlog.Warn("overlay %q is in use by %s", name, users)
	}
}
