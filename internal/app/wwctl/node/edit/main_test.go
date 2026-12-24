package edit

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/warewulfd"
)

func Test_NodeEditSave(t *testing.T) {
	tests := map[string]struct {
		readOnlyConfDir bool
		wantErr         string
		wantSaved       bool
		wantKept        bool
	}{
		"save removes the edited file": {
			wantSaved: true,
		},
		"failed save keeps the edited file": {
			readOnlyConfDir: true,
			wantErr:         "edits kept in",
			wantKept:        true,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if tt.readOnlyConfDir && os.Geteuid() == 0 {
				t.Skip("root can write to a read-only directory")
			}
			warewulfd.SetNoDaemon()
			env := testenv.New(t)
			defer env.RemoveAll()
			tmpDir := t.TempDir()
			t.Setenv("TMPDIR", tmpDir)

			editor := filepath.Join(t.TempDir(), "editor.sh")
			require.NoError(t, os.WriteFile(editor, []byte("#!/bin/sh\necho 'node2: {}' >> \"$1\"\n"), 0o755))
			t.Setenv("EDITOR", editor)
			confirm = func(string) bool { return true }
			t.Cleanup(func() { confirm = util.Confirm })

			if tt.readOnlyConfDir {
				env.Chmod("etc/warewulf", 0o555)
				defer env.Chmod("etc/warewulf", 0o755)
			}

			cmd := GetCommand()
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)
			cmd.SetArgs([]string{"node1"})
			err := cmd.Execute()
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}

			if tt.wantSaved {
				assert.Contains(t, env.ReadFile("etc/warewulf/nodes.conf"), "node2:")
			} else {
				assert.NotContains(t, env.ReadFile("etc/warewulf/nodes.conf"), "node2:")
			}

			kept, err := filepath.Glob(filepath.Join(tmpDir, "ww4NodeEdit*.yaml"))
			require.NoError(t, err)
			if tt.wantKept {
				require.Len(t, kept, 1)
				data, err := os.ReadFile(kept[0])
				require.NoError(t, err)
				assert.Contains(t, string(data), "node2:")
			} else {
				assert.Empty(t, kept)
			}
		})
	}
}

func Test_NodeEditReplacedFile(t *testing.T) {
	warewulfd.SetNoDaemon()
	env := testenv.New(t)
	defer env.RemoveAll()
	env.WriteFile("etc/warewulf/nodes.conf", "nodeprofiles: {}\nnodes:\n  n1:\n    comment: one\n")

	// sed -i writes a new file and renames it over the one it edits.
	editor := filepath.Join(t.TempDir(), "editor.sh")
	require.NoError(t, os.WriteFile(editor, []byte("#!/bin/sh\nsed -i 's/comment: one/comment: uno/' \"$1\"\n"), 0o755))
	t.Setenv("EDITOR", editor)
	confirm = func(string) bool { return true }
	t.Cleanup(func() { confirm = util.Confirm })

	cmd := GetCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"n1"})
	assert.NoError(t, cmd.Execute())
	assert.Contains(t, env.ReadFile("etc/warewulf/nodes.conf"), "comment: uno")
}

