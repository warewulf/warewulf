package warewulfd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

var ipxeHandlerTests = []struct {
	description string
	url         string
	body        string
	status      int
	ip          string
}{
	{
		"ipxe with NetDevs, KernelVersion, and Authority",
		"/ipxe/00:00:00:00:00:ff",
		"1.1.1 ifname=net:00:00:00:00:00:ff  10.10.0.1 fd00:10::1 10.10.0.1:9873",
		200,
		"10.10.10.12:9873",
	},
	{
		"ipxe over ipv6",
		"/ipxe/00:00:00:00:00:ff",
		"1.1.1 ifname=net:00:00:00:00:00:ff  10.10.0.1 fd00:10::1 [fd00:10::1]:9873",
		200,
		"[fd00:10::10:12]:9873",
	},
}

var ipxeDracutNetTests = []struct {
	description string
	url         string
	expected    string
	unexpected  string
}{
	{
		"IPv6-only node gets IPv6 autoconfiguration",
		"/ipxe/00:00:00:00:00:06",
		"ip=net:auto6",
		"ip=net:dhcp",
	},
	{
		"IPv4-only node keeps DHCPv4",
		"/ipxe/00:00:00:00:00:04",
		"ip=net:dhcp",
		"ip=net:auto6",
	},
	{
		"dual-stack node keeps DHCPv4",
		"/ipxe/00:00:00:00:00:46",
		"ip=net:dhcp",
		"ip=net:auto6",
	},
	{
		"node with no address configured keeps DHCPv4",
		"/ipxe/00:00:00:00:00:ab",
		"ifname=net:00:00:00:00:00:ab ip=net:dhcp",
		"ip=net:auto6",
	},
}

var ipxeDracutStaticNetTests = []struct {
	description string
	url         string
	remoteAddr  string
	expected    string
	unexpected  string
}{
	{
		"IPv6-only node gets a static IPv6 address",
		"/ipxe/00:00:00:00:00:06",
		ipv6Remote,
		"ip=[fd00:10::6]:::64::net:none",
		"<nil>",
	},
	{
		"IPv6-only node with a gateway gets a static IPv6 address and gateway",
		"/ipxe/00:00:00:00:00:66",
		ipv6Remote,
		"ip=[fd00:10::66]::[fd00:10::1]:64::net:none",
		"<nil>",
	},
	{
		"IPv6-only node booted over IPv4 still gets its static IPv6 address",
		"/ipxe/00:00:00:00:00:06",
		ipv4Remote,
		"ip=[fd00:10::6]:::64::net:none",
		"<nil>",
	},
	{
		"IPv6-only node without prefixlen6 gets no ip= argument",
		"/ipxe/00:00:00:00:00:60",
		ipv6Remote,
		"ifname=net:00:00:00:00:00:60",
		"ip=",
	},
	{
		"IPv4-only node booted over IPv6 keeps a static IPv4 address",
		"/ipxe/00:00:00:00:00:04",
		ipv6Remote,
		"ip=10.10.0.4:::255.255.255.0::net:on",
		"ip=[",
	},
	{
		"IPv4-only node booted over IPv4 keeps a static IPv4 address",
		"/ipxe/00:00:00:00:00:04",
		ipv4Remote,
		"ip=10.10.0.4:::255.255.255.0::net:on",
		"ip=[",
	},
	{
		"dual-stack node booted over IPv6 gets a static IPv6 address",
		"/ipxe/00:00:00:00:00:46",
		ipv6Remote,
		"ip=[fd00:10::46]:::64::net:none",
		"ip=10.",
	},
	{
		"dual-stack node booted over IPv4 gets a static IPv4 address",
		"/ipxe/00:00:00:00:00:46",
		ipv4Remote,
		"ip=10.10.0.46:::255.255.255.0::net:on",
		"ip=[",
	},
	{
		"dual-stack node without prefixlen6 booted over IPv6 gets a static IPv4 address",
		"/ipxe/00:00:00:00:04:60",
		ipv6Remote,
		"ip=10.10.0.60:::255.255.255.0::net:on",
		"ip=[",
	},
	{
		"node with no address configured gets no ip= argument",
		"/ipxe/00:00:00:00:00:ab",
		ipv6Remote,
		"ifname=net:00:00:00:00:00:ab",
		"ip=",
	},
}

const (
	ipv6Remote = "[fd00:10::10:12]:9873"
	ipv4Remote = "10.10.0.12:9873"
)

// dracutNetLine returns the "set dracut_net" line from the given iPXE entry.
// default.ipxe defines dracut_net twice, once under :dracut_continue and once
// under :dracut_static_continue. Anchoring on the label keeps the assertions on
// the intended entry even if the entries are reordered.
func dracutNetLine(script string, label string) string {
	inEntry := false
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(line, ":") {
			inEntry = line == label
			continue
		}
		if inEntry && strings.HasPrefix(line, "set dracut_net ") {
			return line
		}
	}
	return ""
}

