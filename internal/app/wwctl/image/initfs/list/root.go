package list

import (
	"github.com/spf13/cobra"

	"github.com/warewulf/warewulf/internal/app/wwctl/completions"
)

func GetCommand() *cobra.Command {
	baseCmd := &cobra.Command{
		DisableFlagsInUseLine: true,
		Use:                   "list [OPTIONS] [IMAGE...]",
		Short:                 "List image kernels and their initramfs",
		Long: `List the kernels in each IMAGE (default: all images) and the initramfs
that warewulfd serves for each kernel during a two-stage boot.`,
		Aliases:           []string{"ls"},
		RunE:              CobraRunE,
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: completions.Images,
	}
	return baseCmd
}
