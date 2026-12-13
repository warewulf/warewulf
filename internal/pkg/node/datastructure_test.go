package node

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// DeepCopy must preserve unexported state that gob does not encode.
func TestNode_DeepCopy(t *testing.T) {
	original := NewNode("node1")
	original.valid = true
	original.Profile.id = "profile1"
	original.NetDevs["default"] = &NetDev{Device: "eth0"}
	original.PrimaryNetDev = "default"
	original.updatePrimaryNetDev()
	original.Disks = map[string]*Disk{
		"sda": {
			Partitions: map[string]*Partition{
				"root": {Number: "1"},
			},
		},
	}
	original.FileSystems = map[string]*FileSystem{
		"/": {Format: "xfs"},
	}
	original.setIds("node1")

	copied, err := original.DeepCopy()
	require.NoError(t, err)

	assert.Equal(t, "node1", copied.Id())
	assert.Equal(t, "profile1", copied.Profile.Id())
	assert.True(t, copied.Valid())
	assert.True(t, copied.NetDevs["default"].Primary())
	assert.Equal(t, "sda", copied.Disks["sda"].Id())
	assert.Equal(t, "root", copied.Disks["sda"].Partitions["root"].Id())
	assert.Equal(t, "/", copied.FileSystems["/"].Id())

	copied.Disks["sdb"] = &Disk{}
	copied.FileSystems["/"].Format = "ext4"
	assert.NotContains(t, original.Disks, "sdb")
	assert.Equal(t, "xfs", original.FileSystems["/"].Format)
}
