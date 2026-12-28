package upgrade

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

var configUpgradeTests = []struct {
	name         string
	legacyYaml   string
	upgradedYaml string
	// retainLegacyHostOverlay simulates a `host` overlay still present on
	// disk, which the caller detects and passes to Upgrade.
	retainLegacyHostOverlay bool
}{
	{
		name:       "empty",
		legacyYaml: ``,
		upgradedYaml: `
{}
`,
	},
	{
		name: "v4.0.0",
		legacyYaml: `
ipaddr: 192.168.1.1
netmask: 255.255.255.0
warewulf:
  port: 9873
  secure: true
  update interval: 60
dhcp:
  enabled: true
  range start: 192.168.1.150
  range end: 192.168.1.200
  template: default
  systemd name: dhcpd
tftp:
  enabled: true
  tftproot: /var/lib/tftpboot
  systemd name: tftp
nfs:
  systemd name: nfs-server
  exports:
  - /home
  - /var/warewulf
`,
		upgradedYaml: `
ipaddr: 192.168.1.1
netmask: 255.255.255.0
warewulf:
  port: 9873
  secure: true
  update interval: 60
dhcp:
  enabled: true
  template: default
  range start: 192.168.1.150
  range end: 192.168.1.200
  systemd name: dhcpd
  overlays: dhcpd
tftp:
  enabled: true
  tftproot: /var/lib/tftpboot
  systemd name: tftp
  overlays: tftproot
nfs:
  export paths:
    - path: /home
    - path: /var/warewulf
  systemd name: nfs-server
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "v4.1.0",
		legacyYaml: `
ipaddr: 192.168.1.1
netmask: 255.255.255.0
warewulf:
  port: 9873
  secure: true
  update interval: 60
dhcp:
  enabled: true
  range start: 192.168.1.150
  range end: 192.168.1.200
  template: default
  systemd name: dhcpd
tftp:
  enabled: true
  tftproot: /var/lib/tftpboot
  systemd name: tftp
nfs:
  systemd name: nfs-server
  exports:
  - /home
  - /var/warewulf
`,
		upgradedYaml: `
ipaddr: 192.168.1.1
netmask: 255.255.255.0
warewulf:
  port: 9873
  secure: true
  update interval: 60
dhcp:
  enabled: true
  template: default
  range start: 192.168.1.150
  range end: 192.168.1.200
  systemd name: dhcpd
  overlays: dhcpd
tftp:
  enabled: true
  tftproot: /var/lib/tftpboot
  systemd name: tftp
  overlays: tftproot
nfs:
  export paths:
    - path: /home
    - path: /var/warewulf
  systemd name: nfs-server
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "v4.2.0",
		legacyYaml: `
ipaddr: 192.168.200.1
netmask: 255.255.255.0
warewulf:
  port: 9873
  secure: true
  autobuild overlays: true
  update interval: 60
  syslog: false
dhcp:
  enabled: true
  range start: 192.168.200.50
  range end: 192.168.200.99
  template: default
  systemd name: dhcpd
tftp:
  enabled: true
  tftproot: /var/lib/tftpboot
  systemd name: tftp
nfs:
  systemd name: nfs-server
  exports:
  - /home
  - /var/warewulf
`,
		upgradedYaml: `
ipaddr: 192.168.200.1
netmask: 255.255.255.0
warewulf:
  port: 9873
  secure: true
  update interval: 60
  autobuild overlays: true
dhcp:
  enabled: true
  template: default
  range start: 192.168.200.50
  range end: 192.168.200.99
  systemd name: dhcpd
  overlays: dhcpd
tftp:
  enabled: true
  tftproot: /var/lib/tftpboot
  systemd name: tftp
  overlays: tftproot
nfs:
  export paths:
    - path: /home
    - path: /var/warewulf
  systemd name: nfs-server
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "v4.3.0",
		legacyYaml: `
WW_INTERNAL: 43
ipaddr: 192.168.200.1
netmask: 255.255.255.0
network: 192.168.200.0
warewulf:
  port: 9873
  secure: false
  update interval: 60
  autobuild overlays: true
  host overlay: true
  syslog: false
  datastore: ""
dhcp:
  enabled: true
  template: default
  range start: 192.168.200.50
  range end: 192.168.200.99
  systemd name: dhcpd
tftp:
  enabled: true
  tftproot: ""
  systemd name: tftp
nfs:
  enabled: true
  export paths:
  - path: /home
    export options: rw,sync
    mount options: defaults
    mount: true
  - path: /opt
    export options: ro,sync,no_root_squash
    mount options: defaults
    mount: false
  systemd name: nfs-server
`,
		upgradedYaml: `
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
  template: default
  range start: 192.168.200.50
  range end: 192.168.200.99
  systemd name: dhcpd
  overlays: dhcpd
tftp:
  enabled: true
  systemd name: tftp
  overlays: tftproot
nfs:
  enabled: true
  export paths:
    - path: /home
      export options: rw,sync
    - path: /opt
      export options: ro,sync,no_root_squash
  systemd name: nfs-server
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "v4.4.1",
		legacyYaml: `
WW_INTERNAL: 43
ipaddr: 192.168.200.1
netmask: 255.255.255.0
network: 192.168.200.0
warewulf:
  port: 9873
  secure: false
  update interval: 60
  autobuild overlays: true
  host overlay: true
  syslog: false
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
    mount options: defaults
    mount: true
  - path: /opt
    export options: ro,sync,no_root_squash
    mount options: defaults
    mount: false
  systemd name: nfs-server
`,
		upgradedYaml: `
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
  overlays: dhcpd
tftp:
  enabled: true
  systemd name: tftp
  overlays: tftproot
nfs:
  enabled: true
  export paths:
    - path: /home
      export options: rw,sync
    - path: /opt
      export options: ro,sync,no_root_squash
  systemd name: nfs-server
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "v4.5.8",
		legacyYaml: `
WW_INTERNAL: 45
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
warewulf:
  port: 9873
  secure: false
  update interval: 60
  autobuild overlays: true
  host overlay: true
  syslog: false
dhcp:
  enabled: true
  range start: 10.0.1.1
  range end: 10.0.1.255
  systemd name: dhcpd
tftp:
  enabled: true
  systemd name: tftp
  ipxe:
    00:09: ipxe-snponly-x86_64.efi
    00:00: undionly.kpxe
    00:0B: arm64-efi/snponly.efi
    00:07: ipxe-snponly-x86_64.efi
nfs:
  enabled: true
  export paths:
  - path: /home
    export options: rw,sync
    mount options: defaults
    mount: true
  - path: /opt
    export options: ro,sync,no_root_squash
    mount options: defaults
    mount: false
  systemd name: nfs-server
container mounts:
  - source: /etc/resolv.conf
    dest: /etc/resolv.conf
    readonly: true
ssh:
  key types:
    - rsa
    - dsa
    - ecdsa
    - ed25519
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
warewulf:
  port: 9873
  secure: false
  update interval: 60
  autobuild overlays: true
  host overlay: true
dhcp:
  enabled: true
  range start: 10.0.1.1
  range end: 10.0.1.255
  systemd name: dhcpd
  overlays: dhcpd
tftp:
  enabled: true
  systemd name: tftp
  overlays: tftproot
  ipxe:
    00:0B: arm64-efi/snponly.efi
    "00:00": undionly.kpxe
    "00:07": ipxe-snponly-x86_64.efi
    "00:09": ipxe-snponly-x86_64.efi
nfs:
  enabled: true
  export paths:
    - path: /home
      export options: rw,sync
    - path: /opt
      export options: ro,sync,no_root_squash
  systemd name: nfs-server
  overlays: nfsd
ssh:
  key types:
    - rsa
    - dsa
    - ecdsa
    - ed25519
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
image mounts:
  - source: /etc/resolv.conf
    dest: /etc/resolv.conf
    readonly: true
`,
	},
	{
		name: "v4.6.0",
		legacyYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
warewulf:
  port: 9873
  secure: false
  update interval: 60
  autobuild overlays: true
  host overlay: true
  syslog: false
  datastore: /usr/share
dhcp:
  enabled: true
  range start: 10.0.1.1
  range end: 10.0.1.255
  systemd name: dhcpd
tftp:
  enabled: true
  systemd name: tftp
  ipxe:
    00:0B: arm64-efi/snponly.efi
    "00:00": undionly.kpxe
    "00:07": ipxe-snponly-x86_64.efi
    "00:09": ipxe-snponly-x86_64.efi
nfs:
  enabled: true
  export paths:
    - path: /home
      export options: rw,sync
      mount options: defaults
      mount: true
    - path: /opt
      export options: ro,sync,no_root_squash
      mount options: defaults
      mount: false
  systemd name: nfs-server
ssh:
  key types:
    - rsa
    - dsa
    - ecdsa
    - ed25519
container mounts:
  - source: /etc/resolv.conf
    dest: /etc/resolv.conf
    readonly: true
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
warewulf:
  port: 9873
  secure: false
  update interval: 60
  autobuild overlays: true
  host overlay: true
dhcp:
  enabled: true
  range start: 10.0.1.1
  range end: 10.0.1.255
  systemd name: dhcpd
  overlays: dhcpd
tftp:
  enabled: true
  systemd name: tftp
  overlays: tftproot
  ipxe:
    00:0B: arm64-efi/snponly.efi
    "00:00": undionly.kpxe
    "00:07": ipxe-snponly-x86_64.efi
    "00:09": ipxe-snponly-x86_64.efi
nfs:
  enabled: true
  export paths:
    - path: /home
      export options: rw,sync
    - path: /opt
      export options: ro,sync,no_root_squash
  systemd name: nfs-server
  overlays: nfsd
ssh:
  key types:
    - rsa
    - dsa
    - ecdsa
    - ed25519
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
image mounts:
  - source: /etc/resolv.conf
    dest: /etc/resolv.conf
    readonly: true
paths:
  datadir: /usr/share
`,
	},
	{
		name: "v4.6.3",
		legacyYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
warewulf:
  port: 9873
  secure: false
  update interval: 60
  autobuild overlays: true
  host overlay: true
  syslog: false
  datastore: /usr/share
  systemd name: warewulfd
dhcp:
  enabled: true
  range start: 10.0.1.1
  range end: 10.0.1.255
  systemd name: dhcpd
tftp:
  enabled: true
  systemd name: tftp
  ipxe:
    00:0B: arm64-efi/snponly.efi
    "00:00": undionly.kpxe
    "00:07": ipxe-snponly-x86_64.efi
    "00:09": ipxe-snponly-x86_64.efi
nfs:
  enabled: true
  export paths:
    - path: /home
      export options: rw,sync
      mount options: defaults
      mount: true
    - path: /opt
      export options: ro,sync,no_root_squash
      mount options: defaults
      mount: false
  systemd name: nfs-server
ssh:
  key types:
    - rsa
    - dsa
    - ecdsa
    - ed25519
container mounts:
  - source: /etc/resolv.conf
    dest: /etc/resolv.conf
    readonly: true
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
warewulf:
  port: 9873
  secure: false
  update interval: 60
  autobuild overlays: true
  host overlay: true
  systemd name: warewulfd
dhcp:
  enabled: true
  range start: 10.0.1.1
  range end: 10.0.1.255
  systemd name: dhcpd
  overlays: dhcpd
tftp:
  enabled: true
  systemd name: tftp
  overlays: tftproot
  ipxe:
    00:0B: arm64-efi/snponly.efi
    "00:00": undionly.kpxe
    "00:07": ipxe-snponly-x86_64.efi
    "00:09": ipxe-snponly-x86_64.efi
nfs:
  enabled: true
  export paths:
    - path: /home
      export options: rw,sync
    - path: /opt
      export options: ro,sync,no_root_squash
  systemd name: nfs-server
  overlays: nfsd
ssh:
  key types:
    - rsa
    - dsa
    - ecdsa
    - ed25519
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
image mounts:
  - source: /etc/resolv.conf
    dest: /etc/resolv.conf
    readonly: true
paths:
  datadir: /usr/share
`,
	},
	{
		name: "secure files override",
		legacyYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
warewulf:
  port: 9873
  secure: true
  secure files: false
  update interval: 60
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
warewulf:
  port: 9873
  secure:
    - runtime
  update interval: 60
dhcp:
  overlays: dhcpd
tftp:
  overlays: tftproot
nfs:
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "v4.6.5-tls",
		legacyYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
warewulf:
  port: 9873
  tls port: 9874
  secure: true
  tls: true
  update interval: 60
  autobuild overlays: true
  host overlay: true
api:
  enabled: true
  tls: true
  allowed subnets:
    - 127.0.0.0/8
    - ::1/128
dhcp:
  enabled: true
  range start: 10.0.1.1
  range end: 10.0.1.255
  systemd name: dhcpd
tftp:
  enabled: true
  systemd name: tftp
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
warewulf:
  port: 9873
  tls port: 9874
  secure: true
  tls: true
  update interval: 60
  autobuild overlays: true
  host overlay: true
api:
  enabled: true
  tls: true
  allowed subnets:
    - 127.0.0.0/8
    - ::1/128
dhcp:
  enabled: true
  range start: 10.0.1.1
  range end: 10.0.1.255
  systemd name: dhcpd
  overlays: dhcpd
tftp:
  enabled: true
  systemd name: tftp
  overlays: tftproot
nfs:
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "v4.6.5-ipv6",
		legacyYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
ipaddr6: 2001:db8::1
prefixlen6: 64
warewulf:
  port: 9873
  secure: true
  update interval: 60
dhcp:
  enabled: true
  range start: 10.0.1.1
  range end: 10.0.1.255
  range6 start: 2001:db8::100
  range6 end: 2001:db8::1ff
  systemd name: dhcpd
tftp:
  enabled: true
  systemd name: tftp
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
ipaddr6: 2001:db8::1
prefixlen6: "64"
warewulf:
  port: 9873
  secure: true
  update interval: 60
dhcp:
  enabled: true
  range start: 10.0.1.1
  range end: 10.0.1.255
  range6 start: 2001:db8::100
  range6 end: 2001:db8::1ff
  systemd name: dhcpd
  overlays: dhcpd
tftp:
  enabled: true
  systemd name: tftp
  overlays: tftproot
nfs:
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "router-advertisements",
		legacyYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
ipaddr6: 2001:db8::1
prefixlen6: 64
warewulf:
  port: 9873
  secure: true
  update interval: 60
dhcp:
  enabled: true
  ra: upstream
  range start: 10.0.1.1
  range end: 10.0.1.255
  range6 start: 2001:db8::100
  range6 end: 2001:db8::1ff
  systemd name: dnsmasq
tftp:
  enabled: true
  systemd name: tftp
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
ipaddr6: 2001:db8::1
prefixlen6: "64"
warewulf:
  port: 9873
  secure: true
  update interval: 60
dhcp:
  enabled: true
  ra: upstream
  range start: 10.0.1.1
  range end: 10.0.1.255
  range6 start: 2001:db8::100
  range6 end: 2001:db8::1ff
  systemd name: dnsmasq
  overlays: dnsmasq
tftp:
  enabled: true
  systemd name: tftp
  overlays: tftproot
nfs:
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "v4.5-ipv6net",
		legacyYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
ipv6net: 2001:db8::/64
warewulf:
  port: 9873
  secure: true
  update interval: 60
dhcp:
  enabled: true
  systemd name: dhcpd
tftp:
  enabled: true
  systemd name: tftp
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
netmask: 255.255.252.0
network: 10.0.0.0
ipaddr6: '2001:db8::'
prefixlen6: "64"
warewulf:
  port: 9873
  secure: true
  update interval: 60
dhcp:
  enabled: true
  systemd name: dhcpd
  overlays: dhcpd
tftp:
  enabled: true
  systemd name: tftp
  overlays: tftproot
nfs:
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "overlays from dnsmasq systemd names",
		legacyYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
  systemd name: dnsmasq
tftp:
  enabled: true
  systemd name: dnsmasq
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
  systemd name: dnsmasq
  overlays: dnsmasq
tftp:
  enabled: true
  systemd name: dnsmasq
  overlays: dnsmasq,tftproot
nfs:
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "overlays from debian systemd names",
		legacyYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
  systemd name: isc-dhcp-server
tftp:
  enabled: true
  systemd name: tftpd-hpa
nfs:
  enabled: true
  systemd name: nfs-kernel-server
ssh:
  key types:
    - ed25519
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
  systemd name: isc-dhcp-server
  overlays: dhcpd
tftp:
  enabled: true
  systemd name: tftpd-hpa
  overlays: tftproot
nfs:
  enabled: true
  systemd name: nfs-kernel-server
  overlays: nfsd
ssh:
  key types:
    - ed25519
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "overlays from default (unset) systemd names",
		legacyYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
tftp:
  enabled: true
nfs:
  enabled: true
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
  overlays: dhcpd
tftp:
  enabled: true
  overlays: tftproot
nfs:
  enabled: true
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "no overlays for unrecognized systemd names",
		legacyYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
  systemd name: mystery-dhcp
tftp:
  enabled: true
  systemd name: mystery-tftp
nfs:
  enabled: true
  systemd name: mystery-nfs
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
  systemd name: mystery-dhcp
tftp:
  enabled: true
  systemd name: mystery-tftp
nfs:
  enabled: true
  systemd name: mystery-nfs
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name:                    "legacy host overlay retained",
		retainLegacyHostOverlay: true,
		legacyYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
  systemd name: dhcpd
tftp:
  enabled: true
  systemd name: tftp
nfs:
  enabled: true
  systemd name: nfs-server
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
  systemd name: dhcpd
  overlays: dhcpd,host
tftp:
  enabled: true
  systemd name: tftp
  overlays: tftproot,host
nfs:
  enabled: true
  systemd name: nfs-server
  overlays: nfsd,host
ssh:
  overlays: ssh.wwctl,host
hostfile:
  overlays: hosts,host
`,
	},
	{
		// A service whose systemd name is unrecognized infers no overlay of
		// its own, so the retained legacy overlay is all it has -- which is
		// exactly what such a site applies today.
		name:                    "legacy host overlay retained for unrecognized systemd names",
		retainLegacyHostOverlay: true,
		legacyYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
  systemd name: mystery-dhcp
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
  systemd name: mystery-dhcp
  overlays: host
tftp:
  overlays: tftproot,host
nfs:
  overlays: nfsd,host
ssh:
  overlays: ssh.wwctl,host
hostfile:
  overlays: hosts,host
`,
	},
	{
		// An administrator who already listed `host` should not get it twice.
		name:                    "legacy host overlay not duplicated",
		retainLegacyHostOverlay: true,
		legacyYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
  systemd name: dhcpd
  overlays: host,dhcpd
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
dhcp:
  enabled: true
  systemd name: dhcpd
  overlays: host,dhcpd
tftp:
  overlays: tftproot,host
nfs:
  overlays: nfsd,host
ssh:
  overlays: ssh.wwctl,host
hostfile:
  overlays: hosts,host
`,
	},
	{
		name: "secure files enables files",
		legacyYaml: `
warewulf:
  secure: false
  secure files: true
`,
		upgradedYaml: `
warewulf:
  secure:
    - files
dhcp:
  overlays: dhcpd
tftp:
  overlays: tftproot
nfs:
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "secure files agrees with secure",
		legacyYaml: `
warewulf:
  secure: true
  secure files: true
`,
		upgradedYaml: `
warewulf:
  secure: true
dhcp:
  overlays: dhcpd
tftp:
  overlays: tftproot
nfs:
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "secure files agrees with unset secure",
		legacyYaml: `
warewulf:
  port: 9873
  secure files: true
`,
		upgradedYaml: `
warewulf:
  port: 9873
dhcp:
  overlays: dhcpd
tftp:
  overlays: tftproot
nfs:
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "secure files disagrees with unset secure",
		legacyYaml: `
warewulf:
  port: 9873
  secure files: false
`,
		upgradedYaml: `
warewulf:
  port: 9873
  secure:
    - runtime
dhcp:
  overlays: dhcpd
tftp:
  overlays: tftproot
nfs:
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		name: "secure list round-trip",
		legacyYaml: `
warewulf:
  secure:
    - files
    - system
`,
		upgradedYaml: `
warewulf:
  secure:
    - system
    - files
dhcp:
  overlays: dhcpd
tftp:
  overlays: tftproot
nfs:
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		// A legacy config that relied on the default (enabled) services
		// still gets their host overlays, even without a `warewulf` section.
		name: "overlays for absent service sections",
		legacyYaml: `
ipaddr: 10.0.0.1
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
dhcp:
  overlays: dhcpd
tftp:
  overlays: tftproot
nfs:
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
	{
		// A legacy `http boot` key must survive `wwctl upgrade config`; the
		// upgrade rebuilds warewulf.conf field by field, so an unmapped key
		// would otherwise be silently dropped.
		name: "http boot carried through",
		legacyYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
  http boot: ipxe
`,
		upgradedYaml: `
ipaddr: 10.0.0.1
warewulf:
  port: 9873
  http boot: ipxe
dhcp:
  overlays: dhcpd
tftp:
  overlays: tftproot
nfs:
  overlays: nfsd
ssh:
  overlays: ssh.wwctl
hostfile:
  overlays: hosts
`,
	},
}

func Test_UpgradeConfig(t *testing.T) {
	for _, tt := range configUpgradeTests {
		t.Run(tt.name, func(t *testing.T) {
			legacy, err := ParseConfig([]byte(tt.legacyYaml))
			assert.NoError(t, err)
			upgraded := legacy.Upgrade(tt.retainLegacyHostOverlay)
			upgradedYaml, _, err := upgraded.Dump()
			assert.NoError(t, err)
			assert.Equal(t, strings.TrimSpace(tt.upgradedYaml), strings.TrimSpace(string(upgradedYaml)))
		})
	}
}

func Test_UpgradeConfigComments(t *testing.T) {
	legacy, err := ParseConfig([]byte(`# Site warewulf.conf

ipaddr: 10.0.0.1 # head node
warewulf:
  # serve over TLS
  tls: true
  # restrict file routes
  secure files: true
`))
	assert.NoError(t, err)

	upgraded := legacy.Upgrade(false)
	upgradedYaml, dropped, err := upgraded.Dump()
	assert.NoError(t, err)
	assert.Contains(t, string(upgradedYaml), "# Site warewulf.conf\n\nipaddr: 10.0.0.1 # head node\n")
	assert.Contains(t, string(upgradedYaml), "  # serve over TLS\n  tls: true\n")
	assert.Equal(t, []string{"warewulf.secure files: # restrict file routes"}, dropped)
}

func Test_UpgradeConfigNFSComments(t *testing.T) {
	legacy, err := ParseConfig([]byte(`nfs:
  exports:
    - /home
  export paths:
    # scratch, rw
    - path: /scratch
      export options: rw
`))
	assert.NoError(t, err)

	upgraded := legacy.Upgrade(false)
	upgradedYaml, dropped, err := upgraded.Dump()
	assert.NoError(t, err)
	assert.Contains(t, string(upgradedYaml), `  export paths:
    - path: /home
    # scratch, rw
    - path: /scratch
      export options: rw
`)
	assert.Empty(t, dropped)
}
