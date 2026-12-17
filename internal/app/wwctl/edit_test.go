package wwctl

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/warewulfd"
)

func TestEditRejectsInvalidNumericField(t *testing.T) {
	for _, kind := range []string{"node", "profile"} {
		for _, action := range []string{"non-terminal", "decline", "retry"} {
			t.Run(kind+"/"+action, func(t *testing.T) {
				if os.Getenv("WWCTL_EDIT_TEST_CHILD") == "" {
					runEditTest(t, action)
					return
				}

				env := testenv.New(t)
				defer env.RemoveAll()
				warewulfd.SetNoDaemon()
				const nodesConf = "etc/warewulf/nodes.conf"
				const before = "nodes: {a: {}, b: {comment: kept}, c: {}}\nnodeprofiles: {a: {}, b: {comment: kept}, c: {}}\n"
				env.WriteFile(nodesConf, before)
				env.WriteFile("invalid", "a: {network devices: {eth0: {mtu: jumbo}}}\n")
				env.WriteFile("corrected", "a: {network devices: {eth0: {mtu: 9000}}}\nb: {comment: kept}\nc: null\n")
				// Save by replacing the file, as editors do. On retry the same
				// invalid draft must still be available and the DB untouched.
				env.WriteFile("editor", `#!/bin/sh
set -eu
cd "$WWCTL_EDIT_TEST_DIR"
if test -f visited; then
    cmp invalid "$1"
    cmp before etc/warewulf/nodes.conf
    cp corrected "$1.new"
else
    touch visited
    cp invalid "$1.new"
fi
mv "$1.new" "$1"
`)
				env.WriteFile("before", before)
				env.Chmod("editor", 0755)
				t.Setenv("WWCTL_EDIT_TEST_DIR", env.BaseDir)
				t.Setenv("EDITOR", env.GetPath("editor"))

				_, _, err := runRoot(t, kind, "edit", "a", "b", "c")
				if action != "retry" {
					require.ErrorContains(t, err, "mtu")
					assert.ErrorContains(t, err, "jumbo")
					assert.Equal(t, before, env.ReadFile(nodesConf))
					return
				}
				require.NoError(t, err)
				const changed = `{a: {network devices: {eth0: {mtu: "9000"}}}, b: {comment: kept}}`
				const kept = "{a: {}, b: {comment: kept}, c: {}}"
				nodes, profiles := changed, kept
				if kind == "profile" {
					nodes, profiles = kept, changed
				}
				assert.YAMLEq(t, "nodes: "+nodes+"\nnodeprofiles: "+profiles, env.ReadFile(nodesConf))
			})
		}
	}
}

// Run the subtest with real process stdin so that the editor and prompts
// see the same terminal or pipe as wwctl.
func runEditTest(t *testing.T, action string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	env := append(os.Environ(), "WWCTL_EDIT_TEST_CHILD=1")
	if action == "non-terminal" {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run", t.Name())
		cmd.Env = env
		cmd.Stdin = strings.NewReader("y\n")
		output, err := cmd.CombinedOutput()
		require.NoErrorf(t, err, "%s", output)
		assert.NotContains(t, string(output), "Validation error: retry")
		return
	}

	script, err := exec.LookPath("script")
	if err != nil {
		t.Skip("interactive edit test requires script(1)")
	}
	cmd := exec.CommandContext(ctx, script, "-qec", `exec "$WWCTL_EDIT_TEST_BIN" -test.run "$WWCTL_EDIT_TEST_NAME"`, os.DevNull)
	cmd.Env = append(env, "WWCTL_EDIT_TEST_BIN="+os.Args[0], "WWCTL_EDIT_TEST_NAME="+t.Name())
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	cmd.Stderr = cmd.Stdout
	require.NoError(t, cmd.Start())
	var output bytes.Buffer
	reader := bufio.NewReader(io.TeeReader(stdout, &output))
	answer := func(prompt, reply string) {
		t.Helper()
		for {
			line, err := reader.ReadString(']')
			require.NoErrorf(t, err, "waiting for %q: %s", prompt, output.String())
			if strings.Contains(line, prompt) {
				_, err := io.WriteString(stdin, reply+"\n")
				require.NoError(t, err)
				return
			}
		}
	}
	// Answer each prompt separately so its buffered input cannot consume the next answer.
	if action == "retry" {
		answer("Validation error: retry", "y")
		answer("Are you sure you want to", "y")
	} else {
		answer("Validation error: retry", "n")
	}
	_, err = io.Copy(io.Discard, reader)
	require.NoError(t, err)
	require.NoErrorf(t, cmd.Wait(), "%s", output.String())
}
