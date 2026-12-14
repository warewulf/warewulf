package warewulfd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

var provisionSendTests = []struct {
	description string
	url         string
	body        string
	status      int
	ip          string
}{
	{"system overlay", "/provision/00:00:00:ff:ff:ff?stage=system", "system overlay", 200, "10.10.10.10:9873"},
	{"runtime overlay", "/provision/00:00:00:ff:ff:ff?stage=runtime", "runtime overlay", 200, "10.10.10.10:9873"},
	{"grub config", "/provision/00:00:00:ff:ff:ff?stage=grub", "", 200, "10.10.10.10:9873"},
	{"grub config rendered", "/provision/00:00:00:00:ff:ff?stage=grub", "dracut 10.10.0.1:9873", 200, "10.10.10.11:9873"},
	{"find initramfs", "/provision/00:00:00:ff:ff:ff?stage=initramfs", "", 200, "10.10.10.10:9873"},
	{"ipxe test with NetDevs, KernelVersion, and Authority", "/provision/00:00:00:00:00:ff?stage=ipxe", "1.1.1 ifname=net:00:00:00:00:00:ff  10.10.0.1 fd00:10::1 10.10.0.1:9873", 200, "10.10.10.12:9873"},
	{"ipxe ipv6", "/provision/00:00:00:00:00:ff?stage=ipxe", "1.1.1 ifname=net:00:00:00:00:00:ff  10.10.0.1 fd00:10::1 [fd00:10::1]:9873", 200, "[fd00:10::10:12]:9873"},
}

func TestDracutRootArgument(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	env.ImportFile("etc/warewulf/nodes.conf", "../../../etc/nodes.conf")
	env.ImportFile("etc/warewulf/ipxe/default.ipxe", "../../../etc/ipxe/default.ipxe")
	env.ImportFile("etc/warewulf/grub/grub.cfg.ww", "../../../etc/grub/grub.cfg.ww")

	const hwaddr = "00:00:00:00:00:01"
	registry, err := node.New()
	require.NoError(t, err)
	n, err := registry.AddNode("n1")
	require.NoError(t, err)
	n.ImageName = "test"
	n.NetDevs["default"] = &node.NetDev{HwaddrP: node.MustParseHardwareAddr(hwaddr)}

	render := func(t *testing.T, stage string, handler http.HandlerFunc) string {
		t.Helper()
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest(http.MethodGet, "/"+stage+"/"+hwaddr, nil))
		require.Equal(t, http.StatusOK, w.Code)
		return w.Body.String()
	}

	const customRoot = "root=wwinit:initramfs"
	for _, tt := range []struct {
		name       string
		profiles   []string
		root       string
		kernelArgs []string
		want       string
	}{
		{"default profile", []string{"default"}, "", nil, "root=wwinit"},
		{"explicit initramfs", nil, "initramfs", nil, "root=wwinit"},
		{"custom kernel argument", nil, "initramfs", []string{customRoot}, "root=wwinit"},
		{"disk root", nil, "/dev/vda1", nil, "root=wwinit:/dev/vda1"},
		{"explicit tmpfs", nil, "tmpfs", nil, "root=wwinit"},
		{"unset root", nil, "", nil, "root=wwinit"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			n.Profiles = tt.profiles
			n.Root = tt.root
			n.Kernel = &node.KernelConf{Args: tt.kernelArgs}
			require.NoError(t, registry.Persist())
			require.NoError(t, LoadNodeDB())

			ipxe := render(t, "ipxe", HandleIpxe)
			grub := render(t, "grub", HandleGrub)
			assert.Equal(t, 2, strings.Count(ipxe, "set dracut_wwinit "+tt.want+" "))
			assert.Contains(t, grub, `wwinit_args="`+tt.want+" ")
			if len(tt.kernelArgs) > 0 {
				assert.Contains(t, ipxe, "${dracut_wwinit} wwid="+hwaddr+" "+customRoot+" ")
				assert.Contains(t, grub, "wwid=${net_default_mac} "+customRoot+" $net_args $wwinit_args")
			}
		})
	}
}

