package api

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kinbiko/jsonassert"
	"github.com/stretchr/testify/assert"
	"github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/image/siftest"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/warewulfd"
)

var imageTests = []struct {
	name              string
	initFiles         []string
	request           func(serverURL string) (*http.Request, error)
	response          string
	status            int
	resultFiles       []string
	resultAbsentFiles []string
	authenticate      bool
}{
	{
		name: "test no authentication",
		initFiles: []string{
			"/var/lib/warewulf/chroots/test-image/rootfs/file",
		},
		request: func(serverURL string) (*http.Request, error) {
			return http.NewRequest(http.MethodGet, serverURL+"/api/images", nil)
		},
		response:     fmt.Sprintln("Unauthorized"),
		status:       http.StatusUnauthorized,
		authenticate: false,
	},
	{
		name: "test get all images",
		initFiles: []string{
			"/var/lib/warewulf/chroots/test-image/rootfs/file",
		},
		request: func(serverURL string) (*http.Request, error) {
			return http.NewRequest(http.MethodGet, serverURL+"/api/images", nil)
		},
		response:     `{"test-image": {"kernels":[], "size":0, "buildtime":0, "writable":true}}`,
		authenticate: true,
	},
	{
		name: "test get single image",
		initFiles: []string{
			"/var/lib/warewulf/chroots/test-image/rootfs/file",
		},
		request: func(serverURL string) (*http.Request, error) {
			return http.NewRequest(http.MethodGet, serverURL+"/api/images/test-image", nil)
		},
		response:     `{"kernels":[], "size":0, "buildtime":0, "writable":true}`,
		authenticate: true,
	},
	{
		name: "test build image",
		initFiles: []string{
			"/var/lib/warewulf/chroots/test-image/rootfs/file",
		},
		request: func(serverURL string) (*http.Request, error) {
			return http.NewRequest(http.MethodPost, serverURL+"/api/images/test-image/build?force=true&default=true", nil)
		},
		response: `{"kernels":[], "size":512, "buildtime":"<<PRESENCE>>", "writable":true}`,
		resultFiles: []string{
			"/srv/warewulf/images/test-image.img",
			"/srv/warewulf/images/test-image.img.gz",
		},
		authenticate: true,
	},
	{
		name: "test rename image",
		initFiles: []string{
			"/var/lib/warewulf/chroots/test-image/rootfs/file",
		},
		request: func(serverURL string) (*http.Request, error) {
			return http.NewRequest(http.MethodPatch, serverURL+"/api/images/test-image?build=true", bytes.NewBuffer([]byte(`{"name": "new-image"}`)))
		},
		response:     `{"kernels":[], "size":512, "buildtime":"<<PRESENCE>>", "writable":true}`,
		authenticate: true,
	},
	{
		name: "test delete image",
		initFiles: []string{
			"/var/lib/warewulf/chroots/new-image/rootfs/file",
		},
		request: func(serverURL string) (*http.Request, error) {
			return http.NewRequest(http.MethodDelete, serverURL+"/api/images/new-image", nil)
		},
		response: `{"kernels":[], "size":512, "buildtime":"<<PRESENCE>>", "writable":true}`,
		resultAbsentFiles: []string{
			"/var/lib/warewulf/chroots/new-image",
			"/srv/warewulf/images/new-image.img",
			"/srv/warewulf/images/new-image.img.gz",
		},
		authenticate: true,
	},
}

