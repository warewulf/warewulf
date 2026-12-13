package decrypt

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/wwenc"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// Shared by the test functions below.
const password = "correct horse battery staple"

// errNoTerminal stands in for a prompt that cannot read a terminal. The real
// prompt is covered by TestPromptPasswordNoTerminal in the encryption package.
var errNoTerminal = errors.New("no terminal available for the password prompt")

// run executes the command with the default password prompt.
func run(t *testing.T, args []string, stdin string) (string, string, error) {
	t.Helper()
	return runCommand(t, GetCommand(), args, stdin)
}

// runWithPrompt executes the command with the given password prompt.
func runWithPrompt(t *testing.T, prompt passwordPrompt, args []string, stdin string) (string, string, error) {
	t.Helper()
	return runCommand(t, getCommand(prompt), args, stdin)
}

// runCommand captures stdout and stderr, silencing usage.
func runCommand(t *testing.T, cmd *cobra.Command, args []string, stdin string) (string, string, error) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetArgs(args)

	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func TestDecryptCommand(t *testing.T) {
	ciphertext, err := wwenc.Encrypt("production", "s3cret-v4lue",
		map[string]string{"production": password})
	require.NoError(t, err)

	tests := []struct {
		name        string
		stdin       string
		env         string
		unsetEnv    bool
		prompt      passwordPrompt
		want        string
		wantErr     error
		wantErrText string
	}{
		{
			name:  "decrypts and prints the plaintext",
			stdin: ciphertext + "\n",
			env:   `{"production": "` + password + `"}`,
			want:  "s3cret-v4lue",
		},
		{
			name:  "input without trailing newline is accepted",
			stdin: ciphertext,
			env:   `{"production": "` + password + `"}`,
			want:  "s3cret-v4lue",
		},
		{
			name:  "CRLF line ending is stripped",
			stdin: ciphertext + "\r\n",
			env:   `{"production": "` + password + `"}`,
			want:  "s3cret-v4lue",
		},
		{
			// The CLI strips Enter and nothing else; ciphertext is validated
			// strictly by the wwenc package.
			name:    "surrounding whitespace is rejected",
			stdin:   "  " + ciphertext + "  \n",
			env:     `{"production": "` + password + `"}`,
			wantErr: wwenc.ErrMalformedCiphertext,
		},
		{
			name:        "multi-line standard input is rejected",
			stdin:       ciphertext + "\nsecond line\n",
			env:         `{"production": "` + password + `"}`,
			wantErrText: "input has multiple lines",
		},
		{
			name:    "wrong password",
			stdin:   ciphertext + "\n",
			env:     `{"production": "not the right password"}`,
			wantErr: wwenc.ErrAuthentication,
		},
		{
			name:    "label not in environment",
			stdin:   ciphertext + "\n",
			env:     `{"staging": "different password"}`,
			wantErr: wwenc.ErrUnknownLabel,
		},
		{
			name:     "missing environment variable prompts",
			stdin:    ciphertext + "\n",
			unsetEnv: true,
			// A real prompt would grab /dev/tty and block when the tests run
			// from a terminal, so inject one.
			prompt:  func(string, bool) (string, error) { return "", errNoTerminal },
			wantErr: errNoTerminal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(wwenc.PasswordsEnvVar, tt.env)
			if tt.unsetEnv {
				require.NoError(t, os.Unsetenv(wwenc.PasswordsEnvVar))
			}

			var stdout, stderr string
			var err error
			if tt.prompt != nil {
				stdout, stderr, err = runWithPrompt(t, tt.prompt, nil, tt.stdin)
			} else {
				stdout, stderr, err = run(t, nil, tt.stdin)
			}

			if tt.wantErr != nil || tt.wantErrText != "" {
				require.Error(t, err)
				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
				}
				if tt.wantErrText != "" {
					assert.ErrorContains(t, err, tt.wantErrText)
				}
				assert.Empty(t, stdout, "no plaintext should be printed on failure")
				assert.NotContains(t, stdout, "Usage:")
				return
			}

			require.NoError(t, err)

			assert.Contains(t, stderr, "Enter ciphertext:")
			assert.NotContains(t, stdout, "Enter ciphertext:")
			assert.Contains(t, stderr,
				`Using the password for encryption label "production" from WW_ENCRYPTION_PASSWORDS`)
			assert.NotContains(t, stdout, "Using the password for encryption label")
			assert.Equal(t, 1, strings.Count(stdout, "\n"))
			assert.Equal(t, tt.want, strings.TrimSuffix(stdout, "\n"))
		})
	}
}

