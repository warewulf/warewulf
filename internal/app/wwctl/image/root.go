package image

import (
	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/app/wwctl/image/build"
	"github.com/warewulf/warewulf/internal/app/wwctl/image/copy"
	"github.com/warewulf/warewulf/internal/app/wwctl/image/delete"
	"github.com/warewulf/warewulf/internal/app/wwctl/image/exec"
	"github.com/warewulf/warewulf/internal/app/wwctl/image/imprt"
	"github.com/warewulf/warewulf/internal/app/wwctl/image/initfs"
	"github.com/warewulf/warewulf/internal/app/wwctl/image/kernels"
	"github.com/warewulf/warewulf/internal/app/wwctl/image/list"
	"github.com/warewulf/warewulf/internal/app/wwctl/image/rename"
	"github.com/warewulf/warewulf/internal/app/wwctl/image/shell"
	"github.com/warewulf/warewulf/internal/app/wwctl/image/show"
	"github.com/warewulf/warewulf/internal/app/wwctl/image/syncuser"
)

var baseCmd = &cobra.Command{
	DisableFlagsInUseLine: true,
	Use:                   "image COMMAND [OPTIONS]",
	Short:                 "Operating system image management",
	Long:                  "Import, manage, and transform OS images as bootable Warewulf images.",
	Aliases:               []string{"vnfs", "container"},
	Args:                  cobra.NoArgs,
}

func init() {
	baseCmd.AddCommand(build.GetCommand())
	baseCmd.AddCommand(list.GetCommand())
	baseCmd.AddCommand(imprt.GetCommand())
	baseCmd.AddCommand(exec.GetCommand())
	baseCmd.AddCommand(shell.GetCommand())
	baseCmd.AddCommand(delete.GetCommand())
	baseCmd.AddCommand(show.GetCommand())
	baseCmd.AddCommand(syncuser.GetCommand())
	baseCmd.AddCommand(copy.GetCommand())
	baseCmd.AddCommand(rename.GetCommand())
	baseCmd.AddCommand(kernels.GetCommand())
	baseCmd.AddCommand(initfs.GetCommand())
}

// GetRootCommand returns the root cobra.Command for the application.
func GetCommand() *cobra.Command {
	return baseCmd
}
