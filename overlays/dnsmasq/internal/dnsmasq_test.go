package dnsmasq

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/warewulf/warewulf/internal/app/wwctl/overlay/show"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func Test_dnsmasqOverlay(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	env.ImportFile("etc/warewulf/nodes.conf", "nodes.conf")
	env.ImportFile("var/lib/warewulf/overlays/dnsmasq/rootfs/etc/dnsmasq.d/ww4-hosts.conf.ww", "../rootfs/etc/dnsmasq.d/ww4-hosts.conf.ww")
	env.ImportFile("var/lib/warewulf/overlays/dnsmasq/rootfs/etc/dnsmasq.d/ww4-listen.conf.ww", "../rootfs/etc/dnsmasq.d/ww4-listen.conf.ww")

	tests := []struct {
		name         string
		conf         string
		args         []string
		grubBoot     bool
		ipxeBinaries map[string]string
		interface6   string
		log          string
	}{
		{
			name: "dnsmasq:ww4-hosts.conf",
			conf: "warewulf.conf",
			args: []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-hosts.conf.ww"},
			log:  dnsmasq_hosts,
		},
		{
			name: "dnsmasq:ww4-hosts.conf(static)",
			conf: "warewulf.conf-static",
			args: []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-hosts.conf.ww"},
			log:  dnsmasq_hosts_static,
		},
		{
			name:     "dnsmasq:ww4-hosts.conf(GRUB boot)",
			conf:     "warewulf.conf",
			args:     []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-hosts.conf.ww"},
			grubBoot: true,
			log: `# http boot chooses what UEFI HTTP boot clients start: shim/grub (default) or iPXE
dhcp-boot=tag:efi-http,"http://192.168.0.1:9873/efiboot/shim.efi"
dhcp-boot=tag:x86PC,"warewulf/shim.efi"
dhcp-boot=tag:aarch64,tag:!efi-http,"warewulf/aarch64/shim.efi"
# iPXE binary will get the following configuration file
dhcp-boot=tag:iPXE,"http://192.168.0.1:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"`,
		},
		{
			name: "dnsmasq:ww4-hosts.conf(custom BIOS binary)",
			conf: "warewulf.conf",
			args: []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-hosts.conf.ww"},
			ipxeBinaries: map[string]string{
				"00:00": "bios/custom.kpxe",
				"00:07": "ipxe-snponly-x86_64.efi",
				"00:0B": "arm64-efi/snponly.efi",
			},
			log: strings.Replace(dnsmasq_hosts, dnsmasq_bios_boot, "dhcp-boot=tag:!iPXE,tag:bios,\"/warewulf/custom.kpxe\"\n", 1),
		},
		{
			name: "dnsmasq:ww4-hosts.conf(no BIOS binary)",
			conf: "warewulf.conf",
			args: []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-hosts.conf.ww"},
			ipxeBinaries: map[string]string{
				"00:07": "ipxe-snponly-x86_64.efi",
				"00:0B": "arm64-efi/snponly.efi",
			},
			log: strings.Replace(dnsmasq_hosts, dnsmasq_bios_boot, "", 1),
		},
		{
			name: "dnsmasq:ww4-hosts.conf(empty BIOS binary)",
			conf: "warewulf.conf",
			args: []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-hosts.conf.ww"},
			ipxeBinaries: map[string]string{
				"00:00": "",
				"00:07": "ipxe-snponly-x86_64.efi",
				"00:0B": "arm64-efi/snponly.efi",
			},
			log: strings.Replace(dnsmasq_hosts, dnsmasq_bios_boot, "", 1),
		},
		{
			name: "dnsmasq:ww4-hosts.conf(ra-warewulf)",
			conf: "warewulf.conf.ra-warewulf",
			args: []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-hosts.conf.ww"},
			log:  dnsmasq_hosts,
		},
		{
			name: "dnsmasq:ww4-hosts.conf(ra-unknown is treated as warewulf)",
			conf: "warewulf.conf.ra-unknown",
			args: []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-hosts.conf.ww"},
			log:  dnsmasq_hosts,
		},
		{
			name: "dnsmasq:ww4-hosts.conf(ra-no-default-route)",
			conf: "warewulf.conf.ra-no-default-route",
			args: []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-hosts.conf.ww"},
			log:  dnsmasq_hosts_ra_no_default_route,
		},
		{
			name: "dnsmasq:ww4-hosts.conf(ra-upstream)",
			conf: "warewulf.conf.ra-upstream",
			args: []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-hosts.conf.ww"},
			log:  dnsmasq_hosts_ra_upstream,
		},
		{
			name: "dnsmasq:ww4-hosts.conf(ra-upstream,static6)",
			conf: "warewulf.conf.ra-upstream-range6",
			args: []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-hosts.conf.ww"},
			log:  dnsmasq_hosts_ra_upstream_range6,
		},
		{
			name: "dnsmasq:ww4-listen.conf",
			conf: "warewulf.conf",
			args: []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-listen.conf.ww"},
			log:  dnsmasq_listen,
		},
		{
			name:       "dnsmasq:ww4-listen.conf(interface)",
			conf:       "warewulf.conf",
			args:       []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-listen.conf.ww"},
			interface6: "eth0",
			log:        dnsmasq_listen_interface,
		},
		{
			name: "dnsmasq:ww4-hosts.conf(httpboot-ipxe)",
			conf: "warewulf.conf.httpboot-ipxe",
			args: []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-hosts.conf.ww"},
			log:  dnsmasq_hosts_httpboot_ipxe,
		},
		{
			// HTTP boot clients get iPXE; PXE clients still get shim over
			// TFTP. The iPXE rule must stay last: dnsmasq uses the last
			// matching dhcp-boot.
			name:     "dnsmasq:ww4-hosts.conf(grubboot-httpboot-ipxe)",
			conf:     "warewulf.conf.httpboot-ipxe",
			args:     []string{"--render-host", "dnsmasq", "etc/dnsmasq.d/ww4-hosts.conf.ww"},
			grubBoot: true,
			log: `dhcp-match=set:efi-http-a64,option:client-arch,19
# http boot chooses what UEFI HTTP boot clients start: shim/grub (default) or iPXE
dhcp-boot=tag:efi-http,tag:efi-http-x64,tag:!iPXE,"http://192.168.0.1:9873/efiboot/ipxe-snponly-x86_64.efi"
dhcp-boot=tag:efi-http,tag:efi-http-a64,tag:!iPXE,"http://192.168.0.1:9873/efiboot/arm64-efi/snponly.efi"
dhcp-boot=tag:x86PC,"warewulf/shim.efi"
dhcp-boot=tag:aarch64,tag:!efi-http,"warewulf/aarch64/shim.efi"
# iPXE binary will get the following configuration file
dhcp-boot=tag:iPXE,"http://192.168.0.1:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"
dhcp-no-override`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env.ImportFile("etc/warewulf/warewulf.conf", tt.conf)
			conf := env.Configure()
			conf.Warewulf.GrubBootP = &tt.grubBoot
			if tt.ipxeBinaries != nil {
				conf.TFTP.IpxeBinaries = tt.ipxeBinaries
			}
			conf.Interface6 = tt.interface6
			cmd := show.GetCommand()
			cmd.SetArgs(tt.args)
			stdout := bytes.NewBufferString("")
			stderr := bytes.NewBufferString("")
			logbuf := bytes.NewBufferString("")
			cmd.SetOut(stdout)
			cmd.SetErr(stderr)
			wwlog.SetLogWriter(logbuf)
			assert.NoError(t, cmd.Execute())
			assert.Empty(t, stdout.String())
			assert.Empty(t, stderr.String())
			if tt.grubBoot {
				assert.Contains(t, logbuf.String(), tt.log)
			} else {
				assert.Equal(t, tt.log, logbuf.String())
			}
		})
	}
}

