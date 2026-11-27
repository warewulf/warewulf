package vault

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writePasswordFile(t *testing.T, content string, mode fs.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "passwords.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	require.NoError(t, os.Chmod(path, mode))
	return path
}

func TestPasswordsFromEnv(t *testing.T) {
	tests := []struct {
		name    string
		env     string
		unset   bool
		want    map[string]string
		wantErr error
	}{
		{
			name: "multiple vaults",
			env: `{"default": "password1", "production": "password2", ` +
				`"development": "password3"}`,
			want: map[string]string{
				"default":     "password1",
				"production":  "password2",
				"development": "password3",
			},
		},
		{
			name: "formatted over several lines",
			env: `{
                "default": "password1",
                "production": "password2",
                "development": "password3"
            }`,
			want: map[string]string{
				"default":     "password1",
				"production":  "password2",
				"development": "password3",
			},
		},
		{
			name: "single vault",
			env:  `{"production": "password2"}`,
			want: map[string]string{"production": "password2"},
		},
		{
			name: "numeric vault ID keeps leading zeros",
			env:  `{"001": "numeric password"}`,
			want: map[string]string{"001": "numeric password"},
		},
		{
			name: "password with JSON escapes",
			env:  `{"production": "p\"a\\s\ns"}`,
			want: map[string]string{"production": "p\"a\\s\ns"},
		},
		{
			name: "unicode password",
			env:  `{"production": "pässwörd-密码"}`,
			want: map[string]string{"production": "pässwörd-密码"},
		},
		{
			name:    "unset",
			unset:   true,
			wantErr: ErrPasswordSource,
		},
		{
			name:    "empty string",
			env:     "",
			wantErr: ErrPasswordSource,
		},
		{
			name:    "whitespace only",
			env:     "  \n\t ",
			wantErr: ErrPasswordSource,
		},
		{
			name:    "truncated JSON",
			env:     `{"production": "password2"`,
			wantErr: ErrPasswordSource,
		},
		{
			name:    "trailing comma",
			env:     `{"production": "password2",}`,
			wantErr: ErrPasswordSource,
		},
		{
			name:    "JSON array instead of object",
			env:     `["password1", "password2"]`,
			wantErr: ErrPasswordSource,
		},
		{
			name:    "non-string password",
			env:     `{"production": 123}`,
			wantErr: ErrPasswordSource,
		},
		{
			name:    "null password",
			env:     `{"production": null}`,
			wantErr: ErrInvalidPassword,
		},
		{
			name:    "empty password",
			env:     `{"production": ""}`,
			wantErr: ErrInvalidPassword,
		},
		{
			name:    "empty object",
			env:     `{}`,
			wantErr: ErrPasswordSource,
		},
		{
			name:    "colon in vault ID",
			env:     `{"pro:duction": "password2"}`,
			wantErr: ErrInvalidVaultID,
		},
		{
			name:    "bracket in vault ID",
			env:     `{"pro[duction": "password2"}`,
			wantErr: ErrInvalidVaultID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// t.Setenv records the previous value and restores it afterwards,
			// even when the next statement unsets the variable again.
			t.Setenv(PasswordsEnvVar, tt.env)
			if tt.unset {
				require.NoError(t, os.Unsetenv(PasswordsEnvVar))
			}

			passwords, err := PasswordsFromEnv()
			if tt.wantErr != nil {
				assert.Nil(t, passwords)
				assert.ErrorIs(t, err, tt.wantErr)
				// Every failure must also be identifiable as a source problem.
				assert.ErrorIs(t, err, ErrPasswordSource)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, passwords)
		})
	}
}

func TestPasswordsFromEnvNoSource(t *testing.T) {
	tests := []struct {
		name  string
		value string
		unset bool
	}{
		{name: "unset", unset: true},
		{name: "empty", value: ""},
		{name: "whitespace only", value: "  \n\t "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(PasswordsEnvVar, tt.value)
			if tt.unset {
				require.NoError(t, os.Unsetenv(PasswordsEnvVar))
			}

			_, err := PasswordsFromEnv()
			assert.ErrorIs(t, err, ErrPasswordSource)
			assert.ErrorIs(t, err, ErrNoPasswordSource)
		})
	}
}

