package warewulfd

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

func Test_GetNodeOrSetDiscoverable(t *testing.T) {
	var tests = map[string]struct {
		nodesConf    string
		hwaddr       string
		node         string
		err          bool
		initFiles    []string
		removedFiles []string
		// a later request, and the node it should discover
		nextHwaddr string
		nextNode   string
	}{
		"empty": {
			nodesConf: `
nodes: {}
`,
			hwaddr: "00:00:00:00:00:00",
			err:    true,
		},
		"configured": {
			nodesConf: `
nodes:
  n1:
    network devices:
      default:
        hwaddr: 00:00:00:00:00:01
`,
			hwaddr: "00:00:00:00:00:01",
			node:   "n1",
		},
		"discoverable": {
			nodesConf: `
nodes:
  n1:
    discoverable: true
    network devices:
      default: {}
`,
			hwaddr: "00:00:00:00:00:01",
			node:   "n1",
		},
		"discoverable autobuild": {
			initFiles: []string{
				"/srv/warewulf/overlays/n1/__SYSTEM__.img",
				"/srv/warewulf/overlays/n1/__SYSTEM__.img.gz",
				"/srv/warewulf/overlays/n1/__RUNTIME__.img",
				"/srv/warewulf/overlays/n1/__RUNTIME__.img.gz",
			},
			removedFiles: []string{
				"/srv/warewulf/overlays/n1/__SYSTEM__.img",
				"/srv/warewulf/overlays/n1/__SYSTEM__.img.gz",
				"/srv/warewulf/overlays/n1/__RUNTIME__.img",
				"/srv/warewulf/overlays/n1/__RUNTIME__.img.gz",
			},
			nodesConf: `
nodes:
  n1:
    discoverable: true
    network devices:
      default: {}
`,
			hwaddr: "00:00:00:00:00:01",
			node:   "n1",
		},
		"discoverable with primary": {
			nodesConf: `
nodes:
  n1:
    discoverable: true
    primary netdev: default
    network devices:
      default: {}
`,
			hwaddr: "00:00:00:00:00:01",
			node:   "n1",
		},
		"discoverable without network": {
			nodesConf: `
nodeprofiles:
  default:
    network devices:
      default:
        netmask: 255.255.255.0
nodes:
  n1:
    profiles:
    - default
    discoverable: true
`,
			hwaddr: "00:00:00:00:00:01",
			node:   "n1",
		},
		"discoverable infiniband": {
			nodesConf: `
nodes:
  n1:
    discoverable: true
    network devices:
      ib0: {}
`,
			hwaddr: "80:00:02:08:fe:80:00:00:00:00:00:00:00:02:c9:03:00:11:22:33",
			node:   "n1",
		},
		"discoverable invalid hwaddr": {
			nodesConf: `
nodes:
  n1:
    discoverable: true
    network devices:
      default: {}
`,
			hwaddr:     "00:00:00:00:00:01;\n}",
			err:        true,
			nextHwaddr: "00:00:00:00:00:02",
			nextNode:   "n1",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			for _, file := range tt.initFiles {
				env.CreateFile(file)
			}
			defer env.RemoveAll()
			env.WriteFile("/etc/warewulf/nodes.conf", tt.nodesConf)

			err := LoadNodeDB()
			assert.NoError(t, err)

			node, err := GetOrDiscoverNode(tt.hwaddr, "", true)
			if tt.err {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.node, node.Id())
			}
			for _, file := range tt.removedFiles {
				assert.NoFileExists(t, env.GetPath(file), "File should not exist: %s", file)
			}
			if tt.nextHwaddr != "" {
				node, err := GetOrDiscoverNode(tt.nextHwaddr, "", true)
				assert.NoError(t, err)
				assert.Equal(t, tt.nextNode, node.Id())
			}
		})
	}
}