const dnsmasq_bios_boot = `dhcp-boot=tag:!iPXE,tag:bios,"/warewulf/undionly.kpxe"
`

const dnsmasq_hosts string = `backupFile: false
writeFile: true
Filename: etc/dnsmasq.d/ww4-hosts.conf
# This file was autgenerated by warewulf

# select the x86 hosts which will get the iXPE binary
dhcp-match=set:bios,option:client-arch,0   #legacy boot
dhcp-match=set:x86PC,option:client-arch, 7 #EFI x86-64
dhcp-match=set:x86PC,option:client-arch, 6 #EFI x86-64
dhcp-match=set:x86PC,option:client-arch, 9 #EFI x86-64
dhcp-match=set:aarch64,option:client-arch, 11 #EFI aarch64
dhcp-match=set:iPXE,77,"iPXE"
dhcp-userclass=set:iPXE,iPXE
dhcp-vendorclass=set:efi-http,HTTPClient
dhcp-option-force=tag:efi-http,60,HTTPClient
dhcp-match=set:efi-http-x64,option:client-arch,16
dhcp-match=set:efi-http-a64,option:client-arch,19
` + dnsmasq_bios_boot + `# http boot chooses what UEFI HTTP boot clients start: shim/grub (default) or iPXE
dhcp-boot=tag:efi-http,"http://192.168.0.1:9873/efiboot/shim.efi"
dhcp-boot=tag:x86PC,"/warewulf/ipxe-snponly-x86_64.efi"
dhcp-boot=tag:aarch64,"/warewulf/snponly.efi"
# iPXE binary will get the following configuration file
dhcp-boot=tag:iPXE,"http://192.168.0.1:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"
dhcp-no-override

# IPv6 routing announcements
enable-ra

# IPv6 matching (client-arch=61)
dhcp-match=set:x86PC,option6:61,0007   # EFI x86-64
dhcp-match=set:aarch64,option6:61,0011 # EFI aarch64
dhcp-vendorclass=set:x86PC,enterprise:343,PXEClient:Arch:00007   # EFI x86-64
dhcp-vendorclass=set:aarch64,enterprise:343,PXEClient:Arch:00011 # EFI aarch64
dhcp-match=set:efi-http6-x64,option6:61,16  # EFI x86-64 HTTP boot
dhcp-match=set:efi-http6-a64,option6:61,19  # EFI aarch64 HTTP boot

# IPv6 bootfile-url (iPXE EFI binary)
dhcp-option=tag:x86PC,option6:bootfile-url,"tftp://[2001:db8::1]/warewulf/ipxe-snponly-x86_64.efi"
dhcp-option=tag:aarch64,option6:bootfile-url,"tftp://[2001:db8::1]/warewulf/snponly.efi"
# IPv6 iPXE binary will get the following configuration file
dhcp-option=tag:iPXE,option6:bootfile-url,"http://[2001:db8::1]:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"

# define the dhcp range
dhcp-range=192.168.0.100,192.168.0.199,255.255.255.0,6h
dhcp-range=2001:db8::,ra-stateless,64,6h
`

