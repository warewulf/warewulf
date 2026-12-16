package node

import (
	"testing"

	types_3_4 "github.com/coreos/ignition/v2/config/v3_2/types"
	"github.com/stretchr/testify/assert"
)

func Test_GetIgnitionStorage(t *testing.T) {
	label := "scratch"
	size := 1024
	start := 2048
	tests := map[string]struct {
		partition  Partition
		partitions []types_3_4.Partition
		err        string
	}{
		"size and start": {
			partition:  Partition{Number: "1", SizeMiB: "1024", StartMiB: "2048"},
			partitions: []types_3_4.Partition{{Label: &label, Number: 1, SizeMiB: &size, StartMiB: &start}},
		},
		"invalid number": {
			partition: Partition{Number: "one"},
			err:       `disk /dev/vda, partition scratch: invalid number "one": strconv.Atoi: parsing "one": invalid syntax`,
		},
		"invalid size": {
			partition: Partition{SizeMiB: "20G"},
			err:       `disk /dev/vda, partition scratch: invalid size_mib "20G": strconv.Atoi: parsing "20G": invalid syntax`,
		},
		"invalid start": {
			partition: Partition{StartMiB: "1G"},
			err:       `disk /dev/vda, partition scratch: invalid start_mib "1G": strconv.Atoi: parsing "1G": invalid syntax`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			n := NewNode("n1")
			n.Disks = map[string]*Disk{
				"/dev/vda": {Partitions: map[string]*Partition{"scratch": &tt.partition}},
			}
			stor, _, err := n.GetIgnitionStorage()
			if tt.err != "" {
				assert.EqualError(t, err, tt.err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.partitions, stor.Disks[0].Partitions)
		})
	}
}

func Test_GetIgnitionStorage_MountOptions(t *testing.T) {
	tests := map[string]struct {
		mountOptions string
		expected     []types_3_4.MountOption
	}{
		"none": {
			mountOptions: "",
			expected:     nil,
		},
		"single": {
			mountOptions: "sync",
			expected:     []types_3_4.MountOption{"sync"},
		},
		"multiple": {
			mountOptions: "sync,noatime",
			expected:     []types_3_4.MountOption{"sync", "noatime"},
		},
		"spaces and empty entries": {
			mountOptions: " sync, ,noatime,",
			expected:     []types_3_4.MountOption{"sync", "noatime"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			n := NewNode("n1")
			n.FileSystems = map[string]*FileSystem{
				"/dev/vda1": {Format: "ext4", Path: "/scratch", MountOptions: tt.mountOptions},
			}
			stor, _, err := n.GetIgnitionStorage()
			assert.NoError(t, err)
			assert.Len(t, stor.Filesystems, 1)
			assert.Equal(t, tt.expected, stor.Filesystems[0].MountOptions)
		})
	}
}
