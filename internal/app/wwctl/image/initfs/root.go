package initfs

import (
	"github.com/spf13/cobra"

	"github.com/warewulf/warewulf/internal/app/wwctl/image/initfs/build"
	"github.com/warewulf/warewulf/internal/app/wwctl/image/initfs/list"
)

func GetCommand() *cobra.Command {
	baseCmd := &cobra.Command{
		DisableFlagsInUseLine: true,
		Use:                   "initfs COMMAND [OPTIONS]",
		Short:                 "Manage image initramfs for two-stage boot",
		Long: `Build and list the initramfs (also called the initrd) that nodes boot as the
first stage of a two-stage boot. The initramfs loads the node's image and
overlays.`,
		Aliases: []string{"initrd", "initramfs"},
		Args:    cobra.NoArgs,
	}
	baseCmd.AddCommand(list.GetCommand())
	baseCmd.AddCommand(build.GetCommand())
	return baseCmd
}
