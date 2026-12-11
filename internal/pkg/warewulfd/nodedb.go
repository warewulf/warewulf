package warewulfd

import (
	"fmt"
	"sync"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/hostlist"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/overlay"
	"github.com/warewulf/warewulf/internal/pkg/tpm"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

type nodeDB struct {
	lock     sync.RWMutex
	NodeInfo map[string]string
	yml      node.NodesYaml
}

var (
	db nodeDB
)

func LoadNodeDB() error {

	db.lock.Lock()
	defer db.lock.Unlock()
	return loadNodeDB()
}

// loadNodeDB reads nodes.conf into db. The caller must hold db.lock for
// writing. db is left unchanged if nodes.conf cannot be read.
func loadNodeDB() (err error) {
	TmpMap := make(map[string]string)

	yml, err := node.New()
	if err != nil {
		return
	}

	nodes, err := yml.FindAllNodes()
	if err != nil {
		return err
	}

	var tpmNodes []string
	for _, n := range nodes {
		if n.Tpm() {
			tpmNodes = append(tpmNodes, n.Id())
		}
		if n.Discoverable.Bool() {
			continue
		}
		for _, netdev := range n.NetDevs {
			TmpMap[netdev.Hwaddr()] = n.Id()
		}
	}

	db.yml = yml
	db.NodeInfo = TmpMap
	if len(tpmNodes) > 0 {
		for _, problem := range tpm.ServerProblems(warewulfconf.Get()) {
			if problem.Fatal {
				wwlog.Error("%s: %s", problem.Message, hostlist.Compress(tpmNodes))
			} else {
				wwlog.Warn("%s: %s", problem.Message, hostlist.Compress(tpmNodes))
			}
		}
	}
	return nil
}

// GetNode looks up a configured node by hardware address. It returns an error
// if no node is configured for the given hwaddr.
func GetNode(hwaddr string) (node.Node, error) {
	db.lock.RLock()
	defer db.lock.RUnlock()

	nId, ok := db.NodeInfo[hwaddr]
	if !ok {
		return node.Node{}, fmt.Errorf("no node configured for hwaddr %s", hwaddr)
	}
	return db.yml.GetNode(nId)
}

// GetOrDiscoverNode looks up a configured node by hardware address. If no
// node is configured for hwaddr, it claims the first discoverable node that a
// request presenting assetkey may claim, records hwaddr on it, and persists
// nodes.conf.
func GetOrDiscoverNode(hwaddr string, assetkey string, autobuildOverlays bool) (node.Node, error) {
	if n, found, claimable, err := lookupNode(hwaddr, assetkey); found || !claimable {
		return n, err
	}

	// Discovery reads, modifies, and writes nodes.conf, then reloads it. Hold
	// the write lock for all of it so that concurrent requests cannot claim the
	// same node, modify the database while it is being read, or write back a
	// stale copy of it.
	db.lock.Lock()
	defer db.lock.Unlock()

	// Start from nodes.conf as it is now, not as it was last loaded.
	if err := loadNodeDB(); err != nil {
		return node.EmptyNode(), fmt.Errorf("%s (failed to reload configuration) %w", hwaddr, err)
	}
	// Another request may have claimed a node for this hwaddr while this one
	// waited for the lock.
	if nId, ok := db.NodeInfo[hwaddr]; ok {
		return db.yml.GetNode(nId)
	}

	// Discovery records hwaddr in nodes.conf, from where it is rendered into
	// host configuration such as dhcpd.conf. lookupNode has already rejected
	// an invalid hwaddr.
	mac, err := node.ParseHardwareAddr(hwaddr)
	if err != nil || len(mac) == 0 {
		return node.EmptyNode(), node.ErrNoUnconfigured
	}

	nodeFound, netdev, err := db.yml.FindDiscoverableNode(assetkey)
	if err != nil {
		// NOTE: this is taken as there is no discoverable node, so return the
		// empty one
		return nodeFound, err
	}
	// update node
	wwlog.Debug("discovered node: %s netdev: %s", nodeFound.Id(), netdev)
	nodeChanges, _ := db.yml.GetNodeOnly(nodeFound.Id()) // ignore error as nodeId is in db
	if _, ok := nodeChanges.NetDevs[netdev]; !ok {
		nodeChanges.NetDevs = make(map[string]*node.NetDev)
		nodeChanges.NetDevs[netdev] = new(node.NetDev)
	}
	wwlog.Debug("node: %v", nodeChanges)
	nodeChanges.NetDevs[netdev].HwaddrP = mac
	nodeChanges.Discoverable = "UNDEF"
	err = db.yml.SetNode(nodeFound.Id(), nodeChanges)
	if err != nil {
		return nodeFound, err
	}
	err = db.yml.Persist()
	if err != nil {
		return nodeFound, fmt.Errorf("%s (failed to persist node configuration) %w", hwaddr, err)
	}
	err = loadNodeDB()
	if err != nil {
		return nodeFound, fmt.Errorf("%s (failed to reload configuration) %w", hwaddr, err)
	}
	if autobuildOverlays {
		if err := overlay.RemoveImage(nodeFound.Id(), "system", []string{}); err != nil {
			wwlog.Warn("Failed to clear system overlay image: %s: %s", nodeFound.Id(), err)
		}
		if err := overlay.RemoveImage(nodeFound.Id(), "runtime", []string{}); err != nil {
			wwlog.Warn("Failed to clear runtime overlay image: %s: %s", nodeFound.Id(), err)
		}
	}

	wwlog.Serv("%s (node %s automatically configured)", hwaddr, nodeFound.Id())

	// return the discovered node
	return db.yml.GetNode(nodeFound.Id())
}

// lookupNode looks up hwaddr under the read lock. found reports whether a
// node is configured for hwaddr. When it is not, claimable reports whether
// discovery could claim a node for it: hwaddr is a valid hardware address and
// a discoverable node exists that a request presenting assetkey may claim.
func lookupNode(hwaddr string, assetkey string) (n node.Node, found bool, claimable bool, err error) {
	db.lock.RLock()
	defer db.lock.RUnlock()

	if nId, ok := db.NodeInfo[hwaddr]; ok {
		n, err = db.yml.GetNode(nId)
		return n, true, false, err
	}

	wwlog.Warn("node not configured: %s", hwaddr)

	// Discovery records hwaddr in nodes.conf, from where it is rendered into
	// host configuration such as dhcpd.conf.
	if mac, err := node.ParseHardwareAddr(hwaddr); err != nil || len(mac) == 0 {
		wwlog.Warn("not discovering a node for invalid hardware address %q", hwaddr)
		return node.EmptyNode(), false, false, node.ErrNoUnconfigured
	}

	if _, _, err := db.yml.FindDiscoverableNode(assetkey); err != nil {
		return node.EmptyNode(), false, false, node.ErrNoUnconfigured
	}
	return node.EmptyNode(), false, true, nil
}

func Reload() {
	if err := LoadNodeDB(); err != nil {
		wwlog.Error("Could not load node DB: %s", err)
	}

	if err := LoadNodeStatus(); err != nil {
		wwlog.Error("Could not prepopulate node status DB: %s", err)
	}
}
