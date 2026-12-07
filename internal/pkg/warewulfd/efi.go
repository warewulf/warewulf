package warewulfd

import (
	"fmt"
	"net/http"
	"path"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/image"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// servableIpxeFile returns the path of the configured iPXE binary (relative
// to the iPXE source directory) that is requested under the given efiboot
// path, and whether such a binary exists. The efiboot path must match the
// configured value in full, so binaries with the same file name in different
// directories (e.g. x86_64-efi/snponly.efi and arm64-efi/snponly.efi) are
// told apart. Only relative-path values of TFTP.IpxeBinaries are servable
// over HTTP; absolute-path values and unknown paths are not.
func servableIpxeFile(conf *warewulfconf.WarewulfYaml, efifile string) (string, bool) {
	if efifile == "" {
		return "", false
	}
	for _, f := range conf.TFTP.IpxeBinaries {
		if f == "" || path.IsAbs(f) {
			continue
		}
		if path.Clean(f) == efifile {
			return f, true
		}
	}
	return "", false
}

// HandleEfiBoot handles EFI boot file requests (shim, grub, grub.cfg, iPXE)
func HandleEfiBoot(w http.ResponseWriter, req *http.Request) {
	ctx, err := initHandleRequest(w, req)
	if err != nil {
		return // response already written
	}

	// iPXE binaries are the same for every node and are served from the iPXE
	// source directory without node identification.
	if ipxeFile, ok := servableIpxeFile(ctx.conf, ctx.rinfo.efifile); ok {
		stageFile := path.Join(ctx.conf.Paths.Ipxesource, ipxeFile)
		sendResponse(w, req, ctx.conf.Paths.Ipxesource, stageFile, nil, ctx)
		return
	}

	if !ctx.remoteNode.Valid() {
		wwlog.Error("%s (unknown/unconfigured node)", ctx.rinfo.hwaddr)
		sendResponse(w, req, "", "", nil, ctx)
		return
	}

	wwlog.Debug("requested method: %s", req.Method)
	imageName := ctx.remoteNode.ImageName
	// without an image, the bootloaders are found on the server itself
	imageDir := "/"
	if imageName != "" {
		imageDir = imageRootFs(imageName)
	}
	var dir, stageFile string
	var tmplData *templateVars

	switch ctx.rinfo.efifile {
	case "shim.efi":
		dir = imageDir
		stageFile = image.ShimFind(imageName)
		if stageFile == "" {
			wwlog.Error("couldn't find shim.efi for %s", imageName)
			w.WriteHeader(http.StatusNotFound)
			return
		}
	case "grub.efi", "grub-tpm.efi", "grubx64.efi", "grubia32.efi", "grubaa64.efi", "grubarm.efi":
		dir = imageDir
		stageFile = image.GrubFind(imageName)
		if stageFile == "" {
			wwlog.Error("couldn't find grub*.efi for %s", imageName)
			w.WriteHeader(http.StatusNotFound)
			return
		}
	case "grub.cfg":
		// Fetching grub.cfg starts a boot.
		startTPMBoot(ctx)
		dir = path.Join(ctx.conf.Paths.Sysconfdir, "warewulf/grub")
		stageFile = path.Join(dir, "grub.cfg.ww")
		tmplData = buildTemplateVars(ctx.conf, ctx.rinfo, ctx.remoteNode)
		if !util.IsFile(stageFile) {
			wwlog.Error("couldn't find grub.cfg template for %s", imageName)
			w.WriteHeader(http.StatusNotFound)
			return
		}
	default:
		wwlog.ErrorExc(fmt.Errorf("couldn't find efiboot file: %s", ctx.rinfo.efifile), "")
		w.WriteHeader(http.StatusNotFound)
		return
	}

	sendResponse(w, req, dir, stageFile, tmplData, ctx)
}
