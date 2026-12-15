package encrypt

import (
	"github.com/spf13/cobra"

	"github.com/warewulf/warewulf/internal/app/wwctl/encryption"
)

func CobraRunE(cmd *cobra.Command, args []string) error {
	return encryption.MigrateProfiles(encryption.MigrateOptions{
		InputPath:      inputPath,
		OutputPath:     outputPath,
		PasswordFile:   passwordFile,
		FieldWithLabel: fieldsWithLabel,
		Prompt:         encryption.PromptPassword,
		ErrOut:         cmd.ErrOrStderr(),
	})
}
