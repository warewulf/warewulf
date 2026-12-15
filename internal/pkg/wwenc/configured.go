package wwenc

import (
	"errors"
	"fmt"

	"github.com/warewulf/warewulf/internal/pkg/config"
)

// PasswordSourceHint describes how to configure encryption passwords for code
// that cannot prompt or take a flag.
const PasswordSourceHint = `set "encryption password file" in the Warewulf configuration, ` +
	`or set ` + PasswordFileEnvVar + ` or ` + PasswordsEnvVar

// LoadConfiguredPasswords resolves the password source the way callers that
// cannot prompt or take a flag do: the password file configured in
// warewulf.conf, then the environment. When none is configured, the error
// names the usable sources.
func LoadConfiguredPasswords() (map[string]string, error) {
	var configFile string
	if conf := config.Get(); conf.Warewulf != nil {
		configFile = conf.Warewulf.EncryptionPasswordFile
	}
	passwords, err := LoadPasswords("", configFile)
	if errors.Is(err, ErrNoPasswordSource) {
		return nil, fmt.Errorf("%w: %w; %s",
			ErrPasswordSource, ErrNoPasswordSource, PasswordSourceHint)
	}
	return passwords, err
}
