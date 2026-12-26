package siftest

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Registry serves path as a SIF in a test registry. Tags other than latest
// simulate older images and invalid registry responses.
func Registry(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, password, ok := r.BasicAuth(); !ok || user != "test" || password != "secret" {
			w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.URL.Path == "/v2/":
			w.WriteHeader(http.StatusOK)
		case strings.HasPrefix(r.URL.Path, "/v2/node/manifests/"):
			mediaType, size, want := "application/vnd.sylabs.sif.layer.v1.sif", len(data), digest
			switch strings.TrimPrefix(r.URL.Path, "/v2/node/manifests/") {
			case "legacy":
				mediaType = "appliciation/vnd.sylabs.sif.layer.tar"
			case "other":
				mediaType = "application/octet-stream"
			case "short":
				size--
			case "corrupt":
				want = fmt.Sprintf("sha256:%x", sha256.Sum256(nil))
			}
			w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
			_, _ = fmt.Fprintf(w, `{"schemaVersion":2,"config":{"mediaType":"application/vnd.sylabs.sif.config.v1+json"},
				"layers":[{"mediaType":%q,"digest":%q,"size":%d}]}`, mediaType, want, size)
		case strings.HasPrefix(r.URL.Path, "/v2/node/blobs/"):
			_, _ = w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return "oras://" + server.Listener.Addr().String() + "/node"
}
