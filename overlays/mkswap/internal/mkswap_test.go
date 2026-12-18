package mkswap

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/warewulf/warewulf/internal/app/wwctl/overlay/show"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func Test_mkswapOverlay(t *testing.T) {
	tests := map[string]struct {
		args      []string
		nodesConf string
		output    string
	}{
		"mkswap:20-mkswap.sh.ww (empty)": {
			args: []string{"--quiet=true", "--render=node1", "mkswap", "warewulf/wwinit.d/20-mkswap.sh.ww"},
			nodesConf: `
nodes:
  node1: {}`,
			output: `#!/bin/sh

PATH=$PATH:/sbin:/usr/sbin:/bin:/usr/bin

case "$(type info 2>/dev/null)" in
    *function*) ;;
    *)
        info() {
            printf '%s\n' "$*" || :
        }
        ;;
esac

if ! command -v die >/dev/null; then
    die() {
        printf '%s\n' "$*" >&2
        exit 1
    }
fi

# Returns 0 ("leave it alone") unless the device exists and is positively
# blank. blkid -p exits 0 when it finds a signature and 2 when it finds none,
# but also 2 when the device is missing, hence the block-device test first.
# (wipefs -n can't be used: it exits 0 whether or not it finds a signature.)
already_formatted() {
    if [ ! -b "${1}" ]; then
        info "warewulf: mkswap: ${1} is not a block device, not formatting"
        return 0
    fi

    if ! command -v blkid >/dev/null ; then
        info "warewulf: mkswap: blkid not found, cannot check if ${1} is already formatted"
        return 0
    fi

    blkid -p "${1}" >/dev/null 2>&1
    case $? in
        0)
            info "warewulf: ${1} already formatted"
            return 0
            ;;
        2)
            return 1
            ;;
        *)
            info "warewulf: mkswap: cannot probe ${1}, not formatting"
            return 0
            ;;
    esac
}

if command -v mkswap >/dev/null; then :
else
    info "warewulf: mkswap not found"
fi
`,
		},

		"mkswap:20-mkswap.sh.ww (resource)": {
			args: []string{"--quiet=true", "--render=node1", "mkswap", "warewulf/wwinit.d/20-mkswap.sh.ww"},
			nodesConf: `
nodes:
  node1:
    resources:
      mkswap:
        - device: /dev/disk/by-partlabel/swap`,
			output: `#!/bin/sh

PATH=$PATH:/sbin:/usr/sbin:/bin:/usr/bin

case "$(type info 2>/dev/null)" in
    *function*) ;;
    *)
        info() {
            printf '%s\n' "$*" || :
        }
        ;;
esac

if ! command -v die >/dev/null; then
    die() {
        printf '%s\n' "$*" >&2
        exit 1
    }
fi

# Returns 0 ("leave it alone") unless the device exists and is positively
# blank. blkid -p exits 0 when it finds a signature and 2 when it finds none,
# but also 2 when the device is missing, hence the block-device test first.
# (wipefs -n can't be used: it exits 0 whether or not it finds a signature.)
already_formatted() {
    if [ ! -b "${1}" ]; then
        info "warewulf: mkswap: ${1} is not a block device, not formatting"
        return 0
    fi

    if ! command -v blkid >/dev/null ; then
        info "warewulf: mkswap: blkid not found, cannot check if ${1} is already formatted"
        return 0
    fi

    blkid -p "${1}" >/dev/null 2>&1
    case $? in
        0)
            info "warewulf: ${1} already formatted"
            return 0
            ;;
        2)
            return 1
            ;;
        *)
            info "warewulf: mkswap: cannot probe ${1}, not formatting"
            return 0
            ;;
    esac
}

if command -v mkswap >/dev/null; then :
    if false || ! already_formatted /dev/disk/by-partlabel/swap; then
        info "warewulf: mkswap: formatting /dev/disk/by-partlabel/swap"
        mkswap   /dev/disk/by-partlabel/swap  || die "warewulf: mkswap: failed to format /dev/disk/by-partlabel/swap"
    else
        info "warewulf: mkswap: skipping /dev/disk/by-partlabel/swap"
    fi
else
    info "warewulf: mkswap not found"
fi
`,
		},

		"mkswap:20-mkswap.sh.ww (resource overwrite)": {
			args: []string{"--quiet=true", "--render=node1", "mkswap", "warewulf/wwinit.d/20-mkswap.sh.ww"},
			nodesConf: `
nodes:
  node1:
    resources:
      mkswap:
        - device: /dev/disk/by-partlabel/swap
          overwrite: true`,
			output: `#!/bin/sh

PATH=$PATH:/sbin:/usr/sbin:/bin:/usr/bin

case "$(type info 2>/dev/null)" in
    *function*) ;;
    *)
        info() {
            printf '%s\n' "$*" || :
        }
        ;;
esac

if ! command -v die >/dev/null; then
    die() {
        printf '%s\n' "$*" >&2
        exit 1
    }
fi

# Returns 0 ("leave it alone") unless the device exists and is positively
# blank. blkid -p exits 0 when it finds a signature and 2 when it finds none,
# but also 2 when the device is missing, hence the block-device test first.
# (wipefs -n can't be used: it exits 0 whether or not it finds a signature.)
already_formatted() {
    if [ ! -b "${1}" ]; then
        info "warewulf: mkswap: ${1} is not a block device, not formatting"
        return 0
    fi

    if ! command -v blkid >/dev/null ; then
        info "warewulf: mkswap: blkid not found, cannot check if ${1} is already formatted"
        return 0
    fi

    blkid -p "${1}" >/dev/null 2>&1
    case $? in
        0)
            info "warewulf: ${1} already formatted"
            return 0
            ;;
        2)
            return 1
            ;;
        *)
            info "warewulf: mkswap: cannot probe ${1}, not formatting"
            return 0
            ;;
    esac
}

if command -v mkswap >/dev/null; then :
    if true || ! already_formatted /dev/disk/by-partlabel/swap; then
        info "warewulf: mkswap: formatting /dev/disk/by-partlabel/swap"
        mkswap   /dev/disk/by-partlabel/swap  || die "warewulf: mkswap: failed to format /dev/disk/by-partlabel/swap"
    else
        info "warewulf: mkswap: skipping /dev/disk/by-partlabel/swap"
    fi
else
    info "warewulf: mkswap not found"
fi
`,
		},

		"mkswap:20-mkswap.sh.ww (native)": {
			args: []string{"--quiet=true", "--render=node1", "mkswap", "warewulf/wwinit.d/20-mkswap.sh.ww"},
			nodesConf: `
nodes:
  node1:
    filesystems:
      /dev/disk/by-partlabel/rootfs:
        format: ext4
        path: /
      /dev/disk/by-partlabel/scratch:
        format: ext4
        path: /scratch
        wipe_filesystem: true
      /dev/disk/by-partlabel/swap:
        format: swap
        path: swap`,
			output: `#!/bin/sh

PATH=$PATH:/sbin:/usr/sbin:/bin:/usr/bin

case "$(type info 2>/dev/null)" in
    *function*) ;;
    *)
        info() {
            printf '%s\n' "$*" || :
        }
        ;;
esac

if ! command -v die >/dev/null; then
    die() {
        printf '%s\n' "$*" >&2
        exit 1
    }
fi

# Returns 0 ("leave it alone") unless the device exists and is positively
# blank. blkid -p exits 0 when it finds a signature and 2 when it finds none,
# but also 2 when the device is missing, hence the block-device test first.
# (wipefs -n can't be used: it exits 0 whether or not it finds a signature.)
already_formatted() {
    if [ ! -b "${1}" ]; then
        info "warewulf: mkswap: ${1} is not a block device, not formatting"
        return 0
    fi

    if ! command -v blkid >/dev/null ; then
        info "warewulf: mkswap: blkid not found, cannot check if ${1} is already formatted"
        return 0
    fi

    blkid -p "${1}" >/dev/null 2>&1
    case $? in
        0)
            info "warewulf: ${1} already formatted"
            return 0
            ;;
        2)
            return 1
            ;;
        *)
            info "warewulf: mkswap: cannot probe ${1}, not formatting"
            return 0
            ;;
    esac
}

if command -v mkswap >/dev/null; then :
    if false || ! already_formatted /dev/disk/by-partlabel/swap; then
        info "warewulf: mkswap: formatting /dev/disk/by-partlabel/swap"
        mkswap   /dev/disk/by-partlabel/swap  || die "warewulf: mkswap: failed to format /dev/disk/by-partlabel/swap"
    else
        info "warewulf: mkswap: skipping /dev/disk/by-partlabel/swap"
    fi
else
    info "warewulf: mkswap not found"
fi
`,
		},

		"mkswap:20-mkswap.sh.ww (native overwrite)": {
			args: []string{"--quiet=true", "--render=node1", "mkswap", "warewulf/wwinit.d/20-mkswap.sh.ww"},
			nodesConf: `
nodes:
  node1:
    filesystems:
      /dev/disk/by-partlabel/rootfs:
        format: ext4
        path: /
      /dev/disk/by-partlabel/scratch:
        format: ext4
        path: /scratch
        wipe_filesystem: true
      /dev/disk/by-partlabel/swap:
        format: swap
        path: swap
        wipe_filesystem: true`,
			output: `#!/bin/sh

PATH=$PATH:/sbin:/usr/sbin:/bin:/usr/bin

case "$(type info 2>/dev/null)" in
    *function*) ;;
    *)
        info() {
            printf '%s\n' "$*" || :
        }
        ;;
esac

if ! command -v die >/dev/null; then
    die() {
        printf '%s\n' "$*" >&2
        exit 1
    }
fi

# Returns 0 ("leave it alone") unless the device exists and is positively
# blank. blkid -p exits 0 when it finds a signature and 2 when it finds none,
# but also 2 when the device is missing, hence the block-device test first.
# (wipefs -n can't be used: it exits 0 whether or not it finds a signature.)
already_formatted() {
    if [ ! -b "${1}" ]; then
        info "warewulf: mkswap: ${1} is not a block device, not formatting"
        return 0
    fi

    if ! command -v blkid >/dev/null ; then
        info "warewulf: mkswap: blkid not found, cannot check if ${1} is already formatted"
        return 0
    fi

    blkid -p "${1}" >/dev/null 2>&1
    case $? in
        0)
            info "warewulf: ${1} already formatted"
            return 0
            ;;
        2)
            return 1
            ;;
        *)
            info "warewulf: mkswap: cannot probe ${1}, not formatting"
            return 0
            ;;
    esac
}

if command -v mkswap >/dev/null; then :
    if true || ! already_formatted /dev/disk/by-partlabel/swap; then
        info "warewulf: mkswap: formatting /dev/disk/by-partlabel/swap"
        mkswap   /dev/disk/by-partlabel/swap  || die "warewulf: mkswap: failed to format /dev/disk/by-partlabel/swap"
    else
        info "warewulf: mkswap: skipping /dev/disk/by-partlabel/swap"
    fi
else
    info "warewulf: mkswap not found"
fi
`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			env.ImportFile("var/lib/warewulf/overlays/mkswap/rootfs/warewulf/wwinit.d/20-mkswap.sh.ww", "../rootfs/warewulf/wwinit.d/20-mkswap.sh.ww")
			env.WriteFile("etc/warewulf/nodes.conf", tt.nodesConf)
			cmd := show.GetCommand()
			cmd.SetArgs(tt.args)
			stdout := bytes.NewBufferString("")
			stderr := bytes.NewBufferString("")
			logbuf := bytes.NewBufferString("")
			cmd.SetOut(stdout)
			cmd.SetErr(stderr)
			wwlog.SetLogWriter(logbuf)
			err := cmd.Execute()
			assert.NoError(t, err)
			assert.Empty(t, stdout.String())
			assert.Empty(t, stderr.String())
			assert.Equal(t, tt.output, logbuf.String())
		})
	}
}
