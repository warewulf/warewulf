package info

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/warewulfd"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func Test_Overlay_Variables(t *testing.T) {
	tests := []struct {
		name           string
		writeFiles     map[string]string
		args           []string
		expectError    bool
		expectedOutput string
	}{
		{
			name: "overlay variables",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/test.ww": `
{{/* .Kernel.Tags.foo: "some help text" */}}
{{/* wwdoc1: First Line */}}
{{ .Node.Tags.bar }}
{{/* wwdoc2: Second Line */}}
`,
			},
			args:        []string{"test-overlay", "test.ww"},
			expectError: false,
			expectedOutput: "First Line\n" +
				"Second Line\n" +
				"\n" +
				"VARIABLE        OPTION  TYPE    HELP\n" +
				"--------        ------  ----    ----\n" +
				".Node.Tags.bar          string  \n",
		},
		{
			name: "overlay variables no file",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/test.ww": ``,
			},
			args:        []string{"test-overlay", "no-file.ww"},
			expectError: true,
		},
		{
			name:        "overlay variables no overlay",
			args:        []string{"no-overlay", "test.ww"},
			expectError: true,
		},
		{
			name: "nested fields multiple levels",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/nested.ww": `
{{ .Kernel.Args }}
{{ .Ipmi.UserName }}
{{ .Ipmi.Ipaddr }}
{{ .Warewulf.Port }}
`,
			},
			args:        []string{"test-overlay", "nested.ww"},
			expectError: false,
			expectedOutput: "VARIABLE        OPTION        TYPE      HELP\n" +
				"--------        ------        ----      ----\n" +
				".Ipmi.Ipaddr    --ipmiaddr    IP        the IPMI IP address\n" +
				".Ipmi.UserName  --ipmiuser    string    the IPMI username\n" +
				".Kernel.Args    --kernelargs  []string  kernel arguments\n" +
				".Warewulf.Port                int       Deprecated. Use .Config.Warewulf.Port.\n",
		},
		{
			name: "template without variables",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/no-vars.ww": `
# Static configuration file
# This file has no template variables
static_value=true
`,
			},
			args:        []string{"test-overlay", "no-vars.ww"},
			expectError: false,
			expectedOutput: `VARIABLE  OPTION  TYPE  HELP
--------  ------  ----  ----
`,
		},
		{
			name: "only documentation no variables",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/doc-only.ww": `
{{/* wwdoc: This is just documentation */}}
{{/* wwdoc2: No actual template variables used */}}
Static content here
`,
			},
			args:        []string{"test-overlay", "doc-only.ww"},
			expectError: false,
			expectedOutput: `This is just documentation
No actual template variables used

VARIABLE  OPTION  TYPE  HELP
--------  ------  ----  ----
`,
		},
		{
			name: "template parse error",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/invalid.ww": `
{{ .Id }
{{ unclosed range .NetDevs }}
`,
			},
			args:        []string{"test-overlay", "invalid.ww"},
			expectError: true,
		},
		{
			name: "inline comment documentation",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/inline-doc.ww": `
{{/* .Id: The unique node identifier */}}
{{/* .Hostname: The node's hostname in DNS */}}
{{/* .Tags.env: Environment tag (prod, dev, test) */}}
{{ .Id }}
{{ .Hostname }}
{{ .Tags.env }}
`,
			},
			args:        []string{"test-overlay", "inline-doc.ww"},
			expectError: false,
			expectedOutput: `VARIABLE   OPTION  TYPE    HELP
--------   ------  ----    ----
.Hostname          string  The node's hostname in DNS
.Id                string  The unique node identifier
.Tags.env          string  Environment tag (prod, dev, test)
`,
		},
		{
			name: "complex conditional branches",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/conditionals.ww": `
{{ if eq .Kernel.Version "5.15" }}
Old kernel
{{ else if gt (len .NetDevs) 0 }}
Has network: {{ .Id }}
{{ else }}
Default: {{ .Hostname }}
{{ end }}
`,
			},
			args:        []string{"test-overlay", "conditionals.ww"},
			expectError: false,
			expectedOutput: "VARIABLE         OPTION           TYPE                     HELP\n" +
				"--------         ------           ----                     ----\n" +
				".Hostname                         string                   \n" +
				".Id                               string                   \n" +
				".Kernel.Version  --kernelversion  string                   kernel version\n" +
				".NetDevs                          map[string]*node.NetDev  \n",
		},
		{
			name: "sprig function pipelines",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/sprig.ww": `
{{ .Id | upper }}
{{ .Hostname | lower }}
{{ .Kernel.Args | join " " }}
{{ .Tags.foo | default "bar" }}
`,
			},
			args:        []string{"test-overlay", "sprig.ww"},
			expectError: false,
			expectedOutput: "VARIABLE      OPTION        TYPE      HELP\n" +
				"--------      ------        ----      ----\n" +
				".Hostname                   string    \n" +
				".Id                         string    \n" +
				".Kernel.Args  --kernelargs  []string  kernel arguments\n" +
				".Tags.foo                   string    \n",
		},
		{
			name: "include function usage",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/include.ww": `
{{ Include "/etc/passwd" }}
{{ IncludeFrom .ImageName "/etc/group" }}
`,
			},
			args:        []string{"test-overlay", "include.ww"},
			expectError: false,
			expectedOutput: "VARIABLE    OPTION   TYPE    HELP\n" +
				"--------    ------   ----    ----\n" +
				".ImageName  --image  string  image name\n",
		},
		{
			name: "mixed documentation types",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/mixed-doc.ww": `
{{/* wwdoc: Configuration for network interfaces */}}
{{/* wwdoc-details: This template generates network configs */}}
{{/* .NetDevs: Map of network devices by name */}}
{{/* .Id: Node identifier */}}
{{ .Id }}
{{ .NetDevs }}
`,
			},
			args:        []string{"test-overlay", "mixed-doc.ww"},
			expectError: false,
			expectedOutput: "Configuration for network interfaces\n" +
				"This template generates network configs\n" +
				"\n" +
				"VARIABLE  OPTION  TYPE                     HELP\n" +
				"--------  ------  ----                     ----\n" +
				".Id               string                   Node identifier\n" +
				".NetDevs          map[string]*node.NetDev  Map of network devices by name\n",
		},
		{
			name: "tag field access",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/tags.ww": `
{{ .Tags.foo }}
{{ .Ipmi.Tags.vlan }}
{{ .NetDevs }}
`,
			},
			args:        []string{"test-overlay", "tags.ww"},
			expectError: false,
			expectedOutput: "VARIABLE         OPTION  TYPE                     HELP\n" +
				"--------         ------  ----                     ----\n" +
				".Ipmi.Tags.vlan          string                   \n" +
				".NetDevs                 map[string]*node.NetDev  \n" +
				".Tags.foo                string                   \n",
		},
		{
			name: "dollar sign root context",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/dollar.ww": `
{{ $.Id }}
{{ $.BuildHost }}
{{ $.Ipaddr }}
`,
			},
			args:        []string{"test-overlay", "dollar.ww"},
			expectError: false,
			expectedOutput: "VARIABLE     OPTION  TYPE    HELP\n" +
				"--------     ------  ----    ----\n" +
				"$.BuildHost          string  \n" +
				"$.Id                 string  \n" +
				"$.Ipaddr             string  Deprecated. Use .Config.Ipaddr.\n",
		},
		{
			name: "range over map basic",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/range-map.ww": `
{{/* wwdoc: Network device iteration */}}
{{- range $devname, $netdev := .NetDevs }}
Device: {{ $netdev.Device }}
Type: {{ $netdev.Type }}
IP: {{ $netdev.Ipaddr }}
{{- end }}
`,
			},
			args:        []string{"test-overlay", "range-map.ww"},
			expectError: false,
			expectedOutput: "Network device iteration\n" +
				"\n" +
				"VARIABLE        OPTION    TYPE                     HELP\n" +
				"--------        ------    ----                     ----\n" +
				"$netdev.Device  --netdev  string                   the device for given network\n" +
				"$netdev.Ipaddr  --ipaddr  IP                       IPv4 address in given network\n" +
				"$netdev.Type    --type    string                   device type of given network\n" +
				".NetDevs                  map[string]*node.NetDev  \n",
		},
		{
			name: "range over map with output verification",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/range-verify.ww": `
{{- range $devname, $netdev := .NetDevs }}
{{ $devname }}
{{ $netdev.Device }}
{{ $netdev.Type }}
{{- end }}
`,
			},
			args:        []string{"test-overlay", "range-verify.ww"},
			expectError: false,
			expectedOutput: "VARIABLE        OPTION    TYPE                     HELP\n" +
				"--------        ------    ----                     ----\n" +
				"$netdev.Device  --netdev  string                   the device for given network\n" +
				"$netdev.Type    --type    string                   device type of given network\n" +
				".NetDevs                  map[string]*node.NetDev  \n",
		},
		{
			name: "empty collection checks",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/empty.ww": `
{{ if gt (len .NetDevs) 0 }}
Has devices
{{ end }}
{{ if .FileSystems }}
Has filesystems
{{ end }}
`,
			},
			args:        []string{"test-overlay", "empty.ww"},
			expectError: false,
			expectedOutput: "VARIABLE      OPTION  TYPE                         HELP\n" +
				"--------      ------  ----                         ----\n" +
				".FileSystems          map[string]*node.FileSystem  \n" +
				".NetDevs              map[string]*node.NetDev      \n",
		},
		{
			name: "file and abort directives",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/control.ww": `
{{ file "output.conf" }}
{{ if .Tags.enabled }}
Config: {{ .Tags.value }}
{{ else }}
{{ abort }}
{{ end }}
`,
			},
			args:        []string{"test-overlay", "control.ww"},
			expectError: false,
			expectedOutput: "VARIABLE       OPTION  TYPE    HELP\n" +
				"--------       ------  ----    ----\n" +
				".Tags.enabled          string  \n" +
				".Tags.value            string  \n",
		},
		{
			name: "wwdoc comments with trimmed whitespace",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/trimmed-doc.ww": `
{{- /* wwdoc: Configuration for GPU MIG partitions with trimmed whitespace */ -}}
{{- /* wwdoc-details: This template demonstrates wwdoc comments with {{- -}} syntax */ -}}
{{- /* .Tags.gpuMigProfiles: List of MIG profile IDs with GPU indices */ -}}}
GPU Profile: {{ .Tags.gpuMigProfiles }}
`,
			},
			args:        []string{"test-overlay", "trimmed-doc.ww"},
			expectError: false,
			expectedOutput: "Configuration for GPU MIG partitions with trimmed whitespace\n" +
				"This template demonstrates wwdoc comments with {{- -}} syntax\n" +
				"\n" +
				"VARIABLE              OPTION  TYPE    HELP\n" +
				"--------              ------  ----    ----\n" +
				".Tags.gpuMigProfiles          string  List of MIG profile IDs with GPU indices\n",
		},
		{
			name: "wwdoc comments with half-trimmed whitespace",
			writeFiles: map[string]string{
				"var/lib/warewulf/overlays/test-overlay/half-trimmed-doc.ww": `
{{- /* wwdoc: Configuration for GPU MIG partitions with half-trimmed whitespace */}}
{{- /* wwdoc-details: This template demonstrates wwdoc comments with {{- }} syntax */}}
{{- /* .Tags.gpuMigProfiles: List of MIG profile IDs with GPU indices */}}}
GPU Profile: {{ .Tags.gpuMigProfiles }}
`,
			},
			args:        []string{"test-overlay", "half-trimmed-doc.ww"},
			expectError: false,
			expectedOutput: "Configuration for GPU MIG partitions with half-trimmed whitespace\n" +
				"This template demonstrates wwdoc comments with {{- }} syntax\n" +
				"\n" +
				"VARIABLE              OPTION  TYPE    HELP\n" +
				"--------              ------  ----    ----\n" +
				".Tags.gpuMigProfiles          string  List of MIG profile IDs with GPU indices\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			warewulfd.SetNoDaemon()

			for path, content := range tt.writeFiles {
				env.WriteFile(path, content)
			}
			baseCmd := GetCommand()
			buf := new(bytes.Buffer)
			baseCmd.SetOut(buf)
			baseCmd.SetErr(buf)
			wwlog.SetLogWriter(buf)

			baseCmd.SetArgs(tt.args)
			err := baseCmd.Execute()

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			if tt.expectedOutput != "" {
				output := buf.String()
				assert.Equal(t, tt.expectedOutput, output)
			} else {
				// For tests without expected output, print actual output for debugging
				// This helps understand what variables are being detected
				if testing.Verbose() {
					t.Logf("Output:\n%s", buf.String())
				}
			}
		})
	}
}

const nodeInfoTestNodesConf = `nodeprofiles:
  default:
    tags:
      profiletag: from-profile
nodes:
  node1:
    profiles:
      - default
    image name: test-image
    kernel:
      version: 6.1.0
      args:
        - quiet
    tags:
      foo: bar
    network devices:
      default:
        device: eth0
        ipaddr: 10.0.0.10
      ib0:
        device: ib0
        ipaddr: 192.168.1.10
`

func TestOverlayInfoNodeValues(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	warewulfd.SetNoDaemon()

	env.WriteFile("etc/warewulf/nodes.conf", nodeInfoTestNodesConf)
	env.WriteFile("var/lib/warewulf/overlays/test-overlay/node.ww", `{{ .Id }}
{{ .Hostname }}
{{ .ImageName }}
{{ .Kernel.Version }}
{{ .Tags.foo }}
{{ .NetDevs }}
{{ range $devname, $netdev := .NetDevs }}{{ $netdev.Ipaddr }}{{ end }}
`)

	output, err := executeInfoCommand("--node", "node1", "test-overlay", "node.ww")
	assert.NoError(t, err)
	assert.Contains(t, output, "VARIABLE")
	assert.Contains(t, output, "VALUE")
	assert.Contains(t, normalizedOutputRows(output), ".Id node1 string")
	assert.Contains(t, normalizedOutputRows(output), ".Hostname node1 string")
	assert.Contains(t, normalizedOutputRows(output), ".ImageName test-image --image string image name")
	assert.Contains(t, normalizedOutputRows(output), ".Tags.foo bar string")
	assert.Contains(t, normalizedOutputRows(output), ".NetDevs 2 entries map[string]*node.NetDev")
	assert.Contains(t, normalizedOutputRows(output), "$netdev.Ipaddr default=10.0.0.10, ib0=192.168.1.10 --ipaddr IP IPv4 address in given network")
}

func TestOverlayInfoConfigScopes(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	warewulfd.SetNoDaemon()

	env.WriteFile("etc/warewulf/nodes.conf", `nodes:
  node1:
    ipmi:
      ipaddr: 198.51.100.2
    network devices:
      eth0:
        ipaddr: 192.0.2.2
        netmask: 255.255.255.0
`)
	env.WriteFile("etc/warewulf/warewulf.conf", `ipaddr: 192.0.2.1/24
wwclient:
  port: 1111
`)
	env.Configure()
	env.WriteFile("var/lib/warewulf/overlays/test-overlay/config.ww", `{{ .Ipaddr }}
{{ with .Config }}{{ .Ipaddr }}{{ with .WWClient }}{{ .Port }}{{ end }}{{ end }}
{{ with .Ipmi }}{{ .Ipaddr }}{{ end }}
{{ range .NetDevs }}{{ .Ipaddr }} {{ .IpCIDR }} {{ $.NetworkCIDR }}{{ end }}
{{/* .Dhcp.Enabled: Site DHCP setting. */}}{{ .Dhcp.Enabled }}
{{ $ctx := . }}
{{ with $ctx := .Config }}{{ .IpCIDR }}{{ end }}{{ $ctx.Ipaddr }}
{{ $cfg := .Config }}{{ with $cfg }}{{ .Network }}{{ end }}
{{ range .NetDevs }}{{ with $.Config }}{{ .Netmask }}{{ end }}{{ end }}
{{ .Config.Comment }} {{ .Node.id }}
`)

	output, err := executeInfoCommand("--node", "node1", "test-overlay", "config.ww")
	assert.NoError(t, err)
	rows := normalizedOutputRows(output)
	assert.Contains(t, rows, ".Ipaddr 192.0.2.1 string Deprecated. Use .Config.Ipaddr.")
	assert.Contains(t, rows, "$ctx.Ipaddr 192.0.2.1 string Deprecated. Use .Config.Ipaddr.")
	assert.Contains(t, rows, ".Config.IpCIDR 192.0.2.1/24 string")
	assert.Contains(t, rows, ".Config.Network 192.0.2.0 string")
	assert.Contains(t, rows, ".Config.Netmask 255.255.255.0 string")
	assert.Contains(t, rows, ".Config.Comment string")
	assert.NotContains(t, output, ".Node.id")
	assert.Contains(t, rows, ".Config.Ipaddr 192.0.2.1 string")
	assert.Contains(t, rows, ".Config.WWClient.Port 1111 uint16")
	assert.Contains(t, rows, ".Ipmi.Ipaddr 198.51.100.2 --ipmiaddr IP the IPMI IP address")
	assert.Contains(t, rows, ".NetDevs.Ipaddr eth0=192.0.2.2 --ipaddr IP IPv4 address in given network")
	assert.Contains(t, rows, ".NetDevs.IpCIDR eth0=192.0.2.2/24 string")
	assert.Contains(t, rows, "$.NetworkCIDR 192.0.2.0/24 string Deprecated. Use .Config.NetworkCIDR.")
	assert.Contains(t, rows, ".Dhcp.Enabled true bool Site DHCP setting. Deprecated. Use .Config.DHCP.Enabled.")

	env.WriteFile("etc/warewulf/warewulf.conf", "")
	env.Configure()
	output, err = executeInfoCommand("--node", "node1", "--format", "json", "test-overlay", "config.ww")
	assert.NoError(t, err)
	var payload infoOutput
	if assert.NoError(t, json.Unmarshal([]byte(output), &payload)) {
		assert.True(t, containsVariableValue(payload.Vars, ".Config.WWClient", "<nil>"))
		assert.True(t, containsVariableValue(payload.Vars, ".Config.WWClient.Port", "<unresolved>"))
	}
}

func TestOverlayInfoVariableBindings(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	warewulfd.SetNoDaemon()
	env.WriteFile("etc/warewulf/warewulf.conf", "ipaddr: 192.0.2.1/24\n")
	env.Configure()
	env.WriteFile("etc/warewulf/nodes.conf", `nodes:
  empty: {}
  one:
    network devices:
      a: {ipaddr: 192.0.2.11}
  two:
    ipmi: {ipaddr: 198.51.100.2}
    network devices:
      a: {ipaddr: 192.0.2.11}
      b: {ipaddr: 192.0.2.12}
`)

	const afterRange = `{{$ctx := .}}{{range .NetDevs}}{{$ctx = .}}{{end}}actual={{$ctx.Ipaddr}}`
	const shadow = `{{$ctx := .}}{{$ctx.Ipaddr}}{{range $ctx := .NetDevs}}/{{$ctx.Ipaddr}}{{end}}`
	const recursive = `{{define "r"}}{{if .next}}{{template "r" (dict "next" false "ctx" .ctx)}}{{else}}{{.ctx.Ipaddr}}{{end}}{{end}}{{template "r" (dict "next" true "ctx" .)}}`
	tests := []struct {
		name, template, node, renderedSuffix string
		variable, value, replacement         string
	}{
		{"empty range", afterRange, "empty", "actual=192.0.2.1", "$ctx.Ipaddr", "<dynamic>", ""},
		{"one iteration", afterRange, "one", "actual=192.0.2.11", "$ctx.Ipaddr", "<dynamic>", ""},
		{"two iterations", afterRange, "two", "actual=192.0.2.12", "$ctx.Ipaddr", "<dynamic>", ""},
		{"loop-carried binding", `{{$ctx := .}}{{range .NetDevs}}{{$ctx.Ipaddr}}/{{$ctx = .}}{{end}}`, "two", "192.0.2.1/192.0.2.11/", "$ctx.Ipaddr", "<dynamic>", ""},
		{"conditional assignment", `{{$ctx := .}}{{if .Ipmi}}{{$ctx = .Ipmi}}{{end}}{{$ctx.Ipaddr}}`, "two", "198.51.100.2", "$ctx.Ipaddr", "<dynamic>", ""},
		{"assigned range pipeline", `{{$ctx := .}}{{range $ctx = .NetDevs}}{{end}}{{$ctx.Ipaddr}}`, "two", "192.0.2.12", "$ctx.Ipaddr", "<dynamic>", ""},
		{"grouped argument assignment", `{{$ctx := .}}{{printf "%v" ($ctx = .Ipmi)}}actual={{$ctx.Ipaddr}}`, "two", "actual=198.51.100.2", "$ctx.Ipaddr", "<dynamic>", ""},
		{"short-circuit loop assignment", `{{$ctx := .}}{{range .NetDevs}}{{and ($ctx = .) true}}{{end}}actual={{$ctx.Ipaddr}}`, "two", "actual=192.0.2.12", "$ctx.Ipaddr", "<dynamic>", ""},
		{"straight-line assignment", `{{$ctx := .}}{{$ctx = .Ipmi}}{{$ctx.Ipaddr}}`, "two", "198.51.100.2", "$ctx.Ipaddr", "198.51.100.2", ""},
		{"local assignment", `{{$ctx := .}}{{with $ctx := .Ipmi}}{{$ctx = $.Config}}{{end}}{{$ctx.Ipaddr}}`, "two", "192.0.2.1", "$ctx.Ipaddr", "192.0.2.1", ".Config.Ipaddr"},
		{"shadowed root", shadow, "one", "192.0.2.1/192.0.2.11", "$ctx.Ipaddr (deprecated alias for .Config.Ipaddr)", "192.0.2.1", ".Config.Ipaddr"},
		{"shadowed node", shadow, "one", "192.0.2.1/192.0.2.11", "$ctx.Ipaddr (.NetDevs.Ipaddr in range .NetDevs)", "a=192.0.2.11", ""},
		{"named template with node dot", `{{define "addr"}}{{$.Ipaddr}}{{end}}{{template "addr" .Ipmi}}`, "two", "198.51.100.2", "$.Ipaddr", "198.51.100.2", ""},
		{"named template with root dot", `{{define "addr"}}{{$.Ipaddr}}{{end}}{{template "addr" .}}`, "two", "192.0.2.1", "$.Ipaddr", "192.0.2.1", ".Config.Ipaddr"},
		{"recursive template", recursive, "two", "192.0.2.1", ".ctx.Ipaddr", "<dynamic>", ""},
		{"parenthesized selector", `{{(.Warewulf).Port}}`, "two", "9873", "(.Warewulf).Port", "9873", ".Config.Warewulf.Port"},
		{"computed receiver input", `{{(index .NetDevs "a").Ipaddr}}`, "two", "192.0.2.11", ".NetDevs", "2 entries", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env.WriteFile("var/lib/warewulf/overlays/test-overlay/binding.ww", tt.template)
			output, err := executeInfoCommand("--node", tt.node, "--format", "json", "--render", "test-overlay", "binding.ww")
			if !assert.NoError(t, err) {
				return
			}
			var info infoOutput
			if !assert.NoError(t, json.Unmarshal([]byte(output), &info)) {
				return
			}
			assert.True(t, strings.HasSuffix(info.Rendered, tt.renderedSuffix), info.Rendered)
			for _, variable := range info.Vars {
				if variable.Name == tt.variable {
					assert.Equal(t, tt.value, variable.Value)
					if tt.value == "<dynamic>" {
						assert.True(t, variable.Dynamic)
					}
					if tt.replacement == "" {
						assert.NotContains(t, variable.Help, "Deprecated.")
					} else {
						assert.Contains(t, variable.Help, "Deprecated. Use "+tt.replacement+".")
					}
					return
				}
			}
			t.Errorf("missing variable %q in %+v", tt.variable, info.Vars)
		})
	}
}

func TestOverlayInfoDynamicEmptyRange(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	warewulfd.SetNoDaemon()

	env.WriteFile("etc/warewulf/nodes.conf", `nodeprofiles:
  default: {}
nodes:
  node1: {}
`)
	env.WriteFile("var/lib/warewulf/overlays/test-overlay/empty-range.ww", `{{ range $devname, $netdev := .NetDevs }}{{ $netdev.Ipaddr }}{{ end }}
`)

	output, err := executeInfoCommand("--node", "node1", "test-overlay", "empty-range.ww")
	assert.NoError(t, err)
	assert.Contains(t, output, "<dynamic: .NetDevs has 0 entries>")
}

func TestOverlayInfoRenderPreview(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	warewulfd.SetNoDaemon()

	env.WriteFile("etc/warewulf/nodes.conf", nodeInfoTestNodesConf)
	env.WriteFile("var/lib/warewulf/overlays/test-overlay/render.ww", "node={{ .Id }}\nimage={{ .ImageName }}\n")

	output, err := executeInfoCommand("--node", "node1", "--render", "test-overlay", "render.ww")
	assert.NoError(t, err)
	assert.Contains(t, output, "Rendered output:\nnode=node1\nimage=test-image\n")
}

func TestOverlayInfoRenderAbort(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	warewulfd.SetNoDaemon()

	env.WriteFile("etc/warewulf/nodes.conf", nodeInfoTestNodesConf)
	env.WriteFile("var/lib/warewulf/overlays/test-overlay/abort.ww", "{{ abort }}\n")

	output, err := executeInfoCommand("--node", "node1", "--render", "test-overlay", "abort.ww")
	assert.NoError(t, err)
	assert.Contains(t, output, "Rendered output: <template aborted; no output written>")
}

func TestOverlayInfoNodeJSON(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	warewulfd.SetNoDaemon()

	env.WriteFile("etc/warewulf/nodes.conf", nodeInfoTestNodesConf)
	env.WriteFile("var/lib/warewulf/overlays/test-overlay/json.ww", "{{ .Id }}\n{{ .Tags.foo }}\n")

	output, err := executeInfoCommand("--node", "node1", "--render", "--format", "json", "test-overlay", "json.ww")
	assert.NoError(t, err)

	var payload infoOutput
	if !assert.NoError(t, json.Unmarshal([]byte(output), &payload)) {
		return
	}
	assert.Equal(t, "test-overlay", payload.Overlay)
	assert.Equal(t, "json.ww", payload.Template)
	assert.Equal(t, "node1", payload.Node)
	assert.Equal(t, "node1\nbar\n", payload.Rendered)
	assert.NotEmpty(t, payload.Vars)
	assert.True(t, containsVariableValue(payload.Vars, ".Id", "node1"))
}

func TestOverlayInfoValidationErrors(t *testing.T) {
	_, err := executeInfoCommand("--format", "yaml", "test-overlay", "test.ww")
	assert.ErrorContains(t, err, `invalid format "yaml": expected table or json`)

	_, err = executeInfoCommand("--render", "test-overlay", "test.ww")
	assert.ErrorContains(t, err, "--render requires --node")
}

func TestOverlayInfoMissingNode(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	warewulfd.SetNoDaemon()

	env.WriteFile("etc/warewulf/nodes.conf", nodeInfoTestNodesConf)
	env.WriteFile("var/lib/warewulf/overlays/test-overlay/test.ww", "{{ .Id }}\n")

	_, err := executeInfoCommand("--node", "missing", "test-overlay", "test.ww")
	assert.ErrorContains(t, err, "could not get node missing")
}

func executeInfoCommand(args ...string) (string, error) {
	cmd := GetCommand()
	stdout := new(bytes.Buffer)
	stderr := new(bytes.Buffer)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	wwlog.SetLogWriter(stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	if stdout.Len() == 0 && stderr.Len() > 0 {
		return stderr.String(), err
	}
	return stdout.String(), err
}

func containsVariableValue(vars []variableInfo, name string, value string) bool {
	for _, variable := range vars {
		if variable.Name == name && variable.Value == value {
			return true
		}
	}
	return false
}

func normalizedOutputRows(output string) []string {
	var rows []string
	for _, line := range strings.Split(output, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		rows = append(rows, strings.Join(strings.Fields(line), " "))
	}
	return rows
}
