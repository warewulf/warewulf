package decrypt

import (
	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/app/wwctl/completions"
	"github.com/warewulf/warewulf/internal/app/wwctl/vault/common"
)

type variables struct {
	file         string
	passwordFile string
}

// GetCommand returns the wwctl vault decrypt command.
func GetCommand() *cobra.Command {
	return getCommand(common.PromptPassword)
}

// getCommand builds the command with the given password prompt.
func getCommand(prompt passwordPrompt) *cobra.Command {
	vars := variables{}

	baseCmd := &cobra.Command{
		DisableFlagsInUseLine: true,
		Use:                   "decrypt",
		Short:                 "Decrypt a value or file",
		Long: `Decrypt a WWVAULT ciphertext using the password for the vault ID it carries.

The ciphertext is read from standard input and terminated by Enter or from a
file. The plaintext is written to standard output and the prompt to standard error.

Standard input holds a single line; --file - reads all of standard input, like
a named file.

The vault ID is taken from the ciphertext itself; there is no vault ID
argument. A wrong password and a modified ciphertext produce the same error,
because GCM cannot distinguish them.

Vault passwords are read from a JSON file named by --vault-password-file,
WW_VAULT_PASSWORD_FILE, or the "vault password file" setting in warewulf.conf,
falling back to the WW_VAULT_PASSWORDS environment variable. The file must be
a regular file with no group or other access.

If none of those is set, the password is requested without echo. Otherwise the
source in use, and the vault ID, are reported on standard error.

In case of a file, the plaintext is written byte for byte, without a trailing newline,
so it restores an encrypted file exactly.`,
		Example: `# Decrypt interactively
wwctl vault decrypt

# Decrypt from a variable
printf '%s\n' "$CIPHERTEXT" | wwctl vault decrypt

# Decrypt a whole file, restoring it byte for byte
wwctl vault decrypt --file app.conf.ww > /tmp/app.conf`,
		RunE:              CobraRunE(&vars, prompt),
		Args:              cobra.NoArgs,
		ValidArgsFunction: completions.None,
	}

	baseCmd.Flags().StringVarP(&vars.file, "file", "f", "",
		"read the ciphertext from FILE instead of one line of standard input; use - for standard input")
	baseCmd.Flags().StringVar(&vars.passwordFile, "vault-password-file", "",
		common.PasswordFileFlagUsage)
	if err := baseCmd.RegisterFlagCompletionFunc("vault-password-file", completions.LocalFiles); err != nil {
		panic(err)
	}

	return baseCmd
}
