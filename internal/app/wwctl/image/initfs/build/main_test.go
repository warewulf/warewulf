//go:build linux
// +build linux

package build

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"

	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

const (
	rootfs  = "/var/lib/warewulf/chroots/rocky/rootfs"
	release = "5.14.0-427.24.1.el9_4.x86_64"
	older   = "5.14.0-427.18.1.el9_4.x86_64"
	debug   = "5.14.0-427.24.1.el9_4.x86_64+debug"
)

type call struct {
	image string
	binds []string
	args  []string
}

func dracutCmd(release string, extra ...string) []string {
	args := []string{"/usr/bin/dracut", "--force", "--no-hostonly", "--add", "wwinit", "--kver", release}
	args = append(args, extra...)
	return append(args, "/boot/initramfs-"+release+".img")
}

func Test_Build(t *testing.T) {
	image := []string{
		"/usr/bin/dracut",
		"/usr/bin/curl",
		"/usr/bin/cpio",
		"/usr/sbin/dmidecode",
		"/boot/vmlinuz-" + release,
		"/boot/vmlinuz-" + older,
		"/boot/vmlinuz-" + debug,
		"/boot/vmlinuz-0-rescue-eb46964329b146e39518c625feab3ea0",
		"/lib/modules/" + release + "/vmlinuz",
		"/lib/modules/" + older + "/vmlinuz",
		"/lib/modules/" + debug + "/vmlinuz",
	}
	tests := map[string]struct {
		args    []string
		files   []string // added to the image
		remove  []string // removed from the image
		noMod   bool     // server module missing
		calls   [][]string
		err     string
		warning string
	}{
		"default kernel": {
			args:  []string{"rocky"},
			calls: [][]string{dracutCmd(release)},
		},
		"kernel version": {
			args:  []string{"rocky", "--kernel", "5.14.0-427.18.1"},
			calls: [][]string{dracutCmd(older)},
		},
		"kernel path": {
			args:  []string{"rocky", "--kernel", "/boot/vmlinuz-" + debug},
			calls: [][]string{dracutCmd(debug)},
		},
		"several kernels": {
			args:  []string{"rocky", "-k", "5.14.0-427.18.1", "-k", "5.14.0-427.24.1"},
			calls: [][]string{dracutCmd(older), dracutCmd(release)},
		},
		"all kernels": {
			args:  []string{"rocky", "--all"},
			calls: [][]string{dracutCmd(older), dracutCmd(release)},
		},
		"dracut options": {
			args:  []string{"rocky", "--", "--add", "ignition", "--install", "sfdisk"},
			calls: [][]string{dracutCmd(release, "--add", "ignition", "--install", "sfdisk")},
		},
		"dracut options with kernel": {
			args:  []string{"--kernel", "5.14.0-427.18.1", "rocky", "--", "--add", "ignition"},
			calls: [][]string{dracutCmd(older, "--add", "ignition")},
		},
		"image module is not used": {
			args:    []string{"rocky"},
			files:   []string{"/usr/lib/dracut/modules.d/90wwinit/module-setup.sh"},
			calls:   [][]string{dracutCmd(release)},
			warning: "the image's own wwinit dracut module (/usr/lib/dracut/modules.d/90wwinit) is not used; remove the obsolete warewulf-dracut package from the image",
		},
		"missing module dependency": {
			args:    []string{"rocky"},
			remove:  []string{"/usr/sbin/dmidecode"},
			calls:   [][]string{dracutCmd(release)},
			warning: "rocky: dmidecode not found in image: the wwinit dracut module requires it",
		},
		"unknown image": {
			args: []string{"none"},
			err:  "unknown Warewulf image: none",
		},
		"no image": {
			args: []string{"--", "--add", "ignition"},
			err:  "accepts 1 image, received 0",
		},
		"two images": {
			args: []string{"rocky", "leap"},
			err:  "accepts 1 image, received 2",
		},
		"kernel and all": {
			args: []string{"rocky", "--all", "--kernel", "5.14.0"},
			err:  "if any flags in the group [kernel all] are set none of the others can be; [all kernel] were all set",
		},
		"no dracut": {
			args:   []string{"rocky"},
			remove: []string{"/usr/bin/dracut"},
			err:    "dracut not found in image rocky: install dracut (and, on Enterprise Linux, dracut-network) in the image",
		},
		"no server module": {
			args:  []string{"rocky"},
			noMod: true,
			err:   "wwinit dracut module not found at %MODULE%: the Warewulf installation is incomplete",
		},
		"unknown kernel": {
			args: []string{"rocky", "--kernel", "6.0"},
			err:  "kernel 6.0 not found in image rocky",
		},
		"unknown release": {
			args:  []string{"rocky", "--kernel", "/boot/vmlinuz-linux"},
			files: []string{"/boot/vmlinuz-linux"},
			err:   "rocky: cannot determine the release of kernel /boot/vmlinuz-linux",
		},
		"no kernel modules": {
			args:   []string{"rocky"},
			remove: []string{"/lib/modules/" + release + "/vmlinuz", "/lib/modules/" + release},
			err:    "rocky: kernel modules for " + release + " not found in /lib/modules/" + release,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			module := "/usr/share/warewulf/dracut/modules.d/90wwinit"
			if !tt.noMod {
				env.CreateFile(filepath.Join(module, "module-setup.sh"))
			}
			for _, file := range append(image, tt.files...) {
				env.CreateFile(filepath.Join(rootfs, file))
			}
			for _, file := range tt.remove {
				assert.NoError(t, os.Remove(env.GetPath(filepath.Join(rootfs, file))))
			}

			var calls []call
			original := runContained
			defer func() { runContained = original }()
			runContained = func(_ *cobra.Command, image string, binds []string, args []string) error {
				calls = append(calls, call{image, binds, args})
				return nil
			}

			buf := new(bytes.Buffer)
			wwlog.SetLogWriter(buf)
			cmd := GetCommand()
			cmd.SetArgs(tt.args)
			cmd.SetOut(buf)
			cmd.SetErr(buf)
			err := cmd.Execute()
			if tt.err != "" {
				assert.EqualError(t, err, strings.ReplaceAll(tt.err, "%MODULE%", env.GetPath(module)))
				assert.Empty(t, calls)
				return
			}
			assert.NoError(t, err)
			if tt.warning != "" {
				assert.Contains(t, buf.String(), tt.warning)
			} else {
				assert.NotContains(t, buf.String(), "WARN")
			}
			var args [][]string
			for _, c := range calls {
				assert.Equal(t, "rocky", c.image)
				assert.Equal(t, []string{env.GetPath(module) + ":/usr/lib/dracut/modules.d/90wwinit:ro"}, c.binds)
				args = append(args, c.args)
			}
			assert.Equal(t, tt.calls, args)
		})
	}
}
