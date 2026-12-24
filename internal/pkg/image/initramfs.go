package image

import (
	"path/filepath"

	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

var initramfsSearchPaths = []string{
	"/boot/initramfs-*",
	"/boot/initrd-*",
	"/boot/initrd.img-*",
}

type Initramfs struct {
	Path      string
	imageName string
}

func (initrd *Initramfs) Version() string {
	version := util.ParseVersion(initrd.Path)
	if version == nil {
		return ""
	} else {
		return version.String()
	}
}

func (initrd *Initramfs) FullPath() string {
	root := RootFsDir(initrd.imageName)
	return filepath.Join(root, initrd.Path)
}

// FindInitramfsFromPattern returns the first initramfs matching pattern whose
// version begins with version (see util.HasVersionPrefix).
func FindInitramfsFromPattern(imageName string, version string, pattern string) (initramfs *Initramfs) {
	wwlog.Debug("FindInitramfsFromPattern(%v, %v, %v)", imageName, version, pattern)
	root := RootFsDir(imageName)
	fullPaths, err := filepath.Glob(filepath.Join(root, pattern))
	wwlog.Debug("%v: fullPaths: %v", filepath.Join(root, pattern), fullPaths)
	if err != nil {
		panic(err)
	}
	for _, fullPath := range fullPaths {
		path, err := filepath.Rel(root, fullPath)
		if err != nil {
			continue
		} else {
			initramfs := &Initramfs{Path: filepath.Join("/", path), imageName: imageName}
			if util.HasVersionPrefix(initramfs.Version(), version) {
				return initramfs
			}
		}
	}
	return nil
}

// FindInitramfs returns the Initramfs for a kernel in the given image.
//
// If the kernel's release (as reported by "uname -r") is known, it returns
// only an initramfs named for that exact release, such as
// /boot/initramfs-<release>.img: an initramfs built for any other kernel,
// even one with the same version such as its "+debug" variant, does not match
// the kernel's modules. If the release is not known, it returns the first
// initramfs whose version has the kernel's version as a prefix.
func FindInitramfs(imageName string, release string, version string) *Initramfs {
	wwlog.Debug("FindInitramfs(%v, %v, %v)", imageName, release, version)
	if release != "" {
		for _, name := range []string{
			"/boot/initramfs-" + release + ".img",
			"/boot/initramfs-" + release,
			"/boot/initrd-" + release,
			"/boot/initrd-" + release + ".img",
			"/boot/initrd.img-" + release,
		} {
			initramfs := &Initramfs{Path: name, imageName: imageName}
			if util.IsFile(initramfs.FullPath()) {
				return initramfs
			}
		}
		return nil
	}
	if version == "" {
		return nil
	}
	for _, pattern := range initramfsSearchPaths {
		initramfs := FindInitramfsFromPattern(imageName, version, pattern)
		if initramfs != nil {
			return initramfs
		}
	}
	return nil
}
