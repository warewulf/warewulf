package imprt

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/pkg/image"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
	"go.podman.io/image/v5/types"
)

func CobraRunE(cmd *cobra.Command, args []string) error {
	source := args[0]

	sifPath := ""
	isORAS := strings.HasPrefix(source, "oras://")
	if isORAS {
		sifPath = source
	} else if local := strings.TrimPrefix(source, "file://"); util.IsFile(local) {
		isSIF, err := image.IsSIF(local)
		if err != nil {
			return fmt.Errorf("could not read %s: %w", local, err)
		}
		if isSIF {
			sifPath = local
		}
	}

	// Shim in a name if none given.
	name := ""
	if len(args) == 2 {
		name = args[1]
	}
	if name == "" {
		name = path.Base(source)
		if isORAS {
			name, _, _ = strings.Cut(name, "@")
		} else if sifPath != "" {
			name = strings.TrimSuffix(name, ".sif")
		}
		wwlog.Info("Setting image name: %s", name)
	}
	if !image.ValidName(name) {
		return fmt.Errorf("invalid image name: %s", name)
	}
	// A SIF named "..sif" or "...sif" would otherwise name the image "." or
	// "..", which refers to the image directory itself or its parent.
	if sifPath != "" && (name == "." || name == "..") {
		return fmt.Errorf("invalid image name: %s", name)
	}

	fullPath := image.SourceDir(name)

	// image already exists and should be removed first
	if util.IsDir(fullPath) {
		// unsquashfs follows symlinks already in the destination, so a SIF
		// image is never extracted over an existing image.
		if sifPath != "" && SetUpdate && !SetForce {
			return fmt.Errorf("--update is not supported for SIF images, use --force to replace %s", name)
		}
		if SetUpdate && sifPath == "" {
			wwlog.Info("Updating existing image")
		} else if SetForce {
			wwlog.Info("Overwriting existing image")
			if err := os.RemoveAll(fullPath); err != nil {
				return err
			}
		} else {
			return fmt.Errorf("image name exists, specify --force, --update, or choose a different name: %s", name)
		}
	}

	if sifPath != "" {
		if !isORAS && Platform != "" {
			wwlog.Warn("--platform is ignored for SIF images")
		}
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		if err := image.ImportSIFSource(ctx, sifPath, name, OciNoHttps, OciUsername, OciPassword, Platform); err != nil {
			return fmt.Errorf("could not import image: %w", err)
		}
	} else if strings.HasPrefix(source, "docker://") || strings.HasPrefix(source, "docker-daemon://") ||
		strings.HasPrefix(source, "file://") || util.IsFile(source) {
		var sCtx *types.SystemContext
		sCtx, err := image.GetSystemContext(OciNoHttps, OciUsername, OciPassword, Platform)
		if err != nil {
			return err
		}

		if util.IsFile(source) && !filepath.IsAbs(source) {
			source, err = filepath.Abs(source)
			if err != nil {
				return fmt.Errorf("when resolving absolute path of %s, err: %w", source, err)
			}
		}
		err = image.ImportDocker(source, name, sCtx)
		if err != nil {
			_ = image.DeleteSource(name)
			return fmt.Errorf("could not import image: %w", err)
		}
	} else if util.IsDir(source) {
		if err := image.ImportDirectory(source, name); err != nil {
			_ = image.DeleteSource(name)
			return fmt.Errorf("could not import image: %w", err)
		}
	} else {
		return fmt.Errorf("invalid dir or uri: %s", source)
	}

	if SyncUser {
		if err := image.Syncuser(name, true); err != nil {
			return fmt.Errorf("syncuser error: %w", err)
		}
	}

	if SetBuild {
		wwlog.Info("Building image: %s", name)
		if err := image.Build(name, true); err != nil {
			return fmt.Errorf("could not build image %s: %w", name, err)
		}
	}
	return nil
}
