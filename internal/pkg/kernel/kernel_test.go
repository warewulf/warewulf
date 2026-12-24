package kernel

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

func Test_FindKernel(t *testing.T) {
	var tests = map[string]struct {
		files   []string
		version string
		path    string
	}{
		"/boot/vmlinuz-* (1)": {
			files: []string{
				"/boot/vmlinuz-5.14.0-427.18.1.el9_4.x86_64",
				"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64",
				"/boot/vmlinuz-4.14.0-427.18.1.el8_4.x86_64",
			},
			version: "5.14.0-427.24.1",
			path:    "/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64",
		},
		"/boot/vmlinuz-* (2)": {
			files: []string{
				"/boot/vmlinuz-5.15.0-119-generic",
				"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64",
				"/boot/vmlinuz-6.15.0-119-generic",
			},
			version: "6.15.0-119",
			path:    "/boot/vmlinuz-6.15.0-119-generic",
		},
		"/boot/vmlinuz-* (3)": {
			files: []string{
				"/boot/vmlinuz-5.15.0-0-vanilla",
				"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64",
			},
			version: "5.15.0-0",
			path:    "/boot/vmlinuz-5.15.0-0-vanilla",
		},
		"/boot/vmlinuz-* (4)": {
			files: []string{
				"/boot/vmlinuz-5.15.0-generic",
				"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64",
				"/boot/vmlinuz-5.13.0-427.24.1.el9_4.x86_64",
			},
			version: "5.15.0",
			path:    "/boot/vmlinuz-5.15.0-generic",
		},
		"/lib/modules/*/vmlinuz": {
			files: []string{
				"/lib/modules/5.14.0-427.18.1.el9_4.x86_64/vmlinuz",
				"/lib/modules/5.14.0-427.24.1.el9_4.x86_64/vmlinuz",
			},
			version: "5.14.0-427.24.1",
			path:    "/lib/modules/5.14.0-427.24.1.el9_4.x86_64/vmlinuz",
		},
		"/boot/vmlinuz-*.gz": {
			files: []string{
				"/boot/vmlinuz-5.14.0-427.18.1.el9_4.x86_64.gz",
				"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64.gz",
			},
			version: "5.14.0-427.24.1",
			path:    "/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64.gz",
		},
		"ignore rescue and debug kernels": {
			files: []string{
				"/boot/vmlinuz-0-rescue-eb46964329b146e39518c625feab3ea0",
				"/boot/vmlinuz-5.14.0-362.24.1.el9_3.aarch64",
				"/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64+debug",
				"/boot/vmlinuz-5.14.0-284.30.1.el9_2.aarch64",
				"/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64",
			},
			version: "5.14.0-427.31.1",
			path:    "/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64",
		},
		"ignore combined debug variants": {
			files: []string{
				"/boot/vmlinuz-5.14.0-503.15.1.el9_5.x86_64",
				"/boot/vmlinuz-5.14.0-570.12.1.el9_6.x86_64+rt-debug",
			},
			version: "5.14.0-503.15.1",
			path:    "/boot/vmlinuz-5.14.0-503.15.1.el9_5.x86_64",
		},
		"same version, first found": {
			files: []string{
				"/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64+64k",
				"/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64",
				"/lib/modules/5.14.0-427.31.1.el9_4.aarch64/vmlinuz",
			},
			version: "5.14.0-427.31.1",
			path:    "/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64",
		},
		"same version, first found (many kernels)": {
			files: []string{
				"/boot/vmlinuz-5.14.0-10.1.1.el9_4.aarch64",
				"/lib/modules/5.14.0-10.1.1.el9_4.aarch64/vmlinuz",
				"/boot/vmlinuz-5.14.0-11.1.1.el9_4.aarch64",
				"/lib/modules/5.14.0-11.1.1.el9_4.aarch64/vmlinuz",
				"/boot/vmlinuz-5.14.0-12.1.1.el9_4.aarch64",
				"/lib/modules/5.14.0-12.1.1.el9_4.aarch64/vmlinuz",
				"/boot/vmlinuz-5.14.0-13.1.1.el9_4.aarch64",
				"/lib/modules/5.14.0-13.1.1.el9_4.aarch64/vmlinuz",
				"/boot/vmlinuz-5.14.0-14.1.1.el9_4.aarch64",
				"/lib/modules/5.14.0-14.1.1.el9_4.aarch64/vmlinuz",
				"/boot/vmlinuz-5.14.0-15.1.1.el9_4.aarch64",
				"/lib/modules/5.14.0-15.1.1.el9_4.aarch64/vmlinuz",
				"/boot/vmlinuz-5.14.0-16.1.1.el9_4.aarch64",
				"/lib/modules/5.14.0-16.1.1.el9_4.aarch64/vmlinuz",
				"/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64",
				"/lib/modules/5.14.0-427.31.1.el9_4.aarch64/vmlinuz",
				"/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64+64k",
				"/lib/modules/5.14.0-427.31.1.el9_4.aarch64+64k/vmlinuz",
			},
			version: "5.14.0-427.31.1",
			path:    "/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64",
		},
		"no kernels": {
			files:   []string{},
			version: "",
			path:    "",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			rootfs := "/var/lib/warewulf/chroots/testimage/rootfs"
			for _, file := range tt.files {
				env.CreateFile(filepath.Join(rootfs, file))
			}

			kernels := FindKernels("testimage")
			assert.Equal(t, len(tt.files), len(kernels))
			kernel := kernels.Default()
			if tt.version == "" && tt.path == "" {
				assert.Nil(t, kernel)
			} else {
				assert.Equal(t, "testimage", kernel.ImageName)
				assert.Equal(t, tt.version, kernel.Version())
				assert.Equal(t, tt.path, kernel.Path)
				assert.Equal(t, env.GetPath(filepath.Join(rootfs, tt.path)), kernel.FullPath())
			}
		})
	}
}

