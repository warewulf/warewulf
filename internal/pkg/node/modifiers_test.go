package node

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_PersistToFile(t *testing.T) {
	registry, err := Parse([]byte("nodes:\n  n1: {}\n"))
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "nodes.conf")
	require.NoError(t, os.WriteFile(path, []byte("nodes: {}\n"), 0o640))

	require.NoError(t, registry.PersistToFile(path))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	persisted, err := Parse(data)
	require.NoError(t, err)
	assert.Contains(t, persisted.Nodes, "n1")
}
