package list

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/warewulf/warewulf/internal/app/wwctl/table"
	"github.com/warewulf/warewulf/internal/pkg/image"
	"github.com/warewulf/warewulf/internal/pkg/kernel"
)

func CobraRunE(cmd *cobra.Command, args []string) error {
	sources := args
	if len(sources) == 0 {
		var err error
		if sources, err = image.ListSources(); err != nil {
			return err
		}
	}
	for _, source := range sources {
		if !image.ValidSource(source) {
			return fmt.Errorf("unknown Warewulf image: %s", source)
		}
	}

	t := table.New(cmd.OutOrStdout())
	t.AddHeader("Image", "Kernel", "Version", "Default", "Initramfs")
	for _, source := range sources {
		imageKernels := kernel.FindKernels(source)
		defaultKernel := imageKernels.Default()
		for _, kernel_ := range imageKernels {
			initramfsPath := ""
			// An empty version would match any initramfs.
			if version := kernel_.Version(); version != "" {
				if initramfs := image.FindInitramfs(source, version); initramfs != nil {
					initramfsPath = initramfs.Path
				}
			}
			isDefault := defaultKernel != nil && defaultKernel == kernel_
			t.AddLine(table.Prep([]string{source, kernel_.Path, kernel_.Version(), strconv.FormatBool(isDefault), initramfsPath})...)
		}
	}
	t.Print()
	return nil
}