func Test_FromNode(t *testing.T) {
	tests := map[string]struct {
		files   []string
		version string
		path    string
	}{
		"default": {
			files: []string{
				"/boot/vmlinuz-5.14.0-427.18.1.el9_4.x86_64",
				"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64",
				"/boot/vmlinuz-4.14.0-427.18.1.el8_4.x86_64",
			},
			version: "",
			path:    "/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64",
		},
		"path": {
			files: []string{
				"/boot/vmlinuz-5.14.0-427.18.1.el9_4.x86_64",
				"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64",
				"/boot/vmlinuz-4.14.0-427.18.1.el8_4.x86_64",
			},
			version: "/boot/vmlinuz-4.14.0-427.18.1.el8_4.x86_64",
			path:    "/boot/vmlinuz-4.14.0-427.18.1.el8_4.x86_64",
		},
		"version": {
			files: []string{
				"/boot/vmlinuz-5.14.0-427.18.1.el9_4.x86_64",
				"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64",
				"/boot/vmlinuz-4.14.0-427.18.1.el8_4.x86_64",
			},
			version: "4.14.0-427.18.1",
			path:    "/boot/vmlinuz-4.14.0-427.18.1.el8_4.x86_64",
		},
		"version prefix, newest match": {
			files: []string{
				"/boot/vmlinuz-5.14.0-427.18.1.el9_4.x86_64",
				"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64",
				"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64+debug",
				"/boot/vmlinuz-4.14.0-427.18.1.el8_4.x86_64",
			},
			version: "5.14.0-427",
			path:    "/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64",
		},
		"version prefix, whole parts": {
			files: []string{
				"/boot/vmlinuz-5.14.0-427.3.1.el9_4.x86_64",
				"/boot/vmlinuz-5.14.0-427.31.1.el9_4.x86_64",
			},
			version: "5.14.0-427.3",
			path:    "/boot/vmlinuz-5.14.0-427.3.1.el9_4.x86_64",
		},
		"none": {
			files:   []string{},
			version: "",
			path:    "",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			rootfs := "/var/lib/warewulf/chroots/testimage/rootfs"
			for _, file := range tt.files {
				env.CreateFile(filepath.Join(rootfs, file))
			}
			node := node.EmptyNode()
			node.ImageName = "testimage"
			node.Kernel.Version = tt.version
			kernel := FromNode(&node)
			if tt.path == "" {
				assert.Nil(t, kernel)
			} else {
				assert.Equal(t, "testimage", kernel.ImageName)
				assert.Equal(t, tt.path, kernel.Path)
			}
		})
	}
}

func Test_FindAllKernels(t *testing.T) {
	tests := map[string]struct {
		files map[string][]string
		count int
	}{
		"two images": {
			files: map[string][]string{
				"image1": {
					"/boot/vmlinuz-5.14.0-427.18.1.el9_4.x86_64",
					"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64",
					"/boot/vmlinuz-4.14.0-427.18.1.el8_4.x86_64",
				},
				"image2": {
					"/boot/vmlinuz-0-rescue-eb46964329b146e39518c625feab3ea0",
					"/boot/vmlinuz-5.14.0-362.24.1.el9_3.aarch64",
					"/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64+debug",
					"/boot/vmlinuz-5.14.0-284.30.1.el9_2.aarch64",
					"/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64",
				},
			},
			count: 8,
		},
		"empty": {
			files: map[string][]string{},
			count: 0,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			for image, files := range tt.files {
				rootfs := filepath.Join(filepath.Join("/var/lib/warewulf/chroots", image), "rootfs")
				for _, file := range files {
					env.CreateFile(filepath.Join(rootfs, file))
				}
			}
			kernels := FindAllKernels()
			assert.Equal(t, tt.count, len(kernels))
		})
	}
}

