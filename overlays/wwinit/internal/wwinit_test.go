package wwinit

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/warewulf/warewulf/internal/app/wwctl/overlay/show"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func Test_wwinitOverlay(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	env.ImportFile("etc/warewulf/warewulf.conf", "warewulf.conf")
	env.ImportFile("etc/warewulf/nodes.conf", "nodes.conf")
	env.Configure() // Reload configuration to pick up the changes to warewulf.conf and nodes.conf

	env.ImportFile("var/lib/warewulf/overlays/wwinit/rootfs/etc/warewulf/warewulf.conf.ww", "../rootfs/etc/warewulf/warewulf.conf.ww")
	env.ImportFile("var/lib/warewulf/overlays/wwinit/rootfs/warewulf/config.ww", "../rootfs/warewulf/config.ww")
	env.ImportFile("var/lib/warewulf/overlays/wwinit/rootfs/warewulf/init.d/50-ipmi.ww", "../rootfs/warewulf/init.d/50-ipmi.ww")
	env.ImportFile("var/lib/warewulf/overlays/wwinit/rootfs/warewulf/mounts.ww", "../rootfs/warewulf/mounts.ww")

	tests := []struct {
		name string
		args []string
		log  string
	}{
		{
			name: "wwinit:warewulf.conf.ww",
			args: []string{"--render", "node1", "wwinit", "etc/warewulf/warewulf.conf.ww"},
			log:  wwinit_warewulf_conf,
		},
		{
			name: "wwinit:config.ww",
			args: []string{"--render", "node1", "wwinit", "warewulf/config.ww"},
			log:  wwinit_config,
		},
		{
			name: "wwinit:config.ww without IPMI",
			args: []string{"--render", "node2", "wwinit", "warewulf/config.ww"},
			log:  wwinit_config_without_ipmi,
		},
		{
			name: "wwinit:50-ipmi.ww",
			args: []string{"--render", "node1", "wwinit", "warewulf/init.d/50-ipmi.ww"},
			log:  wwinit_50_ipmi,
		},
		{
			name: "wwinit:50-ipmi.ww with profile channel and node slot",
			args: []string{"--render", "node2", "wwinit", "warewulf/init.d/50-ipmi.ww"},
			log: strings.NewReplacer(
				"channel=1\nuser_slot=2\n", "channel=7\nuser_slot=4\n",
				"speed=115.2\n", "speed=38.4\n",
			).Replace(wwinit_50_ipmi),
		},
		{
			name: "wwinit:mounts.ww",
			args: []string{"--render", "node1", "wwinit", "warewulf/mounts.ww"},
			log:  wwinit_mounts,
		},
		{
			name: "wwinit:mounts_ignition.ww",
			args: []string{"--render", "node2", "wwinit", "warewulf/mounts.ww"},
			log:  wwinit_mounts_ignition,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := show.GetCommand()
			cmd.SetArgs(tt.args)
			stdout := bytes.NewBufferString("")
			stderr := bytes.NewBufferString("")
			logbuf := bytes.NewBufferString("")
			cmd.SetOut(stdout)
			cmd.SetErr(stderr)
			wwlog.SetLogWriter(logbuf)
			err := cmd.Execute()
			assert.NoError(t, err)
			assert.Empty(t, stdout.String())
			assert.Empty(t, stderr.String())
			assert.Equal(t, tt.log, logbuf.String())
		})
	}
}

func TestIPMISelectorTags(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	const hook = "warewulf/init.d/50-ipmi.ww"
	env.ImportFile("var/lib/warewulf/overlays/wwinit/rootfs/"+hook, "../rootfs/"+hook)

	for _, tt := range []struct {
		tag, value, selection string
	}{
		{"channel", "1", "channel=1\nuser_slot=2"},
		{"channel", "11", "channel=11\nuser_slot=2"},
		{"user-slot", "2", "channel=1\nuser_slot=2"},
		{"user-slot", "63", "channel=1\nuser_slot=63"},
		{"channel", "", ""},
		{"channel", "0", ""},
		{"channel", "12", ""},
		{"channel", "01", ""},
		{"channel", "2\n", ""},
		{"user-slot", "", ""},
		{"user-slot", "1", ""},
		{"user-slot", "64", ""},
		{"user-slot", "abc", ""},
		{"user-slot", "+4", ""},
	} {
		t.Run(fmt.Sprintf("%s=%q", tt.tag, tt.value), func(t *testing.T) {
			env.WriteFile("etc/warewulf/nodes.conf", fmt.Sprintf(
				"nodes:\n  n1:\n    ipmi:\n      tags:\n        %s: %q\n", tt.tag, tt.value))
			cmd := show.GetCommand()
			cmd.SetArgs([]string{"--quiet", "--render", "n1", "wwinit", hook})
			cmd.SilenceErrors = true
			cmd.SilenceUsage = true
			var output bytes.Buffer
			wwlog.SetLogWriter(&output)
			err := cmd.Execute()
			if tt.selection == "" {
				require.ErrorContains(t, err, "IPMI tag "+tt.tag+" must be a decimal integer")
				assert.Empty(t, output.String())
			} else {
				require.NoError(t, err)
				assert.Contains(t, output.String(), "\n"+tt.selection+"\n")
			}
		})
	}
}

