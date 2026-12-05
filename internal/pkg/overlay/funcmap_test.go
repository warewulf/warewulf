package overlay

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func Test_createIgnitionJson(t *testing.T) {
	tests := map[string]struct {
		nodes  string
		json   string
		output string
		log    string
	}{
		"disk and filesystem": {
			nodes: `nodes:
  n1:
    disks:
      /dev/vda:
        wipe_table: true
        partitions:
          scratch:
            should_exist: true
    filesystems:
      /dev/disk/by-partlabel/scratch:
        format: btrfs
        path: /scratch
        wipe_filesystem: true`,
			json: `{
  "ignition": {
    "version": "3.1.0"
  },
  "storage": {
    "disks": [
      {
        "device": "/dev/vda",
        "partitions": [
          {
            "label": "scratch",
            "shouldExist": true
          }
        ],
        "wipeTable": true
      }
    ],
    "filesystems": [
      {
        "device": "/dev/disk/by-partlabel/scratch",
        "format": "btrfs",
        "path": "/scratch",
        "wipeFilesystem": true
      }
    ]
  }
}`,
		},
		"invalid partition size": {
			nodes: `nodes:
  n1:
    disks:
      /dev/vda:
        partitions:
          scratch:
            size_mib: 20G`,
			output: `disk /dev/vda, partition scratch: invalid size_mib "20G": strconv.Atoi: parsing "20G": invalid syntax`,
			log:    `ERROR  : disk, filesystem configuration has following error: disk /dev/vda, partition scratch: invalid size_mib "20G": strconv.Atoi: parsing "20G": invalid syntax` + "\n",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			logbuf := bytes.NewBufferString("")
			wwlog.SetLogWriter(logbuf)

			config, parse_error := node.Parse([]byte(tt.nodes))
			assert.Empty(t, parse_error)

			nodeInfos, info_error := config.FindAllNodes()
			assert.Empty(t, info_error)

			node := nodeInfos[0]
			if tt.json != "" {
				assert.JSONEq(t, tt.json, createIgnitionJson(&node))
			} else {
				assert.Equal(t, tt.output, createIgnitionJson(&node))
			}
			assert.Equal(t, tt.log, logbuf.String())
		})
	}
}

func Test_UniqueField(t *testing.T) {
	tests := map[string]struct {
		input  string
		sep    string
		field  int
		output string
	}{
		"empty": {
			input:  ``,
			sep:    ":",
			field:  0,
			output: ``,
		},

		"unique input": {
			input: `
name1:aaaa
name2:bbbb
`,
			sep:   ":",
			field: 0,
			output: `
name1:aaaa
name2:bbbb
`,
		},

		"duplicate field": {
			input: `
name1: aaaa
name1: bbbb
`,
			sep:   ":",
			field: 0,
			output: `
name1: aaaa
`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tt.output, UniqueField(tt.sep, tt.field, tt.input))
		})
	}
}
