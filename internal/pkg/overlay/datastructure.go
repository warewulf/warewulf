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
	Ipaddr        string
	IpCIDR        string
	Netmask       string
	Network       string
	NetworkCIDR   string
	Interface     string
	Overlay       string
	Ipaddr6       string
	PrefixLen6    string
	Interface6    string
	IpCIDR6       string
	Network6      string
	NetworkCIDR6  string
	Ipv6          bool
	Dhcp          warewulfconf.DHCPConf
	Nfs           warewulfconf.NFSConf
	Ssh           warewulfconf.SSHConf
	Warewulf      warewulfconf.WarewulfConf
	Tftp          warewulfconf.TFTPConf
	Paths         warewulfconf.BuildConfig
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
	controller := warewulfconf.Get()
	tstruct.ThisNode = &nodeData
	tstruct.ThisNode.Expand()
	if tstruct.ThisNode.Kernel.Version == "" {
		if kernel_ := kernel.FromNode(tstruct.ThisNode); kernel_ != nil {
			tstruct.ThisNode.Kernel.Version = kernel_.Version()
		}
	}
	tstruct.Nfs = *controller.NFS
	tstruct.Ssh = *controller.SSH
	tstruct.Dhcp = *controller.DHCP
	tstruct.Tftp = *controller.TFTP
	tstruct.Paths = *controller.Paths
	tstruct.Warewulf = *controller.Warewulf
	tstruct.Ipaddr = controller.Ipaddr
	tstruct.IpCIDR = controller.IpCIDR()
	tstruct.Netmask = controller.Netmask
	tstruct.Network = controller.Network
	tstruct.NetworkCIDR = controller.NetworkCIDR()
	tstruct.Interface = controller.Interface
	tstruct.Ipaddr6 = controller.Ipaddr6
	tstruct.PrefixLen6 = controller.PrefixLen6
	tstruct.Interface6 = controller.Interface6
	tstruct.IpCIDR6 = controller.IpCIDR6()
	tstruct.Network6 = controller.Network6()
	tstruct.NetworkCIDR6 = controller.NetworkCIDR6()
	if controller.Ipaddr6 != "" && controller.PrefixLen6 != "" {
		tstruct.Ipv6 = true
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