const dnsmasq_hosts_ra_no_default_route string = `backupFile: false
writeFile: true
Filename: etc/dnsmasq.d/ww4-hosts.conf
# This file was autgenerated by warewulf

# select the x86 hosts which will get the iXPE binary
dhcp-match=set:bios,option:client-arch,0   #legacy boot
dhcp-match=set:x86PC,option:client-arch, 7 #EFI x86-64
dhcp-match=set:x86PC,option:client-arch, 6 #EFI x86-64
dhcp-match=set:x86PC,option:client-arch, 9 #EFI x86-64
dhcp-match=set:aarch64,option:client-arch, 11 #EFI aarch64
dhcp-match=set:iPXE,77,"iPXE"
dhcp-userclass=set:iPXE,iPXE
dhcp-vendorclass=set:efi-http,HTTPClient
dhcp-option-force=tag:efi-http,60,HTTPClient
dhcp-match=set:efi-http-x64,option:client-arch,16
dhcp-match=set:efi-http-a64,option:client-arch,19
` + dnsmasq_bios_boot + `# http boot chooses what UEFI HTTP boot clients start: shim/grub (default) or iPXE
dhcp-boot=tag:efi-http,"http://192.168.0.1:9873/efiboot/shim.efi"
dhcp-boot=tag:x86PC,"/warewulf/ipxe-snponly-x86_64.efi"
dhcp-boot=tag:aarch64,"/warewulf/snponly.efi"
# iPXE binary will get the following configuration file
dhcp-boot=tag:iPXE,"http://192.168.0.1:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"
dhcp-no-override

# IPv6 routing announcements
enable-ra
# interval 0 (dnsmasq's default) and router lifetime 0: advertise
# prefixes, but not as the default router
ra-param=*,0,0

# IPv6 matching (client-arch=61)
dhcp-match=set:x86PC,option6:61,0007   # EFI x86-64
dhcp-match=set:aarch64,option6:61,0011 # EFI aarch64
dhcp-vendorclass=set:x86PC,enterprise:343,PXEClient:Arch:00007   # EFI x86-64
dhcp-vendorclass=set:aarch64,enterprise:343,PXEClient:Arch:00011 # EFI aarch64
dhcp-match=set:efi-http6-x64,option6:61,16  # EFI x86-64 HTTP boot
dhcp-match=set:efi-http6-a64,option6:61,19  # EFI aarch64 HTTP boot

# IPv6 bootfile-url (iPXE EFI binary)
dhcp-option=tag:x86PC,option6:bootfile-url,"tftp://[2001:db8::1]/warewulf/ipxe-snponly-x86_64.efi"
dhcp-option=tag:aarch64,option6:bootfile-url,"tftp://[2001:db8::1]/warewulf/snponly.efi"
# IPv6 iPXE binary will get the following configuration file
dhcp-option=tag:iPXE,option6:bootfile-url,"http://[2001:db8::1]:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"

# define the dhcp range
dhcp-range=192.168.0.100,192.168.0.199,255.255.255.0,6h
dhcp-range=2001:db8::,ra-stateless,64,6h
`

