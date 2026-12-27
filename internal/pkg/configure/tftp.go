package configure

import (
	"debug/pe"
	"fmt"
	"os"
	"path"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/image"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
	"golang.org/x/sys/unix"
)

func TFTP() (err error) {
	controller := warewulfconf.Get()
	oldMask := unix.Umask(0)
	defer unix.Umask(oldMask)

	// Check if TftpRoot exists, create and restore context if needed
	if _, err := os.Stat(controller.TFTP.TftpRoot); err != nil {
		err = os.MkdirAll(controller.TFTP.TftpRoot, 0755)
		if err != nil {
			return err
		}
		if err := util.RestoreSELinuxContext(controller.TFTP.TftpRoot); err != nil {
			wwlog.Warn("failed to restore SELinux context for %s: %s", controller.TFTP.TftpRoot, err)
		}
	}

	// Create tftpdir if needed
	tftpdir := path.Join(controller.TFTP.TftpRoot, "warewulf")
	err = os.MkdirAll(tftpdir, 0755)
	if err != nil {
		return
	}
	// MkdirAll keeps the mode of an existing directory, which a host overlay
	// build may have created with the mode of the overlay's rootfs (#1991).
	if err := os.Chmod(tftpdir, 0755); err != nil {
		wwlog.Warn("could not set the mode of %s to 0755, booting may not work: %s", tftpdir, err)
	}

	if controller.Warewulf.GrubBoot() {
		err := CopyShimGrub()
		if err != nil {
			wwlog.Warn("error when copying shim/grub binaries: %s", err)
		}
	} else {
		wwlog.Info("Writing PXE files to: %s", tftpdir)
		copyCheck := make(map[string]bool)
		for _, f := range controller.TFTP.IpxeBinaries {
			if !path.IsAbs(f) {
				f = path.Join(controller.Paths.Ipxesource, f)
			}
			if copyCheck[f] {
				continue
			}
			copyCheck[f] = true
			err = util.SafeCopyFile(f, path.Join(tftpdir, path.Base(f)))
			if err != nil {
				wwlog.Warn("ipxe binary could not be copied, booting may not work: %s", err)
			}
		}
	}

	if err := buildHostOverlays("tftp", controller.TFTP.Overlays); err != nil {
		wwlog.Warn("host overlay could not be built: %s", err)
	}

	if !controller.TFTP.Enabled() {
		wwlog.Warn("Warewulf does not auto start TFTP services due to disable by warewulf.conf")
		return nil
	}

	wwlog.Info("Enabling and restarting the TFTP services")
	err = util.SystemdStart(controller.TFTP.SystemdName)
	if err != nil {
		return
	}

	return nil
}

func CopyShimGrub() error {
	tftpDir := path.Join(warewulfconf.Get().TFTP.TftpRoot, "warewulf")
	files := make(map[string]string)
	var defaultShim, defaultGrub string
	for _, machine := range []uint16{pe.IMAGE_FILE_MACHINE_AMD64, pe.IMAGE_FILE_MACHINE_ARM64} {
		shim := image.ShimFind("", machine)
		grub := image.GrubFind("", machine)
		if shim == "" || grub == "" {
			if shim != "" || grub != "" {
				wwlog.Warn("Missing shim or GRUB for PE machine %#x", machine)
			}
			continue
		}

		// Keep the original filenames for x86, or for ARM when it is the only pair.
		if defaultShim == "" {
			defaultShim, defaultGrub = shim, grub
		}
		switch machine {
		case pe.IMAGE_FILE_MACHINE_AMD64:
			files["grubx64.efi"] = grub
		case pe.IMAGE_FILE_MACHINE_ARM64:
			// Some shims request grub.efi, so ARM needs its own directory.
			armDir := path.Join(tftpDir, "aarch64")
			if err := os.MkdirAll(armDir, 0o755); err != nil {
				return err
			}
			// Share the TFTP configuration warewulfd records for TPM boots.
			if err := os.Symlink("../grub.cfg", path.Join(armDir, "grub.cfg")); err != nil && !os.IsExist(err) {
				return err
			}
			files["grubaa64.efi"] = grub
			files["aarch64/shim.efi"] = shim
			files["aarch64/grub.efi"] = grub
			files["aarch64/grubaa64.efi"] = grub
		}
	}
	if defaultShim == "" {
		// Preserve the generic boot files on installations using another EFI machine.
		defaultShim = image.ShimFind("")
		if defaultShim == "" {
			return fmt.Errorf("no shim found on the host")
		}
		header, err := pe.Open(defaultShim)
		if err != nil {
			return fmt.Errorf("reading shim %s: %w", defaultShim, err)
		}
		_ = header.Close()
		defaultGrub = image.GrubFind("", header.Machine)
		if defaultGrub == "" {
			return fmt.Errorf("no GRUB found for shim %s (PE machine %#x)", defaultShim, header.Machine)
		}
	}
	files["shim.efi"] = defaultShim
	files["grub.efi"] = defaultGrub
	for name, src := range files {
		dst := path.Join(tftpDir, name)
		if err := util.CopyFile(src, dst); err != nil {
			return err
		}
		if err := os.Chmod(dst, 0o755); err != nil {
			return err
		}
	}
	return nil
}
