package node

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	types_3_4 "github.com/coreos/ignition/v2/config/v3_2/types"
	"github.com/coreos/vcontext/path"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func (node *Node) DiskList() (disks []*Disk) {
	names := make([]string, 0, len(node.Disks))
	for name := range node.Disks {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		disk := node.Disks[name]
		if disk != nil {
			disks = append(disks, disk)
		}
	}
	return disks
}

func (node *Node) FileSystemList() (fs []*FileSystem) {
	names := make([]string, 0, len(node.FileSystems))
	for name := range node.FileSystems {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fsys := node.FileSystems[name]
		if fsys != nil {
			fs = append(fs, fsys)
		}
	}
	return fs
}

func (disk *Disk) Id() string {
	return disk.id
}

func (disk *Disk) PartitionList() (partitions []*Partition) {
	names := make([]string, 0, len(disk.Partitions))
	for name := range disk.Partitions {
		names = append(names, name)
	}
	sort.SliceStable(names, func(i, j int) bool {
		pi := disk.Partitions[names[i]]
		pj := disk.Partitions[names[j]]

		// Try to compare by Number (as int)
		ni, erri := strconv.Atoi(pi.Number)
		nj, errj := strconv.Atoi(pj.Number)
		if erri == nil && errj == nil {
			if ni != nj {
				return ni < nj
			}
		} else if erri == nil {
			return true // i has a number, j does not
		} else if errj == nil {
			return false // j has a number, i does not
		}

		// Next, compare by id if set
		if pi.id != "" && pj.id != "" {
			if pi.id != pj.id {
				return pi.id < pj.id
			}
		} else if pi.id != "" {
			return true // i has id, j does not
		} else if pj.id != "" {
			return false // j has id, i does not
		}

		// Fallback: compare by name (map key)
		return names[i] < names[j]
	})
	for _, name := range names {
		part := disk.Partitions[name]
		if part != nil {
			partitions = append(partitions, part)
		}
	}
	return partitions
}

func (partition *Partition) Id() string {
	return partition.id
}

func (fs *FileSystem) Id() string {
	return fs.id
}

/*
Create a ignition struct class for ignition
*/
func (node *Node) GetIgnitionStorage() (stor types_3_4.Storage, rep string, err error) {
	var fileSystems []types_3_4.Filesystem
	for fsdevice, fs := range node.FileSystems {
		var mountOptions []types_3_4.MountOption
		for _, opt := range strings.Split(fs.MountOptions, ",") {
			if opt = strings.TrimSpace(opt); opt != "" {
				mountOptions = append(mountOptions, types_3_4.MountOption(opt))
			}
		}
		var fsOption []types_3_4.FilesystemOption
		for _, opt := range fs.Options {
			fsOption = append(fsOption, types_3_4.FilesystemOption(opt))
		}
		myFs := types_3_4.Filesystem{
			Device: fsdevice,
			Path:   &fs.Path,
		}
		if fs.WipeFileSystemP != nil {
			wipeFs := fs.WipeFileSystem()
			myFs.WipeFilesystem = &wipeFs
		}
		if fs.Format != "" {
			myFs.Format = &fs.Format
		}
		if fs.Label != "" {
			myFs.Label = &fs.Label
		}
		if len(mountOptions) != 0 {
			myFs.MountOptions = mountOptions
		}
		if len(fs.Options) != 0 {
			myFs.Options = fsOption
		}
		if fs.Uuid != "" {
			myFs.UUID = &fs.Uuid
		}
		wwlog.Debug("created file system struct: %v", myFs)
		fileSystems = append(fileSystems, myFs)
	}
	sort.SliceStable(fileSystems, func(i int, j int) bool {
		return fileSystems[i].Device < fileSystems[j].Device
	})
	var disks []types_3_4.Disk
	for diskDev, disk := range node.Disks {
		var partitions []types_3_4.Partition
		for partlabel, part := range disk.Partitions {
			label := partlabel
			var number int
			if part.Number != "" {
				number, err = strconv.Atoi(part.Number)
				if err != nil {
					err = fmt.Errorf("disk %s, partition %s: invalid number %q: %w", diskDev, partlabel, part.Number, err)
					return
				}
			}
			myPart := types_3_4.Partition{
				Label:  &label,
				Number: number,
			}
			if part.ShouldExistP != nil {
				shouldExist := part.ShouldExist()
				myPart.ShouldExist = &shouldExist
			}
			if part.WipePartitionEntryP != nil {
				wipeEntry := part.WipePartitionEntry()
				myPart.WipePartitionEntry = &wipeEntry
			}
			if part.Guid != "" {
				myPart.GUID = &part.Guid
			}
			if part.ResizeP != nil {
				resize := part.Resize()
				myPart.Resize = &resize
			}
			if part.SizeMiB != "" {
				var size int
				size, err = strconv.Atoi(part.SizeMiB)
				if err != nil {
					err = fmt.Errorf("disk %s, partition %s: invalid size_mib %q: %w", diskDev, partlabel, part.SizeMiB, err)
					return
				}
				myPart.SizeMiB = &size
			}
			if part.StartMiB != "" {
				var start int
				start, err = strconv.Atoi(part.StartMiB)
				if err != nil {
					err = fmt.Errorf("disk %s, partition %s: invalid start_mib %q: %w", diskDev, partlabel, part.StartMiB, err)
					return
				}
				myPart.StartMiB = &start
			}
			if part.TypeGuid != "" {
				myPart.TypeGUID = &part.TypeGuid
			}
			partitions = append(partitions, myPart)
		}
		sort.SliceStable(partitions, func(i int, j int) bool {
			if partitions[i].Number == partitions[j].Number {
				if partitions[i].SizeMiB != nil && partitions[j].SizeMiB == nil {
					return true
				}
				if partitions[j].SizeMiB != nil && partitions[i].SizeMiB == nil {
					return false
				}
				return *partitions[i].SizeMiB < *partitions[j].SizeMiB
			}
			return partitions[i].Number < partitions[j].Number
		})
		disk_struct := types_3_4.Disk{
			Device:     diskDev,
			Partitions: partitions,
		}
		if disk.WipeTableP != nil {
			wipe := disk.WipeTable()
			disk_struct.WipeTable = &wipe
		}
		disks = append(disks, disk_struct)
	}
	stor = types_3_4.Storage{
		Disks:       disks,
		Filesystems: fileSystems,
	}
	report := stor.Validate(path.ContextPath{})
	if report.IsFatal() {
		err = errors.New(report.String())
	}
	rep = report.String()
	return
}

type MyIgnition struct {
	Version string `json:"version"`
}
type SimpleIgnitionConfig struct {
	Ignition MyIgnition        `json:"ignition"`
	Storage  types_3_4.Storage `json:"storage"`
}

/*
Get a simple config which can be marshalled to json
*/
func (node *Node) GetIgnitionConfig() (conf SimpleIgnitionConfig, rep string, err error) {
	conf.Storage, rep, err = node.GetIgnitionStorage()
	conf.Ignition.Version = "3.1.0"
	return
}
