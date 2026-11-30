package wwclient

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/util"
)

func runtimeOverlayArchive(t *testing.T, files ...string) []byte {
	t.Helper()
	env := testenv.New(t)
	defer env.RemoveAll()
	env.WriteFile("overlay/marker", "ready\n")
	image := filepath.Join(t.TempDir(), "__RUNTIME__.img")
	require.NoError(t, util.CpioCreate(env.GetPath("overlay"), files, image, "newc"))
	require.NoError(t, util.FileGz(image))
	body, err := os.ReadFile(image + ".gz")
	require.NoError(t, err)
	return body
}

func TestApplyRuntimeOverlay(t *testing.T) {
	apply := func(target string, status int, body []byte) error {
		response := httptest.NewRecorder()
		response.WriteHeader(status)
		_, _ = response.Write(body)
		return applyRuntimeOverlay(target, response.Result())
	}
	withMarker := runtimeOverlayArchive(t, "marker")
	empty := runtimeOverlayArchive(t)

	for _, status := range []int{http.StatusNotModified, http.StatusNotFound, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			require.ErrorContains(t, apply(t.TempDir(), status, nil), strconv.Itoa(status))
		})
	}
	for _, tc := range []struct {
		name string
		body []byte
	}{
		{"incomplete cpio archive", withMarker[:len(withMarker)/2]},
		{"missing gzip footer", withMarker[:len(withMarker)-8]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := t.TempDir()
			require.Error(t, apply(target, http.StatusOK, tc.body))
			assert.NoFileExists(t, filepath.Join(target, "marker"))
		})
	}
	t.Run("staging unavailable", func(t *testing.T) {
		target := t.TempDir()
		t.Setenv("TMPDIR", filepath.Join(target, "missing"))
		require.Error(t, apply(target, http.StatusOK, withMarker))
		assert.NoFileExists(t, filepath.Join(target, "marker"))
	})
	t.Run("cannot install marker", func(t *testing.T) {
		target := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(target, "marker"), 0o755))
		require.Error(t, apply(target, http.StatusOK, withMarker))
	})
	t.Run("empty runtime overlay", func(t *testing.T) {
		target := t.TempDir()
		require.NoError(t, apply(target, http.StatusOK, empty))
		files, err := os.ReadDir(target)
		require.NoError(t, err)
		assert.Empty(t, files)
	})
	t.Run("install and reapply", func(t *testing.T) {
		target := t.TempDir()
		marker := filepath.Join(target, "marker")
		require.NoError(t, apply(target, http.StatusOK, withMarker))
		content, err := os.ReadFile(marker)
		require.NoError(t, err)
		assert.Equal(t, "ready\n", string(content))

		before, err := os.Stat(marker)
		require.NoError(t, err)
		require.NoError(t, apply(target, http.StatusOK, withMarker))
		after, err := os.Stat(marker)
		require.NoError(t, err)
		assert.True(t, os.SameFile(before, after), "an unchanged marker should keep its inode")
	})
}

func TestRunUpdatesReadiness(t *testing.T) {
	archive := runtimeOverlayArchive(t, "marker")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	oldOnce, oldClient := Once, Webclient
	defer func() { Once, Webclient = oldOnce, oldClient }()
	Once, Webclient = false, server.Client()

	socket := filepath.Join(t.TempDir(), "notify")
	listener, err := net.ListenPacket("unixgram", socket)
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()
	t.Setenv("NOTIFY_SOCKET", socket)

	target := t.TempDir()
	marker := filepath.Join(target, "marker")
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	// Stop the daemon between its first failed attempt and its retry.
	stop := make(chan bool)
	close(stop)
	require.NoError(t, os.Mkdir(marker, 0o755))
	require.NoError(t, runUpdates(target, server.URL, time.Hour, timer, stop))
	var packet [128]byte
	require.NoError(t, listener.SetReadDeadline(time.Now().Add(50*time.Millisecond)))
	_, _, err = listener.ReadFrom(packet[:])
	require.ErrorIs(t, err, os.ErrDeadlineExceeded, "a failed installation must not notify systemd")

	require.NoError(t, os.Remove(marker))
	Once = true
	require.NoError(t, runUpdates(target, server.URL, time.Hour, timer, nil))
	require.NoError(t, listener.SetReadDeadline(time.Now().Add(time.Second)))
	n, _, err := listener.ReadFrom(packet[:])
	require.NoError(t, err)
	assert.Equal(t, "READY=1", string(packet[:n]))
	content, err := os.ReadFile(marker)
	require.NoError(t, err)
	assert.Equal(t, "ready\n", string(content))
}
