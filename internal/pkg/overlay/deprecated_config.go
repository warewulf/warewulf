package overlay

import (
	"sync"

	"github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// These aliases are methods so site overlays can use their original names,
// including when the template root is passed by value.
var deprecatedConfigFields = map[string]string{
	"Ipaddr":       "Ipaddr",
	"IpCIDR":       "IpCIDR",
	"Netmask":      "Netmask",
	"Network":      "Network",
	"NetworkCIDR":  "NetworkCIDR",
	"Interface":    "Interface",
	"Ipaddr6":      "Ipaddr6",
	"PrefixLen6":   "PrefixLen6",
	"Interface6":   "Interface6",
	"IpCIDR6":      "IpCIDR6",
	"Network6":     "Network6",
	"NetworkCIDR6": "NetworkCIDR6",
	"Ipv6":         "Ipv6",
	"Dhcp":         "DHCP",
	"Nfs":          "NFS",
	"Ssh":          "SSH",
	"Tftp":         "TFTP",
	"Paths":        "Paths",
	"Warewulf":     "Warewulf",
}

var warnedConfigFields sync.Map

func (t TemplateStruct) deprecatedConfig(field string) *config.WarewulfYaml {
	if _, warned := warnedConfigFields.LoadOrStore(field, true); !warned {
		source := t.BuildSource
		if source == "" {
			source = t.Overlay
		}
		wwlog.Warn("template %q uses deprecated .%s (use .Config.%s)", source, field, deprecatedConfigFields[field])
	}
	if t.Config == nil {
		// An uninitialized TemplateStruct used to have zero-valued fields.
		return &config.WarewulfYaml{}
	}
	return t.Config
}

func (t TemplateStruct) Ipaddr() string {
	return t.deprecatedConfig("Ipaddr").Ipaddr
}

func (t TemplateStruct) IpCIDR() string {
	return t.deprecatedConfig("IpCIDR").IpCIDR()
}

func (t TemplateStruct) Netmask() string {
	return t.deprecatedConfig("Netmask").Netmask
}

func (t TemplateStruct) Network() string {
	return t.deprecatedConfig("Network").Network
}

func (t TemplateStruct) NetworkCIDR() string {
	return t.deprecatedConfig("NetworkCIDR").NetworkCIDR()
}

func (t TemplateStruct) Interface() string {
	return t.deprecatedConfig("Interface").Interface
}

func (t TemplateStruct) Ipaddr6() string {
	return t.deprecatedConfig("Ipaddr6").Ipaddr6
}

func (t TemplateStruct) PrefixLen6() string {
	return t.deprecatedConfig("PrefixLen6").PrefixLen6
}

func (t TemplateStruct) Interface6() string {
	return t.deprecatedConfig("Interface6").Interface6
}

func (t TemplateStruct) IpCIDR6() string {
	return t.deprecatedConfig("IpCIDR6").IpCIDR6()
}

func (t TemplateStruct) Network6() string {
	return t.deprecatedConfig("Network6").Network6()
}

func (t TemplateStruct) NetworkCIDR6() string {
	return t.deprecatedConfig("NetworkCIDR6").NetworkCIDR6()
}

func (t TemplateStruct) Ipv6() bool {
	return t.deprecatedConfig("Ipv6").Ipv6()
}

// Legacy section variables were struct values, including in a zero-valued
// TemplateStruct; native warewulf.conf sections are pointers.
func sectionValue[T any](section *T) (value T) {
	if section != nil {
		return *section
	}
	return value
}

func (t TemplateStruct) Dhcp() config.DHCPConf {
	return sectionValue(t.deprecatedConfig("Dhcp").DHCP)
}

func (t TemplateStruct) Nfs() config.NFSConf {
	return sectionValue(t.deprecatedConfig("Nfs").NFS)
}

func (t TemplateStruct) Ssh() config.SSHConf {
	return sectionValue(t.deprecatedConfig("Ssh").SSH)
}

func (t TemplateStruct) Tftp() config.TFTPConf {
	return sectionValue(t.deprecatedConfig("Tftp").TFTP)
}

func (t TemplateStruct) Paths() config.BuildConfig {
	return sectionValue(t.deprecatedConfig("Paths").Paths)
}

func (t TemplateStruct) Warewulf() config.WarewulfConf {
	return sectionValue(t.deprecatedConfig("Warewulf").Warewulf)
}
