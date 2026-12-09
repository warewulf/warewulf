package kernel

import (
	"bufio"
	"compress/gzip"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// headerSize is how much of the (decompressed) kernel Arch reads: enough
// for the DOS, PE, arm64 Image and x86 boot headers.
const headerSize = 4096

// Arch returns the CPU architecture the kernel is built for, named as ELFArch
// names it (e.g. x86_64, aarch64). It reads the kernel's arm64
// Image header, EFI stub (PE) header, x86 boot header or ELF header,
// gunzipping a gzip-compressed kernel first.
func (kernel *Kernel) Arch() (string, error) {
	f, err := os.Open(kernel.FullPath())
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return readArch(f)
}

func readArch(r io.Reader) (string, error) {
	br := bufio.NewReader(r)
	if magic, err := br.Peek(2); err == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		gz, err := gzip.NewReader(br)
		if err != nil {
			return "", err
		}
		defer func() { _ = gz.Close() }()
		r = gz
	} else {
		r = br
	}

	head := make([]byte, headerSize)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	head = head[:n]

	// arm64 Image header (also present in an arm64 EFI stub kernel).
	if len(head) >= 0x3c && string(head[0x38:0x3c]) == "ARM\x64" {
		return "aarch64", nil
	}
	// EFI stub: DOS header pointing at a PE header.
	if len(head) >= 0x40 && string(head[:2]) == "MZ" {
		peOff := int(binary.LittleEndian.Uint32(head[0x3c:]))
		if peOff >= 0x40 && peOff+6 <= len(head) && string(head[peOff:peOff+4]) == "PE\x00\x00" {
			machine := binary.LittleEndian.Uint16(head[peOff+4:])
			if arch, ok := peArch[machine]; ok {
				return arch, nil
			}
			return "", fmt.Errorf("unknown PE machine type 0x%04x", machine)
		}
	}
	// x86 boot protocol header without an EFI stub.
	if len(head) >= 0x237 && string(head[0x202:0x206]) == "HdrS" {
		const xlfKernel64 = 1
		if head[0x236]&xlfKernel64 != 0 {
			return "x86_64", nil
		}
		return "i686", nil
	}
	// Uncompressed ELF kernel (vmlinux).
	if len(head) >= 20 && string(head[:4]) == elf.ELFMAG {
		data := elf.Data(head[elf.EI_DATA])
		var order binary.ByteOrder = binary.LittleEndian
		if data == elf.ELFDATA2MSB {
			order = binary.BigEndian
		}
		return ELFArch(elf.Machine(order.Uint16(head[18:])), data), nil
	}
	return "", errors.New("unrecognized kernel image format")
}

// peArch names the PE machine types of EFI stub kernels.
var peArch = map[uint16]string{
	0x8664: "x86_64",
	0xaa64: "aarch64",
	0x014c: "i686",
	0x01c2: "arm",
	0x01c4: "arm",
	0x5064: "riscv64",
	0x6264: "loongarch64",
}

// ELFArch names an ELF machine type, with its byte order, as `uname -m`
// names it. 32-bit ARM is "arm": `uname -m` includes the ARM version
// (armv6l, armv7l, ...), which the machine type doesn't record.
func ELFArch(m elf.Machine, data elf.Data) string {
	switch m {
	case elf.EM_PPC64:
		if data == elf.ELFDATA2MSB {
			return "ppc64"
		}
		return "ppc64le"
	case elf.EM_X86_64:
		return "x86_64"
	case elf.EM_AARCH64:
		return "aarch64"
	case elf.EM_386:
		return "i686"
	case elf.EM_ARM:
		return "arm"
	case elf.EM_RISCV:
		return "riscv64"
	case elf.EM_S390:
		return "s390x"
	case elf.EM_LOONGARCH:
		return "loongarch64"
	default:
		return m.String()
	}
}