// The :dracut entry must not request DHCPv4 for a device that only has an IPv6
// address: NetworkManager's initrd generator turns ip=<device>:dhcp into
// ipv4.method=auto with ipv4.may-fail=no, which can never activate on a fabric
// with no DHCPv4 server, so the initramfs never fetches the image.
func Test_HandleIpxeDracutNet(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()

	env.WriteFile("/etc/warewulf/nodes.conf", `nodes:
  n6:
    image name: rockylinux-9
    network devices:
      default:
        hwaddr: 00:00:00:00:00:06
        device: net
        ipaddr6: fd00:10::6
        prefixlen6: "64"
  n66:
    image name: rockylinux-9
    network devices:
      default:
        hwaddr: 00:00:00:00:00:66
        device: net
        ipaddr6: fd00:10::66
        prefixlen6: "64"
        gateway6: fd00:10::1
  n4:
    image name: rockylinux-9
    network devices:
      default:
        hwaddr: 00:00:00:00:00:04
        device: net
        ipaddr: 10.10.0.4
        netmask: 255.255.255.0
  n46:
    image name: rockylinux-9
    network devices:
      default:
        hwaddr: 00:00:00:00:00:46
        device: net
        ipaddr: 10.10.0.46
        netmask: 255.255.255.0
        ipaddr6: fd00:10::46
        prefixlen6: "64"
  n60:
    image name: rockylinux-9
    network devices:
      default:
        hwaddr: 00:00:00:00:00:60
        device: net
        ipaddr6: fd00:10::60
  n460:
    image name: rockylinux-9
    network devices:
      default:
        hwaddr: 00:00:00:00:04:60
        device: net
        ipaddr: 10.10.0.60
        netmask: 255.255.255.0
        ipaddr6: fd00:10::460
  n0:
    image name: rockylinux-9
    network devices:
      default:
        hwaddr: 00:00:00:00:00:aB
        device: net`)
	env.ImportFile("etc/warewulf/ipxe/default.ipxe", "../../../etc/ipxe/default.ipxe")

	dbErr := LoadNodeDB()
	assert.NoError(t, dbErr)

	// an IPv6-only server, as deployed on the fabric where this was found
	conf := warewulfconf.Get()
	conf.Warewulf.SecureP = warewulfconf.NewSecureRoutes()
	conf.Ipaddr = ""
	conf.Ipaddr6 = "fd00:10::1"

	for _, tt := range ipxeDracutNetTests {
		t.Run(tt.description, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			req.RemoteAddr = "[fd00:10::10:12]:9873"
			w := httptest.NewRecorder()
			HandleIpxe(w, req)
			res := w.Result()
			defer func() { _ = res.Body.Close() }()

			data, readErr := io.ReadAll(res.Body)
			assert.NoError(t, readErr)
			assert.Equal(t, 200, res.StatusCode)

			dracutNet := dracutNetLine(string(data), ":dracut_continue")
			assert.NotEmpty(t, dracutNet, "template did not render a dracut_net line")
			assert.Contains(t, dracutNet, tt.expected)
			assert.NotContains(t, dracutNet, tt.unexpected)
		})
	}

	// a dual-stack server, so that nodes can boot over either family
	conf.Ipaddr = "10.10.0.1"

	for _, tt := range ipxeDracutStaticNetTests {
		t.Run("dracut_static: "+tt.description, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			req.RemoteAddr = tt.remoteAddr
			w := httptest.NewRecorder()
			HandleIpxe(w, req)
			res := w.Result()
			defer func() { _ = res.Body.Close() }()

			data, readErr := io.ReadAll(res.Body)
			assert.NoError(t, readErr)
			assert.Equal(t, 200, res.StatusCode)

			dracutNet := dracutNetLine(string(data), ":dracut_static_continue")
			assert.NotEmpty(t, dracutNet, "template did not render a dracut_net line")
			assert.Contains(t, dracutNet, tt.expected)
			assert.NotContains(t, dracutNet, tt.unexpected)
			// dracut's network-legacy backend rejects a second ip= for a device
			assert.LessOrEqual(t, strings.Count(dracutNet, " ip="), 1)
		})
	}
}

func Test_HandleIpxe(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()

	env.WriteFile("/etc/warewulf/nodes.conf", `nodes:
  n3:
    network devices:
      default:
        hwaddr: 00:00:00:00:00:ff
        device: net
    ipxe template: test
    kernel:
      version: 1.1.1`)

	env.WriteFile("/etc/warewulf/ipxe/test.ipxe", "{{.KernelVersion}}{{range $devname, $netdev := .NetDevs}}{{if and $netdev.Hwaddr $netdev.Device}} ifname={{$netdev.Device}}:{{$netdev.Hwaddr}} {{end}}{{end}} {{.Ipaddr}} {{.Ipaddr6}} {{.Authority}}")

	dbErr := LoadNodeDB()
	assert.NoError(t, dbErr)

	conf := warewulfconf.Get()
	conf.Warewulf.SecureP = warewulfconf.NewSecureRoutes()
	conf.Ipaddr = "10.10.0.1"
	conf.Ipaddr6 = "fd00:10::1"

	for _, tt := range ipxeHandlerTests {
		t.Run(tt.description, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			req.RemoteAddr = tt.ip
			w := httptest.NewRecorder()
			HandleIpxe(w, req)
			res := w.Result()
			defer func() { _ = res.Body.Close() }()

			data, readErr := io.ReadAll(res.Body)
			assert.NoError(t, readErr)
			if tt.body != "" {
				assert.Equal(t, tt.body, string(data))
			}
			assert.Equal(t, tt.status, res.StatusCode)
		})
	}
}
