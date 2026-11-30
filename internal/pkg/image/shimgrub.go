package image

import (
	"debug/pe"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

var hostRoot = "/"

func shimDirs() []string {
	return []string{
		`/usr/share/efi/*/`,
		`/usr/lib64/efi/`,
		`/boot/efi/EFI/*/`,
	}
}
func shimNames() []string {
	return []string{
		`shim.efi`,
		`shim-sles.efi`,
		`shimx64.efi`,
		`shim-susesigned.efi`,
	}
}

func grubDirs() []string {
	return []string{
		`/usr/lib64/efi/`,
		`/usr/share/grub2/*-efi/`,
		`/usr/share/efi/*/`,
		`/boot/efi/EFI/*/`,
	}
}
func grubNames() []string {
	return []string{
		`grub-tpm.efi`,
		`grub.efi`,
		`grubx64.efi`,
		`grubia32.efi`,
		`grubaa64.efi`,
		`grubarm.efi`,
	}
}

/*
find the path of the shim binary in image
*/
func ShimFind(image string, machines ...uint16) string {
	imagePath := hostRoot
	if image != "" {
		imagePath = RootFsDir(image)
	}
	wwlog.Debug("Finding shim under paths: %s", imagePath)
	names := shimNames()
	if len(machines) > 0 {
		names = append(names, "shimaa64.efi")
	}
	return BootLoaderFindPath(imagePath, names, shimDirs(), machines...)
}

/*
find a grub.efi in the used image
*/
func GrubFind(image string, machines ...uint16) string {
	imagePath := hostRoot
	if image != "" {
		imagePath = RootFsDir(image)
	}
	wwlog.Debug("Finding grub under paths: %s", imagePath)
	return BootLoaderFindPath(imagePath, grubNames(), grubDirs(), machines...)
}

// BootLoaderFindPath finds the first matching bootloader, optionally filtering by PE machine.
func BootLoaderFindPath(cpath string, names, paths []string, machines ...uint16) string {
	for _, bdir := range paths {
		wwlog.Debug("Checking directory: %s", bdir)
		for _, bname := range names {
			wwlog.Debug("Checking for bootloader name: %s", path.Join(cpath, bdir, bname))
			shimPaths, err := filepath.Glob(path.Join(cpath, bdir, bname))
			if err != nil {
				wwlog.Debug("Got error when globing %s: %s", path.Join(cpath, bdir, bname), err)
			}
			for _, shimPath := range shimPaths {
				wwlog.Debug("Checking for bootloader path: %s", shimPath)
				// Only succeeds if shimPath exists and, if a
				// symlink, links to a path that also exists
				if _, err := os.Stat(shimPath); err != nil {
					continue
				}
				if len(machines) > 0 {
					binary, err := pe.Open(shimPath)
					if err != nil {
						wwlog.Debug("Could not read PE header from %s: %s", shimPath, err)
						continue
					}
					_ = binary.Close()
					if !slices.Contains(machines, binary.Machine) {
						continue
					}
				}
				return shimPath
			}
		}
	}
	return ""
}
