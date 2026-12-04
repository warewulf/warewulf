package image_test

import (
	"debug/pe"
	"encoding/binary"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/warewulf/warewulf/internal/app/wwctl/configure/tftp"
	"github.com/warewulf/warewulf/internal/pkg/image"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

func TestConfigureTFTPBootloaders(t *testing.T) {
	const (
		x86Shim   = "usr/share/efi/vendor/shim.efi"
		x86Grub   = "usr/share/grub2/vendor-efi/grub.efi"
		armShim   = "boot/efi/EFI/vendor/shimaa64.efi"
		armGrub   = "usr/lib64/efi/grub.efi"
		x86TPM    = "usr/share/grub2/vendor-efi/grub-tpm.efi"
		armTPM    = "usr/lib64/efi/grub-tpm.efi"
		ia32Shim  = "usr/share/efi/ia32/shim.efi"
		ia32Grub  = "usr/share/efi/ia32/grubia32.efi"
		arm32Shim = "usr/share/efi/arm/shim.efi"
		arm32Grub = "usr/share/efi/arm/grubarm.efi"
	)
	contents := make(map[string]string)
	for src, machine := range map[string]uint16{
		x86Shim: pe.IMAGE_FILE_MACHINE_AMD64, x86Grub: pe.IMAGE_FILE_MACHINE_AMD64,
		armShim: pe.IMAGE_FILE_MACHINE_ARM64, armGrub: pe.IMAGE_FILE_MACHINE_ARM64,
		x86TPM: pe.IMAGE_FILE_MACHINE_AMD64, armTPM: pe.IMAGE_FILE_MACHINE_ARM64,
		ia32Shim: pe.IMAGE_FILE_MACHINE_I386, ia32Grub: pe.IMAGE_FILE_MACHINE_I386,
		arm32Shim: pe.IMAGE_FILE_MACHINE_ARMNT, arm32Grub: pe.IMAGE_FILE_MACHINE_ARMNT,
	} {
		// A DOS stub and PE/COFF header identify the machine. Appending the
		// source path makes a shim distinguishable from its matching GRUB.
		const peOffset = 0x80
		data := make([]byte, peOffset+4+binary.Size(pe.FileHeader{}))
		copy(data, "MZ")
		binary.LittleEndian.PutUint32(data[0x3c:], peOffset)
		copy(data[peOffset:], "PE\x00\x00")
		binary.LittleEndian.PutUint16(data[peOffset+4:], machine)
		contents[src] = string(data) + src
	}
	originalRoot := *image.HostRoot
	t.Cleanup(func() { *image.HostRoot = originalRoot })

	wantX86 := map[string]string{"shim.efi": x86Shim, "grub.efi": x86Grub, "grubx64.efi": x86Grub}
	wantARM := map[string]string{
		"shim.efi": armShim, "grub.efi": armGrub, "grubaa64.efi": armGrub,
		"aarch64/shim.efi": armShim, "aarch64/grub.efi": armGrub, "aarch64/grubaa64.efi": armGrub,
	}
	wantBoth := maps.Clone(wantARM)
	maps.Copy(wantBoth, wantX86)
	wantTPM := maps.Clone(wantBoth)
	for name, src := range wantTPM {
		switch src {
		case x86Grub:
			wantTPM[name] = x86TPM
		case armGrub:
			wantTPM[name] = armTPM
		}
	}
	tests := map[string]struct {
		sources []string
		want    map[string]string
	}{
		"mixed":                   {[]string{armShim, armGrub, x86Shim, x86Grub}, wantBoth},
		"mixed with grub-tpm.efi": {[]string{armShim, armGrub, armTPM, x86Shim, x86Grub, x86TPM}, wantTPM},
		"x86 only":                {[]string{x86Shim, x86Grub}, wantX86},
		"arm only":                {[]string{armShim, armGrub}, wantARM},
		"mismatched":              {[]string{x86Shim, armGrub}, nil},
		"incomplete x86":          {[]string{x86Shim, armShim, armGrub}, wantARM},
		"IA32 only":               {[]string{ia32Shim, ia32Grub}, map[string]string{"shim.efi": ia32Shim, "grub.efi": ia32Grub}},
		"32-bit ARM only":         {[]string{arm32Shim, arm32Grub}, map[string]string{"shim.efi": arm32Shim, "grub.efi": arm32Grub}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			env.WriteFile("etc/warewulf/warewulf.conf", `warewulf:
  grubboot: true
  host overlay: false
tftp:
  enabled: false
`)
			conf := env.Configure()
			*image.HostRoot = env.BaseDir
			for _, src := range tt.sources {
				env.WriteFile(src, contents[src])
			}
			env.WriteFile(filepath.Join(testenv.Tftpdir, "warewulf/grub.cfg"), "# shared GRUB configuration")
			cmd := tftp.GetCommand()
			cmd.SetArgs([]string{})
			require.NoError(t, cmd.Execute())

			dir := filepath.Join(conf.TFTP.TftpRoot, "warewulf")
			var deployed []string
			for _, pattern := range []string{"*.efi", "aarch64/*.efi"} {
				names, err := fs.Glob(os.DirFS(dir), pattern)
				require.NoError(t, err)
				deployed = append(deployed, names...)
			}
			assert.ElementsMatch(t, slices.Collect(maps.Keys(tt.want)), deployed)
			for dest, src := range tt.want {
				data, err := os.ReadFile(filepath.Join(dir, dest))
				require.NoError(t, err)
				assert.Equal(t, contents[src], string(data), dest)
			}
			if tt.want["aarch64/shim.efi"] != "" {
				target, err := os.Readlink(filepath.Join(dir, "aarch64/grub.cfg"))
				require.NoError(t, err)
				assert.Equal(t, "../grub.cfg", target)
				assert.Equal(t, "# shared GRUB configuration", env.ReadFile(filepath.Join(testenv.Tftpdir, "warewulf/aarch64/grub.cfg")))
			}
		})
	}
}
