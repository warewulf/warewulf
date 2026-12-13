package decrypt

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/app/wwctl/encryption"
	"github.com/warewulf/warewulf/internal/pkg/wwenc"
)

// passwordPrompt obtains an encryption password from the user.
type passwordPrompt func(label string, confirm bool) (string, error)

func CobraRunE(vars *variables, prompt passwordPrompt) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		// Load passwords first so a broken source fails before the prompt.
		passwords, source, err := encryption.LoadPasswords(vars.passwordFile)
		promptForPassword := errors.Is(err, wwenc.ErrNoPasswordSource)
		if err != nil && !promptForPassword {
			return err
		}

		ciphertext, err := readCiphertext(vars, cmd)
		if err != nil {
			return err
		}

		// The label is in the ciphertext, so the prompt and the source
		// report can name it.
		label, err := wwenc.Label(ciphertext)
		if err != nil {
			return err
		}
		if promptForPassword {
			password, promptErr := prompt(label, false)
			if promptErr != nil {
				return promptErr
			}
			passwords = map[string]string{label: password}
		} else {
			encryption.ReportSource(cmd.ErrOrStderr(), label, source)
		}

		// No extra context: the error already carries the label.
		plaintext, err := wwenc.Decrypt(ciphertext, passwords)
		if err != nil {
			return err
		}

		if vars.file != "" {
			// Raw bytes, no trailing newline: a restored template must match
			// byte for byte.
			_, err = io.WriteString(cmd.OutOrStdout(), plaintext)
			return err
		}

		// Write the payload directly: wwlog adds a level prefix when verbose
		// logging is enabled, which would corrupt the plaintext.
		_, err = fmt.Fprintln(cmd.OutOrStdout(), plaintext)
		return err
	}
}

// readCiphertext returns the ciphertext to decrypt from --file, --file -, or
// one line of standard input. File content is trimmed of surrounding
// whitespace, since a ciphertext file normally ends with a newline. Standard
// input is one line and is left as read, so accidental whitespace is reported
// as malformed rather than silently accepted.
func readCiphertext(vars *variables, cmd *cobra.Command) (string, error) {
	if vars.file == "-" {
		raw, err := io.ReadAll(cmd.InOrStdin())
		if err != nil {
			return "", fmt.Errorf("reading standard input: %w", err)
		}
		return strings.TrimSpace(string(raw)), nil
	}
	if vars.file != "" {
		raw, err := os.ReadFile(vars.file)
		if err != nil {
			return "", fmt.Errorf("reading ciphertext file: %w", err)
		}
		return strings.TrimSpace(string(raw)), nil
	}

	// Prompt on stderr so stdout carries only the plaintext.
	_, _ = fmt.Fprint(cmd.ErrOrStderr(), "Enter ciphertext: ")

	ciphertext, err := encryption.ReadSingleLine(cmd.InOrStdin())
	if err != nil {
		return "", fmt.Errorf("reading ciphertext: %w", err)
	}
	return ciphertext, nil
}
