package set

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/app/wwctl/flags"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/hostlist"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/tpm"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/warewulfd"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func CobraRunE(vars *variables) func(cmd *cobra.Command, args []string) (err error) {
	return func(cmd *cobra.Command, args []string) error {
		// remove the default network as the all network values are assigned
		// to this network
		if !node.ObjectIsEmpty(vars.nodeConf.NetDevs["UNDEF"]) || len(vars.nodeAdd.NetTagsAdd) > 0 {
			netDev := *vars.nodeConf.NetDevs["UNDEF"]
			vars.nodeConf.NetDevs[vars.nodeAdd.Net] = &netDev
		}
		delete(vars.nodeConf.NetDevs, "UNDEF")
		if vars.nodeAdd.FsName != "" {
			if !strings.HasPrefix(vars.nodeAdd.FsName, "/dev") {
				if vars.nodeAdd.FsName == vars.nodeAdd.PartName {
					vars.nodeAdd.FsName = "/dev/disk/by-partlabel/" + vars.nodeAdd.PartName
				} else {
					return fmt.Errorf("filesystems need to have a underlying blockdev")
				}
			}
			fs := *vars.nodeConf.FileSystems["UNDEF"]
			vars.nodeConf.FileSystems[vars.nodeAdd.FsName] = &fs
		}
		delete(vars.nodeConf.FileSystems, "UNDEF")
		if vars.nodeAdd.DiskName != "" && vars.nodeAdd.PartName != "" {
			prt := *vars.nodeConf.Disks["UNDEF"].Partitions["UNDEF"]
			vars.nodeConf.Disks["UNDEF"].Partitions[vars.nodeAdd.PartName] = &prt
			delete(vars.nodeConf.Disks["UNDEF"].Partitions, "UNDEF")
			dsk := *vars.nodeConf.Disks["UNDEF"]
			vars.nodeConf.Disks[vars.nodeAdd.DiskName] = &dsk
		}
		if vars.nodeAdd.PartName != "" && vars.nodeAdd.DiskName == "" {
			return fmt.Errorf("partition and disk must be specified")
		}
		delete(vars.nodeConf.Disks, "UNDEF")

		nodeDB, err := node.New()
		if err != nil {
			return fmt.Errorf("could not open configuration: %w", err)
		}

		args = hostlist.Expand(args)
		if len(args) == 0 && !vars.setNodeAll {
			return fmt.Errorf("no nodes specified; use --all to modify all nodes")
		}
		if vars.setNodeAll {
			args = nodeDB.ListAllNodes()
			wwlog.Warn("this command will modify all nodes")
		} else if len(nodeDB.ListAllNodes()) == 0 {
			wwlog.Warn("no nodes/profiles found")
			return nil
		}

		if err := flags.ValidateImage(cmd, vars.nodeConf.ImageName); err != nil {
			return err
		}
		changed := cmd.Flags().Changed
		if changed("tpm") && util.BoolP(vars.nodeConf.TpmP) {
			for _, problem := range tpm.ServerProblems(warewulfconf.Get()) {
				wwlog.Warn("%s", problem.Message)
			}
		}
		checkReferences := flags.NewReferenceChecker(cmd, &nodeDB)
		nodeChanges := map[string][]node.Change{}
		for _, nId := range args {
			wwlog.Debug("evaluating node: %s", nId)
			nodePtr, err := nodeDB.GetNodeOnlyPtr(nId)
			if err != nil {
				wwlog.Warn("invalid node: %s", nId)
				continue
			}
			before := nodePtr.Clone()
			before.Flatten()
			nodePtr.UpdateFrom(&vars.nodeConf, changed)
			if vars.nodeDel.NetDel != "" {
				if _, ok := nodePtr.NetDevs[vars.nodeDel.NetDel]; !ok {
					return fmt.Errorf("network device name doesn't exist: %s", vars.nodeDel.NetDel)
				}
				wwlog.Verbose("Node: %s, Deleting network device: %s", nId, vars.nodeDel.NetDel)
				delete(nodePtr.NetDevs, vars.nodeDel.NetDel)
			}
			if vars.nodeDel.PartDel != "" {
				if vars.nodeAdd.DiskName != "" {
					disk, ok := nodePtr.Disks[vars.nodeAdd.DiskName]
					if !ok || disk == nil {
						return fmt.Errorf("disk doesn't exist: %s", vars.nodeAdd.DiskName)
					}
					if _, ok := disk.Partitions[vars.nodeDel.PartDel]; !ok {
						return fmt.Errorf("partition doesn't exist: %s", vars.nodeDel.PartDel)
					}
					wwlog.Verbose("Node: %s, on disk %s, deleting partition: %s", nId, vars.nodeAdd.DiskName, vars.nodeDel.PartDel)
					delete(disk.Partitions, vars.nodeDel.PartDel)
				} else {
					found := false
					for diskname, disk := range nodePtr.Disks {
						if _, ok := disk.Partitions[vars.nodeDel.PartDel]; ok {
							wwlog.Verbose("Node: %s, on disk %s, deleting partition: %s", nId, diskname, vars.nodeDel.PartDel)
							delete(disk.Partitions, vars.nodeDel.PartDel)
							found = true
						}
					}
					if !found {
						return fmt.Errorf("partition doesn't exist: %s", vars.nodeDel.PartDel)
					}
				}
			}
			if vars.nodeDel.DiskDel != "" {
				if _, ok := nodePtr.Disks[vars.nodeDel.DiskDel]; ok {
					wwlog.Verbose("Node: %s, deleting disk: %s", nId, vars.nodeDel.DiskDel)
					delete(nodePtr.Disks, vars.nodeDel.DiskDel)
				} else {
					return fmt.Errorf("disk doesn't exist: %s", vars.nodeDel.DiskDel)
				}
			}
			if vars.nodeDel.FsDel != "" {
				if _, ok := nodePtr.FileSystems[vars.nodeDel.FsDel]; ok {
					wwlog.Verbose("Node: %s, deleting filesystem: %s", nId, vars.nodeDel.FsDel)
					delete(nodePtr.FileSystems, vars.nodeDel.FsDel)
				} else {
					return fmt.Errorf("filesystem doesn't exist: %s", vars.nodeDel.FsDel)
				}
			}
			if len(vars.nodeDel.NetTagsDel) > 0 && vars.nodeDel.NetDel != vars.nodeAdd.Net {
				if _, ok := nodePtr.NetDevs[vars.nodeAdd.Net]; !ok {
					wwlog.Warn("Node: %s, network device %s is not defined on this node; no network tags deleted", nId, vars.nodeAdd.Net)
				}
			}
			nodePtr.ApplyTagChanges(vars.nodeAdd, vars.nodeDel)
			nodePtr.Flatten()
			if before != nil {
				checkReferences(&before.Profile, &nodePtr.Profile)
				if ch := node.Diff(before, nodePtr); len(ch) > 0 {
					nodeChanges[nId] = ch
				}
			}
		}

		summary := node.FormatChanges(nodeChanges)
		if !vars.setYes {
			if summary == "" {
				wwlog.Info("No changes to apply.")
				return nil
			}
			wwlog.Output("%s", summary)
			if !util.Confirm(fmt.Sprintf("Apply these changes to %d node(s)?", len(nodeChanges))) {
				wwlog.Info("No changes made!")
				return nil
			}
		} else {
			wwlog.Output("Applying following changes:\n%s", summary)
		}

		if err := nodeDB.Persist(); err != nil {
			return err
		}
		return warewulfd.DaemonReload()
	}
}
