package encrypt

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/warewulf/warewulf/internal/app/wwctl/encryption"
	"github.com/warewulf/warewulf/internal/pkg/wwenc"
)

// passwordPrompt obtains an encryption password from the user.
type passwordPrompt func(label string, confirm bool) (string, error)

// Variables so that tests can supply a fake terminal.
var (
	plaintextIsTerminal = func(file *os.File) bool { return term.IsTerminal(int(file.Fd())) }
	readHiddenPlaintext = term.ReadPassword
)

func CobraRunE(vars *variables, prompt passwordPrompt) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		label := args[0]

		// Validate before prompting for a password or reading the plaintext.
		if err := wwenc.ValidateLabel(label); err != nil {
			return err
		}

		// A configured source wins. Prompt only when none is configured, so a
		// source that is set but broken still fails hard.
		passwords, source, err := encryption.LoadPasswords(vars.passwordFile)
		switch {
		case errors.Is(err, wwenc.ErrNoPasswordSource):
			password, promptErr := prompt(label, true)
			if promptErr != nil {
				return promptErr
			}
			passwords = map[string]string{label: password}
		case err != nil:
			return err
		default:
			encryption.ReportSource(cmd.ErrOrStderr(), label, source)
		}

		plaintext, err := readPlaintext(vars, cmd)
		if err != nil {
			return err
		}

		ciphertext, err := wwenc.Encrypt(label, plaintext, passwords)
		if err != nil {
			return fmt.Errorf("encrypting: %w", err)
		}

		// Write the payload directly: wwlog adds a level prefix when verbose
		// logging is enabled, which would corrupt the ciphertext.
		_, err = fmt.Fprintln(cmd.OutOrStdout(), ciphertext)
		return err
	}
}

// readPlaintext returns the plaintext to encrypt from --file, --file -, or
// one line of standard input. A file is read byte for byte.
func readPlaintext(vars *variables, cmd *cobra.Command) (string, error) {
	if vars.file == "-" {
		raw, err := io.ReadAll(cmd.InOrStdin())
		if err != nil {
			return "", fmt.Errorf("reading standard input: %w", err)
		}
		return string(raw), nil
	}
	if vars.file != "" {
		raw, err := os.ReadFile(vars.file)
		if err != nil {
			return "", fmt.Errorf("reading plaintext file: %w", err)
		}
		return string(raw), nil
	}

	// Prompt on stderr so stdout carries only the ciphertext.
	_, _ = fmt.Fprint(cmd.ErrOrStderr(), "Enter plaintext: ")

	plaintext, err := readPlaintextLine(cmd.ErrOrStderr(), cmd.InOrStdin())
	if err != nil {
		return "", fmt.Errorf("reading plaintext: %w", err)
	}
	return plaintext, nil
}

// readPlaintextLine reads one line of plaintext. A terminal is read without
// echo, since the value is a secret; a pipe goes through ReadSingleLine, which
// rejects input beyond the first line.
func readPlaintextLine(out io.Writer, r io.Reader) (string, error) {
	file, ok := r.(*os.File)
	if ok && plaintextIsTerminal(file) {
		raw, err := readHiddenPlaintext(int(file.Fd()))
		_, _ = fmt.Fprintln(out)
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(raw), "\r\n"), nil
	}
	return encryption.ReadSingleLine(r)
}