const wwinit_warewulf_conf string = `backupFile: true
writeFile: true
Filename: etc/warewulf/warewulf.conf
ipaddr: 192.168.0.1/24
netmask: 255.255.255.0
network: 192.168.0.0
warewulf:
  port: 9873
  secure: false
  update interval: 60
  autobuild overlays: true
  host overlay: true
dhcp:
  enabled: true
  range start: 192.168.0.100
  range end: 192.168.0.199
tftp:
  enabled: false
nfs:
  enabled: true
  export paths:
  - path: /home
    export options: rw,sync
  - path: /opt
    export options: ro,sync,no_root_squash
`

const wwinit_config string = `backupFile: true
writeFile: true
Filename: warewulf/config
WWIMAGE=rockylinux-9
WWHOSTNAME=node1
WWROOT=initramfs
WWINIT=/sbin/init
WWIPMI_IPADDR="192.168.4.21"
WWIPMI_NETMASK="255.255.255.0"
WWIPMI_GATEWAY="192.168.4.1"
WWIPMI_USER="user"
WWIPMI_PASSWORD="password"
WWIPMI_WRITE="true"
WWTLS=false
WWTLSPORT=9874
WWIPADDR=192.168.0.1
`

const wwinit_config_without_ipmi string = `backupFile: true
writeFile: true
Filename: warewulf/config
WWIMAGE=rockylinux-9
WWHOSTNAME=node2
WWROOT=initramfs
WWINIT=/sbin/init
WWIPMI_IPADDR=""
WWIPMI_NETMASK=""
WWIPMI_GATEWAY=""
WWIPMI_USER=""
WWIPMI_PASSWORD=""
WWIPMI_WRITE="false"
WWTLS=false
WWTLSPORT=9874
WWIPADDR=192.168.0.1
`