func TestDecryptCommandVerboseKeepsPayloadClean(t *testing.T) {
	ciphertext, err := wwenc.Encrypt("production", "s3cret-v4lue",
		map[string]string{"production": password})
	require.NoError(t, err)
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "`+password+`"}`)

	oldLevel := wwlog.GetLogLevel()
	wwlog.SetLogLevel(wwlog.VERBOSE)
	t.Cleanup(func() { wwlog.SetLogLevel(oldLevel) })

	stdout, stderr, err := run(t, nil, ciphertext+"\n")
	require.NoError(t, err)

	assert.Equal(t, "s3cret-v4lue\n", stdout,
		"stdout must carry only the plaintext")
	assert.NotContains(t, stdout, "OUT    : ", "verbose logging must not prefix the plaintext")
	assert.Contains(t, stderr, "Using the password for encryption label")
}

func TestDecryptCommandFile(t *testing.T) {
	// The template's own trailing newline must survive: this is the assertion
	// that catches a write through wwlog.Output, which appends one.
	const plaintext = "NODE={{ .Id }}\nDB_USER=admin\n"
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "`+password+`"}`)

	ciphertext, err := wwenc.Encrypt("production", plaintext,
		map[string]string{"production": password})
	require.NoError(t, err)

	ciphertextFile := filepath.Join(t.TempDir(), "app.conf.ww")
	require.NoError(t, os.WriteFile(ciphertextFile, []byte(ciphertext+"\n"), 0o600))

	stdout, stderr, err := run(t, []string{"--file", ciphertextFile}, "")
	require.NoError(t, err)

	// No ciphertext prompt, but the password source is reported.
	assert.NotContains(t, stderr, "Enter ciphertext:", "no prompt when reading a file")
	assert.Contains(t, stderr,
		`Using the password for encryption label "production" from WW_ENCRYPTION_PASSWORDS`)
	assert.Equal(t, plaintext, stdout, "plaintext must be restored byte for byte")
}

func TestDecryptCommandFileWhitespace(t *testing.T) {
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "`+password+`"}`)

	const plaintext = "s3cret-v4lue"
	ciphertext, err := wwenc.Encrypt("production", plaintext,
		map[string]string{"production": password})
	require.NoError(t, err)

	tests := map[string]string{
		"leading and trailing spaces": "  " + ciphertext + "  ",
		"tabs and newlines":           "\n\t" + ciphertext + "\t\n\n",
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "secret.ww")
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

			stdout, _, err := run(t, []string{"--file", path}, "")
			require.NoError(t, err)
			assert.Equal(t, plaintext, stdout)
		})
	}
}

func TestDecryptCommandFileBinary(t *testing.T) {
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "`+password+`"}`)

	plaintext := binaryPlaintext(64 << 10)
	ciphertext, err := wwenc.Encrypt("production", plaintext,
		map[string]string{"production": password})
	require.NoError(t, err)

	ciphertextFile := filepath.Join(t.TempDir(), "binary.dat.ww")
	require.NoError(t, os.WriteFile(ciphertextFile, []byte(ciphertext+"\n"), 0o600))

	stdout, stderr, err := run(t, []string{"--file", ciphertextFile}, "")
	require.NoError(t, err)

	assert.NotContains(t, stderr, "Enter ciphertext:", "no prompt when reading a file")
	assert.True(t, stdout == plaintext,
		"binary file must be restored byte for byte: got %d bytes, want %d",
		len(stdout), len(plaintext))
}

func TestDecryptCommandFileEmpty(t *testing.T) {
	// An empty plaintext must round-trip: encrypt "" and the decrypted output
	// is empty. Empty stdout is also the sharpest silence check, any stray
	// byte, such as the newline a write through wwlog.Output would append,
	// fails an Empty assertion where it would hide inside non-empty output.
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "`+password+`"}`)

	ciphertext, err := wwenc.Encrypt("production", "",
		map[string]string{"production": password})
	require.NoError(t, err, "encrypting an empty plaintext must succeed")

	ciphertextFile := filepath.Join(t.TempDir(), "empty.ww")
	require.NoError(t, os.WriteFile(ciphertextFile, []byte(ciphertext+"\n"), 0o600))

	stdout, stderr, err := run(t, []string{"--file", ciphertextFile}, "")
	require.NoError(t, err)

	assert.NotContains(t, stderr, "Enter ciphertext:", "no prompt when reading a file")
	assert.Contains(t, stderr,
		`Using the password for encryption label "production" from WW_ENCRYPTION_PASSWORDS`)
	assert.Empty(t, stdout, "empty plaintext must decrypt to empty output")
}

func TestDecryptCommandFileDash(t *testing.T) {
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "`+password+`"}`)

	// --file - trims the surrounding whitespace a pipe adds, and writes
	// without a trailing newline, exactly like a named file.
	const plaintext = "NODE={{ .Id }}\nDB_USER=admin\n"

	ciphertext, err := wwenc.Encrypt("production", plaintext,
		map[string]string{"production": password})
	require.NoError(t, err)

	stdout, _, err := run(t, []string{"--file", "-"}, "  "+ciphertext+"\n")
	require.NoError(t, err)
	assert.Equal(t, plaintext, stdout, "plaintext must be restored byte for byte")
}

