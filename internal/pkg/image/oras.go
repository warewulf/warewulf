package image

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"go.podman.io/image/v5/docker"
	ociimage "go.podman.io/image/v5/image"
	"go.podman.io/image/v5/manifest"
	"go.podman.io/image/v5/pkg/blobinfocache/none"
	"go.podman.io/image/v5/types"

	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// ImportSIFSource imports a local SIF or a SIF pushed to an OCI registry by
// Apptainer or Singularity. Only registry sources use the registry settings.
func ImportSIFSource(ctx context.Context, source, name string, noHTTPS bool, username, password string) (err error) {
	if !ValidName(name) {
		return fmt.Errorf("invalid image name: %s", name)
	}
	// Claim the name before downloading or extracting. A failed import
	// must only remove the directory it created.
	if err := os.MkdirAll(SourceParentDir(), 0755); err != nil {
		return err
	}
	if err := os.Mkdir(SourceDir(name), 0755); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			if delErr := DeleteSource(name); delErr != nil {
				wwlog.Error("could not remove %s: %s", SourceDir(name), delErr)
			}
		}
	}()

	if !strings.HasPrefix(source, "oras://") {
		return ImportSIF(source, name)
	}
	sys, err := GetSystemContext(noHTTPS, username, password, "")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp("", "warewulf-*.sif")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()

	err = pullSIF(ctx, source, sys, tmp)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return fmt.Errorf("pulling SIF from %s: %w", source, err)
	}
	if ok, err := IsSIF(tmp.Name()); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("%w: %s does not contain a SIF file", ErrUnsupportedSIF, source)
	}
	if err := ImportSIF(tmp.Name(), name); err != nil {
		return fmt.Errorf("importing %s: %w", source, err)
	}
	return nil
}

func pullSIF(ctx context.Context, uri string, sys *types.SystemContext, dst io.Writer) error {
	ref, err := docker.ParseReference(strings.TrimPrefix(uri, "oras:"))
	if err != nil {
		return fmt.Errorf("%w: invalid ORAS reference: %w", ErrUnsupportedSIF, err)
	}
	src, err := ref.NewImageSource(ctx, sys)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	// UnparsedInstance verifies a digest specified in the reference.
	raw, _, err := ociimage.UnparsedInstance(src, nil).Manifest(ctx)
	if err != nil {
		return err
	}
	m, err := manifest.OCI1FromManifest(raw)
	if err != nil {
		return fmt.Errorf("%w: invalid manifest: %w", ErrUnsupportedSIF, err)
	}
	if m.SchemaVersion != 2 ||
		(m.MediaType != "" && m.MediaType != v1.MediaTypeImageManifest && m.MediaType != manifest.DockerV2Schema2MediaType) {
		return fmt.Errorf("%w: expected an OCI or Docker v2 manifest", ErrUnsupportedSIF)
	}
	if len(m.Layers) != 1 {
		return fmt.Errorf("%w: expected exactly one SIF layer, got %d", ErrUnsupportedSIF, len(m.Layers))
	}
	layer := m.Layers[0]
	// Singularity before 3.7 used the misspelled media type for the same raw SIF.
	if layer.MediaType != "application/vnd.sylabs.sif.layer.v1.sif" &&
		layer.MediaType != "appliciation/vnd.sylabs.sif.layer.tar" {
		return fmt.Errorf("%w: unexpected layer media type %q", ErrUnsupportedSIF, layer.MediaType)
	}
	if err := layer.Digest.Validate(); err != nil {
		return fmt.Errorf("%w: invalid SIF layer digest: %w", ErrUnsupportedSIF, err)
	}
	if layer.Size <= 0 {
		return fmt.Errorf("%w: invalid SIF layer size %d", ErrUnsupportedSIF, layer.Size)
	}

	// Only fetch from the registry, ignoring descriptor URLs and filenames.
	info := types.BlobInfo{Digest: layer.Digest, Size: layer.Size}
	blob, _, err := src.GetBlob(ctx, info, none.NoCache)
	if err != nil {
		return err
	}
	defer func() { _ = blob.Close() }()

	verifier := layer.Digest.Verifier()
	n, err := io.Copy(io.MultiWriter(dst, verifier), io.LimitReader(blob, layer.Size+1))
	if err != nil {
		return err
	}
	if n != layer.Size {
		return fmt.Errorf("%w: SIF layer size mismatch (expected %d bytes)", ErrUnsupportedSIF, layer.Size)
	}
	if !verifier.Verified() {
		return fmt.Errorf("%w: SIF layer digest mismatch (expected %s)", ErrUnsupportedSIF, layer.Digest)
	}
	return nil
}
