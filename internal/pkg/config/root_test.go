package config

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func TestParse(t *testing.T) {
	tests := map[string]struct {
		input  string
		result string
	}{
		"default": {
			input: ``,
			result: `
warewulf:
  autobuild overlays: true
  grubboot: false
  http boot: grub
  host overlay: true
  port: 9873
  secure: true
  tls port: 9874
  update interval: 60
nfs:
  enabled: true
  systemd name: nfsd
dhcp:
  enabled: true
  systemd name: dhcpd
  template: default
image mounts:
- dest: /etc/resolv.conf
  source: /etc/resolv.conf
ssh:
  key types:
  - ed25519
  - ecdsa
  - rsa
tftp:
  enabled: true
  ipxe:
    "00:00": undionly.kpxe
    "00:07": ipxe-snponly-x86_64.efi
    "00:09": ipxe-snponly-x86_64.efi
    "00:0B": arm64-efi/snponly.efi
  systemd name: tftp
api:
  enabled: false
  allowed subnets:
  - 127.0.0.0/8
  - ::1/128
`,
		},
		"cidr": {
			input: `
ipaddr: 192.168.0.1/24
`,
			result: `
ipaddr: 192.168.0.1
network: 192.168.0.0
netmask: 255.255.255.0
warewulf:
  autobuild overlays: true
  grubboot: false
  http boot: grub
  host overlay: true
  port: 9873
  secure: true
  tls port: 9874
  update interval: 60
nfs:
  enabled: true
  systemd name: nfsd
dhcp:
  enabled: true
  systemd name: dhcpd
  template: default
image mounts:
- dest: /etc/resolv.conf
  source: /etc/resolv.conf
ssh:
  key types:
  - ed25519
  - ecdsa
  - rsa
tftp:
  enabled: true
  ipxe:
    "00:00": undionly.kpxe
    "00:07": ipxe-snponly-x86_64.efi
    "00:09": ipxe-snponly-x86_64.efi
    "00:0B": arm64-efi/snponly.efi
  systemd name: tftp
api:
  enabled: false
  allowed subnets:
  - 127.0.0.0/8
  - ::1/128
`,
		},
		"cidr with conflicts": {
			input: `
ipaddr: 192.168.1.1/24
network: 192.168.0.0
netmask: 255.255.0.0
`,
			result: `
ipaddr: 192.168.1.1
network: 192.168.0.0
netmask: 255.255.0.0
warewulf:
  autobuild overlays: true
  grubboot: false
  http boot: grub
  host overlay: true
  port: 9873
  secure: true
  tls port: 9874
  update interval: 60
nfs:
  enabled: true
  systemd name: nfsd
dhcp:
  enabled: true
  systemd name: dhcpd
  template: default
image mounts:
- dest: /etc/resolv.conf
  source: /etc/resolv.conf
ssh:
  key types:
  - ed25519
  - ecdsa
  - rsa
tftp:
  enabled: true
  ipxe:
    "00:00": undionly.kpxe
    "00:07": ipxe-snponly-x86_64.efi
    "00:09": ipxe-snponly-x86_64.efi
    "00:0B": arm64-efi/snponly.efi
  systemd name: tftp
api:
  enabled: false
  allowed subnets:
  - 127.0.0.0/8
  - ::1/128
`,
		},
		"ipv6 cidr": {
			input: `
ipaddr6: "2001:db8::1/64"
`,
			result: `
ipaddr6: "2001:db8::1"
prefixlen6: "64"
warewulf:
  autobuild overlays: true
  grubboot: false
  http boot: grub
  host overlay: true
  port: 9873
  secure: true
  tls port: 9874
  update interval: 60
nfs:
  enabled: true
  systemd name: nfsd
dhcp:
  enabled: true
  systemd name: dhcpd
  template: default
image mounts:
- dest: /etc/resolv.conf
  source: /etc/resolv.conf
ssh:
  key types:
  - ed25519
  - ecdsa
  - rsa
tftp:
  enabled: true
  ipxe:
    "00:00": undionly.kpxe
    "00:07": ipxe-snponly-x86_64.efi
    "00:09": ipxe-snponly-x86_64.efi
    "00:0B": arm64-efi/snponly.efi
  systemd name: tftp
api:
  enabled: false
  allowed subnets:
  - 127.0.0.0/8
  - ::1/128
`,
		},
		"example": {
			input: `
ipaddr: 192.168.200.1
netmask: 255.255.255.0
network: 192.168.200.0
warewulf:
  port: 9873
  secure: false
  update interval: 60
  autobuild overlays: true
  host overlay: true
dhcp:
  enabled: true
  range start: 192.168.200.50
  range end: 192.168.200.99
  systemd name: dhcpd
tftp:
  enabled: true
  systemd name: tftp
nfs:
  enabled: true
  export paths:
  - path: /home
    export options: rw,sync
  - path: /opt
    export options: ro,sync,no_root_squash
  systemd name: nfs-server
image mounts:
  - source: /etc/resolv.conf
    dest: /etc/resolv.conf
    readonly: true
`,
			result: `
ipaddr: 192.168.200.1
netmask: 255.255.255.0
network: 192.168.200.0
warewulf:
  autobuild overlays: true
  grubboot: false
  http boot: grub
  host overlay: true
  port: 9873
  secure: false
  tls port: 9874
  update interval: 60
nfs:
  enabled: true
  systemd name: nfs-server
  export paths:
  - path: /home
    export options: rw,sync
  - path: /opt
    export options: ro,sync,no_root_squash
dhcp:
  enabled: true
  systemd name: dhcpd
  template: default
  range end: 192.168.200.99
  range start: 192.168.200.50
image mounts:
- dest: /etc/resolv.conf
  readonly: true
  source: /etc/resolv.conf
ssh:
  key types:
  - ed25519
  - ecdsa
  - rsa
tftp:
  enabled: true
  ipxe:
    "00:00": undionly.kpxe
    "00:07": ipxe-snponly-x86_64.efi
    "00:09": ipxe-snponly-x86_64.efi
    "00:0B": arm64-efi/snponly.efi
  systemd name: tftp
api:
  enabled: false
  allowed subnets:
  - 127.0.0.0/8
  - ::1/128
`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			conf := New()
			err := conf.Parse([]byte(tt.input), false)
			assert.NoError(t, err)
			removePaths(conf)
			result, _, err := conf.Dump()
			assert.NoError(t, err)
			assert.YAMLEq(t, tt.result, string(result))
		})
	}
}

