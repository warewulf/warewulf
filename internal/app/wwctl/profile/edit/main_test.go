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

func Test_ProfileEditSave(t *testing.T) {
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
			require.NoError(t, os.WriteFile(editor, []byte("#!/bin/sh\necho 'profile2: {}' >> \"$1\"\n"), 0o755))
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
			cmd.SetArgs([]string{"default"})
			err := cmd.Execute()
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}

			if tt.wantSaved {
				assert.Contains(t, env.ReadFile("etc/warewulf/nodes.conf"), "profile2:")
			} else {
				assert.NotContains(t, env.ReadFile("etc/warewulf/nodes.conf"), "profile2:")
			}

			kept, err := filepath.Glob(filepath.Join(tmpDir, "ww4ProfileEdit*.yaml"))
			require.NoError(t, err)
			if tt.wantKept {
				require.Len(t, kept, 1)
				data, err := os.ReadFile(kept[0])
				require.NoError(t, err)
				assert.Contains(t, string(data), "profile2:")
			} else {
				assert.Empty(t, kept)
			}
		})
	}
}

func Test_ProfileEditReplacedFile(t *testing.T) {
	warewulfd.SetNoDaemon()
	env := testenv.New(t)
	defer env.RemoveAll()
	env.WriteFile("etc/warewulf/nodes.conf", "nodeprofiles:\n  p1:\n    comment: one\nnodes: {}\n")

	// sed -i writes a new file and renames it over the one it edits.
	editor := filepath.Join(t.TempDir(), "editor.sh")
	require.NoError(t, os.WriteFile(editor, []byte("#!/bin/sh\nsed -i 's/comment: one/comment: uno/' \"$1\"\n"), 0o755))
	t.Setenv("EDITOR", editor)
	confirm = func(string) bool { return true }
	t.Cleanup(func() { confirm = util.Confirm })

	cmd := GetCommand()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"p1"})
	assert.NoError(t, cmd.Execute())
	assert.Contains(t, env.ReadFile("etc/warewulf/nodes.conf"), "comment: uno")
}

func Test_ProfileEditComments(t *testing.T) {
	const nodesConf = `nodeprofiles:
  # p1 comment
  p1:
    comment: one # p1 line
  # p2 comment
  p2:
    comment: two
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`
	tests := map[string]struct {
		conf   string
		args   []string
		editor string
		prompt string
		want   string
	}{
		"edited comment is saved": {
			args:   []string{"p1"},
			editor: `grep -q '^# DISCARD COMMENTS$' "$1" && printf 'headershown: {}\n' >> "$1"; sed -i 's/# p1 comment/# p1 edited/; s/comment: one/comment: uno/' "$1"`,
			want: `nodeprofiles:
  # p1 edited
  p1:
    comment: uno # p1 line
  # p2 comment
  p2:
    comment: two
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`,
		},
		"deleted comment stays deleted": {
			args:   []string{"p1"},
			editor: `sed -i '/# p1 comment/d; s/ # p1 line//; s/comment: one/comment: uno/' "$1"`,
			prompt: "Are you sure you want to add 0, delete 0, and update 1 profiles, removing all comments from 1 profiles",
			want: `nodeprofiles:
  p1:
    comment: uno
  # p2 comment
  p2:
    comment: two
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`,
		},
		"replaced file removes comments with a warning": {
			args:   []string{"p1", "p2"},
			editor: `printf 'p1:\n  comment: uno\np2:\n  comment: two\n' > "$1"`,
			prompt: "Are you sure you want to add 0, delete 0, and update 1 profiles, removing all comments from 2 profiles",
			want: `nodeprofiles:
  p1:
    comment: uno
  p2:
    comment: two
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`,
		},
		"replacing an existing entry warns about its comments": {
			args:   []string{"p1"},
			editor: `printf 'p2:\n  comment: dos\n' >> "$1"`,
			prompt: "Are you sure you want to add 1, delete 0, and update 0 profiles, removing all comments from 1 profiles",
			want: `nodeprofiles:
  # p1 comment
  p1:
    comment: one # p1 line
  p2:
    comment: dos
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`,
		},
		"comment with a blank line is kept": {
			conf: `nodeprofiles:
  # para1

  # para2
  p1:
    comment: one
  p2:
    comment: two
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`,
			args:   []string{"p1", "p2"},
			editor: `sed -i 's/comment: two/comment: dos/' "$1"`,
			want: `nodeprofiles:
  # para1

  # para2
  p1:
    comment: one
  p2:
    comment: dos
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`,
		},
		"deleted profile loses its comments": {
			args:   []string{"p1", "p2"},
			editor: `sed -i '/# p1 comment/,/comment: one/d' "$1"`,
			prompt: "Are you sure you want to add 0, delete 1, and update 0 profiles",
			want: `nodeprofiles:
  # p2 comment
  p2:
    comment: two
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`,
		},
		"added profile keeps its comment": {
			args:   []string{"p1"},
			editor: `printf '# p3 comment\np3:\n  comment: three\n' >> "$1"`,
			want: `nodeprofiles:
  # p1 comment
  p1:
    comment: one # p1 line
  # p2 comment
  p2:
    comment: two
  # p3 comment
  p3:
    comment: three
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`,
		},
		"without comments, comments are discarded by default": {
			conf: `nodeprofiles:
  p1:
    comment: one
  p2:
    comment: two
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`,
			args:   []string{"p1"},
			editor: `sed -i 's/comment: one/comment: uno # new/' "$1"; printf '# p3 comment\np3:\n  comment: three\n' >> "$1"`,
			want: `nodeprofiles:
  p1:
    comment: uno
  p2:
    comment: two
  p3:
    comment: three
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`,
		},
		"without comments, deleting the discard line saves them": {
			conf: `nodeprofiles:
  p1:
    comment: one
  p2:
    comment: two
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`,
			args:   []string{"p1"},
			editor: `sed -i -e '1,/^#profilename:$/d' -e '/^#  /d' "$1"; sed -i 's/comment: one/comment: uno # new/' "$1"`,
			want: `nodeprofiles:
  p1:
    comment: uno # new
  p2:
    comment: two
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`,
		},
		"without comments, uncommented template adds an entry": {
			conf: `nodeprofiles:
  p1:
    comment: one
  p2:
    comment: two
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
`,
			args:   []string{"p1"},
			editor: `sed -i 's/^#profilename:$/p5:/; s/^#  comment: string$/  comment: new/' "$1"`,
			want: `nodeprofiles:
  p1:
    comment: one
  p2:
    comment: two
  p5:
    comment: new
nodes:
  # n1 comment
  n1:
    profiles:
      - p1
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
