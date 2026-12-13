package encryption

import (
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/warewulf/warewulf/internal/pkg/wwenc"
)

// maxPasswordAttempts bounds the retries after a confirmation mismatch.
const maxPasswordAttempts = 3

// terminal is the part of *os.File the password prompt needs.
type terminal interface {
	io.Writer
	Fd() uintptr
	io.Closer
}

// Variables so that tests can supply a fake terminal.
var (
	openTerminal = func() (terminal, error) {
		return os.OpenFile("/dev/tty", os.O_RDWR, 0)
	}
	readPassword    = term.ReadPassword
	stdinIsTerminal = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }
)

// PromptPassword asks for the password of label without echoing it. With
// confirm, the password is requested twice and rematched up to
// maxPasswordAttempts times, since a typo on encrypt cannot be detected later.
func PromptPassword(label string, confirm bool) (string, error) {
	out, fd, closeTerminal, err := passwordTerminal()
	if err != nil {
		return "", err
	}
	defer closeTerminal()
	return promptNoEcho(out, fd, label, confirm)
}

// passwordTerminal prefers the controlling terminal so the prompt still works
// when standard input carries the value being encrypted.
func passwordTerminal() (io.Writer, int, func(), error) {
	tty, err := openTerminal()
	if err == nil {
		return tty, int(tty.Fd()), func() { _ = tty.Close() }, nil
	}
	if stdinIsTerminal() {
		return os.Stderr, int(os.Stdin.Fd()), func() {}, nil
	}
	return nil, 0, nil, fmt.Errorf(
		"no terminal available for the password prompt; use %s, %s, or %s",
		"--password-file", wwenc.PasswordFileEnvVar, wwenc.PasswordsEnvVar)
}

// promptNoEcho reads the password from fd and writes the prompts to out.
func promptNoEcho(out io.Writer, fd int, label string, confirm bool) (string, error) {
	for attempt := 1; attempt <= maxPasswordAttempts; attempt++ {
		if attempt == 1 {
			_, _ = fmt.Fprintf(out, "Encryption label %q has no password configured. Enter password: ", label)
		} else {
			_, _ = fmt.Fprint(out, "Enter password: ")
		}
		password, err := readPasswordOnce(out, fd)
		if err != nil {
			return "", err
		}
		if password == "" {
			return "", fmt.Errorf("password for encryption label %q is empty", label)
		}
		if !confirm {
			return password, nil
		}

		_, _ = fmt.Fprint(out, "Confirm password: ")
		again, err := readPasswordOnce(out, fd)
		if err != nil {
			return "", err
		}
		if password == again {
			return password, nil
		}
		_, _ = fmt.Fprintln(out, "Passwords do not match.")
	}
	return "", fmt.Errorf("passwords do not match after %d attempts", maxPasswordAttempts)
}

// readPasswordOnce reads one password and starts a new line, which
// term.ReadPassword does not do.
func readPasswordOnce(out io.Writer, fd int) (string, error) {
	raw, err := readPassword(fd)
	_, _ = fmt.Fprintln(out)
	if err != nil {
		return "", fmt.Errorf("reading password: %w", err)
	}
	return strings.TrimRight(string(raw), "\r\n"), nil
}