func Test_ProvisionSend(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()

	env.WriteFile("/etc/warewulf/nodes.conf", `nodeprofiles:
  default:
    image name: suse
nodes:
  n1:
    network devices:
      default:
        hwaddr: 00:00:00:ff:ff:ff
    profiles:
    - default
  n2:
    network devices:
      default:
        hwaddr: 00:00:00:00:ff:ff
    image name: none
    tags:
      GrubMenuEntry: dracut
  n3:
    network devices:
      default:
        hwaddr: 00:00:00:00:00:ff
        device: net
    ipxe template: test
    kernel:
      version: 1.1.1`)

	// create a  arp file as for grub we look up the ip address through the arp cache
	env.WriteFile("/var/tmp/arpcache", `IP address       HW type     Flags       HW address            Mask     Device
10.10.10.10    0x1         0x2         00:00:00:ff:ff:ff     *        dummy
10.10.10.11    0x1         0x2         00:00:00:00:ff:ff     *        dummy
10.10.10.12    0x1         0x2         00:00:00:00:00:ff     *        dummy`)
	prevArpFile := arpFile
	arpFile = env.GetPath("/var/tmp/arpcache")
	defer func() {
		arpFile = prevArpFile
	}()
	env.CreateFile("/var/lib/warewulf/chroots/suse/rootfs/boot/vmlinuz-1.1.0")
	env.CreateFile("/var/lib/warewulf/chroots/suse/rootfs/usr/lib64/efi/shim.efi")
	env.CreateFile("/var/lib/warewulf/chroots/suse/rootfs/usr/share/efi/x86_64/grub.efi")
	env.CreateFile("/var/lib/warewulf/chroots/suse/rootfs/boot/initramfs-1.1.0.img")
	env.WriteFile("/etc/warewulf/ipxe/test.ipxe", "{{.KernelVersion}}{{range $devname, $netdev := .NetDevs}}{{if and $netdev.Hwaddr $netdev.Device}} ifname={{$netdev.Device}}:{{$netdev.Hwaddr}} {{end}}{{end}} {{.Ipaddr}} {{.Ipaddr6}} {{.Authority}}")
	env.WriteFile("/etc/warewulf/grub/grub.cfg.ww", "{{ .Tags.GrubMenuEntry }} {{ .Authority }}")

	dbErr := LoadNodeDB()
	assert.NoError(t, dbErr)

	conf := warewulfconf.Get()
	tlsOff := false
	conf.Warewulf.TLSEnabledP = &tlsOff // these requests are plain HTTP
	conf.Warewulf.SecureP = warewulfconf.NewSecureRoutes()
	conf.Ipaddr = "10.10.0.1"
	conf.Ipaddr6 = "fd00:10::1"
	assert.NoError(t, os.MkdirAll(path.Join(conf.Paths.OverlayProvisiondir(), "n1"), 0700))
	assert.NoError(t, os.WriteFile(path.Join(conf.Paths.OverlayProvisiondir(), "n1", "__SYSTEM__.img"), []byte("system overlay"), 0600))
	assert.NoError(t, os.WriteFile(path.Join(conf.Paths.OverlayProvisiondir(), "n1", "__RUNTIME__.img"), []byte("runtime overlay"), 0600))

	for _, tt := range provisionSendTests {
		t.Run(tt.description, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			req.RemoteAddr = tt.ip
			w := httptest.NewRecorder()
			HandleProvision(w, req)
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

func Test_ProvisionSendOutsideDir(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()

	env.WriteFile("/etc/warewulf/nodes.conf", `nodes:
  n1:
    network devices:
      default:
        hwaddr: 00:00:00:00:00:01
    ipxe template: ../secret
    image name: ../secret
  n2:
    network devices:
      default:
        hwaddr: 00:00:00:00:00:02
    image name: link
`)
	env.WriteFile("/etc/warewulf/secret.ipxe", "secret")

	dbErr := LoadNodeDB()
	assert.NoError(t, dbErr)

	conf := warewulfconf.Get()
	conf.Warewulf.SecureP = warewulfconf.NewSecureRoutes()
	imageDir := path.Join(conf.Paths.WWProvisiondir, "images")
	assert.NoError(t, os.MkdirAll(imageDir, 0700))
	assert.NoError(t, os.WriteFile(path.Join(conf.Paths.WWProvisiondir, "secret.img"), []byte("secret"), 0600))
	assert.NoError(t, os.Symlink(env.GetPath("/etc/warewulf/secret.ipxe"), path.Join(imageDir, "link.img")))

	for _, url := range []string{
		"/provision/00:00:00:00:00:01?stage=ipxe",
		"/provision/00:00:00:00:00:01?stage=image",
		"/provision/00:00:00:00:00:02?stage=image",
	} {
		t.Run(url, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, url, nil)
			req.RemoteAddr = "10.10.10.10:9873"
			w := httptest.NewRecorder()
			HandleProvision(w, req)
			res := w.Result()
			defer func() { _ = res.Body.Close() }()

			data, readErr := io.ReadAll(res.Body)
			assert.NoError(t, readErr)
			assert.NotEqual(t, http.StatusOK, res.StatusCode)
			assert.NotContains(t, string(data), "secret")
		})
	}
}

func Test_ProvisionSendImageRootFs(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()

	env.WriteFile("/etc/warewulf/nodes.conf", `nodes:
  n1:
    network devices:
      default:
        hwaddr: 00:00:00:00:00:01
    image name: linked
  n2:
    network devices:
      default:
        hwaddr: 00:00:00:00:00:02
    image name: ../escape
  n3:
    network devices:
      default:
        hwaddr: 00:00:00:00:00:03
    image name: ..
`)
	// an image directory may be a symlink to another location
	env.WriteFile("/data/linked/rootfs/boot/vmlinuz-1.1.0", "linked kernel")
	env.MkdirAll("/var/lib/warewulf/chroots")
	assert.NoError(t, os.Symlink(env.GetPath("/data/linked"), env.GetPath("/var/lib/warewulf/chroots/linked")))
	// image names must not lead outside the chroots directory
	env.WriteFile("/var/lib/warewulf/escape/rootfs/boot/vmlinuz-1.1.0", "secret")
	env.WriteFile("/var/lib/warewulf/rootfs/boot/vmlinuz-1.1.0", "secret")

	dbErr := LoadNodeDB()
	assert.NoError(t, dbErr)

	conf := warewulfconf.Get()
	conf.Warewulf.SecureP = warewulfconf.NewSecureRoutes()

	tests := []struct {
		url    string
		status int
		body   string
	}{
		{"/provision/00:00:00:00:00:01?stage=kernel", http.StatusOK, "linked kernel"},
		{"/provision/00:00:00:00:00:02?stage=kernel", http.StatusInternalServerError, ""},
		{"/provision/00:00:00:00:00:03?stage=kernel", http.StatusInternalServerError, ""},
	}
	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			req.RemoteAddr = "10.10.10.10:9873"
			w := httptest.NewRecorder()
			HandleProvision(w, req)
			res := w.Result()
			defer func() { _ = res.Body.Close() }()

			data, readErr := io.ReadAll(res.Body)
			assert.NoError(t, readErr)
			assert.Equal(t, tt.status, res.StatusCode)
			assert.Equal(t, tt.body, string(data))
		})
	}
}