func Test_IsDebugOrRescue(t *testing.T) {
	tests := map[string]struct {
		path   string
		debug  bool
		rescue bool
	}{
		"default": {
			path:   "/boot/vmlinuz-1.0.0",
			debug:  false,
			rescue: false,
		},
		"debug": {
			path:   "/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64+debug",
			debug:  true,
			rescue: false,
		},
		"64k debug": {
			path:   "/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64+64k-debug",
			debug:  true,
			rescue: false,
		},
		"rt debug": {
			path:   "/lib/modules/5.14.0-570.12.1.el9_6.x86_64+rt-debug/vmlinuz",
			debug:  true,
			rescue: false,
		},
		"rt 64k debug": {
			path:   "/boot/vmlinuz-6.12.0-55.9.1.el10_0.aarch64+rt-64k-debug",
			debug:  true,
			rescue: false,
		},
		"rt 64k": {
			path:   "/boot/vmlinuz-6.12.0-55.9.1.el10_0.aarch64+rt-64k",
			debug:  false,
			rescue: false,
		},
		"64k": {
			path:   "/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64+64k",
			debug:  false,
			rescue: false,
		},
		"rt": {
			path:   "/lib/modules/5.14.0-570.12.1.el9_6.x86_64+rt/vmlinuz",
			debug:  false,
			rescue: false,
		},
		"rescue": {
			path:   "/boot/vmlinuz-0-rescue-eb46964329b146e39518c625feab3ea0",
			debug:  false,
			rescue: true,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			kernel := &Kernel{ImageName: "", Path: tt.path}
			assert.Equal(t, tt.debug, kernel.IsDebug())
			assert.Equal(t, tt.rescue, kernel.IsRescue())
		})
	}
}

func Test_Release(t *testing.T) {
	tests := map[string]struct {
		path    string
		release string
	}{
		"boot":                  {"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64", "5.14.0-427.24.1.el9_4.x86_64"},
		"boot gz":               {"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64.gz", "5.14.0-427.24.1.el9_4.x86_64"},
		"boot debug":            {"/boot/vmlinuz-5.14.0-427.31.1.el9_4.aarch64+debug", "5.14.0-427.31.1.el9_4.aarch64+debug"},
		"boot respin":           {"/boot/vmlinuz-5.14.0-611.55.1.el9_7.0.3.x86_64", "5.14.0-611.55.1.el9_7.0.3.x86_64"},
		"boot ubuntu":           {"/boot/vmlinuz-6.15.0-119-generic", "6.15.0-119-generic"},
		"boot suse arm":         {"/boot/Image-6.4.0-150600.23.25-default", "6.4.0-150600.23.25-default"},
		"boot arch":             {"/boot/vmlinuz-linux", "linux"},
		"boot rescue":           {"/boot/vmlinuz-0-rescue-eb46964329b146e39518c625feab3ea0", "0-rescue-eb46964329b146e39518c625feab3ea0"},
		"lib/modules":           {"/lib/modules/6.12.0-211.34.1.el10_2.x86_64/vmlinuz", "6.12.0-211.34.1.el10_2.x86_64"},
		"lib/modules gz":        {"/lib/modules/6.12.0-160000.33-default/vmlinuz.gz", "6.12.0-160000.33-default"},
		"usr/lib/modules debug": {"/usr/lib/modules/6.12.0-211.34.1.el10_2.x86_64+debug/vmlinuz", "6.12.0-211.34.1.el10_2.x86_64+debug"},
		"explicit path":         {"/opt/kernels/vmlinuz-6.12.0", "6.12.0"},
		"explicit path debug":   {"/boot/efi/vmlinuz-6.12.0-211.34.1.el10_2.x86_64+debug", "6.12.0-211.34.1.el10_2.x86_64+debug"},
		"no release":            {"/opt/kernels/bzImage", ""},
		"boot no release":       {"/boot/vmlinuz", ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			kernel := &Kernel{ImageName: "testimage", Path: tt.path}
			assert.Equal(t, tt.release, kernel.Release())
		})
	}
}
