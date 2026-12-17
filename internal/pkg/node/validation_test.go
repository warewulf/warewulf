package node

import (
	"math"
	"reflect"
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
		{name: "decimal spelling", partition: Partition{Number: "+0002", StartMiB: "10", SizeMiB: "20"}, netdev: NetDev{MTU: "1500", PrefixLen6: "64"}},
		{name: "size with leading zeros", partition: Partition{SizeMiB: "010"}, wantError: `size_mib "010"`},
		{name: "size with plus", partition: Partition{SizeMiB: "+20"}, wantError: `size_mib "+20"`},
		{name: "start with leading zeros", partition: Partition{StartMiB: "08"}, wantError: `start_mib "08"`},
		{name: "start with plus", partition: Partition{StartMiB: "+10"}, wantError: `start_mib "+10"`},
		{name: "MTU with leading zeros", netdev: NetDev{MTU: "01500"}, wantError: `mtu "01500"`},
		{name: "MTU with plus", netdev: NetDev{MTU: "+1500"}, wantError: `mtu "+1500"`},
		{name: "prefix with leading zeros", netdev: NetDev{PrefixLen6: "064"}, wantError: `prefixlen6 "064"`},
		{name: "prefix with plus", netdev: NetDev{PrefixLen6: "+64"}, wantError: `prefixlen6 "+64"`},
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
	p := Profile{NetDevs: map[string]*NetDev{"eth0": {MTU: "01500"}}}
	edit := p.Clone()
	edit.NetDevs["eth0"].PrefixLen6 = "64"
	edit.Resources = map[string]Resource{"network devices": map[string]string{"mtu": "arbitrary"}}
	require.NoError(t, ValidateNumericFields(edit, &p))
	assert.Equal(t, "01500", edit.NetDevs["eth0"].MTU)

	edit.NetDevs["eth1"] = &NetDev{MTU: "01500"}
	require.ErrorContains(t, ValidateNumericFields(edit, &p), "eth1")
	delete(edit.NetDevs, "eth1")
	edit.NetDevs["eth0"].MTU = "9k"
	require.ErrorContains(t, ValidateNumericFields(edit, &p), "9k")
	edit.NetDevs["eth0"].MTU = ""
	require.NoError(t, ValidateNumericFields(edit, &p))
}

func TestUintTagsUseStringFields(t *testing.T) {
	var check func(reflect.Type)
	check = func(typ reflect.Type) {
		switch typ.Kind() {
		case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Array:
			check(typ.Elem())
		case reflect.Struct:
			for field := range typ.Fields() {
				if field.Tag.Get("type") == "uint" {
					assert.Equal(t, reflect.TypeFor[string](), field.Type, "%s.%s is tagged as uint", typ, field.Name)
				}
				check(field.Type)
			}
		}
	}
	check(reflect.TypeFor[Node]())
}
