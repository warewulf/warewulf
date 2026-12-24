package node

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

func Test_CommentPreservation(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()

	// 1. Set up nodes.conf with a node, a profile, and various comments
	nodesConfContent := `# This is a comment at the very top of the nodes.conf file
nodeprofiles:
  # This comment is for the default profile
  default:
    # This comment is for the comment field
    comment: This profile is automatically included for each node
nodes:
  # This comment is for node1
  node1: {}
  # This is for node3
  node3: {}
`
	env.WriteFile("etc/warewulf/nodes.conf", nodesConfContent)

	// 2. Read in nodes.conf via New()
	registry, err := New()
	assert.NoError(t, err)

	// Verify original node and profile are loaded
	assert.Contains(t, registry.Nodes, "node1")
	assert.Contains(t, registry.NodeProfiles, "default")

	// 3. Manipulate the NodesYaml structure using built-in functions
	// Add a new node
	_, err = registry.AddNode("node2")
	assert.NoError(t, err)
	err = registry.DelNode("node3")
	assert.NoError(t, err)

	// Add a new profile
	_, err = registry.AddProfile("newprofile")
	assert.NoError(t, err)

	// 4. Write/Persist it back to disk
	err = registry.Persist()
	assert.NoError(t, err)

	// 5. Read the nodes.conf file back from the disk and check comments
	savedPath := warewulfconf.Get().Paths.NodesConf()
	savedData, err := os.ReadFile(savedPath)
	assert.NoError(t, err)
	savedContent := string(savedData)

	t.Logf("Saved nodes.conf content:\n%s", savedContent)

	// 6. Assert that original comments are preserved
	assert.True(t, strings.Contains(savedContent, "# This is a comment at the very top of the nodes.conf file"), "Top-level comment was lost!")
	assert.True(t, strings.Contains(savedContent, "# This comment is for the default profile"), "Default profile comment was lost!")
	assert.True(t, strings.Contains(savedContent, "# This comment is for the comment field"), "Comment field comment was lost!")
	assert.True(t, strings.Contains(savedContent, "# This comment is for node1"), "node1 comment was lost!")

	// Assert that new elements are correctly serialized
	assert.True(t, strings.Contains(savedContent, "node2"), "New node node2 was not saved!")
	assert.True(t, strings.Contains(savedContent, "newprofile"), "New profile newprofile was not saved!")

	// Assert that comment belonging to deleted element is removed
	assert.False(t, strings.Contains(savedContent, "node3"))
}

func Test_CommentRoundTrip(t *testing.T) {
	tests := map[string]struct {
		input  string
		change func(*NodesYaml)
		want   string
	}{
		"line comment and list entries": {
			input: `nodeprofiles:
  default:
    resources:
      fstab:
        # home
        - file: /home # line
          spec: warewulf:/home
        # opt
        - file: /opt
          spec: warewulf:/opt
nodes: {}
`,
			want: `nodeprofiles:
  default:
    resources:
      fstab:
        # home
        - file: /home # line
          spec: warewulf:/home
        # opt
        - file: /opt
          spec: warewulf:/opt
nodes: {}
`,
		},
		"dotted node name": {
			input: `nodeprofiles: {}
nodes:
  # dotted
  n1.cluster:
    comment: x
`,
			want: `nodeprofiles: {}
nodes:
  # dotted
  n1.cluster:
    comment: x
`,
		},
		"comment follows its node when sorted": {
			input: `nodeprofiles: {}
nodes:
  # n2
  n2: {}
  # n1
  n1: {}
`,
			change: func(n *NodesYaml) { n0 := NewNode("n0"); n.Nodes["n0"] = &n0 },
			want: `nodeprofiles: {}
nodes:
  n0: {}
  # n1
  n1: {}
  # n2
  n2: {}
`,
		},
		"deleted node takes its comment": {
			input: `nodeprofiles: {}
nodes:
  # n1
  n1: {}
  # n2
  n2:
    comment: x
`,
			change: func(n *NodesYaml) { delete(n.Nodes, "n2") },
			want: `nodeprofiles: {}
nodes:
  # n1
  n1: {}
`,
		},
		"list comment follows its value": {
			input: `nodeprofiles: {}
nodes:
  n1:
    runtime overlay:
      - site # local customizations
      - hosts
`,
			change: func(n *NodesYaml) { n.Nodes["n1"].RuntimeOverlay = []string{"hosts", "site"} },
			want: `nodeprofiles: {}
nodes:
  n1:
    runtime overlay:
      - hosts
      - site # local customizations
`,
		},
		"entry comment survives a change of form": {
			input: `nodeprofiles:
  default: # base
    comment: a
nodes:
  n1: {} # spare chassis
`,
			change: func(n *NodesYaml) {
				n.NodeProfiles["default"].Comment = ""
				n.Nodes["n1"].Comment = "x"
			},
			want: `nodeprofiles:
  default: {} # base
nodes:
  n1: # spare chassis
    comment: x
`,
		},
		"header stays at the top": {
			input: `# header
nodes:
  n1: {}
nodeprofiles: {}
`,
			want: `# header

nodeprofiles: {}
nodes:
  n1: {}
`,
		},
		"file with only comments": {
			input:  "# site notes\n# managed by ops\n",
			change: func(n *NodesYaml) { p := NewProfile("default"); n.NodeProfiles["default"] = &p },
			want: `# site notes
# managed by ops

nodeprofiles:
  default: {}
nodes: {}
`,
		},
		"numeric text keeps its form": {
			input: `nodeprofiles: {}
nodes:
  "0001":
    asset key: 0123
    tags:
      ver: 1.10
`,
			want: `nodeprofiles: {}
nodes:
  "0001":
    asset key: "0123"
    tags:
      ver: "1.10"
`,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			nodes, err := Parse([]byte(tt.input))
			assert.NoError(t, err)
			if tt.change != nil {
				tt.change(&nodes)
			}
			out, err := nodes.Dump()
			assert.NoError(t, err)
			assert.Equal(t, tt.want, string(out))
		})
	}
}

func Test_DumpWithoutCommentsUnchanged(t *testing.T) {
	input := `nodeprofiles:
  default:
    comment: profile
    kernel:
      args:
        - quiet
    network devices:
      default:
        device: eth0
nodes:
  n1:
    profiles:
      - default
    network devices:
      default:
        hwaddr: aa:bb:cc:dd:ee:01
        ipaddr: 10.0.0.11
`
	parsed, err := Parse([]byte(input))
	assert.NoError(t, err)
	withDoc, err := parsed.Dump()
	assert.NoError(t, err)
	parsed.doc = nil
	withoutDoc, err := parsed.Dump()
	assert.NoError(t, err)
	assert.Equal(t, string(withoutDoc), string(withDoc))
}
