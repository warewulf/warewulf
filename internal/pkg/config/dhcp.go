package config

import (
	"github.com/warewulf/warewulf/internal/pkg/util"
)

// DHCPConf represents the configuration for the DHCP service that
// Warewulf will configure.
type DHCPConf struct {
	EnabledP *bool  `yaml:"enabled,omitempty" default:"true"`
	Template string `yaml:"template,omitempty" default:"default"`
	// RA selects where IPv6 router advertisements (RAs) come from on the
	// provisioning network. Only the dnsmasq backend sends RAs; one of
	// "warewulf" (the default: dnsmasq advertises and acts as the default
	// router), "warewulf-no-default-route" (dnsmasq advertises with router
	// lifetime 0, so clients do not use the Warewulf server as their
	// default gateway), or "upstream" (dnsmasq sends no RAs). An unset or
	// unknown value is treated as "warewulf"; `wwctl check` reports an
	// unknown one.
	RA          string `yaml:"ra,omitempty"`
	RangeStart  string `yaml:"range start,omitempty"`
	RangeEnd    string `yaml:"range end,omitempty"`
	Range6Start string `yaml:"range6 start,omitempty"`
	Range6End   string `yaml:"range6 end,omitempty"`
	SystemdName string `yaml:"systemd name,omitempty" default:"dhcpd"`
	// Overlays are the host overlays applied when DHCP is configured.
	Overlays OverlayList `yaml:"overlays,omitempty"`
}

// RADefault is the dhcp:ra value used when it is unset or unknown.
const RADefault = "warewulf"

// RAValues are the values dhcp:ra accepts, besides unset.
var RAValues = []string{RADefault, "warewulf-no-default-route", "upstream"}

func (conf DHCPConf) Enabled() bool {
	return util.BoolP(conf.EnabledP)
}
