package decrypt

import (
	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/app/wwctl/completions"
	"github.com/warewulf/warewulf/internal/app/wwctl/encryption"
)

type variables struct {
	file         string
	passwordFile string
}

// GetCommand returns the wwctl decrypt command.
func GetCommand() *cobra.Command {
	return getCommand(encryption.PromptPassword)
}

// getCommand builds the command with the given password prompt.
func getCommand(prompt passwordPrompt) *cobra.Command {
	vars := variables{}

	baseCmd := &cobra.Command{
		DisableFlagsInUseLine: true,
		Use:                   "decrypt",
		Short:                 "Decrypt a value or file",
		Long: `Decrypt a WWENC ciphertext using the password for the encryption
label it carries.

The ciphertext is read from standard input and terminated by Enter or from a
file. The plaintext is written to standard output and the prompt to standard
error.

Standard input holds a single line; --file - reads all of standard input, like
a named file.

The encryption label is taken from the ciphertext itself; there is no separate
argument. A wrong password and a modified ciphertext produce the same error,
because GCM cannot distinguish them.

Encryption passwords are read from a JSON file named by --password-file,
WW_ENCRYPTION_PASSWORD_FILE, or the "encryption password file" setting in
warewulf.conf, falling back to the WW_ENCRYPTION_PASSWORDS environment
variable. The file must be a regular file with no group or other access.

If none of those is set, the password is requested without echo. Otherwise the
source in use, and the encryption label, are reported on standard error.

In case of a file, the plaintext is written byte for byte, without a trailing
newline, so it restores an encrypted file exactly.`,
		Example: `# Decrypt interactively
wwctl decrypt

# Decrypt from a variable
printf '%s\n' "$CIPHERTEXT" | wwctl decrypt

# Decrypt a whole file, restoring it byte for byte
wwctl decrypt --file app.conf.ww > /tmp/app.conf`,
		RunE:              CobraRunE(&vars, prompt),
		Args:              cobra.NoArgs,
		ValidArgsFunction: completions.None,
	}

	baseCmd.Flags().StringVarP(&vars.file, "file", "f", "",
		"read the ciphertext from FILE instead of one line of standard input; use - for standard input")
	baseCmd.Flags().StringVar(&vars.passwordFile, "password-file", "",
		encryption.PasswordFileFlagUsage)
	if err := baseCmd.RegisterFlagCompletionFunc("password-file", completions.LocalFiles); err != nil {
		panic(err)
	}

	return baseCmd
}
