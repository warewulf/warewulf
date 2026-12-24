package image

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

func TestFindInitramfs(t *testing.T) {
	conf := warewulfconf.Get()
	temp, err := os.MkdirTemp(os.TempDir(), "ww-conf-*")
	assert.NoError(t, err)
	defer func() { _ = os.RemoveAll(temp) }()
	conf.Paths.WWChrootdir = temp

	assert.NoError(t, os.MkdirAll(filepath.Join(RootFsDir("image"), "boot"), 0700))

	const rockyInitramfs = "/boot/initramfs-5.14.0-741.24.1.el9_9.0.1.x86_64.img"
	tests := map[string]struct {
		initramfs []string
		release   string
		ver       string
		path      string
	}{
		"ok case 1": {
			initramfs: []string{"/boot/initramfs-1.1.1.aarch64.img"},
			ver:       "1.1.1",
			path:      "/boot/initramfs-1.1.1.aarch64.img",
		},
		"ok case 2": {
			initramfs: []string{"/boot/initrd-1.1.1.aarch64"},
			ver:       "1.1.1",
			path:      "/boot/initrd-1.1.1.aarch64",
		},
		"ok case 3": {
			initramfs: []string{"/boot/initramfs-1.1.1.aarch64"},
			ver:       "1.1.1",
			path:      "/boot/initramfs-1.1.1.aarch64",
		},
		"ok case 4": {
			initramfs: []string{"/boot/initrd-1.1.1.aarch64.img"},
			ver:       "1.1.1",
			path:      "/boot/initrd-1.1.1.aarch64.img",
		},
		"ok case 5 (ubuntu)": {
			initramfs: []string{"/boot/initrd.img-6.11.0-18-generic"},
			ver:       "6.11.0-18",
			path:      "/boot/initrd.img-6.11.0-18-generic",
		},
		"version-like suffix": {
			initramfs: []string{rockyInitramfs},
			ver:       "5.14.0-741.24.1",
			path:      rockyInitramfs,
		},
		"version-like suffix alone does not match": {
			initramfs: []string{rockyInitramfs},
			ver:       "9.0.1",
			path:      "",
		},
		"prefix match": {
			initramfs: []string{"/boot/initrd-1.1.1.aarch64.img"},
			ver:       "1.1",
			path:      "/boot/initrd-1.1.1.aarch64.img",
		},
		"exact release (#2225)": {
			initramfs: []string{
				"/boot/initramfs-6.12.0-211.34.1.el10_2.x86_64+debug.img",
				"/boot/initramfs-6.12.0-211.34.1.el10_2.x86_64.img",
			},
			release: "6.12.0-211.34.1.el10_2.x86_64",
			ver:     "6.12.0-211.34.1",
			path:    "/boot/initramfs-6.12.0-211.34.1.el10_2.x86_64.img",
		},
		"exact release, debug variant": {
			initramfs: []string{
				"/boot/initramfs-6.12.0-211.34.1.el10_2.x86_64+debug.img",
				"/boot/initramfs-6.12.0-211.34.1.el10_2.x86_64.img",
			},
			release: "6.12.0-211.34.1.el10_2.x86_64+debug",
			ver:     "6.12.0-211.34.1",
			path:    "/boot/initramfs-6.12.0-211.34.1.el10_2.x86_64+debug.img",
		},
		"exact release, same version": {
			initramfs: []string{
				"/boot/initramfs-5.14.0-611.55.1.el9_7.0.3.x86_64.img",
				"/boot/initramfs-5.14.0-611.55.1.el9_7.x86_64.img",
			},
			release: "5.14.0-611.55.1.el9_7.x86_64",
			ver:     "5.14.0-611.55.1",
			path:    "/boot/initramfs-5.14.0-611.55.1.el9_7.x86_64.img",
		},
		"exact release (ubuntu)": {
			initramfs: []string{
				"/boot/initrd.img-6.11.0-18-generic",
				"/boot/initrd.img-6.11.0-18-lowlatency",
			},
			release: "6.11.0-18-lowlatency",
			ver:     "6.11.0-18",
			path:    "/boot/initrd.img-6.11.0-18-lowlatency",
		},
		"exact release (debian)": {
			initramfs: []string{
				"/boot/initrd.img-6.12.41+deb13-amd64",
				"/boot/initrd.img-6.12.41+deb13-rt-amd64",
			},
			release: "6.12.41+deb13-rt-amd64",
			ver:     "6.12.41",
			path:    "/boot/initrd.img-6.12.41+deb13-rt-amd64",
		},
		"exact release (suse)": {
			initramfs: []string{"/boot/initrd-6.4.0-150600.23.25-default"},
			release:   "6.4.0-150600.23.25-default",
			ver:       "6.4.0-150600.23.25",
			path:      "/boot/initrd-6.4.0-150600.23.25-default",
		},
		"exact release without version (arch)": {
			initramfs: []string{"/boot/initramfs-linux.img"},
			release:   "linux",
			path:      "/boot/initramfs-linux.img",
		},
		"release requires an exact match": {
			initramfs: []string{
				"/boot/initramfs-6.12.0-211.34.1.el10_2.x86_64+debug.img",
				"/boot/initramfs-6.12.0-211.34.1.el10_2.x86_64kdump.img",
				"/boot/initramfs-6.12.0-211.34.1.el10_2.x86_64-custom.img",
			},
			release: "6.12.0-211.34.1.el10_2.x86_64",
			ver:     "6.12.0-211.34.1",
			path:    "",
		},
		"version only, whole parts": {
			initramfs: []string{"/boot/initramfs-5.14.0-427.3.10.el9_4.x86_64.img"},
			ver:       "5.14.0-427.3.1",
			path:      "",
		},
		"version only, any variant": {
			initramfs: []string{"/boot/initramfs-6.12.0-211.34.1.el10_2.x86_64+debug.img"},
			ver:       "6.12.0-211.34.1",
			path:      "/boot/initramfs-6.12.0-211.34.1.el10_2.x86_64+debug.img",
		},
		"no release or version": {
			initramfs: []string{"/boot/initramfs-1.1.1.aarch64.img"},
			path:      "",
		},
		"error case, wrong init name": {
			initramfs: []string{"/boot/initrr-1.1.1.aarch64.img"},
			ver:       "1.1.1",
			path:      "",
		},
		"error case, wrong ver": {
			initramfs: []string{"/boot/initrd-1.1.1.aarch64.img"},
			ver:       "1.1.2",
			path:      "",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			for _, init := range tt.initramfs {
				env.CreateFile(filepath.Join("/var/lib/warewulf/chroots/image/rootfs", init))
			}

			initramfs := FindInitramfs("image", tt.release, tt.ver)
			if tt.path == "" {
				assert.Nil(t, initramfs)
			} else if assert.NotNil(t, initramfs) {
				assert.Equal(t, tt.path, initramfs.Path)
			}
		})
	}
}