const dnsmasq_hosts_ra_upstream string = `backupFile: false
writeFile: true
Filename: etc/dnsmasq.d/ww4-hosts.conf
# This file was autgenerated by warewulf

# select the x86 hosts which will get the iXPE binary
dhcp-match=set:bios,option:client-arch,0   #legacy boot
dhcp-match=set:x86PC,option:client-arch, 7 #EFI x86-64
dhcp-match=set:x86PC,option:client-arch, 6 #EFI x86-64
dhcp-match=set:x86PC,option:client-arch, 9 #EFI x86-64
dhcp-match=set:aarch64,option:client-arch, 11 #EFI aarch64
dhcp-match=set:iPXE,77,"iPXE"
dhcp-userclass=set:iPXE,iPXE
dhcp-vendorclass=set:efi-http,HTTPClient
dhcp-option-force=tag:efi-http,60,HTTPClient
dhcp-match=set:efi-http-x64,option:client-arch,16
dhcp-match=set:efi-http-a64,option:client-arch,19
` + dnsmasq_bios_boot + `# http boot chooses what UEFI HTTP boot clients start: shim/grub (default) or iPXE
dhcp-boot=tag:efi-http,"http://192.168.0.1:9873/efiboot/shim.efi"
dhcp-boot=tag:x86PC,"/warewulf/ipxe-snponly-x86_64.efi"
dhcp-boot=tag:aarch64,"/warewulf/snponly.efi"
# iPXE binary will get the following configuration file
dhcp-boot=tag:iPXE,"http://192.168.0.1:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"
dhcp-no-override

# IPv6 routing announcements
# router advertisements come from the upstream router (dhcp:ra: upstream)

# IPv6 matching (client-arch=61)
dhcp-match=set:x86PC,option6:61,0007   # EFI x86-64
dhcp-match=set:aarch64,option6:61,0011 # EFI aarch64
dhcp-vendorclass=set:x86PC,enterprise:343,PXEClient:Arch:00007   # EFI x86-64
dhcp-vendorclass=set:aarch64,enterprise:343,PXEClient:Arch:00011 # EFI aarch64
dhcp-match=set:efi-http6-x64,option6:61,16  # EFI x86-64 HTTP boot
dhcp-match=set:efi-http6-a64,option6:61,19  # EFI aarch64 HTTP boot

# IPv6 bootfile-url (iPXE EFI binary)
dhcp-option=tag:x86PC,option6:bootfile-url,"tftp://[2001:db8::1]/warewulf/ipxe-snponly-x86_64.efi"
dhcp-option=tag:aarch64,option6:bootfile-url,"tftp://[2001:db8::1]/warewulf/snponly.efi"
# IPv6 iPXE binary will get the following configuration file
dhcp-option=tag:iPXE,option6:bootfile-url,"http://[2001:db8::1]:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"

# define the dhcp range
dhcp-range=192.168.0.100,192.168.0.199,255.255.255.0,6h
dhcp-range=2001:db8::,static,64,6h
`

