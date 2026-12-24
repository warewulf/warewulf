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
