package upgrade

import (
	"bytes"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

var nodesYamlUpgradeTests = []struct {
	name            string
	addDefaults     bool
	replaceOverlays bool
	files           map[string]string
	legacyYaml      string
	upgradedYaml    string
	warewulfConf    string
}{
	{
		name:            "captured vers42 example",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
nodeprofiles:
  default:
    comment: This profile is automatically included for each node
    runtime overlay: "generic"
    discoverable: false
  leap:
    comment: openSUSE leap
    kernel version: 5.14.21
    ipmi netmask: "255.255.255.0"
    keys:
      foo: baar
    network devices:
      lan1:
        gateway: 1.1.1.1
nodes:
  node01:
    system overlay: "nodeoverlay"
    discoverable: true
    network devices:
      eth0:
        ipaddr: 1.2.3.4
        default: true
`,
		upgradedYaml: `
nodeprofiles:
  default:
    comment: This profile is automatically included for each node
    runtime overlay:
      - generic
  leap:
    comment: openSUSE leap
    kernel:
      version: 5.14.21
    ipmi:
      netmask: 255.255.255.0
    network devices:
      lan1:
        gateway: 1.1.1.1
    tags:
      foo: baar
nodes:
  node01:
    discoverable: "true"
    system overlay:
      - nodeoverlay
    network devices:
      eth0:
        ipaddr: 1.2.3.4
    primary network: eth0
`,
	},
	{
		name:            "captured vers43 example",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
WW_INTERNAL: 45
nodeprofiles:
  default:
    comment: This profile is automatically included for each node
    runtime overlay:
    - generic
    discoverable: "false"
  leap:
    comment: openSUSE leap
    kernel:
      override: 5.14.21
    ipmi:
      netmask: 255.255.255.0
    discoverable: "false"
    network devices:
      lan1:
        device: lan1
        gateway: 1.1.1.1
        default: "false"
    keys:
      foo: baar
nodes:
  node01:
    system overlay:
    - nodeoverlay
    discoverable: "true"
    network devices:
      eth0:
        device: eth0
        ipaddr: 1.2.3.4
        default: "true"
`,
		upgradedYaml: `
nodeprofiles:
  default:
    comment: This profile is automatically included for each node
    runtime overlay:
      - generic
  leap:
    comment: openSUSE leap
    ipmi:
      netmask: 255.255.255.0
    network devices:
      lan1:
        device: lan1
        gateway: 1.1.1.1
    tags:
      foo: baar
nodes:
  node01:
    discoverable: "true"
    system overlay:
      - nodeoverlay
    network devices:
      eth0:
        device: eth0
        ipaddr: 1.2.3.4
    primary network: eth0
`,
	},
	{
		name:            "remove WW_INTERNAL",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml:      `WW_INTERNAL: 45`,
		upgradedYaml: `
nodeprofiles: {}
nodes: {}
`,
	},
	{
		name:            "disabled is obsolete",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
nodes:
  n1:
    disabled: true
nodeprofiles:
  default:
    disabled: true
`,
		upgradedYaml: `
nodeprofiles:
  default: {}
nodes:
  n1: {}
`,
	},
	{
		name:            "inline IPMI settings",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
nodes:
  n1:
    ipmi escapechar: "~"
    ipmi gateway: 192.168.0.1
    ipmi interface: lanplus
    ipmi ipaddr: 192.168.0.100
    ipmi netmask: 255.255.255.0
    ipmi password: password
    ipmi port: 623
    ipmi username: admin
    ipmi write: true
nodeprofiles:
  default:
    ipmi escapechar: "~"
    ipmi gateway: 192.168.0.1
    ipmi interface: lanplus
    ipmi ipaddr: 192.168.0.100
    ipmi netmask: 255.255.255.0
    ipmi password: password
    ipmi port: 623
    ipmi username: admin
    ipmi write: true
`,
		upgradedYaml: `
nodeprofiles:
  default:
    ipmi:
      username: admin
      password: password
      ipaddr: 192.168.0.100
      gateway: 192.168.0.1
      netmask: 255.255.255.0
      port: "623"
      interface: lanplus
      escapechar: "~"
      write: "true"
nodes:
  n1:
    ipmi:
      username: admin
      password: password
      ipaddr: 192.168.0.100
      gateway: 192.168.0.1
      netmask: 255.255.255.0
      port: "623"
      interface: lanplus
      escapechar: "~"
      write: "true"
`,
	},
	{
		name:            "Rename ip6addr to ipaddr6",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
nodeprofiles: {}
nodes:
  n1:
    network devices:
      default:
        device: wwnet0
        hwaddr: e6:92:39:49:7b:03
        ip6addr: 2001:db8::111
  `,
		upgradedYaml: `
nodeprofiles: {}
nodes:
  n1:
    network devices:
      default:
        device: wwnet0
        hwaddr: e6:92:39:49:7b:03
        ipaddr6: 2001:db8::111
`,
	},
	{
		name:            "inline Kernel settings",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
nodeprofiles:
  default:
    kernel args: quiet
    kernel override: rockylinux-9
    kernel version: 2.6
nodes:
  n1:
    kernel args: quiet
    kernel override: rockylinux-9
    kernel version: 2.6
`,
		upgradedYaml: `
nodeprofiles:
  default:
    kernel:
      version: "2.6"
      args:
      - quiet
nodes:
  n1:
    kernel:
      version: "2.6"
      args:
      - quiet
`,
	},
	{
		name:            "Kernel args as string",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
nodeprofiles:
  default:
    kernel:
      version: "2.6"
      args: quiet
nodes:
  n1:
    kernel:
      version: "2.6"
      args: quiet
`,
		upgradedYaml: `
nodeprofiles:
  default:
    kernel:
      version: "2.6"
      args:
      - quiet
nodes:
  n1:
    kernel:
      version: "2.6"
      args:
      - quiet
`,
	},
	{
		name:            "Kernel args as list",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
nodeprofiles:
  default:
    kernel:
      version: "2.6"
      args:
      - quiet
      - 1
nodes:
  n1:
    kernel:
      version: "2.6"
      args:
      - quiet
      - 2
`,
		upgradedYaml: `
nodeprofiles:
  default:
    kernel:
      version: "2.6"
      args:
      - quiet
      - "1"
nodes:
  n1:
    kernel:
      version: "2.6"
      args:
      - quiet
      - "2"
`,
	},
	{
		name:            "keys, tags, and resources",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
nodeprofiles:
  default:
    keys:
      key1: val1
      key2: val2
    tags:
      key2: valB
      key3: valC
      key4: valD
    tagsdel:
      - key4
    resources:
      res1:
        - val1a
        - val1b
      res2:
        - val2a
        - val2b
    network devices:
      default:
        tags:
          key2: valB
          key3: valC
          key4: valD
        tagsdel:
          - key4
    ipmi:
      tags:
        key2: valB
        key3: valC
        key4: valD
      tagsdel:
        - key4
nodes:
  n1:
    keys:
      key1: val1
      key2: val2
    tags:
      key2: valB
      key3: valC
      key4: valD
    tagsdel:
      - key4
    resources:
      resn1:
        - valn1a
        - valn1b
      resn2:
        - valn2a
        - valn2b
    network devices:
      default:
        tags:
          key2: valB
          key3: valC
          key4: valD
        tagsdel:
          - key4
    ipmi:
      tags:
        key2: valB
        key3: valC
        key4: valD
      tagsdel:
        - key4
`,
		upgradedYaml: `
nodeprofiles:
  default:
    ipmi:
      tags:
        key2: valB
        key3: valC
    network devices:
      default:
        tags:
          key2: valB
          key3: valC
    tags:
      key1: val1
      key2: valB
      key3: valC
    resources:
      res1:
        - val1a
        - val1b
      res2:
        - val2a
        - val2b
nodes:
  n1:
    ipmi:
      tags:
        key2: valB
        key3: valC
    network devices:
      default:
        tags:
          key2: valB
          key3: valC
    tags:
      key1: val1
      key2: valB
      key3: valC
    resources:
      resn1:
        - valn1a
        - valn1b
      resn2:
        - valn2a
        - valn2b
`,
	},
	{
		name:            "primary network",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
nodes:
  n1:
    network devices:
      eth0: {}
      eth1:
        default: true
  n2:
    network devices:
      eth0:
        primary: true
      eth1: {}
  n3:
    network devices:
      eth0:
        primary: true
      eth1: {}
    primary network: eth1
nodeprofiles:
  p1:
    network devices:
      eth0: {}
      eth1:
        default: true
  p2:
    network devices:
      eth0:
        primary: true
      eth1: {}
  p3:
    network devices:
      eth0:
        primary: true
      eth1: {}
    primary network: eth1
`,
		upgradedYaml: `
nodeprofiles:
  p1:
    primary network: eth1
  p2:
    primary network: eth0
  p3:
    primary network: eth1
nodes:
  n1:
    primary network: eth1
  n2:
    primary network: eth0
  n3:
    primary network: eth1
`,
	},
	{
		name:            "overlays",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
nodes:
  n1:
    runtime overlay:
    - r1
    - r2
    system overlay:
    - s1
    - s2
  n2:
    runtime overlay: r1,r2
    system overlay: s1,s2
nodeprofiles:
  p1:
    runtime overlay:
    - r1
    - r2
    system overlay:
    - s1
    - s2
  p2:
    runtime overlay: r1,r2
    system overlay: s1,s2
`,
		upgradedYaml: `
nodeprofiles:
  p1:
    runtime overlay:
      - r1
      - r2
    system overlay:
      - s1
      - s2
  p2:
    runtime overlay:
      - r1
      - r2
    system overlay:
      - s1
      - s2
nodes:
  n1:
    runtime overlay:
      - r1
      - r2
    system overlay:
      - s1
      - s2
  n2:
    runtime overlay:
      - r1
      - r2
    system overlay:
      - s1
      - s2
`,
	},
	{
		name:            "disk example",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
nodes:
  n1:
    disks:
      /dev/vda:
        wipe_table: true
        partitions:
          scratch:
            number: "1"
            should_exist: true
          swap:
            number: "2"
            size_mib: "1024"
    filesystems:
      /dev/disk/by-partlabel/scratch:
        format: btrfs
        path: /scratch
      /dev/disk/by-partlabel/swap:
        format: swap
        path: swap
`,
		upgradedYaml: `
nodeprofiles: {}
nodes:
  n1:
    disks:
      /dev/vda:
        wipe_table: true
        partitions:
          scratch:
            number: "1"
            should_exist: true
          swap:
            number: "2"
            size_mib: "1024"
    filesystems:
      /dev/disk/by-partlabel/scratch:
        format: btrfs
        path: /scratch
      /dev/disk/by-partlabel/swap:
        format: swap
        path: swap
`,
	},
	{
		name:            "add defaults",
		addDefaults:     true,
		replaceOverlays: false,
		legacyYaml: `
nodes:
  n1:
    network devices:
      default:
        ipaddr: 192.168.0.100
`,
		upgradedYaml: `
nodeprofiles:
  default:
    ipxe template: default
    ipmi:
      template: ipmitool.tmpl
    runtime overlay:
      - hosts
      - ssh.authorized_keys
      - syncuser
    system overlay:
      - wwinit
      - wwclient
      - fstab
      - hostname
      - ssh.host_keys
      - issue
      - resolv
      - udev.netname
      - systemd.netname
      - ifcfg
      - ifupdown
      - NetworkManager
      - wicked
      - ignition
    kernel:
      args:
      - quiet
      - crashkernel=no
      - net.ifnames=1
    init: /sbin/init
    root: initramfs
    resources:
      fstab:
        - spec: warewulf:/home
          file: /home
          vfstype: nfs
          mntops: defaults,nofail
        - spec: warewulf:/opt
          file: /opt
          vfstype: nfs
          mntops: defaults,noauto,nofail,ro
nodes:
  n1:
    profiles:
      - default
    network devices:
      default:
        ipaddr: 192.168.0.100
`,
	},
	{
		name:            "add defaults conflicts",
		addDefaults:     true,
		replaceOverlays: false,
		legacyYaml: `
nodeprofiles:
  default:
    system overlay:
      - wwinit
      - wwclient
      - fstab
      - hostname
      - ssh.host_keys
      - issue
      - resolv
      - udev.netname
      - systemd.netname
      - NetworkManager
    resources:
      fstab:
        - spec: warewulf:/scratch
          file: /scratch
          vfstype: nfs
          mntops: defaults,nofail
  custom: {}
nodes:
  n1:
    profiles:
      - custom
    network devices:
      default:
        ipaddr: 10.0.0.100
`,
		upgradedYaml: `
nodeprofiles:
  custom: {}
  default:
    ipmi:
      template: ipmitool.tmpl
    ipxe template: default
    runtime overlay:
      - hosts
      - ssh.authorized_keys
      - syncuser
    system overlay:
      - wwinit
      - wwclient
      - fstab
      - hostname
      - ssh.host_keys
      - issue
      - resolv
      - udev.netname
      - systemd.netname
      - NetworkManager
    kernel:
      args:
      - quiet
      - crashkernel=no
      - net.ifnames=1
    init: /sbin/init
    root: initramfs
    resources:
      fstab:
        - spec: warewulf:/scratch
          file: /scratch
          vfstype: nfs
          mntops: defaults,nofail
nodes:
  n1:
    profiles:
      - custom
    network devices:
      default:
        ipaddr: 10.0.0.100
`,
	},
	{
		name:            "replace overlays",
		addDefaults:     false,
		replaceOverlays: true,
		legacyYaml: `
nodeprofiles:
  default:
    runtime overlay:
      - generic
    system overlay:
      - wwinit
nodes:
  n1:
    runtime overlay:
      - generic
    system overlay:
      - wwinit
`,
		upgradedYaml: `
nodeprofiles:
  default:
    runtime overlay:
      - hosts
      - ssh.authorized_keys
      - syncuser
    system overlay:
      - wwinit
      - wwclient
      - fstab
      - hostname
      - ssh.host_keys
      - issue
      - resolv
      - udev.netname
      - systemd.netname
      - ifcfg
      - ifupdown
      - NetworkManager
      - wicked
      - ignition
nodes:
  n1:
    runtime overlay:
      - hosts
      - ssh.authorized_keys
      - syncuser
    system overlay:
      - wwinit
      - wwclient
      - fstab
      - hostname
      - ssh.host_keys
      - issue
      - resolv
      - udev.netname
      - systemd.netname
      - ifcfg
      - ifupdown
      - NetworkManager
      - wicked
      - ignition
`,
	},
	{
		name:            "replace overlays again",
		addDefaults:     false,
		replaceOverlays: true,
		legacyYaml: `
nodeprofiles:
  default:
    runtime overlay:
      - hosts
      - ssh.authorized_keys
      - syncuser
    system overlay:
      - wwinit
      - wwclient
      - fstab
      - hostname
      - ssh.host_keys
      - issue
      - resolv
      - udev.netname
      - systemd.netname
      - ifcfg
      - ifupdown
      - NetworkManager
      - wicked
      - ignition
nodes:
  n1:
    runtime overlay:
      - hosts
      - ssh.authorized_keys
      - syncuser
    system overlay:
      - wwinit
      - wwclient
      - fstab
      - hostname
      - ssh.host_keys
      - issue
      - resolv
      - udev.netname
      - systemd.netname
      - ifcfg
      - ifupdown
      - NetworkManager
      - wicked
      - ignition
`,
		upgradedYaml: `
nodeprofiles:
  default:
    runtime overlay:
      - hosts
      - ssh.authorized_keys
      - syncuser
    system overlay:
      - wwinit
      - wwclient
      - fstab
      - hostname
      - ssh.host_keys
      - issue
      - resolv
      - udev.netname
      - systemd.netname
      - ifcfg
      - ifupdown
      - NetworkManager
      - wicked
      - ignition
nodes:
  n1:
    runtime overlay:
      - hosts
      - ssh.authorized_keys
      - syncuser
    system overlay:
      - wwinit
      - wwclient
      - fstab
      - hostname
      - ssh.host_keys
      - issue
      - resolv
      - udev.netname
      - systemd.netname
      - ifcfg
      - ifupdown
      - NetworkManager
      - wicked
      - ignition
`,
	},
	{
		name:            "Kernel.Override (legacy)",
		addDefaults:     false,
		replaceOverlays: false,
		files: map[string]string{
			"/srv/warewulf/kernel/mykernel/version":                       "1.2.3",
			"/var/lib/warewulf/chroots/myimage/rootfs/boot/vmlinuz-1.2.3": "",
		},
		legacyYaml: `
nodeprofiles:
  default:
    container name: myimage
    kernel:
      override: mykernel
nodes:
  n1:
    container name: myimage
    kernel:
      override: mykernel
`,
		upgradedYaml: `
nodeprofiles:
  default:
    image name: myimage
    kernel:
      version: /boot/vmlinuz-1.2.3
nodes:
  n1:
    image name: myimage
    kernel:
      version: /boot/vmlinuz-1.2.3
`,
	},
	{
		name:            "Kernel.Override (upgraded)",
		addDefaults:     false,
		replaceOverlays: false,
		files: map[string]string{
			"/srv/warewulf/kernel/mykernel/version":                       "1.2.3",
			"/var/lib/warewulf/chroots/myimage/rootfs/boot/vmlinuz-1.2.3": "",
		},
		legacyYaml: `
nodeprofiles:
  default:
    container name: myimage
    kernel:
      override: /boot/vmlinuz-1.2.3
nodes:
  n1:
    container name: myimage
    kernel:
      override: /boot/vmlinuz-1.2.3
`,
		upgradedYaml: `
nodeprofiles:
  default:
    image name: myimage
    kernel:
      version: /boot/vmlinuz-1.2.3
nodes:
  n1:
    image name: myimage
    kernel:
      version: /boot/vmlinuz-1.2.3
`,
	},
	{
		name:            "Nested profiles",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
nodeprofiles:
  p1:
    profiles:
      - p2
  p2: {}
`,
		upgradedYaml: `
nodeprofiles:
  p1:
    profiles:
      - p2
  p2: {}
nodes: {}
`,
	},
	{
		name: "Legacy export mounts",
		legacyYaml: `
nodeprofiles:
  default: {}
`,
		upgradedYaml: `
nodeprofiles:
  default:
    resources:
      fstab:
        - spec: warewulf:/home
          file: /home
          vfstype: nfs
        - spec: warewulf:/opt
          file: /opt
          vfstype: nfs
nodes: {}
`,
		warewulfConf: `
nfs:
  exports:
  - /home
  - /opt
`,
	},
	{
		name: "Legacy extended export mounts",
		legacyYaml: `
nodeprofiles:
  default: {}
`,
		upgradedYaml: `
nodeprofiles:
  default:
    resources:
      fstab:
        - spec: warewulf:/home
          file: /home
          vfstype: nfs
        - spec: warewulf:/opt
          file: /opt
          mntops: defaults,ro
          vfstype: nfs
nodes: {}
`,
		warewulfConf: `
nfs:
  export paths:
  - path: /home
    mount: true
  - path: /opt
    mount options: defaults,ro
    mount: true
  - path: /var
    mount: false
    mount options: defaults
  - path: /srv
    mount options: defaults
`,
	},
	{
		name:        "Legacy extended export mounts with defaults",
		addDefaults: true,
		legacyYaml: `
nodeprofiles:
  default: {}
`,
		upgradedYaml: `
nodeprofiles:
  default:
    ipmi:
      template: ipmitool.tmpl
    ipxe template: default
    runtime overlay:
      - hosts
      - ssh.authorized_keys
      - syncuser
    system overlay:
      - wwinit
      - wwclient
      - fstab
      - hostname
      - ssh.host_keys
      - issue
      - resolv
      - udev.netname
      - systemd.netname
      - ifcfg
      - ifupdown
      - NetworkManager
      - wicked
      - ignition
    kernel:
      args:
      - quiet
      - crashkernel=no
      - net.ifnames=1
    init: /sbin/init
    root: initramfs
    resources:
      fstab:
        - spec: warewulf:/home
          file: /home
          vfstype: nfs
        - spec: warewulf:/opt
          file: /opt
          mntops: defaults,ro
          vfstype: nfs
nodes: {}
`,
		warewulfConf: `
nfs:
  export paths:
  - path: /home
    mount: true
  - path: /opt
    mount options: defaults,ro
    mount: true
  - path: /var
    mount: false
    mount options: defaults
  - path: /srv
    mount options: defaults
`,
	},
	{
		name: "Replace dracut template with IPXEMenuEntry",
		legacyYaml: `
nodeprofiles:
  default:
    ipxe template: dracut
nodes:
  n1:
    ipxe template: dracut
`,
		upgradedYaml: `
nodeprofiles:
  default:
    ipxe template: default
    tags:
      IPXEMenuEntry: dracut
nodes:
  n1:
    ipxe template: default
    tags:
      IPXEMenuEntry: dracut
`,
	},
	{
		name:            "preserve custom IPMI template",
		addDefaults:     false,
		replaceOverlays: false,
		legacyYaml: `
nodeprofiles:
  default:
    ipmi:
      template: custom-ipmi.tmpl
nodes:
  n1:
    ipmi:
      template: node-ipmi.tmpl
`,
		upgradedYaml: `
nodeprofiles:
  default:
    ipmi:
      template: custom-ipmi.tmpl
nodes:
  n1:
    ipmi:
      template: node-ipmi.tmpl
`,
	},
}

func Test_UpgradeNodesYaml(t *testing.T) {
	for _, tt := range nodesYamlUpgradeTests {
		t.Run(tt.name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			if tt.files != nil {
				for fileName, content := range tt.files {
					env.WriteFile(fileName, content)
				}
			}
			conf, err := ParseConfig([]byte(tt.warewulfConf))
			assert.NoError(t, err)
			legacy, err := ParseNodes([]byte(tt.legacyYaml))
			assert.NoError(t, err)
			upgraded := legacy.Upgrade(tt.addDefaults, tt.replaceOverlays, conf)
			upgradedYaml, _, err := upgraded.Dump()
			assert.NoError(t, err)
			assert.YAMLEq(t, tt.upgradedYaml, string(upgradedYaml))
		})
	}
}

func Test_UpgradeWarnsStartMiB(t *testing.T) {
	tests := map[string]struct {
		legacyYaml string
		warnings   []string
	}{
		"no start_mib": {
			legacyYaml: `
nodes:
  n1:
    disks:
      /dev/vda:
        wipe_table: true
        partitions:
          scratch:
            number: "1"
            size_mib: "1024"
            wipe_partition_entry: true
`,
		},
		"start_mib equal to size_mib": {
			legacyYaml: `
nodes:
  n1:
    disks:
      /dev/vda:
        partitions:
          scratch:
            number: "1"
            size_mib: "1024"
            start_mib: "1024"
`,
		},
		"start_mib and size_mib differ, with wipe settings": {
			legacyYaml: `
nodes:
  n1:
    disks:
      /dev/vda:
        wipe_table: true
        partitions:
          scratch:
            number: "1"
            size_mib: "1024"
            start_mib: "1"
            wipe_partition_entry: true
    filesystems:
      /dev/disk/by-partlabel/scratch:
        format: ext4
        path: /scratch
        wipe_filesystem: true
`,
			warnings: []string{
				"node n1: disk /dev/vda: partition scratch: Warewulf v4.7.2 and earlier placed this partition at size_mib (1024) instead of start_mib (1); v4.7.3 and later use start_mib (wipe_table, wipe_partition_entry, wipe_filesystem set: the partition may be recreated and its data lost); affects nodes using the ignition overlay; see the v4.7.3 release notes",
			},
		},
		"start_mib without size_mib": {
			legacyYaml: `
nodes:
  n1:
    disks:
      /dev/vda:
        partitions:
          scratch:
            number: "1"
            start_mib: "1"
`,
		},
		"profile": {
			legacyYaml: `
nodeprofiles:
  p1:
    disks:
      /dev/vda:
        partitions:
          swap:
            number: "2"
            size_mib: "4096"
            start_mib: "0"
`,
			warnings: []string{
				"profile p1: disk /dev/vda: partition swap: Warewulf v4.7.2 and earlier placed this partition at size_mib (4096) instead of start_mib (0); v4.7.3 and later use start_mib; affects nodes using the ignition overlay; see the v4.7.3 release notes",
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			buf := new(bytes.Buffer)
			wwlog.SetLogWriter(buf)
			defer func() {
				wwlog.SetLogWriterInfo(os.Stdout)
				wwlog.SetLogWriterErr(os.Stderr)
			}()
			legacy, err := ParseNodes([]byte(tt.legacyYaml))
			assert.NoError(t, err)
			legacy.Upgrade(false, false, nil)
			for _, warning := range tt.warnings {
				assert.Contains(t, buf.String(), warning)
			}
			assert.Equal(t, len(tt.warnings), bytes.Count(buf.Bytes(), []byte("see the v4.7.3 release notes")))
		})
	}
}

func Test_UpgradeNodesYamlHwaddr(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	conf, err := ParseConfig([]byte(""))
	assert.NoError(t, err)
	legacy, err := ParseNodes([]byte(`
nodeprofiles:
  p1:
    network devices:
      default:
        hwaddr: "not a mac"
        device: eth0
nodes:
  n1:
    network devices:
      default:
        hwaddr: aa:bb:cc:dd:ee:01
      upper:
        hwaddr: AA-BB-CC-DD-EE-02
      dotted:
        hwaddr: aabb.ccdd.ee03
      invalid:
        hwaddr: "00:00:00:00:00:01;\n}"
        device: eth3
`))
	assert.NoError(t, err)

	buf := new(bytes.Buffer)
	wwlog.SetLogWriter(buf)
	defer func() {
		wwlog.SetLogWriterInfo(os.Stdout)
		wwlog.SetLogWriterErr(os.Stderr)
	}()

	upgraded := legacy.Upgrade(false, false, conf)
	upgradedYaml, _, err := upgraded.Dump()
	assert.NoError(t, err)
	assert.YAMLEq(t, `
nodeprofiles:
  p1:
    network devices:
      default:
        device: eth0
nodes:
  n1:
    network devices:
      default:
        hwaddr: aa:bb:cc:dd:ee:01
      upper:
        hwaddr: aa:bb:cc:dd:ee:02
      dotted:
        hwaddr: aa:bb:cc:dd:ee:03
      invalid:
        device: eth3
`, string(upgradedYaml))
	assert.Contains(t, buf.String(), `profile p1 network device default: removing hwaddr "not a mac"`)
	assert.Contains(t, buf.String(), `node n1 network device invalid: removing hwaddr "00:00:00:00:00:01;\n}"`)

	_, err = node.Parse(upgradedYaml)
	assert.NoError(t, err, "the upgraded configuration loads")
}

func Test_UpgradeNodesYamlComments(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	conf, err := ParseConfig([]byte(""))
	assert.NoError(t, err)
	legacy, err := ParseNodes([]byte(`# Site nodes

WW_INTERNAL: 45 # legacy format
nodeprofiles:
  # default profile
  default:
    comment: base profile # profile comment
nodes:
  # first node
  n1:
    profiles:
    - default
    # legacy image name
    container name: rockylinux-9
`))
	assert.NoError(t, err)

	upgraded := legacy.Upgrade(false, false, conf)
	upgradedYaml, dropped, err := upgraded.Dump()
	assert.NoError(t, err)
	assert.Equal(t, `# Site nodes

nodeprofiles:
  # default profile
  default:
    comment: base profile # profile comment
nodes:
  # first node
  n1:
    profiles:
      - default
    image name: rockylinux-9
`, string(upgradedYaml))
	assert.Equal(t, []string{"WW_INTERNAL: # legacy format", "nodes.n1.container name: # legacy image name"}, dropped)
}

func Test_UpgradeNodesYamlWithoutCommentsDropsNothing(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	conf, err := ParseConfig([]byte(""))
	assert.NoError(t, err)
	legacy, err := ParseNodes([]byte(`WW_INTERNAL: 45
nodes:
  n1:
    container name: rockylinux-9
`))
	assert.NoError(t, err)

	upgraded := legacy.Upgrade(false, false, conf)
	_, dropped, err := upgraded.Dump()
	assert.NoError(t, err)
	assert.Empty(t, dropped)
}

func Test_UpgradeNodesYamlHeader(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	conf, err := ParseConfig([]byte(""))
	assert.NoError(t, err)
	legacy, err := ParseNodes([]byte(`# Cluster foo nodes
WW_INTERNAL: 43
nodes:
  n1: {}
`))
	assert.NoError(t, err)

	upgraded := legacy.Upgrade(false, false, conf)
	upgradedYaml, dropped, err := upgraded.Dump()
	assert.NoError(t, err)
	assert.Equal(t, "# Cluster foo nodes\n\nnodeprofiles: {}\nnodes:\n  n1: {}\n", string(upgradedYaml))
	assert.Empty(t, dropped)
}

func Test_UpgradeNodesYamlCommentsOnly(t *testing.T) {
	conf, err := ParseConfig([]byte("# site notes\n"))
	assert.NoError(t, err)
	legacy, err := ParseNodes([]byte("# site nodes\n# managed by ops\n"))
	assert.NoError(t, err)
	upgraded := legacy.Upgrade(false, false, conf)
	upgradedYaml, dropped, err := upgraded.Dump()
	assert.NoError(t, err)
	assert.Equal(t, "# site nodes\n# managed by ops\n\nnodeprofiles: {}\nnodes: {}\n", string(upgradedYaml))
	assert.Empty(t, dropped)
	upgradedConf, dropped, err := conf.Upgrade(false).Dump()
	assert.NoError(t, err)
	assert.Regexp(t, "^# site notes\n\n", string(upgradedConf))
	assert.Empty(t, dropped)
}
