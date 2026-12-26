package siftest

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"

	v1 "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/require"
	"go.podman.io/image/v5/manifest"
)

// Registry serves path as a SIF and returns its repository and pinned URI.
// The TLS registry requires test credentials. The HTTP registry is anonymous.
func Registry(t *testing.T, path string, useTLS bool) (uri, pinned string) {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	blobDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	badDigest := "sha256:" + strings.Repeat("0", 64)
	const sifType = "application/vnd.sylabs.sif.layer.v1.sif"
	layer := func(mediaType, digest string, size int) string {
		return fmt.Sprintf(`{"mediaType":%q,"digest":%q,"size":%d}`, mediaType, digest, size)
	}
	type response struct{ mediaType, body string }
	single := func(layers ...string) response {
		return response{v1.MediaTypeImageManifest, fmt.Sprintf(`{"schemaVersion":2,
			"config":{"mediaType":"application/vnd.sylabs.sif.config.v1+json"},
			"layers":[%s]}`, strings.Join(layers, ","))}
	}
	instance := func(arch, digest string, size int) string {
		platform := "null"
		if arch != "" {
			platform = fmt.Sprintf(`{"architecture":%q,"os":"linux"}`, arch)
		}
		return fmt.Sprintf(`{"mediaType":%q,"size":%d,"digest":%q,"platform":%s}`,
			v1.MediaTypeImageManifest, size, digest, platform)
	}
	index := func(mediaType string, instances ...string) response {
		// Omit the optional mediaType in the body to exercise Content-Type.
		return response{mediaType, fmt.Sprintf(`{"schemaVersion":2,"manifests":[%s]}`, strings.Join(instances, ","))}
	}
	sif := layer(sifType, blobDigest, len(data))
	valid := single(sif)
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(valid.body)))
	size := len(valid.body)
	manifests := map[string]response{
		"latest":  valid,
		digest:    valid,
		badDigest: valid, // deliberately return a manifest that doesn't match
		"index": index(v1.MediaTypeImageIndex,
			instance("other", badDigest, size), instance(runtime.GOARCH, digest, size)),
		"list":     index(manifest.DockerV2ListMediaType, instance("arm64", digest, size)),
		"badchild": index(v1.MediaTypeImageIndex, instance(runtime.GOARCH, badDigest, size)),
		"badsize":  index(v1.MediaTypeImageIndex, instance(runtime.GOARCH, digest, size+1)),
		"unmatched": index(v1.MediaTypeImageIndex,
			instance("other", digest, size), instance("", digest, size)),
		"legacy":    single(layer("appliciation/vnd.sylabs.sif.layer.tar", blobDigest, len(data))),
		"other":     single(layer("application/octet-stream", blobDigest, len(data))),
		"oversize":  single(layer(sifType, blobDigest, len(data)-1)),
		"truncated": single(layer(sifType, blobDigest, len(data)+1)),
		"corrupt":   single(layer(sifType, badDigest, len(data))),
		"multiple":  single(sif, sif),
		"v1":        {v1.MediaTypeImageManifest, `{"schemaVersion":1}`},
	}

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if useTLS {
			if user, password, ok := r.BasicAuth(); !ok || user != "test" || password != "secret" {
				w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		switch r.URL.Path {
		case "/v2/":
			w.WriteHeader(http.StatusOK)
		case "/v2/node/blobs/" + blobDigest, "/v2/node/blobs/" + badDigest:
			_, _ = w.Write(data)
		default:
			tag, ok := strings.CutPrefix(r.URL.Path, "/v2/node/manifests/")
			m, found := manifests[tag]
			if !ok || !found {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", m.mediaType)
			_, _ = fmt.Fprint(w, m.body)
		}
	}))
	if useTLS {
		server.StartTLS()
	} else {
		server.Start()
	}
	t.Cleanup(server.Close)
	uri = "oras://" + server.Listener.Addr().String() + "/node"
	return uri, uri + "@" + digest
}
