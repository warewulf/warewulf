package overlay

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func TestTemplateConfig(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	n := node.NewNode("node01")
	n.Comment = "node comment"
	empty, err := InitStruct("test", n, nil)
	require.NoError(t, err)
	assert.Nil(t, empty.Config.Hostfile)
	assert.Nil(t, empty.Config.WWClient)
	assert.False(t, empty.Config.Ipv6())

	env.WriteFile("etc/warewulf/warewulf.conf", `comment: controller-comment-canary
ipaddr: 192.0.2.1/24
ipaddr6: 2001:db8::1/64
fqdn: sms.example.test
hostfile: {overlays: hosts}
wwclient: {port: 987}
api: {enabled: true, tls: true, allowed subnets: [198.51.100.0/24]}
image mounts:
  - {source: /srv/source, dest: /dst, readonly: true, options: mount-option-canary}
`)
	conf := env.Configure()
	data, err := InitStruct("test", n, nil)
	require.NoError(t, err)
	require.IsType(t, (*config.WarewulfYaml)(nil), data.Config)
	env.WriteFile("test.ww", `{{.Comment}} {{.Config.Fqdn}} {{.Config.IpCIDR}} {{.Config.NetworkCIDR6}} {{.Config.Ipv6}}
{{with .Config.Hostfile}}{{index .Overlays 0}}{{end}} {{with .Config.WWClient}}{{.Port}}{{end}} {{.Config.API.Enabled}} {{.Config.API.TLSEnabled}}
{{range .Config.MountsImage}}{{.Source}} {{.Dest}} {{.ReadOnly}} {{.Copy}}{{end}}
{{toJson .Config}}`)
	rendered, err := RenderTemplate(env.GetPath("test.ww"), data)
	require.NoError(t, err)
	output := rendered.Files[0].Buffer.String()
	assert.Contains(t, output, "node comment sms.example.test 192.0.2.1/24 2001:db8::/64 true\nhosts 987 true true\n/srv/source /dst true false")
	for _, excluded := range []string{"controller-comment-canary", "mount-option-canary", "198.51.100.", config.GetWarewulfConf(conf)} {
		assert.NotContains(t, output, excluded)
		assert.NotContains(t, fmt.Sprintf("%#v", data.Config), excluded)
	}
	for _, name := range []string{"Dump", "Parse", "Read", "PersistToFile", "GetWarewulfConf", "InitializedFromFile", "Autodetected"} {
		_, found := reflect.TypeOf(data.Config).MethodByName(name)
		assert.False(t, found, "exposed controller method %s", name)
	}

	assert.Empty(t, data.Config.Comment)
	assert.Nil(t, data.Config.API.AllowedNets)
	assert.Empty(t, data.Config.API.AllowedIPNets())
	assert.Empty(t, data.Config.MountsImage[0].Options)
	assert.Equal(t, "controller-comment-canary", conf.Comment)
	assert.NotEmpty(t, conf.API.AllowedNets)
	assert.Equal(t, "mount-option-canary", conf.MountsImage[0].Options)
	*data.Config.API.EnabledP = false
	assert.True(t, conf.API.Enabled())

	data.Config.Hostfile.Overlays[0] = "other"
	data.Config.WWClient.Port++
	data.Config.TFTP.IpxeBinaries["00:00"] = "other"
	assert.Equal(t, "hosts", conf.Hostfile.Overlays[0])
	assert.Equal(t, uint16(987), conf.WWClient.Port)
	assert.NotEqual(t, "other", conf.TFTP.IpxeBinaries["00:00"])
}

func TestDeprecatedConfigAliases(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	env.WriteFile("etc/warewulf/warewulf.conf", "ipaddr: 192.0.2.1/24\nipaddr6: 2001:db8::1/64")
	env.Configure()
	n := node.NewNode("node01")
	n.NetDevs = map[string]*node.NetDev{"eth0": {Ipaddr: net.ParseIP("192.0.2.77")}}
	data, err := InitStruct("site", n, []node.Node{n})
	require.NoError(t, err)
	data.BuildSource = "site/legacy.ww"

	var legacy, current strings.Builder
	require.Len(t, deprecatedConfigFields, 19)
	for old, newField := range deprecatedConfigFields {
		// Compare both the Go type and the serialized value, including when
		// the template accesses an entire section. Native sections are pointers;
		// legacy aliases must continue to return the corresponding struct value.
		fmt.Fprintf(&legacy, "{{printf \"%%T\" $.%[1]s}} {{toJson .%[1]s}}\n", old)
		fmt.Fprintf(&current, "{{printf \"%%T\" $.Config.%[1]s | trimPrefix \"*\"}} {{toJson .Config.%[1]s}}\n", newField)
	}
	env.WriteFile("legacy.ww", legacy.String())
	env.WriteFile("current.ww", current.String())
	env.WriteFile("node.ww", `{{range .AllNodes}}{{range .NetDevs}}{{.Ipaddr}}{{end}}{{end}}`)

	// os.File supports concurrent writes from rendering goroutines.
	logs, err := os.CreateTemp(t.TempDir(), "warnings")
	require.NoError(t, err)
	defer func() { assert.NoError(t, logs.Close()) }()
	warnedConfigFields.Clear()
	t.Cleanup(warnedConfigFields.Clear)
	wwlog.SetLogWriterErr(logs)
	t.Cleanup(func() { wwlog.SetLogWriterErr(os.Stderr) })
	expected, err := RenderTemplate(env.GetPath("current.ww"), data)
	require.NoError(t, err)
	nodeRender, err := RenderTemplate(env.GetPath("node.ww"), data)
	require.NoError(t, err)
	assert.Equal(t, "192.0.2.77", nodeRender.Files[0].Buffer.String())
	before, err := os.ReadFile(logs.Name())
	require.NoError(t, err)
	assert.Empty(t, before)

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			actual, err := RenderTemplate(env.GetPath("legacy.ww"), data)
			if assert.NoError(t, err) {
				assert.Equal(t, expected.Files[0].Buffer.String(), actual.Files[0].Buffer.String())
			}
		})
	}
	wg.Wait()

	// Direct RenderTemplate callers can pass the zero value.
	env.WriteFile("zero.ww", `{{.Ipaddr}}:{{.Warewulf.Port}}:{{.Ipv6}}`)
	zero, err := RenderTemplate(env.GetPath("zero.ww"), TemplateStruct{})
	require.NoError(t, err)
	assert.Equal(t, ":0:false", zero.Files[0].Buffer.String())

	after, err := os.ReadFile(logs.Name())
	require.NoError(t, err)
	assert.Equal(t, len(deprecatedConfigFields), bytes.Count(after, []byte("\n")))
	for old, replacement := range deprecatedConfigFields {
		message := fmt.Sprintf("template %q uses deprecated .%s (use .Config.%s)", data.BuildSource, old, replacement)
		assert.Contains(t, string(after), message)
	}
}
