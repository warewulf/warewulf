package overlay

import (
	"fmt"
	"os"
	"reflect"
	"strconv"
	"time"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/kernel"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/wwenc"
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
	nodeData.Expand()
	if nodeData.Kernel.Version == "" {
		if kernel_ := kernel.FromNode(&nodeData); kernel_ != nil {
			nodeData.Kernel.Version = kernel_.Version()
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
	// The copy is private, so decrypting it cannot reach maps shared with the
	// node store. Both the embedded Node and ThisNode use it, so each node is
	// copied, walked, and password-resolved once per render.
	nodeCopy, err := nodeData.DeepCopy()
	if err != nil {
		return tstruct, fmt.Errorf("copying node %s: %w", nodeData.Id(), err)
	}
	if _, err := decryptNodeValues(nodeCopy); err != nil {
		return tstruct, fmt.Errorf("decrypting values of node %s: %w", nodeData.Id(), err)
	}
	tstruct.Node = *nodeCopy
	tstruct.ThisNode = nodeCopy
	return tstruct, nil
}

var stringType = reflect.TypeOf("")

// decryptNodeValues replaces every ciphertext in the node's tags, resources,
// and IPMI password with its plaintext and reports whether it found one. Tags
// are decrypted at the node/profile, network device, and IPMI level. Resources
// are decrypted with a reflection walk because they hold arbitrary nested
// maps. The node must be a private copy: decrypted values must not reach maps
// shared with the node store. A value that begins with the WWENC prefix is
// always treated as a ciphertext; a truncated or invalid one is an error.
// Passwords are loaded on the first ciphertext, so a node without secrets
// needs no password source.
func decryptNodeValues(n *node.Node) (bool, error) {
	var (
		passwords map[string]string
		loaded    bool
	)
	decrypt := func(s string) (string, bool, error) {
		if !wwenc.HasCiphertextPrefix(s) {
			return s, false, nil
		}
		if err := wwenc.ValidateCiphertext(s); err != nil {
			return "", false, err
		}
		if !loaded {
			var err error
			passwords, err = encryptionPasswords()
			if err != nil {
				return "", false, err
			}
			loaded = true
		}
		plaintext, err := wwenc.Decrypt(s, passwords)
		if err != nil {
			return "", false, err
		}
		return plaintext, true, nil
	}

	decryptTags := func(tags map[string]string) (bool, error) {
		changed := false
		for name, value := range tags {
			plaintext, ok, err := decrypt(value)
			if err != nil {
				return false, err
			}
			if ok {
				tags[name] = plaintext
				changed = true
			}
		}
		return changed, nil
	}

	decrypted, err := decryptTags(n.Tags)
	if err != nil {
		return false, err
	}
	for _, netdev := range n.NetDevs {
		if netdev == nil {
			continue
		}
		changed, err := decryptTags(netdev.Tags)
		if err != nil {
			return false, err
		}
		decrypted = decrypted || changed
	}
	if n.Ipmi != nil {
		changed, err := decryptTags(n.Ipmi.Tags)
		if err != nil {
			return false, err
		}
		decrypted = decrypted || changed
		password, ok, err := decrypt(n.Ipmi.Password)
		if err != nil {
			return false, err
		}
		if ok {
			n.Ipmi.Password = password
			decrypted = true
		}
	}
	found, err := decryptValue(reflect.ValueOf(n).Elem().FieldByName("Resources"), decrypt)
	if err != nil {
		return false, err
	}
	return decrypted || found, nil
}

// decryptValue walks a resource value and reports whether it replaced a
// ciphertext. Map values are not addressable, so they are decrypted into a
// copy and stored back.
func decryptValue(v reflect.Value, decrypt func(string) (string, bool, error)) (bool, error) {
	switch v.Kind() {
	case reflect.String:
		if v.Type() != stringType || !v.CanSet() {
			return false, nil
		}
		plaintext, ok, err := decrypt(v.String())
		if err != nil {
			return false, err
		}
		if ok {
			v.SetString(plaintext)
		}
		return ok, nil
	case reflect.Pointer:
		if !v.IsNil() {
			return decryptValue(v.Elem(), decrypt)
		}
	case reflect.Interface:
		if v.IsNil() || !v.CanSet() {
			return false, nil
		}
		elem := reflect.New(v.Elem().Type()).Elem()
		elem.Set(v.Elem())
		decrypted, err := decryptValue(elem, decrypt)
		if err != nil {
			return false, err
		}
		if decrypted {
			v.Set(elem)
		}
		return decrypted, nil
	case reflect.Struct:
		decrypted := false
		for i := 0; i < v.NumField(); i++ {
			found, err := decryptValue(v.Field(i), decrypt)
			if err != nil {
				return false, err
			}
			decrypted = decrypted || found
		}
		return decrypted, nil
	case reflect.Slice:
		decrypted := false
		for i := 0; i < v.Len(); i++ {
			found, err := decryptValue(v.Index(i), decrypt)
			if err != nil {
				return false, err
			}
			decrypted = decrypted || found
		}
		return decrypted, nil
	case reflect.Map:
		// A map reached through an unexported field is read-only, and
		// SetMapIndex would panic.
		if v.IsNil() || !v.CanSet() {
			return false, nil
		}
		decrypted := false
		iter := v.MapRange()
		for iter.Next() {
			value := reflect.New(iter.Value().Type()).Elem()
			value.Set(iter.Value())
			found, err := decryptValue(value, decrypt)
			if err != nil {
				return false, err
			}
			if found {
				decrypted = true
				v.SetMapIndex(iter.Key(), value)
			}
		}
		return decrypted, nil
	}
	return false, nil
}
