package overlay

import (
	"bytes"
	"encoding/gob"
	"os"
	"strconv"
	"time"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/kernel"
	"github.com/warewulf/warewulf/internal/pkg/node"
)

/*
struct which contains the variables to which are available in
the templates.
*/
type TemplateStruct struct {
	Id       string
	Hostname string
	// BuildHost is the host name of the Warewulf server, whether the
	// overlay is being built for the server itself or for a node.
	BuildHost string
	// HostOverlay is true when this overlay is being built for the
	// Warewulf server itself rather than for a node. Templates shared
	// between the two (such as the hosts overlay) branch on it.
	HostOverlay   bool
	BuildTime     string
	BuildTimeUnix string
	BuildSource   string
	Overlay       string
	Config        *warewulfconf.WarewulfYaml
	AllNodes      []node.Node
	node.Node
	// backward compatiblity
	Container     string
	ContainerName string
	ThisNode      *node.Node
}

/*
Initialize an TemplateStruct with the given node.NodeInfo
*/
func InitStruct(overlayName string, nodeData node.Node, allNodes []node.Node) (TemplateStruct, error) {
	var tstruct TemplateStruct
	tstruct.Overlay = overlayName
	hostname, _ := os.Hostname()
	tstruct.BuildHost = hostname
	tstruct.Config = warewulfconf.ForOverlays(warewulfconf.Get())
	tstruct.ThisNode = &nodeData
	tstruct.ThisNode.Expand()
	if tstruct.ThisNode.Kernel.Version == "" {
		if kernel_ := kernel.FromNode(tstruct.ThisNode); kernel_ != nil {
			tstruct.ThisNode.Kernel.Version = kernel_.Version()
		}
	}
	// init some convenience vars
	tstruct.Id = nodeData.Id()
	tstruct.Hostname = nodeData.Id()
	tstruct.Container = nodeData.ImageName
	tstruct.ContainerName = nodeData.ImageName
	// Backwards compatibility for templates using "Keys"
	tstruct.AllNodes = allNodes
	for i := range tstruct.AllNodes {
		tstruct.AllNodes[i].Expand()
	}
	dt := time.Now()
	tstruct.BuildTime = dt.Format("01-02-2006 15:04:05 MST")
	tstruct.BuildTimeUnix = strconv.FormatInt(dt.Unix(), 10)
	// tstruct.Node.Tags = map[string]string{}
	var buf bytes.Buffer
	enc := gob.NewEncoder(&buf)
	dec := gob.NewDecoder(&buf)
	if err := enc.Encode(nodeData); err != nil {
		return tstruct, err
	}
	if err := dec.Decode(&tstruct); err != nil {
		return tstruct, err
	}
	return tstruct, nil
}
