// Package config reads, parses, and represents the warewulf.conf
// config file.
//
// warewulf.conf is a yaml-formatted configuration file that includes
// configuration for the Warewulf daemon and commands, as well as the
// DHCP, TFTP and NFS services that Warewulf manages.
package config

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"reflect"
	"strconv"

	"github.com/creasty/defaults"
	"github.com/mohae/deepcopy"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
	"gopkg.in/yaml.v3"
)

var cachedConf WarewulfYaml

// WarewulfYaml is the main Warewulf configuration structure. It stores
// some information about the Warewulf server locally, and has
// [WarewulfConf], [DHCPConf], [TFTPConf], and [NFSConf] sub-sections.
type WarewulfYaml struct {
	Comment     string        `yaml:"comment,omitempty"`
	Ipaddr      string        `yaml:"ipaddr,omitempty"`
	Netmask     string        `yaml:"netmask,omitempty"`
	Network     string        `yaml:"network,omitempty"`
	Interface   string        `yaml:"-"`
	Fqdn        string        `yaml:"fqdn,omitempty"`
	Ipaddr6     string        `yaml:"ipaddr6,omitempty"`
	PrefixLen6  string        `yaml:"prefixlen6,omitempty"`
	Interface6  string        `yaml:"-"`
	Warewulf    *WarewulfConf `yaml:"warewulf,omitempty"`
	API         *APIConf      `yaml:"api,omitempty"`
	DHCP        *DHCPConf     `yaml:"dhcp,omitempty"`
	TFTP        *TFTPConf     `yaml:"tftp,omitempty"`
	NFS         *NFSConf      `yaml:"nfs,omitempty"`
	SSH         *SSHConf      `yaml:"ssh,omitempty"`
	Hostfile    *HostfileConf `yaml:"hostfile,omitempty"`
	MountsImage []*MountEntry `yaml:"image mounts,omitempty" default:"[{\"source\": \"/etc/resolv.conf\", \"dest\": \"/etc/resolv.conf\"}]"`
	Paths       *BuildConfig  `yaml:"paths,omitempty"`
	WWClient    *WWClientConf `yaml:"wwclient,omitempty"`

	warewulfconf string
	autodetected bool
}

// New caches and returns a new [WarewulfYaml] initialized with empty
// values, clearing replacing any previously cached value.
func New() *WarewulfYaml {
	cachedConf = WarewulfYaml{}
	cachedConf.warewulfconf = ""
	cachedConf.Warewulf = new(WarewulfConf)
	cachedConf.DHCP = new(DHCPConf)
	cachedConf.TFTP = new(TFTPConf)
	cachedConf.NFS = new(NFSConf)
	cachedConf.SSH = new(SSHConf)
	cachedConf.Paths = new(BuildConfig)
	cachedConf.API = new(APIConf)
	if err := defaults.Set(&cachedConf); err != nil {
		panic(err)
	}
	return &cachedConf
}

// Get returns a previously cached [WarewulfYaml] if it exists, or returns
// a new WarewulfYaml.
func Get() *WarewulfYaml {
	// NOTE: This function can be called before any log level is set
	//       so using wwlog.Verbose or wwlog.Debug won't work
	if reflect.ValueOf(cachedConf).IsZero() {
		cachedConf = *New()
	}
	return &cachedConf
}

// ForOverlays returns an independent copy of the parsed configuration for a
// template, including settings added to WarewulfYaml in the future. Keep
// controller-only policy, free-form text and mount options out of node files:
// templates can serialize or format the entire snapshot.
func ForOverlays(conf *WarewulfYaml) *WarewulfYaml {
	snapshot := deepcopy.Copy(conf).(*WarewulfYaml)
	snapshot.warewulfconf = ""
	snapshot.autodetected = false
	snapshot.Comment = ""
	if snapshot.API != nil {
		snapshot.API.AllowedNets = nil
	}
	for _, mount := range snapshot.MountsImage {
		if mount != nil {
			mount.Options = ""
		}
	}
	return snapshot
}

// Read populates [WarewulfYaml] with the values from a configuration
// file.
func Read(conf *WarewulfYaml, confFileName string, autodetect bool) error {
	wwlog.Debug("Reading warewulf.conf from: %s", confFileName)
	conf.warewulfconf = confFileName
	if data, err := os.ReadFile(confFileName); err != nil {
		return err
	} else if err := Parse(conf, data, autodetect); err != nil {
		return err
	} else {
		return nil
	}
}

