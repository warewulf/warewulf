package imprt

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/warewulfd"
)

func Test_Node_Import(t *testing.T) {
	tests := map[string]struct {
		args       []string
		importFile string
		wantErr    bool
		inDB       string
		outDB      string
	}{
		"reject whole import with invalid partition start": {
			args: []string{"importFile"},
			importFile: `
n1: {comment: changed}
n2: {disks: {/dev/vda: {partitions: {root: {start_mib: 2M}}}}}`,
			inDB:    "nodes: {n1: {comment: original}}",
			wantErr: true,
		},
		"keep unchanged invalid field when importing an existing node": {
			args:       []string{"importFile"},
			importFile: "n1: {comment: changed, network devices: {eth0: {mtu: old-invalid}}}",
			inDB:       "nodes: {n1: {network devices: {eth0: {mtu: old-invalid}}}}",
			outDB:      "nodeprofiles: {}\nnodes: {n1: {comment: changed, network devices: {eth0: {mtu: old-invalid}}}}",
		},
		"import new node": {
			args: []string{"importFile"},
			importFile: `
n1:
  id: n1
  profiles:
  - default
  network devices:
    eth0:
      device: eth0
      hwaddr: c4:cb:e1:bb:dd:e9
      ipaddr: 192.168.1.10`,
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes: {}`,
			outDB: `
nodeprofiles: {}
nodes:
  n1:
    profiles:
    - default
    network devices:
      eth0:
        device: eth0
        hwaddr: c4:cb:e1:bb:dd:e9
        ipaddr: 192.168.1.10`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			{
				wd, err := os.Getwd()
				assert.NoError(t, err)
				defer func() { assert.NoError(t, os.Chdir(wd)) }()
			}
			assert.NoError(t, os.Chdir(env.GetPath(".")))
			env.WriteFile("./importFile", tt.importFile)
			env.WriteFile("etc/warewulf/nodes.conf", tt.inDB)
			warewulfd.SetNoDaemon()

			baseCmd := GetCommand()
			args := append(tt.args, "--yes")
			baseCmd.SetArgs(args)
			buf := new(bytes.Buffer)
			baseCmd.SetOut(buf)
			baseCmd.SetErr(buf)
			err := baseCmd.Execute()
			if tt.wantErr {
				assert.Error(t, err)
				assert.Equal(t, tt.inDB, env.ReadFile("etc/warewulf/nodes.conf"))
			} else {
				assert.NoError(t, err)
				content := env.ReadFile("etc/warewulf/nodes.conf")
				assert.YAMLEq(t, tt.outDB, content)
			}
		})
	}
}

func TestImportValidatesBeforeConfirmation(t *testing.T) {
	const path = "etc/warewulf/nodes.conf"
	const original = "# retain this comment\nnodes: {n1: {}}\n"
	for _, tc := range []struct {
		name   string
		record *node.Node
		field  string
	}{
		{"missing definition", nil, "missing definition"},
		{"invalid numeric field", &node.Node{Profile: node.Profile{NetDevs: map[string]*node.NetDev{"eth0": {MTU: "+1500"}}}}, `invalid mtu "+1500"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			env.WriteFile(path, original)
			incoming := map[string]*node.Node{"n1": {}, "n2": tc.record}
			err := importNodes(incoming, func(string) bool {
				t.Fatal("invalid import prompted for confirmation")
				return false
			})
			require.ErrorContains(t, err, tc.field)
			assert.ErrorContains(t, err, "n2")
			assert.Equal(t, original, env.ReadFile(path))
		})
	}
}

func TestImportPreservesChangesMadeDuringConfirmation(t *testing.T) {
	const path = "etc/warewulf/nodes.conf"
	const newer = "# edited during confirmation\nnodes: {n1: {}, another: {}}\n"
	env := testenv.New(t)
	defer env.RemoveAll()
	env.WriteFile(path, "nodes: {n1: {}}\n")

	incoming := map[string]*node.Node{"n1": {Profile: node.Profile{Comment: "imported"}}}
	err := importNodes(incoming, func(string) bool {
		env.WriteFile(path, newer)
		return true
	})
	require.ErrorContains(t, err, "changed during confirmation")
	assert.Equal(t, newer, env.ReadFile(path))
}
