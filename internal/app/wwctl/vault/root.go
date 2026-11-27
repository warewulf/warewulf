package vault

import (
	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/app/wwctl/vault/decrypt"
	"github.com/warewulf/warewulf/internal/app/wwctl/vault/encrypt"
)

var (
	baseCmd = &cobra.Command{
		DisableFlagsInUseLine: true,
		Use:                   "vault COMMAND [OPTIONS]",
		Short:                 "Warewulf Vault Management",
		Long:                  "Encrypt and decrypt secrets stored in Warewulf overlay templates.",
		Args:                  cobra.NoArgs,
	}
)

func init() {
	baseCmd.AddCommand(encrypt.GetCommand())
	baseCmd.AddCommand(decrypt.GetCommand())
}

// GetCommand returns the root cobra.Command for the vault subcommand tree.
func GetCommand() *cobra.Command {
	return baseCmd
}
