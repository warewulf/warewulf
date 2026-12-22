package warewulfd

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

var parseReqTests = []struct {
	description string
	url         string
	rawQuery    string
	remoteAddr  string
	result      parsedRequest
}{
	{
		description: "basic ipv4 request",
		url:         "/provision/00:00:00:ff:ff:ff",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "ipxe",
		},
	},
	{
		description: "basic ipv6 request",
		url:         "/provision/00:00:00:ff:ff:ff",
		remoteAddr:  "[fd00:5::1:1]:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "fd00:5::1:1",
			remoteport: 9873,
			stage:      "ipxe",
		},
	},
	{
		description: "initramfs dedicated route",
		url:         "/initramfs/00:00:00:ff:ff:ff",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "initramfs",
		},
	},
	{
		description: "grub route with hwaddr in path",
		url:         "/grub/00:00:00:ff:ff:ff",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "grub",
		},
	},
	{
		description: "wwid query param on dedicated route",
		url:         "/kernel/",
		rawQuery:    "wwid=00%3A00%3A00%3Aff%3Aff%3Aff",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "kernel",
		},
	},
	{
		description: "wwid and stage query params on provision route",
		url:         "/provision/",
		rawQuery:    "wwid=00%3A00%3A00%3Aff%3Aff%3Aff&stage=kernel",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "kernel",
		},
	},
	{
		description: "efiboot with wwid and file query params",
		url:         "/efiboot/",
		rawQuery:    "wwid=00%3A00%3A00%3Aff%3Aff%3Aff&file=shim.efi",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "efiboot",
			efifile:    "shim.efi",
		},
	},
	{
		description: "grub with wwid query param",
		url:         "/grub/",
		rawQuery:    "wwid=00%3A00%3A00%3Aff%3Aff%3Aff",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "grub",
		},
	},
	{
		description: "path hwaddr takes priority over wwid query param",
		url:         "/kernel/00:00:00:ff:ff:ff",
		rawQuery:    "wwid=11%3A11%3A11%3A11%3A11%3A11",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "kernel",
		},
	},
	{
		description: "system overlay dedicated route",
		url:         "/system/00:00:00:ff:ff:ff",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "system",
		},
	},
	{
		description: "runtime overlay dedicated route",
		url:         "/runtime/00:00:00:ff:ff:ff",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "runtime",
		},
	},
	{
		description: "stage=grub via provision route serves config (new semantics)",
		url:         "/provision/00:00:00:ff:ff:ff",
		rawQuery:    "stage=grub",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "grub",
		},
	},
	{
		description: "path efifile takes priority over file query param",
		url:         "/efiboot/shim.efi",
		rawQuery:    "wwid=00%3A00%3A00%3Aff%3Aff%3Aff&file=grub.cfg",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "efiboot",
			efifile:    "shim.efi",
		},
	},
	{
		description: "hyphenated upper-case hwaddr is canonicalized",
		url:         "/ipxe/AA-BB-CC-DD-EE-FF",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "aa:bb:cc:dd:ee:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "ipxe",
		},
	},
	{
		description: "dotted hwaddr is canonicalized",
		url:         "/system/aabb.ccdd.eeff",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "aa:bb:cc:dd:ee:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "system",
		},
	},
	{
		description: "EUI-64 wwid is canonicalized",
		url:         "/kernel/",
		rawQuery:    "wwid=02-00-5E-10-00-00-00-01",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "02:00:5e:10:00:00:00:01",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "kernel",
		},
	},
	{
		description: "InfiniBand hwaddr is canonicalized",
		url:         "/tpm/quote/00-00-00-00-FE-80-00-00-00-00-00-00-02-00-5E-10-00-00-00-01",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:00:fe:80:00:00:00:00:00:00:02:00:5e:10:00:00:00:01",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "tpm-quote",
		},
	},
	{
		description: "gz compression",
		url:         "/image/00:00:00:ff:ff:ff",
		rawQuery:    "compress=gz",
		remoteAddr:  "10.5.1.1:9873",
		result: parsedRequest{
			hwaddr:     "00:00:00:ff:ff:ff",
			ipaddr:     "10.5.1.1",
			remoteport: 9873,
			stage:      "image",
			compress:   "gz",
		},
	},
}

func Test_ParseRequest(t *testing.T) {
	for _, tt := range parseReqTests {
		t.Run(tt.description, func(t *testing.T) {
			req := &http.Request{
				URL:        &url.URL{Path: tt.url, RawQuery: tt.rawQuery},
				RemoteAddr: tt.remoteAddr,
			}
			result, err := parseRequest(req)
			assert.NoError(t, err)
			assert.Equal(t, tt.result, result)
		})
	}
}

func Test_ParseRequestUnsupportedCompression(t *testing.T) {
	req := &http.Request{
		URL:        &url.URL{Path: "/image/00:00:00:ff:ff:ff", RawQuery: "compress=bz2"},
		RemoteAddr: "10.5.1.1:9873",
	}
	_, err := parseRequest(req)
	assert.Error(t, err)
}

