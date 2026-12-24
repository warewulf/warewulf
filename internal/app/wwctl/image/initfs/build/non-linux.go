//go:build !linux
// +build !linux

package build

import (
	"errors"

	"github.com/spf13/cobra"
)

func CobraRunE(cmd *cobra.Command, args []string, opts *options) error {
	return errors.New("this command does not work on non-Linux hosts")
}
