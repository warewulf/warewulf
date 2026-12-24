package nodes

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// captureStd runs f with os.Stdout and os.Stderr replaced by pipes, and with
// wwlog wired the way it is by default (info to stdout, everything else to
// stderr), and returns what was written to each.
func captureStd(t *testing.T, f func()) (stdout, stderr string) {
	t.Helper()
	origOut, origErr := os.Stdout, os.Stderr
	outR, outW, err := os.Pipe()
	require.NoError(t, err)
	errR, errW, err := os.Pipe()
	require.NoError(t, err)
	os.Stdout, os.Stderr = outW, errW
	wwlog.SetLogWriterInfo(outW)
	wwlog.SetLogWriterErr(errW)
	defer func() {
		os.Stdout, os.Stderr = origOut, origErr
		wwlog.SetLogWriterInfo(origOut)
		wwlog.SetLogWriterErr(origErr)
	}()

	f()

	require.NoError(t, outW.Close())
	require.NoError(t, errW.Close())
	o, err := io.ReadAll(outR)
	require.NoError(t, err)
	e, err := io.ReadAll(errR)
	require.NoError(t, err)
	return string(o), string(e)
}

func Test_UpgradeNodesConf_logsNotInStdout(t *testing.T) {
	dir := t.TempDir()
	nodesPath := filepath.Join(dir, "nodes.conf")
	confPath := filepath.Join(dir, "warewulf.conf")
	require.NoError(t, os.WriteFile(nodesPath, []byte(`nodeprofiles:
  default:
    ipxe template: dracut
nodes:
  n1:
    profiles:
      - default
`), 0o644))
	require.NoError(t, os.WriteFile(confPath, []byte("ipaddr: 192.168.0.1\nnetmask: 255.255.255.0\n"), 0o644))

	origIn, origOut, origConf := inputPath, outputPath, inputConfPath
	defer func() { inputPath, outputPath, inputConfPath = origIn, origOut, origConf }()
	inputPath, outputPath, inputConfPath = nodesPath, "-", confPath

	var runErr error
	stdout, stderr := captureStd(t, func() {
		runErr = UpgradeNodesConf(nil, nil)
	})
	require.NoError(t, runErr)

	assert.Contains(t, stdout, "nodes:", "the upgraded nodes.conf goes to stdout")
	assert.NotContains(t, stdout, "Replacing ipxe template", "log messages must not be mixed into stdout")
	assert.Contains(t, stderr, "Replacing ipxe template", "log messages go to stderr")
}