func Test_ParseRequestInvalidHwaddr(t *testing.T) {
	tests := map[string]struct {
		url      string
		rawQuery string
	}{
		"path":            {url: "/ipxe/not-a-mac"},
		"path newline":    {url: "/ipxe/aa:bb:cc:dd:ee:ff\nINFO forged"},
		"tpm path":        {url: "/tpm/quote/aa:bb:cc"},
		"wwid":            {url: "/kernel/", rawQuery: "wwid=not-a-mac"},
		"wwid newline":    {url: "/kernel/", rawQuery: "wwid=aa%3Abb%3Acc%3Add%3Aee%3Aff%0AINFO%20forged"},
		"wwid on efiboot": {url: "/efiboot/shim.efi", rawQuery: "wwid=not-a-mac"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			req := &http.Request{
				URL:        &url.URL{Path: tt.url, RawQuery: tt.rawQuery},
				RemoteAddr: "10.5.1.1:9873",
			}
			_, err := parseRequest(req)
			assert.ErrorContains(t, err, "invalid hardware address")
		})
	}
}

func Test_ParseRequestIgnoresInvalidArpEntry(t *testing.T) {
	arp := filepath.Join(t.TempDir(), "arp")
	assert.NoError(t, os.WriteFile(arp, []byte(`IP address       HW type     Flags       HW address            Mask     Device
10.5.1.1         0x1         0x2         not-a-mac             *        dummy
10.5.1.2         0x1         0x2         AA-BB-CC-DD-EE-FF     *        dummy
`), 0o644))
	prevArpFile := arpFile
	arpFile = arp
	defer func() { arpFile = prevArpFile }()

	req := &http.Request{URL: &url.URL{Path: "/kernel/"}, RemoteAddr: "10.5.1.1:9873"}
	result, err := parseRequest(req)
	assert.Error(t, err)
	assert.Empty(t, result.hwaddr)

	req = &http.Request{URL: &url.URL{Path: "/kernel/"}, RemoteAddr: "10.5.1.2:9873"}
	result, err = parseRequest(req)
	assert.NoError(t, err)
	assert.Equal(t, "aa:bb:cc:dd:ee:ff", result.hwaddr)
}

func Test_initHandleRequestHwaddr(t *testing.T) {
	const nodesConf = `
nodes:
  n1:
    discoverable: true
    network devices:
      default: {}
`
	t.Run("invalid hwaddr is rejected before discovery", func(t *testing.T) {
		env := testenv.New(t)
		defer env.RemoveAll()
		env.WriteFile("/etc/warewulf/nodes.conf", nodesConf)
		assert.NoError(t, LoadNodeDB())

		w := httptest.NewRecorder()
		ctx, err := initHandleRequest(w, httptest.NewRequest(http.MethodGet, "/ipxe/not-a-mac", nil))
		assert.Error(t, err)
		assert.Nil(t, ctx)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Equal(t, nodesConf, env.ReadFile("/etc/warewulf/nodes.conf"))
	})

	t.Run("discovery stores the canonical hwaddr", func(t *testing.T) {
		env := testenv.New(t)
		defer env.RemoveAll()
		env.WriteFile("/etc/warewulf/nodes.conf", nodesConf)
		assert.NoError(t, LoadNodeDB())

		w := httptest.NewRecorder()
		ctx, err := initHandleRequest(w, httptest.NewRequest(http.MethodGet, "/ipxe/0000.0000.0001", nil))
		assert.NoError(t, err)
		assert.Equal(t, "n1", ctx.remoteNode.Id())
		assert.Equal(t, "00:00:00:00:00:01", ctx.rinfo.hwaddr)

		conf := warewulfconf.Get()
		nodesConfPath := path.Join(conf.Paths.Sysconfdir, "warewulf", "nodes.conf")
		saved, err := os.ReadFile(nodesConfPath)
		assert.NoError(t, err)
		assert.Contains(t, string(saved), `hwaddr: "00:00:00:00:00:01"`)
		assert.NotContains(t, string(saved), "0000.0000.0001")
	})
}

func Test_RequiresPrivilegedPort(t *testing.T) {
	tests := map[string]struct {
		secure *warewulfconf.SecureRoutes
		stage  string
		result bool
	}{
		"default runtime": {nil, "runtime", true},
		"default system":  {nil, "system", false},
		"none runtime":    {warewulfconf.NewSecureRoutes(), "runtime", false},
		"system system":   {warewulfconf.NewSecureRoutes(warewulfconf.SecureRouteSystem), "system", true},
		"system runtime":  {warewulfconf.NewSecureRoutes(warewulfconf.SecureRouteSystem), "runtime", false},
		"files system":    {warewulfconf.NewSecureRoutes(warewulfconf.SecureRouteFiles), "system", false},
		"all kernel":      {warewulfconf.NewSecureRoutes(warewulfconf.SecureRouteRuntime, warewulfconf.SecureRouteSystem, warewulfconf.SecureRouteFiles), "kernel", false},
		"runtime runtime": {warewulfconf.NewSecureRoutes(warewulfconf.SecureRouteRuntime), "runtime", true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			conf := &warewulfconf.WarewulfConf{SecureP: tt.secure}
			assert.Equal(t, tt.result, requiresPrivilegedPort(tt.stage, conf))
		})
	}
}