func TestDecryptCommandFileMissing(t *testing.T) {
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "`+password+`"}`)

	missing := filepath.Join(t.TempDir(), "absent.ww")

	stdout, _, err := run(t, []string{"--file", missing}, "")

	// A missing file must be reported as a file error, not as a ciphertext
	// problem: the user mistyped a path, they did not corrupt a secret.
	require.Error(t, err)
	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.Contains(t, err.Error(), "reading ciphertext file")
	assert.Contains(t, err.Error(), missing, "the error must name the path")
	assert.NotContains(t, err.Error(), "malformed ciphertext")

	assert.Empty(t, stdout, "a failed decrypt must emit no plaintext")
	assert.NotContains(t, stdout, "Usage:")
}

func TestDecryptCommandFileUnreadableDirectory(t *testing.T) {
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "`+password+`"}`)

	// A directory reads as EISDIR, which is a different errno from ENOENT. Both
	// must surface as an error rather than as an empty ciphertext, which would
	// otherwise be reported as a malformed ciphertext.
	stdout, _, err := run(t, []string{"--file", t.TempDir()}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading ciphertext file")
	assert.NotContains(t, err.Error(), "malformed ciphertext")
	assert.Empty(t, stdout)
}

func TestDecryptCommandPasswordFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "passwords.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"production": "`+password+`"}`), 0o600))
	require.NoError(t, os.Chmod(path, 0o600))
	t.Setenv(wwenc.PasswordsEnvVar, "")
	t.Setenv(wwenc.PasswordFileEnvVar, "")

	ciphertext, err := wwenc.Encrypt("production", "s3cret-v4lue",
		map[string]string{"production": password})
	require.NoError(t, err)

	stdout, stderr, err := run(t, []string{"--password-file", path}, ciphertext+"\n")
	require.NoError(t, err)
	assert.Contains(t, stderr, "Enter ciphertext:")
	assert.Contains(t, stderr, "Using the password for encryption label \"production\" from --password-file "+path)
	assert.Equal(t, "s3cret-v4lue", strings.TrimSuffix(stdout, "\n"))
}

func TestDecryptCommandArity(t *testing.T) {
	ciphertext, err := wwenc.Encrypt("production", "s3cret-v4lue",
		map[string]string{"production": password})
	require.NoError(t, err)
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "`+password+`"}`)

	stdout, _, err := run(t, []string{"production"}, ciphertext+"\n")
	require.Error(t, err, "NoArgs must reject an unexpected argument")
	assert.NotErrorIs(t, err, wwenc.ErrUnknownLabel)
	assert.NotErrorIs(t, err, wwenc.ErrPasswordSource)
	assert.Empty(t, stdout)
	assert.NotContains(t, stdout, "Usage:")
}

// clearPasswordSources makes the command reach the interactive prompt.
func clearPasswordSources(t *testing.T) {
	t.Helper()

	t.Setenv(wwenc.PasswordsEnvVar, "")
	t.Setenv(wwenc.PasswordFileEnvVar, "")
	if conf := config.Get(); conf.Warewulf != nil {
		old := conf.Warewulf.EncryptionPasswordFile
		conf.Warewulf.EncryptionPasswordFile = ""
		t.Cleanup(func() { conf.Warewulf.EncryptionPasswordFile = old })
	}
}

func TestDecryptCommandPrompt(t *testing.T) {
	clearPasswordSources(t)

	var gotLabel string
	var gotConfirm bool
	ciphertext, err := wwenc.Encrypt("production", "s3cret-v4lue",
		map[string]string{"production": "prompt password"})
	require.NoError(t, err)

	stdout, stderr, err := runWithPrompt(t, func(label string, confirm bool) (string, error) {
		gotLabel, gotConfirm = label, confirm
		return "prompt password", nil
	}, nil, ciphertext+"\n")
	require.NoError(t, err)

	assert.Equal(t, "production", gotLabel)
	assert.False(t, gotConfirm, "decrypt must not ask for confirmation")
	assert.Contains(t, stderr, "Enter ciphertext:")
	assert.NotContains(t, stderr, "Using the password for encryption label",
		"the prompt is not a configured source")
	assert.Equal(t, "s3cret-v4lue", strings.TrimSuffix(stdout, "\n"))
}

func TestDecryptCommandPromptError(t *testing.T) {
	clearPasswordSources(t)

	sentinel := errors.New("prompt failed")

	ciphertext, err := wwenc.Encrypt("production", "s3cret-v4lue",
		map[string]string{"production": "prompt password"})
	require.NoError(t, err)

	stdout, _, err := runWithPrompt(t, func(string, bool) (string, error) {
		return "", sentinel
	}, nil, ciphertext+"\n")
	require.ErrorIs(t, err, sentinel)
	assert.Empty(t, stdout)
}

// binaryPlaintext returns a deterministic sequence that contains NUL bytes
// and every byte value. It is not random, so failures reproduce.
func binaryPlaintext(size int) string {
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(i*31 + 7)
	}
	if len(b) > 0 {
		b[0] = 0
		b[len(b)/2] = 0
		b[len(b)-1] = 0
	}
	return string(b)
}