func Test_NodeEditComments(t *testing.T) {
	const nodesConf = `nodeprofiles: {}
nodes:
  # n1 comment
  n1:
    comment: one # n1 line
  # n2 comment
  n2:
    comment: two
`
	tests := map[string]struct {
		conf   string
		args   []string
		editor string
		prompt string
		want   string
	}{
		"edited comment is saved": {
			args:   []string{"n1"},
			editor: `grep -q '^# DISCARD COMMENTS$' "$1" && printf 'headershown: {}\n' >> "$1"; sed -i 's/# n1 comment/# n1 edited/; s/comment: one/comment: uno/' "$1"`,
			want: `nodeprofiles: {}
nodes:
  # n1 edited
  n1:
    comment: uno # n1 line
  # n2 comment
  n2:
    comment: two
`,
		},
		"deleted comment stays deleted": {
			args:   []string{"n1"},
			editor: `sed -i '/# n1 comment/d; s/ # n1 line//; s/comment: one/comment: uno/' "$1"`,
			prompt: "Are you sure you want to add 0, delete 0, and update 1 nodes, removing all comments from 1 nodes",
			want: `nodeprofiles: {}
nodes:
  n1:
    comment: uno
  # n2 comment
  n2:
    comment: two
`,
		},
		"replaced file removes comments with a warning": {
			args:   []string{"n1", "n2"},
			editor: `printf 'n1:\n  comment: uno\nn2:\n  comment: two\n' > "$1"`,
			prompt: "Are you sure you want to add 0, delete 0, and update 1 nodes, removing all comments from 2 nodes",
			want: `nodeprofiles: {}
nodes:
  n1:
    comment: uno
  n2:
    comment: two
`,
		},
		"replacing an existing entry warns about its comments": {
			args:   []string{"n1"},
			editor: `printf 'n2:\n  comment: dos\n' >> "$1"`,
			prompt: "Are you sure you want to add 1, delete 0, and update 0 nodes, removing all comments from 1 nodes",
			want: `nodeprofiles: {}
nodes:
  # n1 comment
  n1:
    comment: one # n1 line
  n2:
    comment: dos
`,
		},
		"comment with a blank line is kept": {
			conf: `nodeprofiles: {}
nodes:
  # para1

  # para2
  n1:
    comment: one
  n2:
    comment: two
`,
			args:   []string{"n1", "n2"},
			editor: `sed -i 's/comment: two/comment: dos/' "$1"`,
			want: `nodeprofiles: {}
nodes:
  # para1

  # para2
  n1:
    comment: one
  n2:
    comment: dos
`,
		},
		"deleted node loses its comments": {
			args:   []string{"n1", "n2"},
			editor: `sed -i '/# n1 comment/,/comment: one/d' "$1"`,
			prompt: "Are you sure you want to add 0, delete 1, and update 0 nodes",
			want: `nodeprofiles: {}
nodes:
  # n2 comment
  n2:
    comment: two
`,
		},
		"added node keeps its comment": {
			args:   []string{"n1"},
			editor: `printf '# n3 comment\nn3:\n  comment: three\n' >> "$1"`,
			want: `nodeprofiles: {}
nodes:
  # n1 comment
  n1:
    comment: one # n1 line
  # n2 comment
  n2:
    comment: two
  # n3 comment
  n3:
    comment: three
`,
		},
		"without comments, comments are discarded by default": {
			conf: `nodeprofiles: {}
nodes:
  n1:
    comment: one
  n2:
    comment: two
`,
			args:   []string{"n1"},
			editor: `sed -i 's/comment: one/comment: uno # new/' "$1"; printf '# n3 comment\nn3:\n  comment: three\n' >> "$1"`,
			want: `nodeprofiles: {}
nodes:
  n1:
    comment: uno
  n2:
    comment: two
  n3:
    comment: three
`,
		},
		"without comments, deleting the discard line saves them": {
			conf: `nodeprofiles: {}
nodes:
  n1:
    comment: one
  n2:
    comment: two
`,
			args:   []string{"n1"},
			editor: `sed -i -e '1,/^#nodename:$/d' -e '/^#  /d' "$1"; sed -i 's/comment: one/comment: uno # new/' "$1"`,
			want: `nodeprofiles: {}
nodes:
  n1:
    comment: uno # new
  n2:
    comment: two
`,
		},
		"without comments, uncommented template adds an entry": {
			conf: `nodeprofiles: {}
nodes:
  n1:
    comment: one
  n2:
    comment: two
`,
			args:   []string{"n1"},
			editor: `sed -i 's/^#nodename:$/n5:/; s/^#  comment: string$/  comment: new/' "$1"`,
			want: `nodeprofiles: {}
nodes:
  n1:
    comment: one
  n2:
    comment: two
  n5:
    comment: new
`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			warewulfd.SetNoDaemon()
			env := testenv.New(t)
			defer env.RemoveAll()
			conf := nodesConf
			if tt.conf != "" {
				conf = tt.conf
			}
			env.WriteFile("etc/warewulf/nodes.conf", conf)

			editor := filepath.Join(t.TempDir(), "editor.sh")
			require.NoError(t, os.WriteFile(editor, []byte("#!/bin/sh\n"+tt.editor+"\n"), 0o755))
			t.Setenv("EDITOR", editor)
			var prompt string
			confirm = func(msg string) bool { prompt = msg; return true }
			t.Cleanup(func() { confirm = util.Confirm })

			cmd := GetCommand()
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)
			cmd.SetArgs(tt.args)
			assert.NoError(t, cmd.Execute())
			assert.Equal(t, tt.want, env.ReadFile("etc/warewulf/nodes.conf"))
			if tt.prompt != "" {
				assert.Equal(t, tt.prompt, prompt)
			}
		})
	}
}
