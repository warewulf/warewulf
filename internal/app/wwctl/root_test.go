package wwctl

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// runRoot executes the root command and captures what Cobra writes.
func runRoot(t *testing.T, args ...string) (string, string, error) {
	t.Helper()

	cmd := GetRootCommand()
	target, _, err := cmd.Find(args)
	require.NoError(t, err)

	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(args)
	t.Cleanup(func() {
		cmd.SetArgs(nil)
		cmd.SetOut(nil)
		cmd.SetErr(nil)
		if target != nil {
			target.SilenceUsage = false
		}
	})

	err = cmd.Execute()
	return out.String(), errOut.String(), err
}

func TestArgumentErrorsShowUsage(t *testing.T) {
	out, errOut, err := runRoot(t, "node", "add")
	require.Error(t, err)
	assert.Contains(t, out, "requires at least 1 arg(s), only received 0")
	assert.Contains(t, out, "Usage:")
	assert.Contains(t, out, "wwctl node add")
	assert.Contains(t, out, "Run 'wwctl node add --help' for more information.")
	assert.Less(t, strings.Index(out, "requires at least 1 arg(s)"), strings.Index(out, "Usage:"))
	assert.NotContains(t, out, "Examples:")
	assert.NotContains(t, out, "Global Options:")
	assert.True(t, IsUsageError(err))
	assert.Empty(t, errOut)
}

func TestFlagErrorsShowShortUsage(t *testing.T) {
	out, errOut, err := runRoot(t, "node", "add", "--badflag")
	require.Error(t, err)
	assert.Contains(t, out, "unknown flag: --badflag")
	assert.Contains(t, out, "Usage:")
	assert.Contains(t, out, "wwctl node add")
	assert.Contains(t, out, "Run 'wwctl node add --help' for more information.")
	assert.Less(t, strings.Index(out, "unknown flag: --badflag"), strings.Index(out, "Usage:"))
	assert.NotContains(t, out, "Examples:")
	assert.True(t, IsUsageError(err))
	assert.Empty(t, errOut)
}

func TestRuntimeErrorsStayQuiet(t *testing.T) {
	oldConfArg, oldConfigFile := WarewulfConfArg, warewulfconf.ConfigFile
	t.Cleanup(func() {
		WarewulfConfArg, warewulfconf.ConfigFile = oldConfArg, oldConfigFile
		wwlog.SetLogWriterErr(os.Stderr)
	})
	wwlog.SetLogWriterErr(&bytes.Buffer{})

	out, _, err := runRoot(t, "--warewulfconf", filepath.Join(t.TempDir(), "missing"), "node", "add", "x")
	require.Error(t, err)
	assert.NotContains(t, out, "Usage:")
	assert.False(t, IsUsageError(err))
}

func TestEditRejectsInvalidNumericField(t *testing.T) {
	original := *warewulfconf.Get()
	t.Cleanup(func() { *warewulfconf.Get() = original })
	for _, kind := range []string{"node", "profile"} {
		t.Run(kind, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			const nodesConf = "etc/warewulf/nodes.conf"
			const before = "nodes: {a: {}, b: {}}\nnodeprofiles: {a: {}, b: {}}\n"
			env.WriteFile(nodesConf, before)
			// Update a, delete b, and add c with an invalid field in the same edit.
			env.WriteFile("editor", `#!/bin/sh
cat > "$1.new" <<'YAML'
a: {comment: changed}
c: {network devices: {eth0: {mtu: jumbo}}}
YAML
mv "$1.new" "$1"
`)
			env.Chmod("editor", 0755)
			t.Setenv("EDITOR", env.GetPath("editor"))

			_, _, err := runRoot(t, kind, "edit", "a", "b")
			require.ErrorContains(t, err, "mtu")
			assert.ErrorContains(t, err, "jumbo")
			assert.Equal(t, before, env.ReadFile(nodesConf))
		})
	}
}
