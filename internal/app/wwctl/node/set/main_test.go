package set

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/warewulfd"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func Test_Node_Set(t *testing.T) {
	tests := map[string]struct {
		args        []string
		wantErr     bool
		inDB        string
		outDB       string
		imageSource string
	}{
		"--profile=foo": {
			args:    []string{"--profile=foo", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - foo`,
		},
		"--comment=UNDEF": {
			args:    []string{"--comment=UNDEF", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n01:
    comment: foo
    profiles:
    - default`,
			outDB: `
nodeprofiles: {}
nodes:
  n01:
    profiles:
    - default`,
		},
		"--ipmiwrite=true": {
			args:    []string{"--ipmiwrite", "true", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n01: {}`,
			outDB: `
nodeprofiles: {}
nodes:
  n01:
    ipmi:
      write: "true"`,
		},
		"--ipmiwrite": {
			args:    []string{"--ipmiwrite", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n01: {}`,
			outDB: `
nodeprofiles: {}
nodes:
  n01:
    ipmi:
      write: "true"`,
		},
		"--ipmiwrite=UNDEF": {
			args:    []string{"--ipmiwrite=UNDEF", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n01:
    ipmi:
      write: "true"`,
			outDB: `
nodeprofiles: {}
nodes:
  n01: {}`,
		},
		"--ipmiwrite=false": {
			args:    []string{"--ipmiwrite=false", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n01: {}`,
			outDB: `
nodeprofiles: {}
nodes:
  n01:
    ipmi:
      write: "false"`,
		},
		"--ipmiwrite=false (override)": {
			args:    []string{"--ipmiwrite=false", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    ipmi:
      write: "true"
nodes:
  n01:
    profiles:
    - default`,
			outDB: `
nodeprofiles:
  default:
    ipmi:
      write: "true"
nodes:
  n01:
    profiles:
    - default
    ipmi:
      write: "false"`,
		},
		"--nettagadd": {
			args:    []string{"--nettagadd=dns=1.1.1.1", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n01: {}`,
			outDB: `
nodeprofiles: {}
nodes:
  n01:
    network devices:
      default:
        tags:
          dns: 1.1.1.1`,
		},
		"--nettagdel": {
			args:    []string{"--nettagdel=dns1,dns2", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n01:
    network devices:
      default:
        tags:
          dns1: 1.1.1.1
          dns2: 2.2.2.2`,
			outDB: `
nodeprofiles: {}
nodes:
  n01: {}`,
		},
		"--tagadd does not add network tags": {
			args:    []string{"--tagadd=foo=bar", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n01:
    network devices:
      default:
        device: eth0
        tags:
          dns1: 1.1.1.1`,
			outDB: `
nodeprofiles: {}
nodes:
  n01:
    network devices:
      default:
        device: eth0
        tags:
          dns1: 1.1.1.1
    tags:
      foo: bar`,
		},
		"--tagadd with --netdev does not add network tags": {
			args:    []string{"--tagadd=foo=bar", "--netdev=eth1", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n01:
    network devices:
      default:
        device: eth0
        tags:
          dns1: 1.1.1.1`,
			outDB: `
nodeprofiles: {}
nodes:
  n01:
    network devices:
      default:
        device: eth1
        tags:
          dns1: 1.1.1.1
    tags:
      foo: bar`,
		},
		"--tagadd with --nettagadd": {
			args:    []string{"--tagadd=foo=bar", "--nettagadd=dns2=1.0.0.1", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n01:
    network devices:
      default:
        device: eth0
        tags:
          dns1: 1.1.1.1`,
			outDB: `
nodeprofiles: {}
nodes:
  n01:
    network devices:
      default:
        device: eth0
        tags:
          dns1: 1.1.1.1
          dns2: 1.0.0.1
    tags:
      foo: bar`,
		},
		"--tagadd with new --netname": {
			args:    []string{"--tagadd=foo=bar", "--netname=ib0", "--netdev=ib0", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n01:
    network devices:
      default:
        device: eth0
        tags:
          dns1: 1.1.1.1`,
			outDB: `
nodeprofiles: {}
nodes:
  n01:
    network devices:
      default:
        device: eth0
        tags:
          dns1: 1.1.1.1
      ib0:
        device: ib0
    tags:
      foo: bar`,
		},
		"--netdel with --nettagadd": {
			args:    []string{"--netname=ib0", "--netdel=ib0", "--nettagadd=mtu=9000", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n01:
    network devices:
      ib0:
        device: ib0`,
			outDB: `
nodeprofiles: {}
nodes:
  n01: {}`,
		},
		"deprecated aliases": {
			args:        []string{"--container=img", "--wwinit=sys", "--runtime=rt", "n01"},
			wantErr:     false,
			imageSource: "img",
			inDB: `
nodeprofiles: {}
nodes:
  n01: {}`,
			outDB: `
nodeprofiles: {}
nodes:
  n01:
    image name: img
    system overlay:
      - sys
    runtime overlay:
      - rt`,
		},
		"single node change profile": {
			args:    []string{"--profile=foo", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - foo`,
		},
		"multiple nodes change profile": {
			args:    []string{"--profile=foo", "n0[1-2]"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
  n02:
    profiles:
    - default`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - foo
  n02:
    profiles:
    - foo`,
		},
		"single node set ipmitag": {
			args:    []string{"--ipmitagadd", "foo=baar", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    ipmi:
      tags:
        foo: baar`,
		},
		"single node delete tag": {
			args:    []string{"--tagdel", "tag1", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    tags:
      tag1: value1
      tag2: value2`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    tags:
      tag2: value2`,
		},
		"single node add tag": {
			args:    []string{"--tagadd", "tag1=foobaar", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default: {}
nodes:
  n01: {}`,
			outDB: `
nodeprofiles:
  default: {}
nodes:
  n01:
    tags:
      tag1: foobaar`,
		},
		"single node add tag with netdev": {
			args:    []string{"--tagadd", "tag1=foobaar", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default: {}
nodes:
  n01:
    network devices:
      default:
        ipaddr: 172.16.130.101`,
			outDB: `
nodeprofiles:
  default: {}
nodes:
  n01:
    tags:
      tag1: foobaar
    network devices:
      default:
        ipaddr: 172.16.130.101`,
		},
		"single node set onboot": {
			args:    []string{"--netname", "default", "--onboot=true", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default: {}
nodes:
  n01:
    network devices:
      default:
        ipaddr: 172.16.130.101`,
			outDB: `
nodeprofiles:
  default: {}
nodes:
  n01:
    network devices:
      default:
        ipaddr: 172.16.130.101
        onboot: "true"`,
		},

		"single node set fs,part and disk": {
			args:    []string{"--fsname=var", "--fspath=/var", "--fsformat=btrfs", "--partname=var", "--partnumber=1", "--diskname=/dev/vda", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda:
        partitions:
          var:
            number: "1"
    filesystems:
      /dev/disk/by-partlabel/var:
        format: btrfs
        path: /var`,
		},
		"single delete not existing fs": {
			args:    []string{"--fsdel=foo", "n01"},
			wantErr: true,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda:
        partitions:
          var:
            number: "1"
        path: /var
    filesystems:
      /dev/disk/by-partlabel/var:
        format: btrfs
        path: /var`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda:
        partitions:
          var:
            number: "1"
    filesystems:
      /dev/disk/by-partlabel/var:
        format: btrfs
        path: /var`,
		},
		"single node delete existing fs": {
			args:    []string{"--fsdel=/dev/disk/by-partlabel/var", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda:
        partitions:
          var:
            number: "1"
        path: /var
    filesystems:
      /dev/disk/by-partlabel/var:
        format: btrfs
        path: /var`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda:
        partitions:
          var:
            number: "1"`,
		},
		"single node delete existing partition": {
			args:    []string{"--partdel=var", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda:
        partitions:
          var:
            number: "1"
        path: /var
    filesystems:
      /dev/disk/by-partlabel/var:
        format: btrfs
        path: /var`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda: {}
    filesystems:
      /dev/disk/by-partlabel/var:
        format: btrfs
        path: /var`,
		},
		"single node delete partition scoped to diskname": {
			args:    []string{"--partdel=var", "--diskname=/dev/vda", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda:
        partitions:
          var:
            number: "1"
      /dev/vdb:
        partitions:
          var:
            number: "1"`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda: {}
      /dev/vdb:
        partitions:
          var:
            number: "1"`,
		},
		"single node delete partition unscoped removes from all disks": {
			args:    []string{"--partdel=var", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda:
        partitions:
          var:
            number: "1"
      /dev/vdb:
        partitions:
          var:
            number: "1"`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda: {}
      /dev/vdb: {}`,
		},
		"single node delete partition unscoped skips disks without it": {
			args:    []string{"--partdel=var", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda:
        partitions:
          var:
            number: "1"
      /dev/vdb:
        partitions:
          boot:
            number: "2"`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda: {}
      /dev/vdb:
        partitions:
          boot:
            number: "2"`,
		},
		"single node delete partition unscoped errors when not found": {
			args:    []string{"--partdel=nonexistent", "n01"},
			wantErr: true,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda:
        partitions:
          var:
            number: "1"`,
		},
		"single node delete existing disk": {
			args:    []string{"--diskdel=/dev/vda", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    disks:
      /dev/vda:
        partitions:
          var: {}
        path: /var
    filesystems:
      /dev/disk/by-partlabel/var:
        format: btrfs
        path: /var`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    filesystems:
      /dev/disk/by-partlabel/var:
        format: btrfs
        path: /var`,
		},
		"single node set mtu": {
			args:    []string{"--mtu", "1234", "--netname=mynet", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
nodes:
  n01:
    profiles:
    - default
    network devices:
      mynet:
        mtu: "1234"`,
		},
		"single node set tag": {
			args:    []string{"--tagadd", "nodetag1=nodevalue1", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  p1:
    comment: testit 1
    tags:
      p1tag1: p1val1
  p2:
    comment: testit 1
    tags:
      p2tag2: p1val2
nodes:
  n01:
    profiles:
    - p1
    - p2`,
			outDB: `
nodeprofiles:
  p1:
    comment: testit 1
    tags:
      p1tag1: p1val1
  p2:
    comment: testit 1
    tags:
      p2tag2: p1val2
nodes:
  n01:
    profiles:
    - p1
    - p2
    tags:
      nodetag1: nodevalue1`,
		},
		"single node set comma in comment": {
			args:    []string{"n01", "--comment", "This is a , comment"},
			wantErr: false,
			inDB: `nodes:
  n01:
    comment: old comment`,
			outDB: `
nodeprofiles: {}
nodes:
  n01:
    comment: This is a , comment`,
		},
		"--tagadd (one)": {
			args:    []string{"--tagadd=email=node", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
    tags:
      email: profile
nodes:
  n01:
    profiles:
    - default`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
    tags:
      email: profile
nodes:
  n01:
    profiles:
    - default
    tags:
      email: node`,
		},
		"--tagadd (second)": {
			args:    []string{"--tagadd=newtag=newval", "n01"},
			wantErr: false,
			inDB: `
nodeprofiles:
  default:
    comment: testit
    tags:
      email: profile
nodes:
  n01:
    profiles:
    - default
    tags:
      email: node`,
			outDB: `
nodeprofiles:
  default:
    comment: testit
    tags:
      email: profile
nodes:
  n01:
    profiles:
    - default
    tags:
      email: node
      newtag: newval`,
		},
		"--image=UNDEF": {
			args:    []string{"--image=UNDEF", "n1"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n1:
    image: rockylinux-9`,
			outDB: `
nodeprofiles: {}
nodes:
  n1: {}`,
		},
		"--image=UNSET": {
			args:    []string{"--image=UNSET", "n1"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n1:
    image: rockylinux-9`,
			outDB: `
nodeprofiles: {}
nodes:
  n1: {}`,
		},
		"--hwaddr is stored in canonical form": {
			args:    []string{"--hwaddr=AA-BB-CC-DD-EE-FF", "n1"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n1: {}`,
			outDB: `
nodeprofiles: {}
nodes:
  n1:
    network devices:
      default:
        hwaddr: aa:bb:cc:dd:ee:ff`,
		},
		"--hwaddr=UNDEF (unset)": {
			args:    []string{"--hwaddr=UNDEF", "n1"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n1:
    network devices:
      default:
        hwaddr: aa:bb:cc:dd:ee:ff`,
			outDB: `
nodeprofiles: {}
nodes:
  n1: {}`,
		},
		"--hwaddr invalid": {
			args:    []string{"--hwaddr=00:00:00:00:00:01;", "n1"},
			wantErr: true,
			inDB: `
nodeprofiles: {}
nodes:
  n1: {}`,
		},
		"--ipaddr=0.0.0.0 (unset)": {
			args:    []string{"--ipaddr=0.0.0.0", "n1"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n1:
    network devices:
      default:
        ipadddr: 192.168.0.1`,
			outDB: `
nodeprofiles: {}
nodes:
  n1: {}`,
		},
		"--partwipe": {
			args:    []string{"--partwipe", "--partname=var", "--diskname=/dev/vda", "n01"},
			wantErr: false,
			inDB: `
nodes:
  n01:
    disks:
      /dev/vda:
        partitions:
          var:
            number: "1"`,
			outDB: `
nodeprofiles: {}
nodes:
  n01:
    disks:
      /dev/vda:
        partitions:
          var:
            number: "1"
            wipe_partition_entry: true`,
		},
		"--all modifies all nodes": {
			args:    []string{"--all", "--comment=batch-update"},
			wantErr: false,
			inDB: `
nodeprofiles: {}
nodes:
  n01: {}
  n02: {}`,
			outDB: `
nodeprofiles: {}
nodes:
  n01:
    comment: batch-update
  n02:
    comment: batch-update`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			env.WriteFile("etc/warewulf/nodes.conf", tt.inDB)
			if tt.imageSource != "" {
				env.MkdirAll(filepath.Join(testenv.WWChrootdir, tt.imageSource, "rootfs"))
			}
			warewulfd.SetNoDaemon()

			baseCmd := GetCommand()
			args := append(tt.args, "--yes")
			baseCmd.SetArgs(args)
			buf := new(bytes.Buffer)
			baseCmd.SetOut(buf)
			baseCmd.SetErr(buf)
			err := baseCmd.Execute()
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				content := env.ReadFile("etc/warewulf/nodes.conf")
				assert.YAMLEq(t, tt.outDB, content)
			}
		})
	}
}

func Test_Node_Set_Rejects_Missing_Image(t *testing.T) {
	const config = `nodeprofiles: {}
nodes:
  n01:
    image name: rockylinux-9
`
	for _, flag := range []string{"--image", "-C"} {
		t.Run(flag, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			env.WriteFile("etc/warewulf/nodes.conf", config)
			warewulfd.SetNoDaemon()

			cmd := GetCommand()
			cmd.SetArgs([]string{"n01", flag, "missing-image", "--yes"})
			buf := new(bytes.Buffer)
			cmd.SetOut(buf)
			cmd.SetErr(buf)
			assert.EqualError(t, cmd.Execute(), `image "missing-image" does not exist`)
			assert.Equal(t, config, env.ReadFile("etc/warewulf/nodes.conf"))
		})
	}
}

func Test_Node_Set_ReferenceWarnings(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	env.MkdirAll(filepath.Join(testenv.WWOverlaydir, "site"))
	env.WriteFile("etc/warewulf/nodes.conf", `nodeprofiles:
  default:
    system overlay: [inherited]
nodes:
  n01:
    profiles: [default, stale]
    system overlay: [old]
  n02:
    profiles: [stale]
    system overlay: [old]`)
	warewulfd.SetNoDaemon()
	var warnings bytes.Buffer
	wwlog.SetLogWriterErr(&warnings)
	defer wwlog.SetLogWriterErr(os.Stderr)

	cmd := GetCommand()
	cmd.SetArgs([]string{"n[01-02]", "--profile=default,stale,absent,~excluded", "--system-overlays=old,site,missing", "--yes"})
	assert.NoError(t, cmd.Execute())
	assert.Contains(t, warnings.String(), `profile "absent" does not exist`)
	assert.Contains(t, warnings.String(), `system overlay "missing" does not exist`)
	assert.Equal(t, 2, bytes.Count(warnings.Bytes(), []byte("WARN")))
	assert.YAMLEq(t, `nodeprofiles:
  default:
    system overlay: [inherited]
nodes:
  n01:
    profiles: [default, stale, absent, ~excluded]
    system overlay: [old, site, missing]
  n02:
    profiles: [default, stale, absent, ~excluded]
    system overlay: [old, site, missing]`, env.ReadFile("etc/warewulf/nodes.conf"))

	warnings.Reset()
	cmd = GetCommand()
	cmd.SetArgs([]string{"n01", "--comment=updated", "--yes"})
	assert.NoError(t, cmd.Execute())
	assert.Empty(t, warnings.String())
}

func Test_Node_Set_OverlayFlags(t *testing.T) {
	for flag, kind := range map[string]string{"--wwinit": "system", "-O": "system", "--runtime": "runtime", "-R": "runtime"} {
		t.Run(flag, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			env.WriteFile("etc/warewulf/nodes.conf", `nodes:
  n01:
    system overlay: [old]
    runtime overlay: [old]
  n02: {}
  n03: {}`)
			warewulfd.SetNoDaemon()
			var warnings bytes.Buffer
			wwlog.SetLogWriterErr(&warnings)
			defer wwlog.SetLogWriterErr(os.Stderr)

			cmd := GetCommand()
			cmd.SetArgs([]string{"n[01-03]", flag, "old", "--yes"})
			assert.NoError(t, cmd.Execute())
			assert.Contains(t, warnings.String(), kind+` overlay "old" does not exist`)
			assert.Equal(t, 1, bytes.Count(warnings.Bytes(), []byte("WARN")))
		})
	}
}

func Test_Node_Set_DeclineReferenceChange(t *testing.T) {
	// promptui reads the process's stdin and writes the prompt to stdout.
	if os.Getenv("WWCTL_TEST_DECLINE") == "" {
		test := exec.Command(os.Args[0], "-test.run=^Test_Node_Set_DeclineReferenceChange$")
		test.Env = append(os.Environ(), "WWCTL_TEST_DECLINE=1")
		test.Stdin = strings.NewReader("n\n")
		output, err := test.CombinedOutput()
		assert.NoError(t, err, "%s", output)
		warn := bytes.Index(output, []byte(`system overlay "missing" does not exist`))
		prompt := bytes.Index(output, []byte("Apply these changes"))
		assert.True(t, warn >= 0 && prompt > warn, "%s", output)
		return
	}

	env := testenv.New(t)
	defer env.RemoveAll()
	const config = "nodes:\n  n01: {}\n"
	env.WriteFile("etc/warewulf/nodes.conf", config)
	warewulfd.SetNoDaemon()
	cmd := GetCommand()
	cmd.SetArgs([]string{"n01", "--system-overlays=missing"})
	assert.NoError(t, cmd.Execute())
	assert.Equal(t, config, env.ReadFile("etc/warewulf/nodes.conf"))
}

func Test_Node_Set_Nettagdel_Warning(t *testing.T) {
	inherited := `
nodeprofiles:
  default:
    network devices:
      default:
        device: eth0
        tags:
          dns1: 1.1.1.1
nodes:
  n01:
    profiles:
    - default`
	tests := map[string]struct {
		args []string
		inDB string
		warn string
	}{
		"inherited network device": {
			args: []string{"--nettagdel=dns1", "n01"},
			inDB: inherited,
			warn: "Node: n01, network device default is not defined on this node; no network tags deleted",
		},
		"undefined network device": {
			args: []string{"--netname=ib0", "--nettagdel=dns1", "n01"},
			inDB: inherited,
			warn: "Node: n01, network device ib0 is not defined on this node; no network tags deleted",
		},
		"deleted network device": {
			args: []string{"--netname=ib0", "--netdel=ib0", "--nettagdel=dns1", "n01"},
			inDB: `
nodeprofiles: {}
nodes:
  n01:
    network devices:
      ib0:
        device: ib0
        tags:
          dns1: 1.1.1.1`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			env.WriteFile("etc/warewulf/nodes.conf", tt.inDB)
			warewulfd.SetNoDaemon()
			buf := new(bytes.Buffer)
			wwlog.SetLogWriter(buf)
			defer wwlog.SetLogWriterInfo(os.Stdout)
			defer wwlog.SetLogWriterErr(os.Stderr)
			baseCmd := GetCommand()
			baseCmd.SetArgs(append(tt.args, "--yes"))
			baseCmd.SetOut(buf)
			baseCmd.SetErr(buf)
			assert.NoError(t, baseCmd.Execute())
			if tt.warn != "" {
				assert.Contains(t, buf.String(), tt.warn)
			} else {
				assert.NotContains(t, buf.String(), "is not defined")
			}
		})
	}
}

func Test_Node_Set_TPMWarnings(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	env.WriteFile("etc/warewulf/nodes.conf", `nodes:
  n01: {}`)
	tlsOff := false
	warewulfconf.Get().Warewulf.TLSEnabledP = &tlsOff
	warewulfd.SetNoDaemon()
	logs := new(bytes.Buffer)
	wwlog.SetLogWriter(logs)
	defer wwlog.SetLogWriter(os.Stdout)

	baseCmd := GetCommand()
	baseCmd.SetArgs([]string{"--tpm=true", "n01", "--yes"})
	baseCmd.SetOut(new(bytes.Buffer))
	assert.NoError(t, baseCmd.Execute())
	assert.Contains(t, logs.String(), "TPM attestation requires TLS")
	assert.Contains(t, logs.String(), "TPM attestation requires GRUB boot")
	assert.Contains(t, env.ReadFile("etc/warewulf/nodes.conf"), "tpm: true", "the setting is still applied")

	logs.Reset()
	baseCmd = GetCommand()
	baseCmd.SetArgs([]string{"--tpm=false", "n01", "--yes"})
	baseCmd.SetOut(new(bytes.Buffer))
	assert.NoError(t, baseCmd.Execute())
	assert.NotContains(t, logs.String(), "TPM attestation requires")
}