const dnsmasq_hosts_ra_upstream_range6 string = `backupFile: false
writeFile: true
Filename: etc/dnsmasq.d/ww4-hosts.conf
# This file was autgenerated by warewulf

# select the x86 hosts which will get the iXPE binary
dhcp-match=set:bios,option:client-arch,0   #legacy boot
dhcp-match=set:x86PC,option:client-arch, 7 #EFI x86-64
dhcp-match=set:x86PC,option:client-arch, 6 #EFI x86-64
dhcp-match=set:x86PC,option:client-arch, 9 #EFI x86-64
dhcp-match=set:aarch64,option:client-arch, 11 #EFI aarch64
dhcp-match=set:iPXE,77,"iPXE"
dhcp-userclass=set:iPXE,iPXE
dhcp-vendorclass=set:efi-http,HTTPClient
dhcp-option-force=tag:efi-http,60,HTTPClient
dhcp-match=set:efi-http-x64,option:client-arch,16
dhcp-match=set:efi-http-a64,option:client-arch,19
` + dnsmasq_bios_boot + `# http boot chooses what UEFI HTTP boot clients start: shim/grub (default) or iPXE
dhcp-boot=tag:efi-http,"http://192.168.0.1:9873/efiboot/shim.efi"
dhcp-boot=tag:x86PC,"/warewulf/ipxe-snponly-x86_64.efi"
dhcp-boot=tag:aarch64,"/warewulf/snponly.efi"
# iPXE binary will get the following configuration file
dhcp-boot=tag:iPXE,"http://192.168.0.1:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"
dhcp-no-override

# IPv6 routing announcements
# router advertisements come from the upstream router (dhcp:ra: upstream)

# IPv6 matching (client-arch=61)
dhcp-match=set:x86PC,option6:61,0007   # EFI x86-64
dhcp-match=set:aarch64,option6:61,0011 # EFI aarch64
dhcp-vendorclass=set:x86PC,enterprise:343,PXEClient:Arch:00007   # EFI x86-64
dhcp-vendorclass=set:aarch64,enterprise:343,PXEClient:Arch:00011 # EFI aarch64
dhcp-match=set:efi-http6-x64,option6:61,16  # EFI x86-64 HTTP boot
dhcp-match=set:efi-http6-a64,option6:61,19  # EFI aarch64 HTTP boot

# IPv6 bootfile-url (iPXE EFI binary)
dhcp-option=tag:x86PC,option6:bootfile-url,"tftp://[2001:db8::1]/warewulf/ipxe-snponly-x86_64.efi"
dhcp-option=tag:aarch64,option6:bootfile-url,"tftp://[2001:db8::1]/warewulf/snponly.efi"
# IPv6 iPXE binary will get the following configuration file
dhcp-option=tag:iPXE,option6:bootfile-url,"http://[2001:db8::1]:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"

# define the dhcp range
dhcp-range=192.168.0.100,192.168.0.199,255.255.255.0,6h
dhcp-range=2001:db8::100,2001:db8::1FF,6h
`

