package warewulfd

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"text/template"

	"github.com/Masterminds/sprig/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

func Test_ImageCompression(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	env.WriteFile("etc/warewulf/nodes.conf", `nodes:
  n1:
    image name: rocky
    network devices:
      default:
        hwaddr: 00:00:00:00:00:ff
`)
	env.WriteFile("etc/warewulf/ipxe/default.ipxe", "{{.ImageCompress}}")
	env.WriteFile("srv/warewulf/images/rocky.img", "raw")
	env.WriteFile("srv/warewulf/images/rocky.img.gz", "gz")
	assert.NoError(t, LoadNodeDB())
	conf := warewulfconf.Get()
	conf.Warewulf.SecureP = warewulfconf.NewSecureRoutes()

	get := func(url string) (int, string) {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		req.RemoteAddr = "10.10.10.10:9873"
		w := httptest.NewRecorder()
		HandleProvision(w, req)
		res := w.Result()
		defer func() { _ = res.Body.Close() }()
		data, err := io.ReadAll(res.Body)
		assert.NoError(t, err)
		return res.StatusCode, string(data)
	}
	ipxe := "/ipxe/00:00:00:00:00:ff"

	// configured, but the image was built without zstd
	conf.Warewulf.ImageCompression = "zstd"
	_, body := get(ipxe)
	assert.Equal(t, "gz", body)
	status, _ := get("/image/00:00:00:00:00:ff?compress=zst")
	assert.Equal(t, http.StatusNotFound, status)

	env.WriteFile("srv/warewulf/images/rocky.img.zst", "zst")
	_, body = get(ipxe)
	assert.Equal(t, "zst", body)
	status, body = get("/image/00:00:00:00:00:ff?compress=zst")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "zst", body)
	_, body = get("/image/00:00:00:00:00:ff?compress=gz")
	assert.Equal(t, "gz", body)

	// not configured, even though a zstd copy is present
	conf.Warewulf.ImageCompression = ""
	_, body = get(ipxe)
	assert.Equal(t, "gz", body)
}

func Test_ImageCompressionIpxeTemplate(t *testing.T) {
	text, err := os.ReadFile("../../../etc/ipxe/default.ipxe")
	require.NoError(t, err)
	tmpl, err := template.New("default.ipxe").Funcs(sprig.TxtFuncMap()).Parse(string(text))
	require.NoError(t, err)

	section := func(compress string) string {
		var buf bytes.Buffer
		require.NoError(t, tmpl.Execute(&buf, &templateVars{ImageCompress: compress}))
		_, rest, found := strings.Cut(buf.String(), "\n:imgextract_continue\n")
		require.True(t, found)
		return rest
	}

	// zstd leaves the imgextract method before its first imgextract command,
	// which some iPXE builds lack
	before, _, _ := strings.Cut(section("zst"), "\nimgextract ")
	assert.Contains(t, before, "\ngoto initrd_continue\n")
	assert.Contains(t, section("zst"), "&compress=zst || goto error_reboot")

	before, _, _ = strings.Cut(section("gz"), "\nimgextract ")
	assert.NotContains(t, before, "goto initrd_continue")
	assert.NotContains(t, section("gz"), "compress=zst")
}
