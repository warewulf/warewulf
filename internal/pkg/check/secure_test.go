package check

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

func TestSecureSystemCheck(t *testing.T) {
	nodesConf := `
nodeprofiles:
  twostage:
    tags:
      IPXEMenuEntry: dracut
nodes:
  n1: {}
  n2:
    tags:
      IPXEMenuEntry: dracut_static
  n3:
    profiles:
    - twostage
  n4:
    tags:
      IPXEMenuEntry: initrd
  n5:
    ipxe template: custom
  n6:
    tags:
      GrubMenuEntry: dracut
`
	tests := map[string]struct {
		secure   *warewulfconf.SecureRoutes
		grubBoot bool
		nodes    []string
		tag      string
	}{
		"system not secured": {secure: warewulfconf.NewSecureRoutes(warewulfconf.SecureRouteRuntime)},
		"default":            {secure: nil},
		"ipxe":               {secure: warewulfconf.NewSecureRoutes(warewulfconf.SecureRouteSystem), nodes: []string{"n1", "n4", "n6"}, tag: "IPXEMenuEntry=dracut"},
		"grub":               {secure: warewulfconf.NewSecureRoutes(warewulfconf.SecureRouteSystem), grubBoot: true, nodes: []string{"n1", "n2", "n3", "n4", "n5"}, tag: "GrubMenuEntry=dracut"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			allNodes := nodes(t, env, nodesConf)

			conf := warewulfconf.Get()
			conf.Warewulf.SecureP = tt.secure
			conf.Warewulf.GrubBootP = &tt.grubBoot

			findings := secureSystemCheck(conf, allNodes)
			if tt.nodes == nil {
				assert.Empty(t, findings)
				return
			}
			require.Len(t, findings, 1)
			assert.Equal(t, Error, findings[0].Severity)
			assert.Equal(t, tt.nodes, findings[0].Nodes)
			assert.Contains(t, findings[0].Message, "set tag "+tt.tag)
		})
	}
}