func TestImageAPIImportSIF(t *testing.T) {
	authData := `
users:
- name: admin
  password hash: $2b$05$5QVWDpiWE7L4SDL9CYdi3O/l6HnbNOLoXgY2sa1bQQ7aSBKdSqvsC
`
	env := testenv.New(t)
	defer env.RemoveAll()
	warewulfd.SetNoDaemon()

	sifPath := env.GetPath("image.sif")
	siftest.WriteSIF(t, sifPath, map[string]string{"bin/sh": "shell"})
	noShellPath := env.GetPath("no-shell.sif")
	siftest.WriteSIF(t, noShellPath, map[string]string{"etc/hostname": ""})
	env.WriteFile("image.tar", "not a sif")
	env.WriteFile("var/lib/warewulf/chroots/existing-remote/rootfs/bin/sh", "shell")
	registry, pinned := siftest.Registry(t, sifPath, true)
	noShell, _ := siftest.Registry(t, noShellPath, true)
	notSIF, _ := siftest.Registry(t, env.GetPath("image.tar"), true)
	t.Setenv("WAREWULF_OCI_PLATFORM", "")

	tests := []struct {
		name   string
		image  string
		uri    string
		status int
		result string
	}{
		{
			name:   "oras",
			image:  "remote-sif",
			uri:    registry,
			status: http.StatusOK,
			result: "/var/lib/warewulf/chroots/remote-sif/rootfs/bin/sh",
		},
		{
			name:   "oras digest",
			image:  "pinned",
			uri:    pinned,
			status: http.StatusOK,
			result: "/var/lib/warewulf/chroots/pinned/rootfs/bin/sh",
		},
		{
			name:   "oras index",
			image:  "index",
			uri:    registry + ":index",
			status: http.StatusOK,
			result: "/var/lib/warewulf/chroots/index/rootfs/bin/sh",
		},
		{
			name:   "oras existing image",
			image:  "existing-remote",
			uri:    registry,
			status: http.StatusConflict,
			result: "/var/lib/warewulf/chroots/existing-remote/rootfs/bin/sh",
		},
		{
			name:   "invalid oras URI",
			uri:    "oras://bad host/node",
			status: http.StatusBadRequest,
		},
		{
			name:   "oras non-SIF content",
			uri:    notSIF,
			status: http.StatusBadRequest,
		},
		{
			name:   "oras without shell",
			uri:    noShell,
			status: http.StatusBadRequest,
		},
		{
			name:   "oras unsupported layer",
			uri:    registry + ":other",
			status: http.StatusBadRequest,
		},
		{
			name:   "sif path",
			image:  "sif-image",
			uri:    sifPath,
			status: http.StatusOK,
			result: "/var/lib/warewulf/chroots/sif-image/rootfs/bin/sh",
		},
		{
			// relies on "sif path" above having imported sif-image
			name:   "existing image",
			image:  "sif-image",
			uri:    sifPath,
			status: http.StatusConflict,
			result: "/var/lib/warewulf/chroots/sif-image/rootfs/bin/sh",
		},
		{
			name:   "sif file uri",
			image:  "sif-uri-image",
			uri:    "file://" + sifPath,
			status: http.StatusOK,
			result: "/var/lib/warewulf/chroots/sif-uri-image/rootfs/bin/sh",
		},
		{
			name:   "not a sif",
			uri:    env.GetPath("image.tar"),
			status: http.StatusBadRequest,
		},
		{
			name:   "relative path",
			uri:    "image.sif",
			status: http.StatusBadRequest,
		},
		{
			name:   "missing sif",
			uri:    env.GetPath("missing.sif"),
			status: http.StatusBadRequest,
		},
		{
			name:   "sif without shell",
			uri:    noShellPath,
			status: http.StatusBadRequest,
		},
	}
	auth := config.NewAuthentication()
	assert.NoError(t, auth.ParseFromRaw([]byte(authData)))
	allowedNets := []net.IPNet{{IP: net.IPv4(127, 0, 0, 0), Mask: net.CIDRMask(8, 32)}}
	srv := httptest.NewServer(Handler(auth, allowedNets))
	defer srv.Close()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name := tt.image
			if name == "" {
				name = "rejected-image"
			}
			body := fmt.Sprintf(`{"uri": %q}`, tt.uri)
			if strings.HasPrefix(tt.uri, "oras://") {
				body = fmt.Sprintf(`{"uri": %q, "nohttps": true, "user": "test", "password": "secret"}`, tt.uri)
			}
			req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/images/"+name+"/import", bytes.NewBufferString(body))
			assert.NoError(t, err)
			req.SetBasicAuth("admin", "admin")
			resp, err := http.DefaultTransport.RoundTrip(req)
			assert.NoError(t, err)
			if tt.uri == noShell {
				data, err := io.ReadAll(resp.Body)
				assert.NoError(t, err)
				assert.Contains(t, string(data), noShell)
				assert.NotContains(t, string(data), env.BaseDir)
			}
			assert.NoError(t, resp.Body.Close())
			assert.Equal(t, tt.status, resp.StatusCode)
			if tt.result != "" {
				assert.Equal(t, "shell", env.ReadFile(tt.result))
			}
		})
	}
	assert.NoDirExists(t, env.GetPath("/var/lib/warewulf/chroots/rejected-image"))
}

func TestImageAPI(t *testing.T) {
	authData := `
users:
- name: admin
  password hash: $2b$05$5QVWDpiWE7L4SDL9CYdi3O/l6HnbNOLoXgY2sa1bQQ7aSBKdSqvsC
`
	env := testenv.New(t)
	defer env.RemoveAll()

	warewulfd.SetNoDaemon()

	for _, tt := range imageTests {
		t.Run(tt.name, func(t *testing.T) {
			// Create test files
			for _, fileName := range tt.initFiles {
				env.CreateFile(fileName)
			}

			auth := config.NewAuthentication()
			err := auth.ParseFromRaw([]byte(authData))
			assert.NoError(t, err)

			allowedNets := []net.IPNet{
				{
					IP:   net.IPv4(127, 0, 0, 0),
					Mask: net.CIDRMask(8, 32),
				},
			}
			srv := httptest.NewServer(Handler(auth, allowedNets))
			defer srv.Close()

			req, err := tt.request(srv.URL)
			assert.NoError(t, err)

			if tt.authenticate {
				req.SetBasicAuth("admin", "admin")
			}

			resp, err := http.DefaultTransport.RoundTrip(req)
			assert.NoError(t, err)

			expectedStatus := tt.status
			if expectedStatus == 0 {
				expectedStatus = http.StatusOK
			}
			assert.Equal(t, expectedStatus, resp.StatusCode)

			body, err := io.ReadAll(resp.Body)
			assert.NoError(t, err)
			assert.NoError(t, resp.Body.Close())

			if expectedStatus == http.StatusUnauthorized {
				// For plain text responses like Unauthorized
				assert.Equal(t, tt.response, string(body))
			} else {
				// For JSON responses
				ja := jsonassert.New(t)
				ja.Assert(string(body), tt.response)
			}

			for _, fileName := range tt.resultFiles {
				assert.FileExists(t, env.GetPath(fileName))
			}

			for _, fileName := range tt.resultAbsentFiles {
				assert.NoFileExists(t, env.GetPath(fileName))
			}
		})
	}
}
