package delete

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

func TestDeleteProfileReferences(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	const config = `nodeprofiles:
  blank: null
  used: {}
  nested:
    profiles: [base]
  base: {}
  unused: {}
  child:
    profiles: [used]
  retired:
    profiles: [unused]
nodes:
  empty: null
  n01:
    profiles: [used, unused, ~unused, nested, ~nested]`
	env.WriteFile("etc/warewulf/nodes.conf", config)

	cmd := GetCommand()
	yes, silent, usage := SetYes, cmd.SilenceErrors, cmd.SilenceUsage
	t.Cleanup(func() {
		SetYes, cmd.SilenceErrors, cmd.SilenceUsage = yes, silent, usage
		cmd.SetArgs(nil)
	})
	SetYes, cmd.SilenceErrors, cmd.SilenceUsage = true, true, true

	// A rejected batch must leave even the unreferenced profiles in place.
	cmd.SetArgs([]string{"retired", "used"})
	assert.EqualError(t, cmd.Execute(), `profile "used" is in use by node n01 and profile child, cannot delete`)
	assert.Equal(t, config, env.ReadFile("etc/warewulf/nodes.conf"))

	cmd.SetArgs([]string{"unused"})
	assert.EqualError(t, cmd.Execute(), `profile "unused" is in use by profile retired, cannot delete`)
	assert.Equal(t, config, env.ReadFile("etc/warewulf/nodes.conf"))

	cmd.SetArgs([]string{"nested"})
	assert.EqualError(t, cmd.Execute(), `profile "nested" is in use by node n01, cannot delete`)
	assert.Equal(t, config, env.ReadFile("etc/warewulf/nodes.conf"))

	cmd.SetArgs([]string{"unused", "retired"})
	assert.NoError(t, cmd.Execute())
	assert.YAMLEq(t, `nodeprofiles:
  blank: null
  used: {}
  nested:
    profiles: [base]
  base: {}
  child:
    profiles: [used]
nodes:
  empty: null
  n01:
    profiles: [used, unused, ~unused, nested, ~nested]`, env.ReadFile("etc/warewulf/nodes.conf"))
}
