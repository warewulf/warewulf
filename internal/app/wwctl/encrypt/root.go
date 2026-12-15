package encrypt

import (
	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/app/wwctl/completions"
	"github.com/warewulf/warewulf/internal/app/wwctl/encryption"
)

type variables struct {
	file         string
	passwordFile string
}

// GetCommand returns the wwctl encrypt command.
func GetCommand() *cobra.Command {
	return getCommand(encryption.PromptPassword)
}

// getCommand builds the command with the given password prompt.
func getCommand(prompt passwordPrompt) *cobra.Command {
	vars := variables{}

	baseCmd := &cobra.Command{
		DisableFlagsInUseLine: true,
		Use:                   "encrypt ENCRYPTION_LABEL",
		Short:                 "Encrypt a value or file",
		Long: `Encrypt a value using the password configured for the given encryption label.

The plaintext is read from standard input and terminated by Enter or from a
file. The ciphertext is written to standard output and the prompt to standard
error, so the result can be captured or piped without cleaning up the output.

Standard input holds a single line. When it is not a terminal, input beyond
the first line is an error rather than being ignored; use --file for
multi-line plaintext, or --file - to read all of standard input.

Encryption passwords are read from a JSON file named by --password-file,
WW_ENCRYPTION_PASSWORD_FILE, or the "encryption password file" setting in
warewulf.conf, falling back to the WW_ENCRYPTION_PASSWORDS environment
variable. The JSON object maps encryption label to password. The file must be a
regular file with no group or other access.

If none of those is set, the password is requested without echo. Otherwise the
source in use, and the encryption label, are reported on standard error.

An encryption label may contain any printable character except '[', ']', and
':'.

A fresh salt and nonce are generated on every invocation, so encrypting the
same plaintext twice produces different ciphertexts.`,
		Example: `# Encrypt interactively
wwctl encrypt production

# Encrypt from a variable
printf '%s' "$DB_PASSWORD" | wwctl encrypt production

# Encrypt a whole template, including newlines
wwctl encrypt --file app.conf production > app.conf.ww

# Encrypt a whole template piped on standard input
cat app.conf | wwctl encrypt --file - production > app.conf.ww`,
		RunE:              CobraRunE(&vars, prompt),
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completions.None,
	}

	baseCmd.Flags().StringVarP(&vars.file, "file", "f", "",
		"read the plaintext from FILE, including newlines, instead of one line of standard input; use - for standard input")
	baseCmd.Flags().StringVar(&vars.passwordFile, "password-file", "",
		encryption.PasswordFileFlagUsage)
	if err := baseCmd.RegisterFlagCompletionFunc("password-file", completions.LocalFiles); err != nil {
		panic(err)
	}

	return baseCmd
}
