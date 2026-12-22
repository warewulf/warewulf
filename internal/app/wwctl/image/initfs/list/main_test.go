package list

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func Test_List(t *testing.T) {
	images := map[string][]string{
		"rocky": {
			"/boot/vmlinuz-5.14.0-427.18.1.el9_4.x86_64",
			"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64",
			"/boot/vmlinuz-0-rescue-eb46964329b146e39518c625feab3ea0",
			"/boot/initramfs-5.14.0-427.24.1.el9_4.x86_64.img",
			"/boot/initramfs-0-rescue-eb46964329b146e39518c625feab3ea0.img",
		},
		"leap": {
			"/boot/Image-6.4.0-150600.23.25-default",
			"/boot/initrd-6.4.0-150600.23.25-default",
		},
		"empty": {},
	}
	tests := map[string]struct {
		args   []string
		stdout string
		err    string
	}{
		"all images": {
			args: []string{},
			stdout: `
Image  Kernel                                                   Version             Default  Initramfs
-----  ------                                                   -------             -------  ---------
leap   /boot/Image-6.4.0-150600.23.25-default                   6.4.0-150600.23.25  true     /boot/initrd-6.4.0-150600.23.25-default
rocky  /boot/vmlinuz-0-rescue-eb46964329b146e39518c625feab3ea0  --                  false    --
rocky  /boot/vmlinuz-5.14.0-427.18.1.el9_4.x86_64               5.14.0-427.18.1     false    --
rocky  /boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64               5.14.0-427.24.1     true     /boot/initramfs-5.14.0-427.24.1.el9_4.x86_64.img
`,
		},
		"single image": {
			args: []string{"leap"},
			stdout: `
Image  Kernel                                  Version             Default  Initramfs
-----  ------                                  -------             -------  ---------
leap   /boot/Image-6.4.0-150600.23.25-default  6.4.0-150600.23.25  true     /boot/initrd-6.4.0-150600.23.25-default
`,
		},
		"unknown image": {
			args: []string{"none"},
			err:  "unknown Warewulf image: none",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			for image, files := range images {
				rootfs := filepath.Join("/var/lib/warewulf/chroots", image, "rootfs")
				env.MkdirAll(rootfs)
				for _, file := range files {
					env.CreateFile(filepath.Join(rootfs, file))
				}
			}
			buf := new(bytes.Buffer)
			cmd := GetCommand()
			cmd.SetArgs(tt.args)
			cmd.SetOut(buf)
			cmd.SetErr(buf)
			wwlog.SetLogWriter(buf)
			err := cmd.Execute()
			if tt.err != "" {
				assert.EqualError(t, err, tt.err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, strings.TrimSpace(tt.stdout), strings.TrimSpace(buf.String()))
		})
	}
}
