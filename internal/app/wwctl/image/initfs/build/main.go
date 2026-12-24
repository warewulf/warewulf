//go:build linux
// +build linux

package build

import (
	"fmt"
	"os"
	"path"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/warewulf/warewulf/internal/app/wwctl/image/exec"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/image"
	"github.com/warewulf/warewulf/internal/pkg/kernel"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// runContained runs a command in an image; tests replace it.
var runContained = exec.RunContained

const (
	// imageDracutModulesdir is where dracut looks for modules in an image.
	imageDracutModulesdir = "/usr/lib/dracut/modules.d"
	wwinitModule          = "90wwinit"
)

var (
	binDirs = []string{"/usr/bin", "/usr/sbin", "/bin", "/sbin"}
	// moduleDeps are the commands that the wwinit module installs in the
	// initramfs.
	moduleDeps = []string{"curl", "cpio", "dmidecode"}
)

func CobraRunE(cmd *cobra.Command, args []string, opts *options) error {
	var dracutArgs []string
	if dash := cmd.ArgsLenAtDash(); dash >= 0 {
		dracutArgs = args[dash:]
		args = args[:dash]
	}
	imageName := args[0]
	if !image.ValidSource(imageName) {
		return fmt.Errorf("unknown Warewulf image: %s", imageName)
	}
	rootfs := image.RootFsDir(imageName)

	moduleSource := filepath.Join(warewulfconf.Get().Paths.DracutModulesdir(), wwinitModule)
	if !util.IsDir(moduleSource) {
		return fmt.Errorf("wwinit dracut module not found at %s: the Warewulf installation is incomplete", moduleSource)
	}
	moduleDest := path.Join(imageDracutModulesdir, wwinitModule)
	if util.IsDir(filepath.Join(rootfs, moduleDest)) {
		wwlog.Warn("%s: the image's own wwinit dracut module (%s) is not used; remove the obsolete warewulf-dracut package from the image", imageName, moduleDest)
	}

	dracut := findCommand(rootfs, "dracut")
	if dracut == "" {
		return fmt.Errorf("dracut not found in image %s: install dracut (and, on Enterprise Linux, dracut-network) in the image", imageName)
	}
	for _, dep := range moduleDeps {
		if findCommand(rootfs, dep) == "" {
			wwlog.Warn("%s: %s not found in image: the wwinit dracut module requires it", imageName, dep)
		}
	}

	releases, err := selectReleases(imageName, opts)
	if err != nil {
		return err
	}
	for _, release := range releases {
		if !util.IsDir(filepath.Join(rootfs, "lib/modules", release)) {
			return fmt.Errorf("%s: kernel modules for %s not found in /lib/modules/%s", imageName, release, release)
		}
	}

	binds := []string{moduleSource + ":" + moduleDest + ":ro"}
	for _, release := range releases {
		output := "/boot/initramfs-" + release + ".img"
		dracutCmd := []string{dracut, "--force", "--no-hostonly", "--add", "wwinit", "--kver", release}
		dracutCmd = append(dracutCmd, dracutArgs...)
		dracutCmd = append(dracutCmd, output)
		wwlog.Info("%s: building %s", imageName, output)
		if err := runContained(cmd, imageName, binds, dracutCmd); err != nil {
			return fmt.Errorf("%s: could not build initramfs for kernel %s: %w", imageName, release, err)
		}
	}
	return nil
}

// selectReleases returns the releases of the kernels to build an initramfs for,
// without duplicates.
func selectReleases(imageName string, opts *options) (releases []string, err error) {
	var kernels []*kernel.Kernel
	if opts.all {
		for _, kernel_ := range kernel.FindKernels(imageName) {
			// A debug kernel's initramfs may be served for the non-debug
			// kernel of the same version (#2225).
			if !kernel_.IsDebug() && !kernel_.IsRescue() {
				kernels = append(kernels, kernel_)
			}
		}
		if len(kernels) == 0 {
			return nil, fmt.Errorf("no kernel found in image %s", imageName)
		}
	} else if len(opts.kernels) > 0 {
		for _, version := range opts.kernels {
			kernel_ := kernel.FindKernel(imageName, version)
			if kernel_ == nil {
				return nil, fmt.Errorf("kernel %s not found in image %s", version, imageName)
			}
			kernels = append(kernels, kernel_)
		}
	} else {
		kernel_ := kernel.FindKernel(imageName, "")
		if kernel_ == nil {
			return nil, fmt.Errorf("no kernel found in image %s", imageName)
		}
		kernels = append(kernels, kernel_)
	}

	seen := map[string]bool{}
	for _, kernel_ := range kernels {
		release := kernel_.Release()
		if release == "" {
			return nil, fmt.Errorf("%s: cannot determine the release of kernel %s", imageName, kernel_.Path)
		}
		if !seen[release] {
			seen[release] = true
			releases = append(releases, release)
		}
	}
	return releases, nil
}

// findCommand returns the path of a command in an image's bin directories, or
// "" if there is none. It does not follow a symlink at the command's path,
// which may be absolute and so refer to the server.
func findCommand(rootfs string, name string) string {
	for _, dir := range binDirs {
		cmdPath := path.Join(dir, name)
		if info, err := os.Lstat(filepath.Join(rootfs, cmdPath)); err == nil && !info.IsDir() {
			return cmdPath
		}
	}
	return ""
}
