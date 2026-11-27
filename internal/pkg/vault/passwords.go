// Vault passwords come from [PasswordsEnvVar] or a JSON file. A source is
// parsed and validated as a whole before use, and every error wraps
// [ErrPasswordSource].

package vault

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
)

// PasswordsEnvVar names the environment variable from which vault passwords are
// read. Its value is a JSON object mapping vault ID to password:
//
//	export WW_VAULT_PASSWORDS='{"default": "password1", "production": "password2"}'
const PasswordsEnvVar = "WW_VAULT_PASSWORDS"

// PasswordFileEnvVar names the environment variable selecting a JSON password
// file. It overrides PasswordsEnvVar when set.
const PasswordFileEnvVar = "WW_VAULT_PASSWORD_FILE"

// ErrPasswordSource reports a problem with the password source itself: it is
// unset, is not a JSON object of vault ID to password, or contains an entry
// that could never be used.
var ErrPasswordSource = errors.New("reading vault passwords")

// ErrNoPasswordSource reports that no password source was configured at all.
// A caller that can prompt interactively can tell it apart with errors.Is from
// a source that is configured but broken.
var ErrNoPasswordSource = errors.New("no password source configured")

// maxPasswordFileSize bounds a password file so a wrong path cannot load an
// arbitrarily large file. A password map is far smaller than 1 MiB.
const maxPasswordFileSize = 1 << 20

// validatePasswords checks every entry of a parsed map. source names the
// environment variable or file path in errors. Entries are sorted so the
// reported entry is deterministic.
func validatePasswords(source string, passwords map[string]string) error {
	for _, vaultID := range slices.Sorted(maps.Keys(passwords)) {
		if !validVaultID(vaultID) {
			return fmt.Errorf("%w: %s: %w: %q",
				ErrPasswordSource, source, ErrInvalidVaultID, vaultID)
		}
		if passwords[vaultID] == "" {
			return fmt.Errorf("%w: %s: %w for vault ID %q",
				ErrPasswordSource, source, ErrInvalidPassword, vaultID)
		}
	}
	return nil
}

// PasswordsFromFile reads a password map from path. The file contains the
// same JSON object as PasswordsEnvVar and must be a regular file with no
// group or other access.
func PasswordsFromFile(path string) (map[string]string, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: empty password file path", ErrPasswordSource)
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("%w: reading %s: %w", ErrPasswordSource, path, err)
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("%w: reading %s: %w", ErrPasswordSource, path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s is not a regular file", ErrPasswordSource, path)
	}
	// Owner is not checked: containers and NFS may present a different UID.
	if mode := info.Mode().Perm(); mode&0o077 != 0 {
		return nil, fmt.Errorf("%w: %s has mode %04o; remove group and other access with chmod 600",
			ErrPasswordSource, path, mode)
	}
	if info.Size() > maxPasswordFileSize {
		return nil, fmt.Errorf("%w: %s is larger than %d bytes",
			ErrPasswordSource, path, maxPasswordFileSize)
	}

	raw, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("%w: reading %s: %w", ErrPasswordSource, path, err)
	}
	return parsePasswords(path, raw)
}

// parsePasswords parses and validates a JSON password document. source names
// the environment variable or file path in errors.
func parsePasswords(source string, raw []byte) (map[string]string, error) {
	var passwords map[string]string
	if err := json.Unmarshal(raw, &passwords); err != nil {
		return nil, fmt.Errorf("%w: parsing %s: %w", ErrPasswordSource, source, err)
	}
	if len(passwords) == 0 {
		return nil, fmt.Errorf("%w: %s contains no vault IDs", ErrPasswordSource, source)
	}
	if err := validatePasswords(source, passwords); err != nil {
		return nil, err
	}
	return passwords, nil
}

// PasswordsFromEnv reads and validates the password map from PasswordsEnvVar.
func PasswordsFromEnv() (map[string]string, error) {
	raw, ok := os.LookupEnv(PasswordsEnvVar)
	if !ok || strings.TrimSpace(raw) == "" {
		return nil, fmt.Errorf("%w: %w: %s is not set; expected a JSON object mapping vault ID to password",
			ErrPasswordSource, ErrNoPasswordSource, PasswordsEnvVar)
	}
	return parsePasswords(PasswordsEnvVar, []byte(raw))
}

// SourceKind identifies the password source that was used.
type SourceKind int

const (
	// SourceFlag is the --vault-password-file flag.
	SourceFlag SourceKind = iota
	// SourceFileEnv is the WW_VAULT_PASSWORD_FILE environment variable.
	SourceFileEnv
	// SourceConfig is the "vault password file" setting in warewulf.conf.
	SourceConfig
	// SourceEnv is the WW_VAULT_PASSWORDS environment variable.
	SourceEnv
	// SourcePrompt means the password was entered at the terminal.
	SourcePrompt
)

// Source describes where a password map came from. It is shown to the user and
// never contains a password.
type Source struct {
	Kind SourceKind
	Path string
}

// String describes the source for display.
func (s Source) String() string {
	switch s.Kind {
	case SourceFlag:
		return "--vault-password-file " + s.Path
	case SourceFileEnv:
		return fmt.Sprintf("%s (%s)", PasswordFileEnvVar, s.Path)
	case SourceConfig:
		return fmt.Sprintf("warewulf.conf (vault password file: %s)", s.Path)
	case SourceEnv:
		return PasswordsEnvVar
	case SourcePrompt:
		return "the password prompt"
	default:
		return "an unknown password source"
	}
}

// LoadPasswordsWithSource is LoadPasswords that also reports which source won,
// so the caller can tell the user. Render-time callers should use
// LoadPasswords to stay quiet.
func LoadPasswordsWithSource(file, configFile string) (map[string]string, Source, error) {
	if file != "" {
		passwords, err := PasswordsFromFile(file)
		return passwords, Source{Kind: SourceFlag, Path: file}, err
	}
	if envFile := os.Getenv(PasswordFileEnvVar); envFile != "" {
		passwords, err := PasswordsFromFile(envFile)
		return passwords, Source{Kind: SourceFileEnv, Path: envFile}, err
	}
	if configFile != "" {
		passwords, err := PasswordsFromFile(configFile)
		return passwords, Source{Kind: SourceConfig, Path: configFile}, err
	}
	passwords, err := PasswordsFromEnv()
	return passwords, Source{Kind: SourceEnv}, err
}

// LoadPasswords returns the password map from the first configured source:
// file, then [PasswordFileEnvVar], then configFile, and finally
// [PasswordsEnvVar]. configFile is typically the "vault password file" setting
// from warewulf.conf. An empty file is skipped, and a source that is set but
// broken is an error rather than a fallback.
func LoadPasswords(file, configFile string) (map[string]string, error) {
	passwords, _, err := LoadPasswordsWithSource(file, configFile)
	return passwords, err
}
