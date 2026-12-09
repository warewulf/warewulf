package node

import (
	"math"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateNumericFields(t *testing.T) {
	maxInt := strconv.Itoa(math.MaxInt)
	aboveInt := strconv.FormatUint(uint64(math.MaxInt)+1, 10)
	maxMTU := strconv.FormatUint(math.MaxUint32, 10)
	aboveMTU := strconv.FormatUint(uint64(math.MaxUint32)+1, 10)

	tests := []struct {
		name      string
		partition Partition
		netdev    NetDev
		wantError string
	}{
		{name: "absent"},
		{name: "zero", partition: Partition{Number: "0", StartMiB: "0", SizeMiB: "0"}, netdev: NetDev{MTU: "0", PrefixLen6: "0"}},
		{name: "decimal spelling", partition: Partition{SizeMiB: "+00020"}, netdev: NetDev{PrefixLen6: "+064"}},
		{name: "unset", partition: Partition{SizeMiB: "UNDEF"}, netdev: NetDev{MTU: "UNSET"}},
		{name: "upper bounds", partition: Partition{Number: maxInt, StartMiB: maxInt, SizeMiB: maxInt}, netdev: NetDev{MTU: maxMTU, PrefixLen6: "128"}},
		{name: "size suffix", partition: Partition{SizeMiB: "20G"}, wantError: `size_mib "20G"`},
		{name: "size overflow", partition: Partition{SizeMiB: aboveInt}, wantError: "size_mib"},
		{name: "start overflow", partition: Partition{StartMiB: aboveInt}, wantError: "start_mib"},
		{name: "number overflow", partition: Partition{Number: aboveInt}, wantError: "number"},
		{name: "negative", partition: Partition{StartMiB: "-1"}, wantError: `start_mib "-1"`},
		{name: "hex", partition: Partition{Number: "0x10"}, wantError: `number "0x10"`},
		{name: "whitespace", netdev: NetDev{MTU: " 9000"}, wantError: `mtu " 9000"`},
		{name: "unsigned overflow", netdev: NetDev{MTU: aboveMTU}, wantError: "mtu"},
		{name: "parse overflow", partition: Partition{SizeMiB: "18446744073709551616"}, wantError: "exceeds maximum"},
		{name: "prefix past 128", netdev: NetDev{PrefixLen6: "129"}, wantError: `prefixlen6 "129"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := Profile{
				Disks:   map[string]*Disk{"/dev/vda": {Partitions: map[string]*Partition{"data": &tc.partition}}},
				NetDevs: map[string]*NetDev{"eth0": &tc.netdev},
			}
			err := ValidateNumericFields(&p, nil)
			if tc.wantError == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.wantError)
				if tc.netdev.MTU != "" || tc.netdev.PrefixLen6 != "" {
					assert.ErrorContains(t, err, "eth0")
				} else {
					assert.ErrorContains(t, err, "/dev/vda")
					assert.ErrorContains(t, err, "data")
				}
			}
		})
	}
}

func TestValidateNumericFieldsLegacyValue(t *testing.T) {
	p := Profile{NetDevs: map[string]*NetDev{"eth0": {MTU: "jumbo"}}}
	edit := p.Clone()
	edit.NetDevs["eth0"].PrefixLen6 = "64"
	edit.Resources = map[string]Resource{"network devices": map[string]string{"mtu": "arbitrary"}}
	require.NoError(t, ValidateNumericFields(edit, &p))
	assert.Equal(t, "jumbo", edit.NetDevs["eth0"].MTU)

	edit.NetDevs["eth1"] = &NetDev{MTU: "jumbo"}
	require.ErrorContains(t, ValidateNumericFields(edit, &p), "eth1")
	delete(edit.NetDevs, "eth1")
	edit.NetDevs["eth0"].MTU = "9k"
	require.ErrorContains(t, ValidateNumericFields(edit, &p), "9k")
	edit.NetDevs["eth0"].MTU = ""
	require.NoError(t, ValidateNumericFields(edit, &p))
}