// These paths are subject to change based on the environment the test is being
// run in.
func removePaths(conf *WarewulfYaml) {
	conf.Paths = nil
	conf.TFTP.TftpRoot = ""
}

func TestInitializedFromFile(t *testing.T) {
	example_warewulf_conf := ""
	tempWarewulfConf, warewulfConfErr := os.CreateTemp("", "warewulf.conf-")
	assert.NoError(t, warewulfConfErr)
	defer func() { _ = os.Remove(tempWarewulfConf.Name()) }()
	_, warewulfConfErr = tempWarewulfConf.Write([]byte(example_warewulf_conf))
	assert.NoError(t, warewulfConfErr)
	assert.NoError(t, tempWarewulfConf.Sync())

	conf := New()
	assert.False(t, conf.InitializedFromFile())
	assert.NoError(t, conf.Read(tempWarewulfConf.Name(), false))
	assert.True(t, conf.InitializedFromFile())
	assert.Equal(t, conf.GetWarewulfConf(), tempWarewulfConf.Name())
}

func TestCache(t *testing.T) {
	confOrig := New()
	confCached := Get()

	assert.Equal(t, 9873, confOrig.Warewulf.Port)
	assert.Equal(t, 9873, confCached.Warewulf.Port)

	confOrig.Warewulf.Port = 9999
	assert.Equal(t, 9999, confCached.Warewulf.Port)
	assert.Equal(t, 9999, Get().Warewulf.Port)

	New()
	assert.NotEqual(t, 9999, Get().Warewulf.Port)
}

func TestIpCIDR(t *testing.T) {
	tests := map[string]struct {
		ipaddr  string
		netmask string
		cidr    string
	}{
		"blank": {
			ipaddr:  "",
			netmask: "",
			cidr:    "",
		},
		"ip only": {
			ipaddr:  "192.168.0.1",
			netmask: "",
			cidr:    "",
		},
		"netmask only": {
			ipaddr:  "",
			netmask: "255.255.255.0",
			cidr:    "",
		},
		"full": {
			ipaddr:  "192.168.0.1",
			netmask: "255.255.255.0",
			cidr:    "192.168.0.1/24",
		},
		"invalid ip": {
			ipaddr:  "asdf",
			netmask: "255.255.255.0",
			cidr:    "",
		},
		"invalid netmask": {
			ipaddr:  "192.168.0.1",
			netmask: "asdf",
			cidr:    "",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			conf := New()
			conf.Ipaddr = tt.ipaddr
			conf.Netmask = tt.netmask
			assert.Equal(t, tt.cidr, conf.IpCIDR())
		})
	}
}

func TestNetworkCIDR(t *testing.T) {
	tests := map[string]struct {
		network string
		netmask string
		cidr    string
	}{
		"blank": {
			network: "",
			netmask: "",
			cidr:    "",
		},
		"network only": {
			network: "192.168.0.0",
			netmask: "",
			cidr:    "",
		},
		"netmask only": {
			network: "",
			netmask: "255.255.255.0",
			cidr:    "",
		},
		"full": {
			network: "192.168.0.0",
			netmask: "255.255.255.0",
			cidr:    "192.168.0.0/24",
		},
		"invalid network": {
			network: "asdf",
			netmask: "255.255.255.0",
			cidr:    "",
		},
		"invalid netmask": {
			network: "192.168.0.0",
			netmask: "asdf",
			cidr:    "",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			conf := New()
			conf.Network = tt.network
			conf.Netmask = tt.netmask
			assert.Equal(t, tt.cidr, conf.NetworkCIDR())
		})
	}
}

