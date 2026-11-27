package vault

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVaultCommandTree(t *testing.T) {
	cmd := GetCommand()

	// Cobra writes help and usage to these; discarding keeps test output clean.
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	t.Run("registers both subcommands", func(t *testing.T) {
		var names []string
		for _, sub := range cmd.Commands() {
			names = append(names, sub.Name())
		}
		assert.Subset(t, names, []string{"encrypt", "decrypt"})
	})

	t.Run("resolves a known subcommand", func(t *testing.T) {
		found, _, err := cmd.Find([]string{"encrypt"})
		require.NoError(t, err)
		assert.Equal(t, "encrypt", found.Name())
	})

	t.Run("does not resolve an unknown subcommand", func(t *testing.T) {
		// The parent is deliberately not runnable, matching the overlay command
		// tree: cobra treats an unmatched argument as "show help" and Execute
		// returns nil, so dispatch is asserted through Find instead.
		found, _, err := cmd.Find([]string{"nonexistent"})
		require.NoError(t, err)
		assert.Same(t, cmd, found, "unknown argument resolved to a subcommand")
	})

	t.Run("bare invocation prints help", func(t *testing.T) {
		cmd.SetArgs(nil)
		assert.NoError(t, cmd.Execute())
	})
}
