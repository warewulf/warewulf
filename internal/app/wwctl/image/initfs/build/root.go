package build

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/warewulf/warewulf/internal/app/wwctl/completions"
)

type options struct {
	kernels []string
	all     bool
}

func GetCommand() *cobra.Command {
	opts := options{}
	baseCmd := &cobra.Command{
		DisableFlagsInUseLine: true,
		Use:                   "build [OPTIONS] IMAGE [-- DRACUT_OPTIONS...]",
		Short:                 "Build an initramfs for two-stage boot",
		Long: `Build an initramfs for two-stage boot in IMAGE with dracut, using the wwinit
dracut module provided by this Warewulf server.

By default, builds an initramfs for the image's default kernel. The initramfs
is written to /boot/initramfs-<release>.img in the image.

The image must contain dracut (and, on Enterprise Linux, dracut-network) and
the commands that the wwinit module uses: curl, cpio, and dmidecode. The
warewulf-dracut package is not needed in the image.

Options after "--" are passed to dracut, e.g., "-- --add ignition".`,
		Example: `wwctl image initfs build rockylinux-9
  wwctl image initfs build rockylinux-9 --all
  wwctl image initfs build rockylinux-9 -- --add ignition`,
		RunE: func(cmd *cobra.Command, args []string) error { return CobraRunE(cmd, args, &opts) },
		Args: func(cmd *cobra.Command, args []string) error {
			n := len(args)
			if dash := cmd.ArgsLenAtDash(); dash >= 0 {
				n = dash
			}
			if n != 1 {
				return fmt.Errorf("accepts 1 image, received %d", n)
			}
			return nil
		},
		ValidArgsFunction: completions.Images,
	}
	baseCmd.Flags().StringArrayVarP(&opts.kernels, "kernel", "k", []string{}, "Build for this kernel `VERSION` or path in the image (repeatable)")
	baseCmd.Flags().BoolVar(&opts.all, "all", false, "Build for all kernels in the image, except debug and rescue kernels")
	baseCmd.MarkFlagsMutuallyExclusive("kernel", "all")
	return baseCmd
}