func TestPasswordsFromEnvRoundTrip(t *testing.T) {
	t.Setenv(PasswordsEnvVar, `{"production": "correct horse battery staple"}`)

	passwords, err := PasswordsFromEnv()
	require.NoError(t, err)

	ciphertext, err := Encrypt("production", "s3cret", passwords)
	require.NoError(t, err)

	plaintext, err := Decrypt(ciphertext, passwords)
	require.NoError(t, err)
	assert.Equal(t, "s3cret", plaintext)
}

func TestPasswordsFromFile(t *testing.T) {
	path := writePasswordFile(t, `{"production": "correct horse battery staple"}`, 0o600)

	passwords, err := PasswordsFromFile(path)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"production": "correct horse battery staple"}, passwords)
}

func TestPasswordsFromFileErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr error
	}{
		{"empty file", "", ErrPasswordSource},
		{"malformed JSON", `{"production":`, ErrPasswordSource},
		{"empty object", `{}`, ErrPasswordSource},
		{"null object", `null`, ErrPasswordSource},
		{"invalid vault ID", `{"pro:duction": "password"}`, ErrInvalidVaultID},
		{"empty password", `{"production": ""}`, ErrInvalidPassword},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writePasswordFile(t, tt.content, 0o600)

			_, err := PasswordsFromFile(path)
			assert.ErrorIs(t, err, tt.wantErr)
			assert.ErrorIs(t, err, ErrPasswordSource)
			if tt.wantErr == ErrInvalidPassword {
				assert.Contains(t, err.Error(), "for vault ID \"production\"")
			}
		})
	}
}

