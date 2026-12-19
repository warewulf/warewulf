package kernel

import (
	"bytes"
	"compress/gzip"
	"debug/elf"
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

// peKernel returns the start of an EFI stub kernel: a DOS header pointing at
// a PE header with the given machine type.
func peKernel(machine uint16) []byte {
	b := make([]byte, 0x200)
	copy(b, "MZ")
	binary.LittleEndian.PutUint32(b[0x3c:], 0x80)
	copy(b[0x80:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(b[0x84:], machine)
	return b
}

// arm64Image returns the start of an arm64 Image with an EFI stub.
func arm64Image() []byte {
	b := peKernel(0xaa64)
	copy(b[0x38:], "ARM\x64")
	return b
}

// bzImage returns the start of an x86 bzImage without an EFI stub.
func bzImage(xloadflags byte) []byte {
	b := make([]byte, 0x400)
	b[0x1fe], b[0x1ff] = 0x55, 0xaa
	copy(b[0x202:], "HdrS")
	b[0x236] = xloadflags
	return b
}

// elfKernel returns an ELF header for the given machine and byte order.
func elfKernel(machine elf.Machine, data elf.Data) []byte {
	b := make([]byte, 64)
	copy(b, elf.ELFMAG)
	b[elf.EI_CLASS] = byte(elf.ELFCLASS64)
	b[elf.EI_DATA] = byte(data)
	var order binary.ByteOrder = binary.LittleEndian
	if data == elf.ELFDATA2MSB {
		order = binary.BigEndian
	}
	order.PutUint16(b[18:], uint16(machine))
	return b
}

func gzipped(t *testing.T, b []byte) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, err := gz.Write(b)
	require.NoError(t, err)
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

func Test_readArch(t *testing.T) {
	tests := map[string]struct {
		kernel []byte
		arch   string
	}{
		"x86_64 EFI stub":         {peKernel(0x8664), "x86_64"},
		"aarch64 EFI zboot":       {peKernel(0xaa64), "aarch64"},
		"riscv64 EFI stub":        {peKernel(0x5064), "riscv64"},
		"arm EFI stub":            {peKernel(0x01c2), "arm"},
		"arm64 Image":             {arm64Image(), "aarch64"},
		"gzipped arm64 Image":     {gzipped(t, arm64Image()), "aarch64"},
		"x86_64 bzImage":          {bzImage(1), "x86_64"},
		"i686 bzImage":            {bzImage(0), "i686"},
		"ppc64le vmlinux":         {elfKernel(elf.EM_PPC64, elf.ELFDATA2LSB), "ppc64le"},
		"ppc64 vmlinux":           {elfKernel(elf.EM_PPC64, elf.ELFDATA2MSB), "ppc64"},
		"s390x vmlinux":           {elfKernel(elf.EM_S390, elf.ELFDATA2MSB), "s390x"},
		"arm vmlinux":             {elfKernel(elf.EM_ARM, elf.ELFDATA2LSB), "arm"},
		"gzipped x86_64 EFI stub": {gzipped(t, peKernel(0x8664)), "x86_64"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			arch, err := readArch(bytes.NewReader(tt.kernel))
			assert.NoError(t, err)
			assert.Equal(t, tt.arch, arch)
		})
	}

	for name, kernel := range map[string][]byte{
		"empty":          {},
		"text":           []byte("not a kernel"),
		"unknown PE":     peKernel(0x1234),
		"truncated gzip": gzipped(t, arm64Image())[:10],
		"MZ without PE":  append([]byte("MZ"), make([]byte, 0x100)...),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := readArch(bytes.NewReader(kernel))
			assert.Error(t, err)
		})
	}
}

func Test_KernelArch(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	env.WriteFile("/var/lib/warewulf/chroots/rocky/rootfs/boot/vmlinuz-6.12.0-1.el10.aarch64", string(arm64Image()))

	n := node.NewNode("n1")
	n.ImageName = "rocky"
	k := FromNode(&n)
	require.NotNil(t, k)
	arch, err := k.Arch()
	assert.NoError(t, err)
	assert.Equal(t, "aarch64", arch)

	_, err = (&Kernel{ImageName: "rocky", Path: "/boot/missing"}).Arch()
	assert.Error(t, err)
}
