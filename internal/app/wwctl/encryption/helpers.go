// Package encryption holds helpers shared by the encryption commands.
package encryption

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/wwenc"
)

// PasswordFileFlagUsage is shared by the encrypt and decrypt commands.
const PasswordFileFlagUsage = "read encryption passwords from FILE (JSON); " +
	"overrides WW_ENCRYPTION_PASSWORD_FILE, warewulf.conf, and " +
	"WW_ENCRYPTION_PASSWORDS"

// LoadPasswords resolves the password source: the flag,
// WW_ENCRYPTION_PASSWORD_FILE, warewulf.conf, then WW_ENCRYPTION_PASSWORDS.
// The returned source names the one that won.
func LoadPasswords(flagPasswordFile string) (map[string]string, wwenc.Source, error) {
	var configFile string
	if conf := config.Get(); conf.Warewulf != nil {
		configFile = conf.Warewulf.EncryptionPasswordFile
	}
	return wwenc.LoadPasswordsWithSource(flagPasswordFile, configFile)
}

// ReportSource tells the user which password source won. It writes to w rather
// than through wwlog because Info goes to stdout, which belongs to the value
// being encrypted or decrypted.
func ReportSource(w io.Writer, label string, source wwenc.Source) {
	_, _ = fmt.Fprintf(w, "Using the password for encryption label %q from %s\n", label, source)
}

// ReadLine reads one line and strips the line ending.
func ReadLine(r io.Reader) (string, error) {
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	line = strings.TrimSuffix(line, "\n")
	line = strings.TrimSuffix(line, "\r")
	return line, nil
}

// ReadSingleLine reads one line and strips the line ending. When the input is
// not a terminal, all of it is read first, so input beyond the first line is an
// error rather than being discarded: a multi-line pipe should fail loudly.
// A terminal is read line by line, because reading it to the end would block.
func ReadSingleLine(r io.Reader) (string, error) {
	if inputIsTerminal(r) {
		return ReadLine(r)
	}

	raw, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	line := strings.TrimSuffix(string(raw), "\n")
	line = strings.TrimSuffix(line, "\r")
	if strings.ContainsAny(line, "\n\r") {
		return "", fmt.Errorf("input has multiple lines; use --file, or --file - for standard input")
	}
	return line, nil
}

// inputIsTerminal reports whether r is a terminal. cobra's InOrStdin returns
// exactly what SetIn provided, so a pipe or a test reader is not a terminal
// even when the process itself has one.
func inputIsTerminal(r io.Reader) bool {
	file, ok := r.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}
