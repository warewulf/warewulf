package warewulfd

import (
	"errors"
	"os"
	"path"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/overlay"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

var getOverlayFileTests = []struct {
	description string
	node        string
	context     string
	result      string
}{
	{
		description: "empty inputs produces no result",
		node:        "",
		context:     "",
		result:      "",
	},
	{
		description: "a node with no context produces no result",
		node:        "node1",
		context:     "",
		result:      "",
	},
	{
		description: "system overlay for a node points to the node's system overlay image",
		node:        "node1",
		context:     "system",
		result:      "node1/__SYSTEM__.img",
	},
	{
		description: "runtime overlay for a node points to the node's runtime overlay image",
		node:        "node1",
		context:     "runtime",
		result:      "node1/__RUNTIME__.img",
	},
}

func Test_getOverlayFile(t *testing.T) {
	env := testenv.New(t)
	env.WriteFile("etc/warewulf/nodes.conf", `
nodes:
  node1: {} `)
	conf := warewulfconf.Get()
	assert.NoError(t, os.MkdirAll(path.Join(conf.Paths.WWOverlaydir, "o1"), 0700))
	assert.NoError(t, os.WriteFile(path.Join(conf.Paths.WWOverlaydir, "o1", "test_file_o1"), []byte("test file"), 0600))
	assert.NoError(t, os.MkdirAll(path.Join(conf.Paths.WWOverlaydir, "o2"), 0700))
	nodeDB, err := node.New()
	assert.NoError(t, err)
	for _, tt := range getOverlayFileTests {
		t.Run(tt.description, func(t *testing.T) {
			nodeInfo, err := nodeDB.GetNode("node1")
			assert.NoError(t, err)
			result, err := getOverlayFile(nodeInfo, tt.context, false)
			assert.NoError(t, err)
			if tt.result != "" {
				tt.result = path.Join(conf.Paths.OverlayProvisiondir(), tt.result)
			}
			assert.Equal(t, tt.result, result)
		})
	}
}

func Test_getOverlayFile_ConcurrentAutobuild(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	env.WriteFile("etc/warewulf/nodes.conf", `
nodes:
  node1: {}`)
	nodeDB, err := node.New()
	assert.NoError(t, err)
	n, err := nodeDB.GetNode("node1")
	assert.NoError(t, err)

	var builds atomic.Int32
	prevBuild := buildNodeOverlays
	buildNodeOverlays = func(n node.Node, _ []node.Node) error {
		builds.Add(1)
		time.Sleep(50 * time.Millisecond)
		for _, context := range []string{"system", "runtime"} {
			image := overlay.Image(n.Id(), context, nil)
			if err := os.MkdirAll(path.Dir(image), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(image, []byte(context), 0o644); err != nil {
				return err
			}
		}
		return nil
	}
	defer func() { buildNodeOverlays = prevBuild }()

	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			result, err := getOverlayFile(n, "system", true)
			assert.NoError(t, err)
			data, err := os.ReadFile(result)
			assert.NoError(t, err)
			assert.Equal(t, "system", string(data))
		})
	}
	wg.Wait()
	assert.Equal(t, int32(1), builds.Load(), "concurrent requests must start one build")
}

func Test_getOverlayFile_BuildError(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	env.WriteFile("etc/warewulf/nodes.conf", `
nodes:
  node1: {}`)
	nodeDB, err := node.New()
	assert.NoError(t, err)
	n, err := nodeDB.GetNode("node1")
	assert.NoError(t, err)

	buildErr := errors.New("build failed")
	prevBuild := buildNodeOverlays
	buildNodeOverlays = func(node.Node, []node.Node) error { return buildErr }
	defer func() { buildNodeOverlays = prevBuild }()

	t.Run("no previous build", func(t *testing.T) {
		result, err := getOverlayFile(n, "system", true)
		assert.ErrorIs(t, err, buildErr)
		assert.Equal(t, "", result)
	})

	t.Run("stale previous build", func(t *testing.T) {
		image := overlay.Image(n.Id(), "system", nil)
		assert.NoError(t, os.MkdirAll(path.Dir(image), 0o755))
		assert.NoError(t, os.WriteFile(image, []byte("previous"), 0o644))
		old := time.Now().Add(-time.Hour)
		assert.NoError(t, os.Chtimes(image, old, old))

		result, err := getOverlayFile(n, "system", true)
		assert.NoError(t, err)
		assert.Equal(t, image, result)
	})
}