const dnsmasq_hosts_static string = `backupFile: false
writeFile: true
Filename: etc/dnsmasq.d/ww4-hosts.conf
# This file was autgenerated by warewulf

# select the x86 hosts which will get the iXPE binary
dhcp-match=set:bios,option:client-arch,0   #legacy boot
dhcp-match=set:x86PC,option:client-arch, 7 #EFI x86-64
dhcp-match=set:x86PC,option:client-arch, 6 #EFI x86-64
dhcp-match=set:x86PC,option:client-arch, 9 #EFI x86-64
dhcp-match=set:aarch64,option:client-arch, 11 #EFI aarch64
dhcp-match=set:iPXE,77,"iPXE"
dhcp-userclass=set:iPXE,iPXE
dhcp-vendorclass=set:efi-http,HTTPClient
dhcp-option-force=tag:efi-http,60,HTTPClient
dhcp-match=set:efi-http-x64,option:client-arch,16
dhcp-match=set:efi-http-a64,option:client-arch,19
` + dnsmasq_bios_boot + `# http boot chooses what UEFI HTTP boot clients start: shim/grub (default) or iPXE
dhcp-boot=tag:efi-http,"http://192.168.0.1:9873/efiboot/shim.efi"
dhcp-boot=tag:x86PC,"/warewulf/ipxe-snponly-x86_64.efi"
dhcp-boot=tag:aarch64,"/warewulf/snponly.efi"
# iPXE binary will get the following configuration file
dhcp-boot=tag:iPXE,"http://192.168.0.1:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"
dhcp-no-override

# IPv6 routing announcements
enable-ra

# IPv6 matching (client-arch=61)
dhcp-match=set:x86PC,option6:61,0007   # EFI x86-64
dhcp-match=set:aarch64,option6:61,0011 # EFI aarch64
dhcp-vendorclass=set:x86PC,enterprise:343,PXEClient:Arch:00007   # EFI x86-64
dhcp-vendorclass=set:aarch64,enterprise:343,PXEClient:Arch:00011 # EFI aarch64
dhcp-match=set:efi-http6-x64,option6:61,16  # EFI x86-64 HTTP boot
dhcp-match=set:efi-http6-a64,option6:61,19  # EFI aarch64 HTTP boot

# IPv6 bootfile-url (iPXE EFI binary)
dhcp-option=tag:x86PC,option6:bootfile-url,"tftp://[2001:db8::1]/warewulf/ipxe-snponly-x86_64.efi"
dhcp-option=tag:aarch64,option6:bootfile-url,"tftp://[2001:db8::1]/warewulf/snponly.efi"
# IPv6 iPXE binary will get the following configuration file
dhcp-option=tag:iPXE,option6:bootfile-url,"http://[2001:db8::1]:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"

# define the dhcp range
dhcp-range=192.168.0.100,192.168.0.199,255.255.255.0,6h
dhcp-range=2001:db8::100,2001:db8::1FF,6h

# hosts
dhcp-host=e6:92:39:49:7b:03,id:00:03:00:01:e6:92:39:49:7b:03,set:warewulf,192.168.3.21,[2001:db8::111],node1,infinite
dhcp-host=9a:77:29:73:14:f1,id:00:03:00:01:9a:77:29:73:14:f1,set:warewulf,192.168.3.22,[2001:db8::112],node1,infinite
dhcp-host=e6:92:39:49:7b:04,id:00:03:00:01:e6:92:39:49:7b:04,set:warewulf,192.168.3.23,[2001:db8::121],node2,infinite
`