// Parse populates [WarewulfYaml] with the values from a yaml document.
func Parse(conf *WarewulfYaml, data []byte, autodetect bool) error {
	// ipxe binaries are merged not overwritten, store defaults separate
	defIpxe := make(map[string]string)
	for k, v := range conf.TFTP.IpxeBinaries {
		defIpxe[k] = v
		delete(conf.TFTP.IpxeBinaries, k)
	}
	if err := yaml.Unmarshal(data, &conf); err != nil {
		return err
	}
	if len(conf.TFTP.IpxeBinaries) == 0 {
		conf.TFTP.IpxeBinaries = defIpxe
	}

	if ip, network, err := net.ParseCIDR(conf.Ipaddr); err == nil {
		conf.Ipaddr = ip.String()
		if conf.Network == "" {
			conf.Network = network.IP.String()
		}
		if conf.Netmask == "" {
			conf.Netmask = net.IP(network.Mask).String()
		}
	}

	if autodetect {
		if conf.Ipaddr == "" {
			if ip := GetOutboundIP(); ip != nil {
				conf.Ipaddr = ip.String()
				conf.autodetected = true
			}
		}

		if conf.Ipaddr != "" {
			conf.Interface = GetInterfaceForIP(conf.Ipaddr)
		}

		if conf.Netmask == "" {
			if ip := net.ParseIP(conf.Ipaddr); ip != nil {
				if network, err := GetIPNetForIP(ip); err == nil {
					conf.Netmask = net.IP(network.Mask).String()
					conf.autodetected = true
				}
			}
		}

		if conf.Network == "" {
			if ip := net.ParseIP(conf.Ipaddr); ip != nil {
				if mask := net.IPMask(net.ParseIP(conf.Netmask)); mask != nil {
					conf.Network = ip.Mask(mask).String()
					conf.autodetected = true
				}
			}
		}
	}

	if ip := net.ParseIP(conf.Ipaddr6); ip != nil {
		if prefix, err := strconv.Atoi(conf.PrefixLen6); err == nil {
			conf.Ipaddr6 = ip.String()
			conf.PrefixLen6 = strconv.Itoa(prefix)
		}
	}

	if ip, net, err := net.ParseCIDR(conf.Ipaddr6); err == nil {
		conf.Ipaddr6 = ip.String()
		prefixLen6, _ := net.Mask.Size()
		conf.PrefixLen6 = strconv.Itoa(prefixLen6)
	}

	if autodetect && conf.Ipaddr6 != "" {
		conf.Interface6 = GetInterfaceForIP(conf.Ipaddr6)
	}

	return nil
}

// Ipv6 reports whether the server has both an IPv6 address and a prefix.
func (config *WarewulfYaml) Ipv6() bool {
	return config.Ipaddr6 != "" && config.PrefixLen6 != ""
}

func (config *WarewulfYaml) Network6() string {
	cidr := fmt.Sprintf("%s/%s", config.Ipaddr6, config.PrefixLen6)
	_, ipnet, err := net.ParseCIDR(cidr)
	if err != nil {
		return ""
	}
	return ipnet.IP.String()
}

func (config *WarewulfYaml) NetworkCIDR() string {
	if config.Network == "" || config.Netmask == "" {
		return ""
	}
	cidr := net.IPNet{
		IP:   net.ParseIP(config.Network),
		Mask: net.IPMask(net.ParseIP(config.Netmask)),
	}
	if cidr.IP == nil || cidr.Mask == nil {
		return ""
	}
	return cidr.String()
}

func (config *WarewulfYaml) NetworkCIDR6() string {
	cidr := fmt.Sprintf("%s/%s", config.Ipaddr6, config.PrefixLen6)
	_, ipnet, err := net.ParseCIDR(cidr)
	if err != nil {
		return ""
	}
	return ipnet.String()
}

func (config *WarewulfYaml) IpCIDR() string {
	if config.Ipaddr == "" || config.Netmask == "" {
		return ""
	}
	cidr := net.IPNet{
		IP:   net.ParseIP(config.Ipaddr),
		Mask: net.IPMask(net.ParseIP(config.Netmask)),
	}
	if cidr.IP == nil || cidr.Mask == nil {
		return ""
	}
	return cidr.String()
}

func (config *WarewulfYaml) IpCIDR6() string {
	cidr := fmt.Sprintf("%s/%s", config.Ipaddr6, config.PrefixLen6)
	ip, _, err := net.ParseCIDR(cidr)
	if err != nil || ip == nil || ip.To4() != nil {
		return ""
	}
	return cidr
}

// InitializedFromFile returns true if [WarewulfYaml] memory was read from
// a file, or false otherwise.
func InitializedFromFile(conf *WarewulfYaml) bool {
	return conf.warewulfconf != ""
}

func GetWarewulfConf(conf *WarewulfYaml) string {
	return conf.warewulfconf
}

func Autodetected(conf *WarewulfYaml) bool {
	return conf.autodetected
}

func Dump(config *WarewulfYaml) ([]byte, error) {
	var buf bytes.Buffer
	yamlEncoder := yaml.NewEncoder(&buf)
	yamlEncoder.SetIndent(2)
	err := yamlEncoder.Encode(config)
	return buf.Bytes(), err
}

func PersistToFile(config *WarewulfYaml, configFile string) (err error) {
	out, dumpErr := Dump(config)
	if dumpErr != nil {
		wwlog.Error("%s", dumpErr)
		return dumpErr
	}
	file, err := os.OpenFile(configFile, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		wwlog.Error("%s", err)
		return err
	}
	defer func() {
		if cerr := file.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	_, err = file.WriteString(string(out))
	if err != nil {
		return err
	}
	wwlog.Debug("persisted: %s", configFile)
	return nil
}