func TestIpCIDR6(t *testing.T) {
	tests := map[string]struct {
		ipaddr6    string
		prefixlen6 string
		cidr       string
	}{
		"blank": {
			ipaddr6:    "",
			prefixlen6: "",
			cidr:       "",
		},
		"ip only": {
			ipaddr6:    "2001:db8::1",
			prefixlen6: "",
			cidr:       "",
		},
		"prefix only": {
			ipaddr6:    "",
			prefixlen6: "64",
			cidr:       "",
		},
		"full": {
			ipaddr6:    "2001:db8::1",
			prefixlen6: "64",
			cidr:       "2001:db8::1/64",
		},
		"invalid ip": {
			ipaddr6:    "asdf",
			prefixlen6: "64",
			cidr:       "",
		},
		"invalid prefix": {
			ipaddr6:    "2001:db8::1",
			prefixlen6: "asdf",
			cidr:       "",
		},
		"ipv4 address": {
			ipaddr6:    "192.168.0.1",
			prefixlen6: "24",
			cidr:       "",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			conf := New()
			conf.Ipaddr6 = tt.ipaddr6
			conf.PrefixLen6 = tt.prefixlen6
			assert.Equal(t, tt.cidr, conf.IpCIDR6())
		})
	}
}

func TestParseInterface(t *testing.T) {
	input := []byte("ipaddr: 127.0.0.1/8\nipaddr6: ::1/128\n")

	conf := New()
	assert.NoError(t, conf.Parse(input, true))
	assert.Equal(t, "lo", conf.Interface)
	assert.Equal(t, "lo", conf.Interface6)
	dump, _, err := conf.Dump()
	assert.NoError(t, err)
	assert.NotContains(t, string(dump), "interface")

	conf = New()
	assert.NoError(t, conf.Parse(input, false))
	assert.Empty(t, conf.Interface)
	assert.Empty(t, conf.Interface6)
}

func TestHTTPBoot(t *testing.T) {
	tests := []struct {
		name   string
		value  string
		expect string
		warn   string
	}{
		{
			name:   "default is grub",
			value:  "",
			expect: "grub",
		},
		{
			name:   "grub stays grub",
			value:  "grub",
			expect: "grub",
		},
		{
			name:   "ipxe",
			value:  "ipxe",
			expect: "ipxe",
		},
		{
			name:   "IPXE any case",
			value:  "IPXE",
			expect: "ipxe",
		},
		{
			name:   " ipxe trimmed",
			value:  " ipxe ",
			expect: "ipxe",
		},
		{
			name:   "bogus warns and falls back to grub",
			value:  "bogus",
			expect: "grub",
			warn:   "invalid warewulf:http boot value \"bogus\"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logbuf := new(bytes.Buffer)
			wwlog.SetLogWriter(logbuf)
			conf := WarewulfConf{HTTPBootP: tt.value}
			assert.Equal(t, tt.expect, conf.HTTPBoot())
			if tt.warn == "" {
				assert.Empty(t, logbuf.String())
			} else {
				assert.Contains(t, logbuf.String(), tt.warn)
			}
		})
	}
}

func TestDumpComments(t *testing.T) {
	conf := New()
	assert.NoError(t, conf.Parse([]byte(`# Site warewulf.conf

ipaddr: 10.0.0.1 # head node
warewulf:
  # keep this off until GRUB is signed
  grubboot: false
dhcp:
  # ranges for rack 1
  range start: 10.0.1.1
  range end: 10.0.1.255
`), false))
	out, _, err := conf.Dump()
	assert.NoError(t, err)
	for _, want := range []string{
		"# Site warewulf.conf\n\nipaddr: 10.0.0.1 # head node\n",
		"  # keep this off until GRUB is signed\n  grubboot: false\n",
		"  # ranges for rack 1\n  range start: 10.0.1.1\n",
	} {
		assert.Contains(t, string(out), want)
	}
}

func TestDumpCommentsOnly(t *testing.T) {
	conf := New()
	assert.NoError(t, conf.Parse([]byte("# site notes\n# managed by ops\n"), false))
	out, _, err := conf.Dump()
	assert.NoError(t, err)
	assert.Regexp(t, "^# site notes\n# managed by ops\n\n", string(out))
}

func TestDumpWithoutCommentsUnchanged(t *testing.T) {
	data, err := os.ReadFile("../../../etc/warewulf.conf")
	assert.NoError(t, err)
	conf := New()
	assert.NoError(t, conf.Parse(data, false))
	withDoc, _, err := conf.Dump()
	assert.NoError(t, err)
	conf.doc = nil
	withoutDoc, _, err := conf.Dump()
	assert.NoError(t, err)
	assert.Equal(t, string(withoutDoc), string(withDoc))
}