func TestPasswordsFromFileMissing(t *testing.T) {
	_, err := PasswordsFromFile(filepath.Join(t.TempDir(), "missing.json"))
	assert.ErrorIs(t, err, ErrPasswordSource)
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestPasswordsFromFilePermissions(t *testing.T) {
	tests := []struct {
		name    string
		mode    fs.FileMode
		wantErr bool
	}{
		{"owner read only", 0o400, false},
		{"owner read and write", 0o600, false},
		{"group readable", 0o640, true},
		{"world readable", 0o644, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writePasswordFile(t, `{"production": "password"}`, tt.mode)

			_, err := PasswordsFromFile(path)
			if tt.wantErr {
				assert.ErrorIs(t, err, ErrPasswordSource)
				assert.Contains(t, err.Error(), "chmod 600")
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestPasswordsFromFileNonRegular(t *testing.T) {
	_, err := PasswordsFromFile(t.TempDir())
	assert.ErrorIs(t, err, ErrPasswordSource)
	assert.Contains(t, err.Error(), "not a regular file")
}

func TestPasswordsFromFileEmptyPath(t *testing.T) {
	_, err := PasswordsFromFile("")
	assert.ErrorIs(t, err, ErrPasswordSource)
	assert.Contains(t, err.Error(), "empty password file path")
}

func TestPasswordsFromFileTooLarge(t *testing.T) {
	path := writePasswordFile(t, strings.Repeat("x", maxPasswordFileSize+1), 0o600)

	_, err := PasswordsFromFile(path)
	assert.ErrorIs(t, err, ErrPasswordSource)
	assert.Contains(t, err.Error(), "larger than")
}

func TestLoadPasswords(t *testing.T) {
	write := func(t *testing.T, content string) string {
		t.Helper()
		return writePasswordFile(t, content, 0o600)
	}

	t.Run("explicit file wins over env file and config", func(t *testing.T) {
		explicit := write(t, `{"production": "explicit"}`)
		t.Setenv(PasswordFileEnvVar, write(t, `{"production": "env-file"}`))
		t.Setenv(PasswordsEnvVar, `{"production": "env-json"}`)

		passwords, err := LoadPasswords(explicit, write(t, `{"production": "config"}`))
		require.NoError(t, err)
		assert.Equal(t, "explicit", passwords["production"])
	})

	t.Run("env file wins over config and env JSON", func(t *testing.T) {
		t.Setenv(PasswordFileEnvVar, write(t, `{"production": "env-file"}`))
		t.Setenv(PasswordsEnvVar, `{"production": "env-json"}`)

		passwords, err := LoadPasswords("", write(t, `{"production": "config"}`))
		require.NoError(t, err)
		assert.Equal(t, "env-file", passwords["production"])
	})

	t.Run("config wins over env JSON", func(t *testing.T) {
		t.Setenv(PasswordFileEnvVar, "")
		t.Setenv(PasswordsEnvVar, `{"production": "env-json"}`)

		passwords, err := LoadPasswords("", write(t, `{"production": "config"}`))
		require.NoError(t, err)
		assert.Equal(t, "config", passwords["production"])
	})

	t.Run("env JSON is the fallback", func(t *testing.T) {
		t.Setenv(PasswordFileEnvVar, "")
		t.Setenv(PasswordsEnvVar, `{"production": "env-json"}`)

		passwords, err := LoadPasswords("", "")
		require.NoError(t, err)
		assert.Equal(t, "env-json", passwords["production"])
	})

	t.Run("broken file does not fall through", func(t *testing.T) {
		t.Setenv(PasswordsEnvVar, `{"production": "env-json"}`)

		_, err := LoadPasswords(filepath.Join(t.TempDir(), "missing.json"), "")
		assert.ErrorIs(t, err, ErrPasswordSource)
		assert.ErrorIs(t, err, fs.ErrNotExist)
	})

	t.Run("broken env file does not fall through", func(t *testing.T) {
		t.Setenv(PasswordFileEnvVar, filepath.Join(t.TempDir(), "missing.json"))
		t.Setenv(PasswordsEnvVar, `{"production": "env-json"}`)

		_, err := LoadPasswords("", "")
		assert.ErrorIs(t, err, ErrPasswordSource)
		assert.ErrorIs(t, err, fs.ErrNotExist)
	})
}

func TestSourceString(t *testing.T) {
	tests := []struct {
		source Source
		want   string
	}{
		{Source{Kind: SourceFlag, Path: "/etc/pw.json"}, "--vault-password-file /etc/pw.json"},
		{Source{Kind: SourceFileEnv, Path: "/etc/pw.json"}, "WW_VAULT_PASSWORD_FILE (/etc/pw.json)"},
		{Source{Kind: SourceConfig, Path: "/etc/pw.json"},
			"warewulf.conf (vault password file: /etc/pw.json)"},
		{Source{Kind: SourceEnv}, "WW_VAULT_PASSWORDS"},
		{Source{Kind: SourcePrompt}, "the password prompt"},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, tt.source.String())
	}
}

func TestLoadPasswordsWithSource(t *testing.T) {
	write := func(t *testing.T, content string) string {
		t.Helper()
		return writePasswordFile(t, content, 0o600)
	}

	t.Run("flag wins", func(t *testing.T) {
		flag := write(t, `{"production": "flag"}`)
		config := write(t, `{"production": "config"}`)

		passwords, source, err := LoadPasswordsWithSource(flag, config)
		require.NoError(t, err)
		assert.Equal(t, "flag", passwords["production"])
		assert.Equal(t, Source{Kind: SourceFlag, Path: flag}, source)
	})

	t.Run("env file wins over config and env JSON", func(t *testing.T) {
		envFile := write(t, `{"production": "env-file"}`)
		t.Setenv(PasswordFileEnvVar, envFile)
		t.Setenv(PasswordsEnvVar, `{"production": "env-json"}`)

		passwords, source, err := LoadPasswordsWithSource("", write(t, `{"production": "config"}`))
		require.NoError(t, err)
		assert.Equal(t, "env-file", passwords["production"])
		assert.Equal(t, Source{Kind: SourceFileEnv, Path: envFile}, source)
	})

	t.Run("config wins over env JSON", func(t *testing.T) {
		t.Setenv(PasswordFileEnvVar, "")
		t.Setenv(PasswordsEnvVar, `{"production": "env-json"}`)
		config := write(t, `{"production": "config"}`)

		passwords, source, err := LoadPasswordsWithSource("", config)
		require.NoError(t, err)
		assert.Equal(t, "config", passwords["production"])
		assert.Equal(t, Source{Kind: SourceConfig, Path: config}, source)
	})

	t.Run("env JSON is the fallback", func(t *testing.T) {
		t.Setenv(PasswordFileEnvVar, "")
		t.Setenv(PasswordsEnvVar, `{"production": "env-json"}`)

		passwords, source, err := LoadPasswordsWithSource("", "")
		require.NoError(t, err)
		assert.Equal(t, "env-json", passwords["production"])
		assert.Equal(t, Source{Kind: SourceEnv}, source)
	})

	t.Run("no source is reported", func(t *testing.T) {
		t.Setenv(PasswordFileEnvVar, "")
		t.Setenv(PasswordsEnvVar, "")

		_, _, err := LoadPasswordsWithSource("", "")
		assert.ErrorIs(t, err, ErrNoPasswordSource)
	})
}
