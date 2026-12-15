package encrypt

import (
	"github.com/spf13/cobra"

	"github.com/warewulf/warewulf/internal/app/wwctl/completions"
	"github.com/warewulf/warewulf/internal/app/wwctl/encryption"
)

var (
	fieldsWithLabel []string
	inputPath       string
	outputPath      string
	passwordFile    string
)

func GetCommand() *cobra.Command {
	command := &cobra.Command{
		DisableFlagsInUseLine: true,
		Use:                   "encrypt [OPTIONS]",
		Short:                 "Encrypt selected fields of nodes in nodes.conf",
		Long: `Encrypts existing plaintext values in nodes.conf under the password for an
encryption label. Name each value by the field name printed by 'wwctl node
list', followed by the label after the last colon:

  wwctl node encrypt --field-with-label 'Tags[db_password]:production'
  wwctl node encrypt --field-with-label 'Ipmi.Password:production'

The flag is repeatable. Supported fields are node tags, IPMI tags, network
device tags, the IPMI password, and string resources. Values inherited from a
profile are not touched; encrypt them once with 'wwctl profile encrypt'.

The previous file is kept as <output-path>-old with mode 0600, because it
still contains the plaintext.`,
		RunE:              CobraRunE,
		Args:              cobra.NoArgs,
		ValidArgsFunction: completions.None,
	}
	command.Flags().StringArrayVar(&fieldsWithLabel, "field-with-label", nil,
		"encrypt FIELD with the password for encryption label LABEL (repeatable)")
	command.Flags().StringVarP(&inputPath, "input-path", "i", "",
		"read nodes.conf from FILE instead of the configured path")
	command.Flags().StringVarP(&outputPath, "output-path", "o", "",
		"write nodes.conf to FILE instead of the configured path")
	command.Flags().StringVar(&passwordFile, "password-file", "",
		encryption.PasswordFileFlagUsage)
	if err := command.MarkFlagRequired("field-with-label"); err != nil {
		panic(err)
	}
	return command
}
