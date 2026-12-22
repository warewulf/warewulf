package warewulfd

import (
	"bufio"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/image"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/overlay"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// imageRootFs returns the rootfs directory of the named image, or "" if the
// name is not a valid image name, so that nothing is served from it.
func imageRootFs(name string) string {
	if name == "" || !image.ValidName(name) {
		return ""
	}
	return image.RootFsDir(name)
}

// openInDir opens file, which must be within dir. Opening through an os.Root
// also refuses symlinks that lead outside dir.
func openInDir(dir string, file string) (*os.File, error) {
	if dir == "" {
		return nil, fmt.Errorf("no directory to serve %s from", file)
	}
	rel, err := filepath.Rel(dir, file)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.Open(rel)
}

func sendFile(
	w http.ResponseWriter,
	req *http.Request,
	dir string,
	filename string,
	sendto string) error {

	fd, err := openInDir(dir, filename)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return err
	}
	defer func() { _ = fd.Close() }()

	stat, err := fd.Stat()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return err
	}

	http.ServeContent(
		w,
		req,
		filename,
		stat.ModTime(),
		fd)

	wwlog.Info("send %s -> %s", filename, sendto)
	_ = req.Body.Close()
	return nil
}

// buildNodeOverlays is overlay.BuildNodeOverlays, replaceable in tests.
var buildNodeOverlays = overlay.BuildNodeOverlays

func getOverlayFile(n node.Node, context string, autobuild bool) (string, error) {
	stage_file := overlay.Image(n.Id(), context, nil)
	wwlog.Verbose("stage file: %s", stage_file)
	needsBuild := func() bool {
		if !util.IsFile(stage_file) {
			return true
		}
		return autobuild && util.PathIsNewer(stage_file, config.Get().Paths.NodesConf())
	}
	if !needsBuild() {
		return stage_file, nil
	}

	defer overlay.LockNode(n.Id())()

	// Another build may have finished while this one waited for the lock.
	if !needsBuild() {
		return stage_file, nil
	}
	registry, err := node.New()
	if err == nil {
		var allNodes []node.Node
		allNodes, err = registry.FindAllNodes()
		if err == nil {
			err = buildNodeOverlays(n, allNodes)
		}
	}
	if err != nil {
		// A previously built overlay is still served when a rebuild fails.
		if util.IsFile(stage_file) {
			wwlog.Warn("Failed to rebuild overlay, serving the previous build: %s, %s\n%s", n.Id(), stage_file, err)
			return stage_file, nil
		}
		wwlog.Error("Failed to build overlay: %s, %s\n%s", n.Id(), stage_file, err)
		return "", err
	}
	return stage_file, nil
}

var arpFile string

func init() {
	arpFile = "/proc/net/arp"
}

/*
returns the mac address if it has an entry in the arp cache
*/
func ArpFind(ip string) (mac string) {
	arpCache, err := os.Open(arpFile)
	if err != nil {
		return
	}
	defer func() { _ = arpCache.Close() }()

	scanner := bufio.NewScanner(arpCache)
	scanner.Scan()
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if strings.EqualFold(fields[0], ip) {
			return fields[3]
		}
	}
	return
}