const dnsmasq_hosts_httpboot_ipxe string = `backupFile: false
writeFile: true
Filename: etc/dnsmasq.d/ww4-hosts.conf
# This file was autgenerated by warewulf

# select the x86 hosts which will get the iXPE binary
dhcp-match=set:bios,option:client-arch,0   #legacy boot
dhcp-match=set:x86PC,option:client-arch, 7 #EFI x86-64
dhcp-match=set:x86PC,option:client-arch, 6 #EFI x86-64
dhcp-match=set:x86PC,option:client-arch, 9 #EFI x86-64
dhcp-match=set:aarch64,option:client-arch, 11 #EFI aarch64
dhcp-match=set:iPXE,77,"iPXE"
dhcp-userclass=set:iPXE,iPXE
dhcp-vendorclass=set:efi-http,HTTPClient
dhcp-option-force=tag:efi-http,60,HTTPClient
dhcp-match=set:efi-http-x64,option:client-arch,16
dhcp-match=set:efi-http-a64,option:client-arch,19
` + dnsmasq_bios_boot + `# http boot chooses what UEFI HTTP boot clients start: shim/grub (default) or iPXE
dhcp-boot=tag:efi-http,tag:efi-http-x64,tag:!iPXE,"http://192.168.0.1:9873/efiboot/ipxe-snponly-x86_64.efi"
dhcp-boot=tag:efi-http,tag:efi-http-a64,tag:!iPXE,"http://192.168.0.1:9873/efiboot/arm64-efi/snponly.efi"
dhcp-boot=tag:x86PC,"/warewulf/ipxe-snponly-x86_64.efi"
dhcp-boot=tag:aarch64,"/warewulf/snponly.efi"
# iPXE binary will get the following configuration file
dhcp-boot=tag:iPXE,"http://192.168.0.1:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"
dhcp-no-override

# IPv6 routing announcements
enable-ra

# IPv6 matching (client-arch=61)
dhcp-match=set:x86PC,option6:61,0007   # EFI x86-64
dhcp-match=set:aarch64,option6:61,0011 # EFI aarch64
dhcp-vendorclass=set:x86PC,enterprise:343,PXEClient:Arch:00007   # EFI x86-64
dhcp-vendorclass=set:aarch64,enterprise:343,PXEClient:Arch:00011 # EFI aarch64
dhcp-match=set:efi-http6-x64,option6:61,16  # EFI x86-64 HTTP boot
dhcp-match=set:efi-http6-a64,option6:61,19  # EFI aarch64 HTTP boot

# IPv6 bootfile-url (iPXE EFI binary)
dhcp-option=tag:x86PC,option6:bootfile-url,"tftp://[2001:db8::1]/warewulf/ipxe-snponly-x86_64.efi"
dhcp-option=tag:aarch64,option6:bootfile-url,"tftp://[2001:db8::1]/warewulf/snponly.efi"

# UEFI HTTP boot over IPv6. EDK2 firmware ignores the boot URL unless the DHCPv6
# vendor class (option 16) has "HTTPClient" at data offset 6. dnsmasq sends each
# item as a 2-byte length plus text and cannot send an enterprise number, so the
# 2-character item "WW" places "HTTPClient" at offset 6. The enterprise number
# that clients read is then 0x00025757, not 343; EDK2 does not check it.
dhcp-option=tag:efi-http6-x64,tag:!iPXE,option6:bootfile-url,"http://[2001:db8::1]:9873/efiboot/ipxe-snponly-x86_64.efi"
dhcp-option-force=tag:efi-http6-x64,option6:16,WW,HTTPClient
dhcp-option=tag:efi-http6-a64,tag:!iPXE,option6:bootfile-url,"http://[2001:db8::1]:9873/efiboot/arm64-efi/snponly.efi"
dhcp-option-force=tag:efi-http6-a64,option6:16,WW,HTTPClient

# IPv6 iPXE binary will get the following configuration file
dhcp-option=tag:iPXE,option6:bootfile-url,"http://[2001:db8::1]:9873/ipxe/${mac:hexhyp}?assetkey=${asset}&uuid=${uuid}"

# define the dhcp range
dhcp-range=192.168.0.100,192.168.0.199,255.255.255.0,6h
dhcp-range=2001:db8::,ra-stateless,64,6h
`

const dnsmasq_listen string = `backupFile: false
writeFile: true
Filename: etc/dnsmasq.d/ww4-listen.conf
# This file was autgenerated by warewulf

listen-address=192.168.0.1
listen-address=2001:db8::1
# no interface that is up holds 2001:db8::1; answering on all interfaces
interface=*
`

const dnsmasq_listen_interface string = `backupFile: false
writeFile: true
Filename: etc/dnsmasq.d/ww4-listen.conf
# This file was autgenerated by warewulf

listen-address=192.168.0.1
listen-address=2001:db8::1
interface=eth0
`
