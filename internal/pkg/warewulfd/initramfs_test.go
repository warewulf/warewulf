package warewulfd

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

var initramfsHandlerTests = []struct {
	description string
	url         string
	status      int
	ip          string
}{
	{"find initramfs", "/initramfs/00:00:00:ff:ff:ff", 200, "10.10.10.10:9873"},
}

func Test_HandleInitramfs(t *testing.T) {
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
    - default`)

	env.CreateFile("/var/lib/warewulf/chroots/suse/rootfs/boot/vmlinuz-1.1.0")
	env.CreateFile("/var/lib/warewulf/chroots/suse/rootfs/boot/initramfs-1.1.0.img")

	dbErr := LoadNodeDB()
	assert.NoError(t, dbErr)

	conf := warewulfconf.Get()
	conf.Warewulf.SecureP = warewulfconf.NewSecureRoutes()

	for _, tt := range initramfsHandlerTests {
		t.Run(tt.description, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			req.RemoteAddr = tt.ip
			w := httptest.NewRecorder()
			HandleInitramfs(w, req)
			res := w.Result()
			defer func() { _ = res.Body.Close() }()

			assert.Equal(t, tt.status, res.StatusCode)
		})
	}
}

// A regular kernel must be served its own initramfs, not the initramfs of a
// variant (+debug) kernel of the same version. (#2225)
func Test_HandleInitramfs_variant(t *testing.T) {
	const root = "/var/lib/warewulf/chroots/rocky/rootfs"
	const release = "6.12.0-211.34.1.el10_2.x86_64"
	tests := map[string]struct {
		kernel string
		body   string
	}{
		"default kernel": {
			kernel: "",
			body:   "regular",
		},
		"debug kernel by path": {
			kernel: "/lib/modules/" + release + "+debug/vmlinuz",
			body:   "debug",
		},
		"debug kernel by path outside the search paths": {
			kernel: "/usr/lib/modules/" + release + "+debug/vmlinuz",
			body:   "debug",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()

			env.WriteFile("/etc/warewulf/nodes.conf", `nodeprofiles:
  default:
    image name: rocky
nodes:
  n1:
    kernel:
      version: "`+tt.kernel+`"
    network devices:
      default:
        hwaddr: 00:00:00:ff:ff:ff
    profiles:
    - default`)

			env.CreateFile(root + "/lib/modules/" + release + "/vmlinuz")
			env.CreateFile(root + "/lib/modules/" + release + "+debug/vmlinuz")
			env.CreateFile(root + "/usr/lib/modules/" + release + "+debug/vmlinuz")
			env.WriteFile(root+"/boot/initramfs-"+release+".img", "regular")
			env.WriteFile(root+"/boot/initramfs-"+release+"+debug.img", "debug")

			assert.NoError(t, LoadNodeDB())
			conf := warewulfconf.Get()
			conf.Warewulf.SecureP = warewulfconf.NewSecureRoutes()

			req := httptest.NewRequest(http.MethodGet, "/initramfs/00:00:00:ff:ff:ff", nil)
			req.RemoteAddr = "10.10.10.10:9873"
			w := httptest.NewRecorder()
			HandleInitramfs(w, req)
			res := w.Result()
			defer func() { _ = res.Body.Close() }()

			assert.Equal(t, http.StatusOK, res.StatusCode)
			assert.Equal(t, tt.body, w.Body.String())
		})
	}
}
