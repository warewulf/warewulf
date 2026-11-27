package decrypt

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/app/wwctl/vault/common"
	"github.com/warewulf/warewulf/internal/pkg/vault"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// passwordPrompt obtains a vault password from the user.
type passwordPrompt func(vaultID string, confirm bool) (string, error)

func CobraRunE(vars *variables, prompt passwordPrompt) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		// Load passwords first so a broken source fails before the prompt.
		passwords, source, err := common.LoadPasswords(vars.passwordFile)
		promptForPassword := errors.Is(err, vault.ErrNoPasswordSource)
		if err != nil && !promptForPassword {
			return err
		}

		ciphertext, err := readCiphertext(vars, cmd)
		if err != nil {
			return err
		}

		// The vault ID is in the ciphertext, so the prompt and the source
		// report can name it.
		vaultID, err := vault.VaultID(ciphertext)
		if err != nil {
			return err
		}
		if promptForPassword {
			password, promptErr := prompt(vaultID, false)
			if promptErr != nil {
				return promptErr
			}
			passwords = map[string]string{vaultID: password}
		} else {
			common.ReportSource(cmd.ErrOrStderr(), vaultID, source)
		}

		// No extra context: the error already carries the vault ID.
		plaintext, err := vault.Decrypt(ciphertext, passwords)
		if err != nil {
			return err
		}

		if vars.file != "" {
			// Raw bytes, no trailing newline: wwlog.Output appends one, which
			// would corrupt a restored template by exactly one byte.
			_, err = io.WriteString(cmd.OutOrStdout(), plaintext)
			return err
		}

		wwlog.Output("%s", plaintext)
		return nil
	}
}

// readCiphertext returns the ciphertext to decrypt from --file, --file -, or
// one line of standard input. File content is trimmed of surrounding
// whitespace.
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

	ciphertext, err := common.ReadSingleLine(cmd.InOrStdin())
	if err != nil {
		return "", fmt.Errorf("reading ciphertext: %w", err)
	}
	return ciphertext, nil
}