func Test_GetNode(t *testing.T) {
	t.Run("configured node found", func(t *testing.T) {
		env := testenv.New(t)
		defer env.RemoveAll()
		env.WriteFile("/etc/warewulf/nodes.conf", `
nodes:
  n1:
    network devices:
      default:
        hwaddr: 00:00:00:00:00:01
`)
		assert.NoError(t, LoadNodeDB())

		n, err := GetNode("00:00:00:00:00:01")
		assert.NoError(t, err)
		assert.Equal(t, "n1", n.Id())
	})

	t.Run("stored hwaddr in another notation is found", func(t *testing.T) {
		env := testenv.New(t)
		defer env.RemoveAll()
		env.WriteFile("/etc/warewulf/nodes.conf", `
nodes:
  n1:
    network devices:
      default:
        hwaddr: AA-BB-CC-DD-EE-01
  n2:
    network devices:
      default:
        hwaddr: aabb.ccdd.ee02
`)
		assert.NoError(t, LoadNodeDB())

		n, err := GetNode("aa:bb:cc:dd:ee:01")
		assert.NoError(t, err)
		assert.Equal(t, "n1", n.Id())
		n, err = GetNode("aa:bb:cc:dd:ee:02")
		assert.NoError(t, err)
		assert.Equal(t, "n2", n.Id())
	})

	t.Run("unknown hwaddr returns error", func(t *testing.T) {
		env := testenv.New(t)
		defer env.RemoveAll()
		env.WriteFile("/etc/warewulf/nodes.conf", `
nodes:
  n1:
    network devices:
      default:
        hwaddr: 00:00:00:00:00:01
`)
		assert.NoError(t, LoadNodeDB())

		_, err := GetNode("ff:ff:ff:ff:ff:ff")
		assert.Error(t, err)
	})

	t.Run("does not consume discoverable nodes", func(t *testing.T) {
		// This is the key behavioral difference from GetOrDiscoverNode:
		// an unknown hwaddr must NOT cause a discoverable node to be
		// configured, even when one is available.
		env := testenv.New(t)
		defer env.RemoveAll()
		env.WriteFile("/etc/warewulf/nodes.conf", `
nodes:
  n1:
    discoverable: true
    network devices:
      default: {}
`)
		assert.NoError(t, LoadNodeDB())

		conf := warewulfconf.Get()
		nodesConfPath := path.Join(conf.Paths.Sysconfdir, "warewulf", "nodes.conf")
		before, err := os.ReadFile(nodesConfPath)
		assert.NoError(t, err)

		_, err = GetNode("ff:ff:ff:ff:ff:ff")
		assert.Error(t, err)

		// Verify the database was not mutated.
		after, err := os.ReadFile(nodesConfPath)
		assert.NoError(t, err)
		assert.Equal(t, string(before), string(after), "GetNode must not write to nodes.conf")
	})
}

func Test_GetOrDiscoverNode_Concurrent(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	env.WriteFile("/etc/warewulf/nodes.conf", `
nodeprofiles:
  default:
    comment: test
nodes:
  n1:
    profiles: [default]
    asset key: key1
    network devices:
      default:
        hwaddr: 00:00:00:00:00:01
  n2:
    profiles: [default]
    network devices:
      default:
        hwaddr: 00:00:00:00:00:02
  d1:
    profiles: [default]
    discoverable: true
    network devices:
      default: {}
`)
	assert.NoError(t, LoadNodeDB())

	const requests = 64
	type result struct {
		id  string
		err error
	}
	results := make([]result, requests)
	var wg sync.WaitGroup
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			n, err := GetOrDiscoverNode(fmt.Sprintf("02:00:01:00:00:%02x", i), "", false)
			results[i] = result{id: n.Id(), err: err}
		}(i)
	}
	wg.Wait()

	// Exactly one request claims d1; every other request finds no
	// discoverable node left, and nothing fails for any other reason.
	var winners []string
	for i, r := range results {
		hwaddr := fmt.Sprintf("02:00:01:00:00:%02x", i)
		if r.err == nil {
			assert.Equal(t, "d1", r.id, "request from %s", hwaddr)
			winners = append(winners, hwaddr)
		} else {
			assert.ErrorIs(t, r.err, node.ErrNoUnconfigured, "request from %s", hwaddr)
		}
	}
	assert.Len(t, winners, 1, "exactly one request should claim the discoverable node")

	conf := warewulfconf.Get()
	data, err := os.ReadFile(path.Join(conf.Paths.Sysconfdir, "warewulf", "nodes.conf"))
	assert.NoError(t, err)
	registry, err := node.Parse(data)
	assert.NoError(t, err)
	assert.Len(t, registry.Nodes, 3)
	if assert.Contains(t, registry.Nodes, "n1") {
		assert.Equal(t, "key1", registry.Nodes["n1"].AssetKey)
		assert.Equal(t, "00:00:00:00:00:01", registry.Nodes["n1"].NetDevs["default"].Hwaddr())
	}
	if assert.Contains(t, registry.Nodes, "n2") {
		assert.Equal(t, "00:00:00:00:00:02", registry.Nodes["n2"].NetDevs["default"].Hwaddr())
	}
	if assert.Contains(t, registry.Nodes, "d1") && len(winners) == 1 {
		assert.False(t, registry.Nodes["d1"].Discoverable.Bool())
		assert.Equal(t, winners[0], registry.Nodes["d1"].NetDevs["default"].Hwaddr())
	}
}

