package node

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"
)

func TestParseHardwareAddr(t *testing.T) {
	for in, want := range map[string]string{
		"":                        "",
		"aa:bb:cc:dd:ee:ff":       "aa:bb:cc:dd:ee:ff",
		"AA:BB:CC:DD:EE:FF":       "aa:bb:cc:dd:ee:ff",
		"aa-bb-cc-dd-ee-ff":       "aa:bb:cc:dd:ee:ff",
		"aabb.ccdd.eeff":          "aa:bb:cc:dd:ee:ff",
		"02:00:5e:10:00:00:00:01": "02:00:5e:10:00:00:00:01",
		"0200.5e10.0000.0001":     "02:00:5e:10:00:00:00:01",
		"00-00-00-00-FE-80-00-00-00-00-00-00-02-00-5E-10-00-00-00-01": "00:00:00:00:fe:80:00:00:00:00:00:00:02:00:5e:10:00:00:00:01",
	} {
		got, err := ParseHardwareAddr(in)
		assert.NoError(t, err, in)
		assert.Equal(t, want, got.String(), in)
	}
	for _, in := range []string{"not-a-mac", "aa:bb:cc", "aa:bb:cc:dd:ee:ff;", "aa:bb:cc:dd:ee:ff\nINFO", " aa:bb:cc:dd:ee:ff"} {
		_, err := ParseHardwareAddr(in)
		var hwErr *InvalidHardwareAddrError
		assert.ErrorAs(t, err, &hwErr, in)
	}
}

func TestHardwareAddrText(t *testing.T) {
	var dev NetDev
	require.NoError(t, yaml.Unmarshal([]byte("hwaddr: AA-BB-CC-DD-EE-FF\n"), &dev))
	assert.Equal(t, "aa:bb:cc:dd:ee:ff", dev.Hwaddr())

	out, err := yaml.Marshal(&dev)
	require.NoError(t, err)
	assert.Equal(t, "hwaddr: aa:bb:cc:dd:ee:ff\n", string(out))

	out, err = json.Marshal(&dev)
	require.NoError(t, err)
	assert.Contains(t, string(out), `"hwaddr":"aa:bb:cc:dd:ee:ff"`)

	var fromJSON NetDev
	require.NoError(t, json.Unmarshal([]byte(`{"hwaddr":"aabb.ccdd.eeff"}`), &fromJSON))
	assert.Equal(t, "aa:bb:cc:dd:ee:ff", fromJSON.Hwaddr())
	assert.Error(t, json.Unmarshal([]byte(`{"hwaddr":"not-a-mac"}`), &fromJSON))

	// An empty address is omitted.
	out, err = yaml.Marshal(&NetDev{Device: "eth0"})
	require.NoError(t, err)
	assert.NotContains(t, string(out), "hwaddr")
	out, err = json.Marshal(&NetDev{Device: "eth0"})
	require.NoError(t, err)
	assert.NotContains(t, string(out), "hwaddr")
}

func TestParseInvalidHardwareAddr(t *testing.T) {
	nodes, err := Parse([]byte(`
nodeprofiles:
  p1:
    network devices:
      default:
        hwaddr: TBD
        device: eth0
nodes:
  n1:
    network devices:
      default:
        hwaddr: "00:00:00:00:00:01;\n}"
        device: eth1
      ib:
        hwaddr: 00:11:22
  n2:
    profiles: [p1]
    network devices:
      default:
        hwaddr: 0200.00ff.ee07
`))
	require.NoError(t, err, "an invalid hwaddr does not stop nodes.conf from loading")

	n1 := nodes.Nodes["n1"]
	require.NotNil(t, n1)
	assert.Nil(t, n1.NetDevs["default"].HwaddrP, "an invalid hwaddr is left unset")
	assert.Equal(t, "eth1", n1.NetDevs["default"].Device, "the rest of the network device loads")
	assert.Nil(t, n1.NetDevs["ib"].HwaddrP)
	assert.Nil(t, nodes.NodeProfiles["p1"].NetDevs["default"].HwaddrP)
	assert.Equal(t, "eth0", nodes.NodeProfiles["p1"].NetDevs["default"].Device)
	assert.Equal(t, "02:00:00:ff:ee:07", nodes.Nodes["n2"].NetDevs["default"].Hwaddr(),
		"a valid hwaddr in another notation loads in canonical form")

	out, err := yaml.Marshal(nodes)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(out), "hwaddr:"), "invalid hwaddrs are dropped when saved")
	assert.Contains(t, string(out), "hwaddr: 02:00:00:ff:ee:07")

	var netdev NetDev
	err = json.Unmarshal([]byte(`{"hwaddr": "TBD"}`), &netdev)
	assert.Error(t, err, "JSON, used by the REST API, still rejects an invalid hwaddr")
}

func TestHardwareAddrFlag(t *testing.T) {
	addr := MustParseHardwareAddr("aa:bb:cc:dd:ee:ff")
	flag := hardwareAddrFlag{ptr: &addr}
	assert.Equal(t, "aa:bb:cc:dd:ee:ff", flag.String())

	require.NoError(t, flag.Set("11-22-33-44-55-66"))
	assert.Equal(t, "11:22:33:44:55:66", addr.String())

	assert.Error(t, flag.Set("not-a-mac"))
	assert.Equal(t, "11:22:33:44:55:66", addr.String(), "an invalid value leaves the address unchanged")

	for _, unset := range []string{"UNDEF", "undef", "UNSET"} {
		addr = MustParseHardwareAddr("aa:bb:cc:dd:ee:ff")
		require.NoError(t, flag.Set(unset))
		assert.Empty(t, addr, unset)
		assert.NotNil(t, addr, "an unset is recorded as an empty, non-nil address")
	}
}

func TestHardwareAddrMerge(t *testing.T) {
	nodes, err := Parse([]byte(`
nodeprofiles:
  p1:
    network devices:
      default:
        hwaddr: aa:aa:aa:aa:aa:aa
        device: eth0
nodes:
  n1:
    profiles: [p1]
    network devices:
      default:
        hwaddr: bb:bb:bb:bb:bb:bb
  n2:
    profiles: [p1]
`))
	require.NoError(t, err)
	n1, err := nodes.GetNode("n1")
	require.NoError(t, err)
	assert.Equal(t, "bb:bb:bb:bb:bb:bb", n1.NetDevs["default"].Hwaddr(), "a node's hwaddr replaces its profile's")
	n2, err := nodes.GetNode("n2")
	require.NoError(t, err)
	assert.Equal(t, "aa:aa:aa:aa:aa:aa", n2.NetDevs["default"].Hwaddr())

	found, err := nodes.FindByHwaddr("BB-BB-BB-BB-BB-BB")
	require.NoError(t, err)
	assert.Equal(t, "n1", found.Id())
}