const wwinit_50_ipmi string = `backupFile: true
writeFile: true
Filename: warewulf/init.d/50-ipmi
#!/bin/sh

. /warewulf/config

export PATH=/usr/bin:/bin:/usr/sbin:/sbin

echo "Warewulf prescript: IPMI"
echo

if [ "$WWIPMI_WRITE" != "true" ]; then
    echo "IPMI write not configured: skipping"
    exit
fi

echo "Loading IPMI kernel modules..."
modprobe ipmi_si ipmi_ssif ipmi_devintf ipmi_msghandler || (
    echo "Unable to load IPMI kernel modules: skipping IPMI configuration"
    exit
)

if [ ! -e /dev/ipmi0 ]; then
    echo "/dev/ipmi0 does not exist; creating..."
    sleep 1
    ipmi_dev=$(grep ipmidev /proc/devices | awk '{ print $1 }')
    mknod -m 0666 /dev/ipmi0 c "$ipmi_dev" 0
fi

command -v ipmitool >/dev/null 2>&1 || (
    echo "ipmitool is not available: skipping IPMI configuration"
    exit
)

channel=1
user_slot=2
lan_info=$(ipmitool lan print "$channel") || {
    echo "Unable to read IPMI LAN channel $channel: skipping IPMI configuration"
    exit 1
}
user_list=$(ipmitool -c user list "$channel") || {
    echo "Unable to list IPMI users on channel $channel: skipping IPMI configuration"
    exit 1
}
prev_user=$(printf '%s\n' "$user_list" | awk -F, -v slot="$user_slot" '
    NF >= 2 && $1 == slot { print $2; found = 1; exit }
    END { if (!found) exit 1 }
') || {
    echo "IPMI user slot $user_slot is unavailable on channel $channel: skipping IPMI configuration"
    exit 1
}

if [ -n "$WWIPMI_VLAN" ]; then
    prev_vlan=$(echo "$lan_info" | grep "^802.1q VLAN ID *:" | awk -F': ' '{print $2 }')
    if [ "$prev_vlan" == "$WWIPMI_VLAN" ] || [ "$prev_vlan" = "Disabled" -a "$WWIPMI_VLAN" = off ]; then
        echo "IPMI VLAN: $WWIPMI_VLAN"
    else
        echo "IPMI VLAN: $prev_vlan -> $WWIPMI_VLAN"
        ipmitool lan set "$channel" vlan id "$WWIPMI_VLAN"
    fi
fi

if [ -n "$WWIPMI_IPADDR" ]; then
    prev_ip=$(echo "$lan_info" | grep "^IP Address *:" | awk -F': ' '{ print $2 }')
    if [ "$prev_ip" != "$WWIPMI_IPADDR" ]; then
        echo "IPMI IP address: $prev_ip -> $WWIPMI_IPADDR"
        ipmitool lan set "$channel" ipsrc static
        ipmitool lan set "$channel" ipaddr "$WWIPMI_IPADDR"
        ipmitool lan set "$channel" access on
    else
        echo "IPMI IP address: $WWIPMI_IPADDR"
    fi
fi

if [ -n "$WWIPMI_NETMASK" ]; then
    prev_netmask=$(echo "$lan_info" | grep "^Subnet Mask *:" | awk -F': ' '{ print $2 }')
    if [ "$prev_netmask" != "$WWIPMI_NETMASK" ]; then
        echo "IPMI netmask: $prev_netmask -> $WWIPMI_NETMASK"
        ipmitool lan set "$channel" netmask $WWIPMI_NETMASK
    else
        echo "IPMI netmask: $WWIPMI_NETMASK"
    fi
fi

if [ -n "$WWIPMI_GATEWAY" ]; then
    prev_gateway=$(echo "$lan_info" | grep "^Default Gateway IP *:" | awk -F': ' '{ print $2 }')
    if [ "$prev_gateway" != "$WWIPMI_GATEWAY" ]; then
        echo "IPMI gateway: $prev_gateway -> $WWIPMI_GATEWAY"
        ipmitool lan set "$channel" defgw ipaddr "$WWIPMI_GATEWAY"
    else
        echo "IPMI gateway: $WWIPMI_GATEWAY"
    fi
fi

if [ -n "$WWIPMI_USER" ]; then
    if [ "$prev_user" != "$WWIPMI_USER" ]; then
        ipmitool user set name "$user_slot" "$WWIPMI_USER"
        ipmitool user priv "$user_slot" 4 "$channel"
        ipmitool user enable "$user_slot"
        echo "IPMI username: $prev_user -> $WWIPMI_USER"
    else
        echo "IPMI username: $WWIPMI_USER"
    fi
fi

if [ -n "$WWIPMI_PASSWORD" ]; then
    ipmitool user test "$user_slot" 20 "$WWIPMI_PASSWORD" >/dev/null || ipmitool user test "$user_slot" 16 "$WWIPMI_PASSWORD" >/dev/null
    if [ $? -ne 0 ]; then
        ipmitool user set password "$user_slot" "$WWIPMI_PASSWORD"
        ipmitool user priv "$user_slot" 4 "$channel"
        ipmitool user enable "$user_slot"
        echo "IPMI password: [updated]"
    else
        echo "IPMI password: [unchanged]"
    fi
fi

echo "Configuring Serial over LAN..."
ipmitool channel setaccess "$channel" "$user_slot" link=on ipmi=on callin=on privilege=4
ipmitool sol set force-encryption true "$channel"
ipmitool sol set force-authentication true "$channel"
ipmitool sol set privilege-level admin "$channel"
ipmitool sol payload enable "$channel" "$user_slot"
ipmitool sol set enabled true "$channel" 1
speed=115.2
ipmitool sol set non-volatile-bit-rate $speed "$channel"
ipmitool sol set volatile-bit-rate $speed "$channel"
`

const wwinit_mounts string = `backupFile: true
writeFile: true
Filename: warewulf/mounts

/dev/sda1 ext4 /mnt/foo
`

const wwinit_mounts_ignition string = `backupFile: true
writeFile: true
Filename: warewulf/mounts

/dev/sdb1 ext4 /mnt/bar
`
