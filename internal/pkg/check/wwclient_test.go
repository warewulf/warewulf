package check

import (
	"debug/elf"
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

// writeWWClient writes a minimal little-endian ELF header for machine as the
// wwclient binary of the named site overlay.
func writeWWClient(env *testenv.TestEnv, overlayName string, machine elf.Machine) {
	b := make([]byte, 64)
	copy(b, elf.ELFMAG)
	b[elf.EI_CLASS] = byte(elf.ELFCLASS64)
	b[elf.EI_DATA] = byte(elf.ELFDATA2LSB)
	b[elf.EI_VERSION] = byte(elf.EV_CURRENT)
	binary.LittleEndian.PutUint16(b[18:], uint16(machine))
	binary.LittleEndian.PutUint32(b[20:], uint32(elf.EV_CURRENT))
	binary.LittleEndian.PutUint16(b[52:], 64) // e_ehsize
	env.WriteFile("var/lib/warewulf/overlays/"+overlayName+"/rootfs/warewulf/wwclient", string(b))
}

// writeKernel writes an EFI stub kernel with the given PE machine type into
// the named image.
func writeKernel(env *testenv.TestEnv, imageName string, peMachine uint16) {
	writeKernelVersion(env, imageName, "6.12.0-1", peMachine)
}

func writeKernelVersion(env *testenv.TestEnv, imageName, version string, peMachine uint16) {
	b := make([]byte, 0x100)
	copy(b, "MZ")
	binary.LittleEndian.PutUint32(b[0x3c:], 0x80)
	copy(b[0x80:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(b[0x84:], peMachine)
	env.WriteFile("var/lib/warewulf/chroots/"+imageName+"/rootfs/boot/vmlinuz-"+version, string(b))
}

func TestWWClientArchCheck(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	conf := warewulfconf.Get()

	writeWWClient(env, "wwclient", elf.EM_X86_64)
	writeWWClient(env, "wwclient.aarch64", elf.EM_AARCH64)
	writeKernel(env, "rocky-x86", 0x8664)
	writeKernel(env, "rocky-arm", 0xaa64)
	writeKernel(env, "rocky-riscv", 0x5064)
	writeKernelVersion(env, "rocky-mixed", "6.12.0-1", 0xaa64)
	writeKernelVersion(env, "rocky-mixed", "6.12.0-2", 0x8664)
	env.WriteFile("var/lib/warewulf/chroots/broken/rootfs/boot/vmlinuz-6.12.0-1", "not a kernel")
	env.Symlink("/usr/local/bin/wwclient", "var/lib/warewulf/overlays/wwclient.link/rootfs/warewulf/wwclient")

	all := nodes(t, env, `nodeprofiles:
  arm:
    image name: rocky-arm
    system overlay: [wwclient]
nodes:
  n1:
    profiles: [arm]
  n2:
    profiles: [arm]
  n3:
    image name: rocky-arm
    system overlay: [wwclient, wwclient.aarch64]
  n4:
    image name: rocky-x86
    system overlay: [wwclient]
  n5:
    system overlay: [wwclient]
  n6:
    image name: rocky-riscv
    runtime overlay: [wwclient]
  n7:
    image name: broken
    system overlay: [wwclient]
  n8:
    image name: rocky-arm
    system overlay: [wwclient, missing]
  n9:
    image name: rocky-arm
    system overlay: [wwclient]
    runtime overlay: [wwclient]
  n10:
    image name: rocky-arm
    system overlay: [wwclient, wwclient.link]
  n11:
    image name: rocky-mixed
    system overlay: [wwclient]
  n12:
    image name: rocky-mixed
    kernel:
      version: 6.12.0-1
    system overlay: [wwclient]`)

	findings := wwclientArchCheck(conf, all)
	require.Len(t, findings, 2)

	assert.Equal(t, Error, findings[0].Severity)
	assert.Equal(t, "wwclient in overlay wwclient is x86_64, but the node's kernel is aarch64, so wwclient fails to run: assign the wwclient.aarch64 overlay instead of wwclient", findings[0].Message)
	assert.Equal(t, []string{"n1", "n12", "n2", "n8", "n9"}, findings[0].Nodes,
		"profile overlays count; the last overlay with wwclient wins (n3); a missing overlay is skipped (n8); "+
			"a node with the same mismatch in system and runtime overlays is listed once (n9); "+
			"a non-regular wwclient in a later overlay shadows an earlier one (n10); "+
			"nodes on one image with different kernel versions are checked against their own kernels (n11, n12)")

	assert.Equal(t, Error, findings[1].Severity)
	assert.Contains(t, findings[1].Message, "kernel is riscv64")
	assert.Contains(t, findings[1].Message, "provide a wwclient built for riscv64 in an overlay instead of wwclient")
	assert.Equal(t, []string{"n6"}, findings[1].Nodes, "runtime overlays are checked too")

	assert.Equal(t, findings, Run(conf, all), "wwctl check runs this check")
	assert.Empty(t, wwclientArchCheck(conf, nil))
}
