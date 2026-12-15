package encryption

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/wwenc"
)

func TestLoadPasswordsUsesConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "passwords.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"production": "config-password"}`), 0o600))

	conf := config.Get()
	old := conf.Warewulf.EncryptionPasswordFile
	conf.Warewulf.EncryptionPasswordFile = path
	t.Cleanup(func() { conf.Warewulf.EncryptionPasswordFile = old })

	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "json-password"}`)
	t.Setenv(wwenc.PasswordFileEnvVar, "")

	passwords, source, err := LoadPasswords("")
	require.NoError(t, err)
	assert.Equal(t, "config-password", passwords["production"])
	assert.Equal(t, wwenc.Source{Kind: wwenc.SourceConfig, Path: path}, source)
}

func TestReportSource(t *testing.T) {
	var buf bytes.Buffer

	ReportSource(&buf, "production", wwenc.Source{Kind: wwenc.SourceFileEnv, Path: "/etc/pw.json"})

	assert.Equal(t,
		"Using the password for encryption label \"production\" from WW_ENCRYPTION_PASSWORD_FILE (/etc/pw.json)\n",
		buf.String())
}

func TestReadLine(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"newline", "hello\n", "hello"},
		{"no newline", "hello", "hello"},
		{"CRLF", "hello\r\n", "hello"},
		{"preserves inner spaces", "  hello world  \n", "  hello world  "},
		{"empty line", "\n", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ReadLine(strings.NewReader(tt.in))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReadSingleLine(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr string
	}{
		{"newline", "hello\n", "hello", ""},
		{"no newline", "hello", "hello", ""},
		{"CRLF", "hello\r\n", "hello", ""},
		{"empty input", "", "", ""},
		{"empty line", "\n", "", ""},
		{"second line", "hello\nworld\n", "", "multiple lines"},
		{"second line without trailing newline", "hello\nworld", "", "multiple lines"},
		{"blank second line", "hello\n\n", "", "multiple lines"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// strings.Reader is not a terminal, so the strict path runs.
			got, err := ReadSingleLine(strings.NewReader(tt.in))
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.Contains(t, err.Error(), "--file", "the error must point at the fix")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestInputIsTerminal(t *testing.T) {
	// The true case needs a real terminal, which tests do not have.
	assert.False(t, inputIsTerminal(strings.NewReader("")), "not an *os.File")

	path := filepath.Join(t.TempDir(), "regular")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	file, err := os.Open(path)
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	assert.False(t, inputIsTerminal(file), "a regular file is not a terminal")
}
