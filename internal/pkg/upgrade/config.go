package upgrade

import (
	"net"
	"reflect"
	"slices"
	"strconv"

	"go.yaml.in/yaml/v4"

	"github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// legacyHostOverlay is the name of the monolithic host overlay that
// Warewulf shipped before it was split into one overlay per service.
const legacyHostOverlay = "host"

func ParseConfig(data []byte) (warewulfYaml *WarewulfYaml, err error) {
	warewulfYaml = new(WarewulfYaml)
	doc, err := util.ParseYamlDocument(data)
	if err != nil {
		return warewulfYaml, err
	}
	if doc != nil {
		if len(doc.Content) > 0 {
			if err = doc.Decode(warewulfYaml); err != nil {
				return warewulfYaml, err
			}
		}
		warewulfYaml.doc = doc
	}
	return warewulfYaml, nil
}

type WarewulfYaml struct {
	WWInternal      string        `yaml:"WW_INTERNAL"`
	Comment         string        `yaml:"comment"`
	Ipaddr          string        `yaml:"ipaddr"`
	Ipaddr6         string        `yaml:"ipaddr6"`
	Netmask         string        `yaml:"netmask"`
	Network         string        `yaml:"network"`
	Ipv6net         string        `yaml:"ipv6net"`
	PrefixLen6      string        `yaml:"prefixlen6"`
	Fqdn            string        `yaml:"fqdn"`
	Warewulf        *WarewulfConf `yaml:"warewulf"`
	API             *APIConf      `yaml:"api"`
	DHCP            *DHCPConf     `yaml:"dhcp"`
	TFTP            *TFTPConf     `yaml:"tftp"`
	NFS             *NFSConf      `yaml:"nfs"`
	SSH             *SSHConf      `yaml:"ssh"`
	Hostfile        *HostfileConf `yaml:"hostfile"`
	MountsImage     []*MountEntry `yaml:"image mounts"`
	MountsContainer []*MountEntry `yaml:"container mounts"`
	Paths           *BuildConfig  `yaml:"paths"`
	WWClient        *WWClientConf `yaml:"wwclient"`

	// doc is the legacy document, whose comments the upgraded
	// warewulf.conf keeps.
	doc *yaml.Node
}

// Upgrade converts a legacy warewulf.conf to the current format.
//
// retainLegacyHostOverlay records that a `host` overlay still exists on
// disk. Warewulf no longer applies it implicitly, so it is appended to
// each service's overlay list -- last, as it was previously applied --
// to preserve the site's existing behavior. The caller is expected to
// tell the administrator to migrate those files into the per-service
// host overlays and remove the entries.
func (legacy *WarewulfYaml) Upgrade(retainLegacyHostOverlay bool) (upgraded *config.WarewulfYaml) {
	upgraded = new(config.WarewulfYaml)
	if legacy.WWInternal != "" {
		logIgnore("WW_INTERNAL", legacy.WWInternal, "obsolete")
	}
	upgraded.Comment = legacy.Comment
	upgraded.Ipaddr = legacy.Ipaddr
	upgraded.Ipaddr6 = legacy.Ipaddr6
	upgraded.Netmask = legacy.Netmask
	upgraded.Network = legacy.Network
	upgraded.PrefixLen6 = legacy.PrefixLen6
	if legacy.Ipv6net != "" {
		if ip, ipnet, err := net.ParseCIDR(legacy.Ipv6net); err == nil {
			if upgraded.Ipaddr6 == "" {
				upgraded.Ipaddr6 = ip.String()
			}
			if upgraded.PrefixLen6 == "" {
				prefixLen, _ := ipnet.Mask.Size()
				upgraded.PrefixLen6 = strconv.Itoa(prefixLen)
			}
		} else {
			logIgnore("Ipv6net", legacy.Ipv6net, "unparsable")
		}
	}
	upgraded.Fqdn = legacy.Fqdn
	if legacy.Warewulf != nil {
		upgraded.Warewulf = legacy.Warewulf.Upgrade()
	}
	if legacy.API != nil {
		upgraded.API = legacy.API.Upgrade()
	}
	// Service sections are upgraded even when absent from a non-empty
	// legacy config, which relied on their defaults, so that their host
	// overlays are configured after upgrade.
	nonEmpty := !reflect.ValueOf(*legacy).IsZero()
	if legacy.DHCP != nil || nonEmpty {
		upgraded.DHCP = legacy.DHCP.Upgrade()
	}
	if legacy.TFTP != nil || nonEmpty {
		upgraded.TFTP = legacy.TFTP.Upgrade()
	}
	if legacy.NFS != nil || nonEmpty {
		upgraded.NFS = legacy.NFS.Upgrade()
	}
	if legacy.SSH != nil || nonEmpty {
		upgraded.SSH = legacy.SSH.Upgrade()
	}
	if legacy.Hostfile != nil || nonEmpty {
		upgraded.Hostfile = legacy.Hostfile.Upgrade()
	}
	if retainLegacyHostOverlay {
		if upgraded.DHCP != nil {
			appendLegacyHostOverlay(&upgraded.DHCP.Overlays)
		}
		if upgraded.TFTP != nil {
			appendLegacyHostOverlay(&upgraded.TFTP.Overlays)
		}
		if upgraded.NFS != nil {
			appendLegacyHostOverlay(&upgraded.NFS.Overlays)
		}
		if upgraded.SSH != nil {
			appendLegacyHostOverlay(&upgraded.SSH.Overlays)
		}
		if upgraded.Hostfile != nil {
			appendLegacyHostOverlay(&upgraded.Hostfile.Overlays)
		}
	}
	upgraded.MountsImage = make([]*config.MountEntry, 0)
	for _, mount := range legacy.MountsImage {
		upgraded.MountsImage = append(upgraded.MountsImage, mount.Upgrade())
	}
	if len(upgraded.MountsImage) == 0 {
		for _, mount := range legacy.MountsContainer {
			upgraded.MountsImage = append(upgraded.MountsImage, mount.Upgrade())
		}
	}
	if legacy.Paths != nil {
		upgraded.Paths = legacy.Paths.Upgrade()
	}
	if legacy.WWClient != nil {
		upgraded.WWClient = legacy.WWClient.Upgrade()
	}
	if legacy.Warewulf != nil && legacy.Warewulf.DataStore != "" {
		if upgraded.Paths == nil {
			upgraded.Paths = new(config.BuildConfig)
		}
		if upgraded.Paths.Datadir == "" {
			upgraded.Paths.Datadir = legacy.Warewulf.DataStore
		}
	}
	if legacy.doc != nil {
		upgraded.SetCommentSource(legacy.doc)
	}
	return upgraded
}

// appendLegacyHostOverlay adds the legacy `host` overlay to the end of a
// service's overlay list, where it takes precedence over the per-service
// overlays, as it did when it was applied implicitly.
func appendLegacyHostOverlay(overlays *config.OverlayList) {
	if slices.Contains(*overlays, legacyHostOverlay) {
		return
	}
	*overlays = append(*overlays, legacyHostOverlay)
}

// logUnrecognizedService warns that no host overlays could be recommended
// for a service because its systemd name is not recognized.
func logUnrecognizedService(service, systemdName string) {
	wwlog.Warn("Unrecognized %s systemd name %q: no host overlays recommended;"+
		" set `%s:overlays` in warewulf.conf.", service, systemdName, service)
}

type WarewulfConf struct {
	Port              int                  `yaml:"port"`
	TLSPort           int                  `yaml:"tls port"`
	Secure            *config.SecureRoutes `yaml:"secure"`
	SecureFiles       *bool                `yaml:"secure files"`
	TLSEnabled        *bool                `yaml:"tls"`
	UpdateInterval    int                  `yaml:"update interval"`
	AutobuildOverlays *bool                `yaml:"autobuild overlays"`
	EnableHostOverlay *bool                `yaml:"host overlay"`
	Syslog            *bool                `yaml:"syslog"`
	DataStore         string               `yaml:"datastore"`
	GrubBoot          *bool                `yaml:"grubboot"`
	HTTPBoot          string               `yaml:"http boot"`
	SystemdName       string               `yaml:"systemd name"`
}

func (legacy *WarewulfConf) Upgrade() (upgraded *config.WarewulfConf) {
	upgraded = new(config.WarewulfConf)
	upgraded.Port = legacy.Port
	upgraded.TLSPort = legacy.TLSPort
	// The deprecated `secure files` setting is folded into `secure`.
	upgraded.SecureP = legacy.Secure
	if legacy.SecureFiles != nil {
		upgraded.SecureP = legacy.Secure.With(config.SecureRouteFiles, *legacy.SecureFiles)
	}
	upgraded.TLSEnabledP = legacy.TLSEnabled
	upgraded.UpdateInterval = legacy.UpdateInterval
	upgraded.AutobuildOverlaysP = legacy.AutobuildOverlays
	upgraded.EnableHostOverlayP = legacy.EnableHostOverlay
	if legacy.Syslog != nil {
		wwlog.Warn("syslog configuration ignored: all logs now go to stdout/stderr")
	}
	upgraded.GrubBootP = legacy.GrubBoot
	upgraded.HTTPBootP = legacy.HTTPBoot
	upgraded.SystemdName = legacy.SystemdName
	return upgraded
}

type APIConf struct {
	Enabled     *bool          `yaml:"enabled"`
	TLSEnabled  *bool          `yaml:"tls"`
	AllowedNets []config.IPNet `yaml:"allowed subnets"`
}

func (legacy *APIConf) Upgrade() (upgraded *config.APIConf) {
	upgraded = new(config.APIConf)
	upgraded.EnabledP = legacy.Enabled
	upgraded.TLSEnabledP = legacy.TLSEnabled
	upgraded.AllowedNets = append([]config.IPNet{}, legacy.AllowedNets...)
	return upgraded
}

type DHCPConf struct {
	Enabled     *bool              `yaml:"enabled"`
	Template    string             `yaml:"template"`
	RA          string             `yaml:"ra"`
	RangeStart  string             `yaml:"range start"`
	RangeEnd    string             `yaml:"range end"`
	Range6Start string             `yaml:"range6 start"`
	Range6End   string             `yaml:"range6 end"`
	SystemdName string             `yaml:"systemd name"`
	Overlays    config.OverlayList `yaml:"overlays"`
}

func (legacy *DHCPConf) Upgrade() (upgraded *config.DHCPConf) {
	if legacy == nil {
		legacy = new(DHCPConf)
	}
	upgraded = new(config.DHCPConf)
	upgraded.EnabledP = legacy.Enabled
	upgraded.Template = legacy.Template
	upgraded.RA = legacy.RA
	upgraded.RangeStart = legacy.RangeStart
	upgraded.RangeEnd = legacy.RangeEnd
	upgraded.Range6Start = legacy.Range6Start
	upgraded.Range6End = legacy.Range6End
	upgraded.SystemdName = legacy.SystemdName
	upgraded.Overlays = legacy.Overlays
	if len(upgraded.Overlays) == 0 {
		switch legacy.SystemdName {
		case "", "dhcpd", "isc-dhcp-server":
			upgraded.Overlays = config.OverlayList{"dhcpd"}
		case "dnsmasq":
			upgraded.Overlays = config.OverlayList{"dnsmasq"}
		default:
			logUnrecognizedService("dhcp", legacy.SystemdName)
		}
	}
	return upgraded
}

type TFTPConf struct {
	Enabled      *bool              `yaml:"enabled"`
	TftpRoot     string             `yaml:"tftproot"`
	SystemdName  string             `yaml:"systemd name"`
	IpxeBinaries map[string]string  `yaml:"ipxe"`
	Overlays     config.OverlayList `yaml:"overlays"`
}

func (legacy *TFTPConf) Upgrade() (upgraded *config.TFTPConf) {
	if legacy == nil {
		legacy = new(TFTPConf)
	}
	upgraded = new(config.TFTPConf)
	upgraded.EnabledP = legacy.Enabled
	upgraded.TftpRoot = legacy.TftpRoot
	upgraded.SystemdName = legacy.SystemdName
	upgraded.IpxeBinaries = make(map[string]string)
	for name, binary := range legacy.IpxeBinaries {
		upgraded.IpxeBinaries[name] = binary
	}
	upgraded.Overlays = legacy.Overlays
	if len(upgraded.Overlays) == 0 {
		switch legacy.SystemdName {
		case "", "tftp", "tftpd", "tftpd-hpa":
			upgraded.Overlays = config.OverlayList{"tftproot"}
		case "dnsmasq":
			upgraded.Overlays = config.OverlayList{"dnsmasq", "tftproot"}
		default:
			logUnrecognizedService("tftp", legacy.SystemdName)
		}
	}
	return upgraded
}

type NFSConf struct {
	Enabled         *bool              `yaml:"enabled"`
	Exports         []string           `yaml:"exports"`
	ExportsExtended []*NFSExportConf   `yaml:"export paths"`
	SystemdName     string             `yaml:"systemd name"`
	Overlays        config.OverlayList `yaml:"overlays"`
}

func (legacy *NFSConf) Upgrade() (upgraded *config.NFSConf) {
	if legacy == nil {
		legacy = new(NFSConf)
	}
	upgraded = new(config.NFSConf)
	upgraded.EnabledP = legacy.Enabled
	upgraded.ExportsExtended = make([]*config.NFSExportConf, 0)
	for _, export := range legacy.Exports {
		extendedExport := new(config.NFSExportConf)
		extendedExport.Path = export
		upgraded.ExportsExtended = append(upgraded.ExportsExtended, extendedExport)
	}
	for _, export := range legacy.ExportsExtended {
		upgraded.ExportsExtended = append(upgraded.ExportsExtended, export.Upgrade())
	}
	upgraded.SystemdName = legacy.SystemdName
	upgraded.Overlays = legacy.Overlays
	if len(upgraded.Overlays) == 0 {
		switch legacy.SystemdName {
		case "", "nfs-server", "nfsd", "nfs-kernel-server":
			upgraded.Overlays = config.OverlayList{"nfsd"}
		default:
			logUnrecognizedService("nfs", legacy.SystemdName)
		}
	}
	return upgraded
}

type NFSExportConf struct {
	Path          string `yaml:"path"`
	ExportOptions string `yaml:"export options"`
	MountOptions  string `yaml:"mount options"`
	Mount         *bool  `yaml:"mount"`
}

func (legacy *NFSExportConf) Upgrade() (upgraded *config.NFSExportConf) {
	upgraded = new(config.NFSExportConf)
	upgraded.Path = legacy.Path
	upgraded.ExportOptions = legacy.ExportOptions
	if legacy.Mount != nil && *(legacy.Mount) {
		wwlog.Warn("Legacy mount configured for NFS export %s: use `wwctl upgrade nodes --with-warewulfconf=<original file>` to port to nodes.conf", legacy.Path)
	}
	return upgraded
}

type SSHConf struct {
	KeyTypes []string           `yaml:"key types"`
	Overlays config.OverlayList `yaml:"overlays"`
}

func (legacy *SSHConf) Upgrade() (upgraded *config.SSHConf) {
	upgraded = new(config.SSHConf)
	if legacy != nil {
		upgraded.KeyTypes = append([]string{}, legacy.KeyTypes...)
		upgraded.Overlays = legacy.Overlays
	}
	if len(upgraded.Overlays) == 0 {
		upgraded.Overlays = config.OverlayList{"ssh.wwctl"}
	}
	return upgraded
}

type HostfileConf struct {
	Overlays config.OverlayList `yaml:"overlays"`
}

func (legacy *HostfileConf) Upgrade() (upgraded *config.HostfileConf) {
	upgraded = new(config.HostfileConf)
	if legacy != nil {
		upgraded.Overlays = legacy.Overlays
	}
	if len(upgraded.Overlays) == 0 {
		upgraded.Overlays = config.OverlayList{"hosts"}
	}
	return upgraded
}

type MountEntry struct {
	Source   string `yaml:"source"`
	Dest     string `yaml:"dest"`
	ReadOnly *bool  `yaml:"readonly"`
	Options  string `yaml:"options"`
	Copy     *bool  `yaml:"copy"`
}

func (legacy *MountEntry) Upgrade() (upgraded *config.MountEntry) {
	upgraded = new(config.MountEntry)
	upgraded.Source = legacy.Source
	upgraded.Dest = legacy.Dest
	upgraded.ReadOnlyP = legacy.ReadOnly
	upgraded.Options = legacy.Options
	upgraded.CopyP = legacy.Copy
	return upgraded
}

type BuildConfig struct {
	Bindir         string
	Sysconfdir     string
	Localstatedir  string
	Cachedir       string
	Ipxesource     string
	Srvdir         string
	Firewallddir   string
	Systemddir     string
	Datadir        string
	WWOverlaydir   string
	WWChrootdir    string
	WWProvisiondir string
	WWClientdir    string
}

func (legacy *BuildConfig) Upgrade() (upgraded *config.BuildConfig) {
	upgraded = new(config.BuildConfig)
	upgraded.Bindir = legacy.Bindir
	upgraded.Sysconfdir = legacy.Sysconfdir
	upgraded.Localstatedir = legacy.Localstatedir
	upgraded.Cachedir = legacy.Cachedir
	upgraded.Ipxesource = legacy.Ipxesource
	upgraded.Srvdir = legacy.Srvdir
	upgraded.Firewallddir = legacy.Firewallddir
	upgraded.Datadir = legacy.Datadir
	upgraded.WWOverlaydir = legacy.WWOverlaydir
	upgraded.WWChrootdir = legacy.WWChrootdir
	upgraded.WWProvisiondir = legacy.WWProvisiondir
	upgraded.WWClientdir = legacy.WWClientdir
	return upgraded
}

type WWClientConf struct {
	Port uint16 `yaml:"port"`
}

func (legacy *WWClientConf) Upgrade() (upgraded *config.WWClientConf) {
	upgraded = new(config.WWClientConf)
	upgraded.Port = legacy.Port
	return upgraded
}
