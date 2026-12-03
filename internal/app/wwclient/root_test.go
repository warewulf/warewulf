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
	oldOnce, oldClient := once, webclient
	defer func() { once, webclient = oldOnce, oldClient }()
	once, webclient = false, server.Client()

	checkReady := listenForReady(t)
	addr := server.Listener.Addr().(*net.TCPAddr)
	opts := updateOptions{target: t.TempDir(), scheme: "http", ipaddr: addr.IP.String(), port: addr.Port, wwid: testWWID}
	secretPath := filepath.Join(t.TempDir(), "secret")
	marker := filepath.Join(opts.target, "marker")
	// Stop the daemon between its first failed attempt and its retry.
	stop := make(chan bool)
	close(stop)
	require.NoError(t, os.Mkdir(marker, 0o755))
	require.NoError(t, runUpdates(opts, secretPath, nil, time.Hour, nil, stop))
	checkReady(false)

	require.NoError(t, os.Remove(marker))
	once = true
	require.NoError(t, runUpdates(opts, secretPath, nil, time.Hour, nil, nil))
	checkReady(true)
	content, err := os.ReadFile(marker)
	require.NoError(t, err)
	assert.Equal(t, "ready\n", string(content))
}

func listenForReady(t *testing.T) func(bool) {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "notify")
	listener, err := net.ListenPacket("unixgram", socket)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	t.Setenv("NOTIFY_SOCKET", socket)
	return func(want bool) {
		t.Helper()
		require.NoError(t, listener.SetReadDeadline(time.Now().Add(50*time.Millisecond)))
		var packet [128]byte
		n, _, err := listener.ReadFrom(packet[:])
		if want {
			require.NoError(t, err)
			assert.Equal(t, "READY=1", string(packet[:n]))
		} else {
			require.ErrorIs(t, err, os.ErrDeadlineExceeded, "a failed update must not notify systemd")
		}
	}
}

func TestParseWWIDFromCmdline(t *testing.T) {
	tests := []struct {
		cmdline     string
		expected    string
		expectError bool
	}{
		{"wwid=123", "123", false},
		{"foo wwid=abc bar", "abc", false},
		{"wwid=", "", true},
		{"foo bar", "", true},
		{"wwid=123 wwid=456", "123", false}, // it takes the first one
	}

	for _, tt := range tests {
		t.Run(tt.cmdline, func(t *testing.T) {
			actual, err := parseWWIDFromCmdline(tt.cmdline)
			if (err != nil) != tt.expectError {
				t.Errorf("parseWWIDFromCmdline(%q) error = %v; expectError %v", tt.cmdline, err, tt.expectError)
				return
			}
			if actual != tt.expected {
				t.Errorf("parseWWIDFromCmdline(%q) = %q; expected %q", tt.cmdline, actual, tt.expected)
			}
		})
	}
}

func TestWWIDFlag(t *testing.T) {
	savedWWID, savedConf := wwid, WarewulfConfArg
	defer func() { wwid, WarewulfConfArg = savedWWID, savedConf }()

	if err := rootCmd.PersistentFlags().Set("wwid", "00:11:22:33:44:55"); err != nil {
		t.Fatal(err)
	}
	if wwid != "00:11:22:33:44:55" {
		t.Errorf("--wwid set wwid = %q", wwid)
	}
	if WarewulfConfArg != savedConf {
		t.Errorf("--wwid changed WarewulfConfArg to %q", WarewulfConfArg)
	}
}

func TestWaitNext(t *testing.T) {
	hup := make(chan struct{}, 1)
	exit := make(chan bool, 1)

	// A SIGHUP that arrived during an update is not lost.
	hup <- struct{}{}
	start := time.Now()
	if waitNext(time.Hour, hup, exit) {
		t.Error("waitNext reported exit for a SIGHUP")
	}
	if time.Since(start) > time.Second {
		t.Error("a pending SIGHUP did not end the wait")
	}

	exit <- true
	if !waitNext(time.Hour, hup, exit) {
		t.Error("waitNext did not report exit")
	}

	start = time.Now()
	if waitNext(10*time.Millisecond, hup, exit) {
		t.Error("waitNext reported exit for the timer")
	}
	if time.Since(start) < 10*time.Millisecond {
		t.Error("waitNext returned before the timer")
	}
}