func Test_GetOrDiscoverNode_AssetKey(t *testing.T) {
	nodesConf := `
nodes:
  d1:
    discoverable: true
    asset key: key1
    network devices:
      default: {}
`
	tests := map[string]struct {
		assetkey string
		claimed  bool
	}{
		"no asset key":      {assetkey: "", claimed: false},
		"wrong asset key":   {assetkey: "wrong", claimed: false},
		"correct asset key": {assetkey: "key1", claimed: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			env.WriteFile("/etc/warewulf/nodes.conf", nodesConf)
			assert.NoError(t, LoadNodeDB())
			conf := warewulfconf.Get()
			nodesConfPath := path.Join(conf.Paths.Sysconfdir, "warewulf", "nodes.conf")
			before, err := os.ReadFile(nodesConfPath)
			assert.NoError(t, err)

			n, err := GetOrDiscoverNode("00:00:00:00:00:01", tt.assetkey, false)

			after, readErr := os.ReadFile(nodesConfPath)
			assert.NoError(t, readErr)
			if tt.claimed {
				assert.NoError(t, err)
				assert.Equal(t, "d1", n.Id())
				assert.NotEqual(t, string(before), string(after))
			} else {
				assert.ErrorIs(t, err, node.ErrNoUnconfigured)
				assert.Equal(t, string(before), string(after), "nodes.conf must not change")
			}
		})
	}
}

func Test_initHandleRequest_EfibootDiscovery(t *testing.T) {
	keyless := `
nodes:
  d1:
    discoverable: true
    network devices:
      default: {}
`
	keyed := `
nodes:
  d1:
    discoverable: true
    asset key: key1
    network devices:
      default: {}
`
	tests := map[string]struct {
		nodesConf string
		url       string
		node      string
		hwaddr    string
	}{
		"node without an asset key is discovered from the ARP cache": {
			nodesConf: keyless, url: "/efiboot/shim.efi", node: "d1", hwaddr: "00:00:00:cc:cc:cc"},
		"node with an asset key is not discovered without the key": {
			nodesConf: keyed, url: "/efiboot/shim.efi"},
		"node with an asset key is not discovered with a wrong key": {
			nodesConf: keyed, url: "/efiboot/shim.efi?assetkey=wrong"},
		"node with an asset key is discovered with the key": {
			nodesConf: keyed, url: "/efiboot/shim.efi?wwid=00:00:00:dd:dd:dd&assetkey=key1", node: "d1", hwaddr: "00:00:00:dd:dd:dd"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			env.WriteFile("/etc/warewulf/nodes.conf", tt.nodesConf)
			env.WriteFile("/var/tmp/arpcache", `IP address       HW type     Flags       HW address            Mask     Device
10.10.10.30    0x1         0x2         00:00:00:cc:cc:cc     *        dummy`)
			prevArpFile := arpFile
			arpFile = env.GetPath("/var/tmp/arpcache")
			defer func() { arpFile = prevArpFile }()
			assert.NoError(t, LoadNodeDB())

			conf := warewulfconf.Get()
			nodesConfPath := path.Join(conf.Paths.Sysconfdir, "warewulf", "nodes.conf")
			before, err := os.ReadFile(nodesConfPath)
			assert.NoError(t, err)

			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			req.RemoteAddr = "10.10.10.30:1000"
			ctx, err := initHandleRequest(httptest.NewRecorder(), req)
			assert.NoError(t, err)
			if assert.NotNil(t, ctx) {
				assert.Equal(t, tt.node, ctx.remoteNode.Id())
			}

			after, err := os.ReadFile(nodesConfPath)
			assert.NoError(t, err)
			if tt.node == "" {
				assert.Equal(t, string(before), string(after), "nodes.conf must not change")
				req := httptest.NewRequest(http.MethodGet, tt.url, nil)
				req.RemoteAddr = "10.10.10.30:1000"
				w := httptest.NewRecorder()
				HandleEfiBoot(w, req)
				assert.Equal(t, http.StatusBadRequest, w.Code)
			} else {
				registry, err := node.New()
				assert.NoError(t, err)
				if assert.Contains(t, registry.Nodes, tt.node) {
					assert.False(t, registry.Nodes[tt.node].Discoverable.Bool())
					assert.Equal(t, tt.hwaddr, registry.Nodes[tt.node].NetDevs["default"].Hwaddr())
				}
			}
		})
	}
}
