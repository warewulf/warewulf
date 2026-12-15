package encrypt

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

func TestEncryptCommand(t *testing.T) {
	const password = "correct horse battery staple"

	tests := []struct {
		name        string
		args        []string
		stdin       string
		env         string
		unsetEnv    bool
		prompt      passwordPrompt
		want        string
		wantErr     error
		wantErrText string
	}{
		{
			name:  "encrypts and prints a ciphertext",
			args:  []string{"production"},
			stdin: "s3cret-v4lue\n",
			env:   `{"production": "` + password + `"}`,
			want:  "s3cret-v4lue",
		},
		{
			name:  "input without trailing newline is accepted",
			args:  []string{"production"},
			stdin: "s3cret-v4lue",
			env:   `{"production": "` + password + `"}`,
			want:  "s3cret-v4lue",
		},
		{
			name:  "CRLF line ending is stripped",
			args:  []string{"production"},
			stdin: "s3cret-v4lue\r\n",
			env:   `{"production": "` + password + `"}`,
			want:  "s3cret-v4lue",
		},
		{
			name:        "multi-line standard input is rejected",
			args:        []string{"production"},
			stdin:       "s3cret-v4lue\nsecond line\n",
			env:         `{"production": "` + password + `"}`,
			wantErrText: "input has multiple lines",
		},
		{
			name:    "unknown label",
			args:    []string{"staging"},
			stdin:   "s3cret-v4lue\n",
			env:     `{"production": "` + password + `"}`,
			wantErr: wwenc.ErrUnknownLabel,
		},
		{
			name:     "missing environment variable prompts",
			args:     []string{"production"},
			stdin:    "s3cret-v4lue\n",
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
				stdout, stderr, err = runWithPrompt(t, tt.prompt, tt.args, tt.stdin)
			} else {
				stdout, stderr, err = run(t, tt.args, tt.stdin)
			}

			if tt.wantErr != nil || tt.wantErrText != "" {
				require.Error(t, err)
				if tt.wantErr != nil {
					assert.ErrorIs(t, err, tt.wantErr)
				}
				if tt.wantErrText != "" {
					assert.ErrorContains(t, err, tt.wantErrText)
				}
				assert.Empty(t, stdout, "no ciphertext should be printed on failure")
				// Named explicitly so that a regression which diverts cobra's
				// output into stdout fails with a recognisable message rather
				// than just "Should be empty".
				assert.NotContains(t, stdout, "Usage:")
				return
			}

			require.NoError(t, err)

			// The prompt belongs on stderr, never on stdout.
			assert.Contains(t, stderr, "Enter plaintext:")
			assert.NotContains(t, stdout, "Enter plaintext:")
			assert.Contains(t, stderr,
				`Using the password for encryption label "production" from WW_ENCRYPTION_PASSWORDS`)
			assert.NotContains(t, stdout, "Using the password for encryption label")

			// Exactly one line of output: the ciphertext and one newline.
			assert.Equal(t, 1, strings.Count(stdout, "\n"))

			// The ciphertext is random, so prove the printed value decrypts to
			// the typed plaintext rather than comparing against a fixture.
			plaintext, err := wwenc.Decrypt(strings.TrimSuffix(stdout, "\n"),
				map[string]string{"production": password})
			require.NoError(t, err)
			assert.Equal(t, tt.want, plaintext)
		})
	}
}

func TestEncryptCommandFile(t *testing.T) {
	const password = "correct horse battery staple"
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "`+password+`"}`)

	// Multi-line: the case stdin mode cannot express, and the reason --file
	// exists.
	const plaintext = "NODE={{ .Id }}\nDB_USER=admin\n"

	plaintextFile := filepath.Join(t.TempDir(), "app.conf.ww")
	require.NoError(t, os.WriteFile(plaintextFile, []byte(plaintext), 0o600))

	stdout, stderr, err := run(t, []string{"--file", plaintextFile, "production"}, "")
	require.NoError(t, err)

	assert.NotContains(t, stderr, "Enter plaintext:", "no prompt when reading a file")
	assert.Contains(t, stderr,
		`Using the password for encryption label "production" from WW_ENCRYPTION_PASSWORDS`,
		"the password source is reported even when reading a file")

	decrypted, err := wwenc.Decrypt(strings.TrimSuffix(stdout, "\n"),
		map[string]string{"production": password})
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted, "multi-line plaintext must round trip")
}

func TestEncryptCommandFileDash(t *testing.T) {
	const password = "correct horse battery staple"
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "`+password+`"}`)

	// --file - reads all of standard input, byte for byte, so multi-line
	// content can be piped without a temporary file.
	const plaintext = "line one\nline two\n"

	stdout, stderr, err := run(t, []string{"--file", "-", "production"}, plaintext)
	require.NoError(t, err)

	assert.NotContains(t, stderr, "Enter plaintext:", "no prompt with --file -")

	decrypted, err := wwenc.Decrypt(strings.TrimSuffix(stdout, "\n"),
		map[string]string{"production": password})
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted, "multi-line stdin must round trip byte for byte")
}

func TestEncryptCommandFileBinary(t *testing.T) {
	const password = "correct horse battery staple"
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "`+password+`"}`)

	plaintext := binaryPlaintext(64 << 10)
	plaintextFile := filepath.Join(t.TempDir(), "binary.dat")
	require.NoError(t, os.WriteFile(plaintextFile, []byte(plaintext), 0o600))

	stdout, stderr, err := run(t, []string{"--file", plaintextFile, "production"}, "")
	require.NoError(t, err)

	assert.NotContains(t, stderr, "Enter plaintext:", "no prompt when reading a file")

	decrypted, err := wwenc.Decrypt(strings.TrimSuffix(stdout, "\n"),
		map[string]string{"production": password})
	require.NoError(t, err)
	assert.True(t, decrypted == plaintext,
		"binary file must round trip: got %d bytes, want %d",
		len(decrypted), len(plaintext))
}

func TestEncryptCommandFileMissing(t *testing.T) {
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "password"}`)

	missing := filepath.Join(t.TempDir(), "absent.ww")

	stdout, stderr, err := run(t, []string{"--file", missing, "production"}, "")

	// A missing file must be reported as a file error, and the command must not
	// fall back to reading stdin, otherwise it would silently encrypt whatever
	// happened to be piped in, or block waiting for it.
	require.Error(t, err)
	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.Contains(t, err.Error(), "reading plaintext file")
	assert.Contains(t, err.Error(), missing, "the error must name the path")
	assert.NotContains(t, stderr, "Enter plaintext:", "no fallback to stdin prompt")

	assert.Empty(t, stdout, "no ciphertext on failure")
	assert.NotContains(t, stdout, "Usage:")
}

func TestEncryptCommandPasswordFile(t *testing.T) {
	const password = "correct horse battery staple"

	path := filepath.Join(t.TempDir(), "passwords.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"production": "`+password+`"}`), 0o600))
	require.NoError(t, os.Chmod(path, 0o600))
	t.Setenv(wwenc.PasswordsEnvVar, "")
	t.Setenv(wwenc.PasswordFileEnvVar, "")

	stdout, stderr, err := run(t, []string{"--password-file", path, "production"}, "s3cret-v4lue\n")
	require.NoError(t, err)
	assert.Contains(t, stderr, "Enter plaintext:")
	assert.Contains(t, stderr, "Using the password for encryption label \"production\" from --password-file "+path)

	plaintext, err := wwenc.Decrypt(strings.TrimSuffix(stdout, "\n"),
		map[string]string{"production": password})
	require.NoError(t, err)
	assert.Equal(t, "s3cret-v4lue", plaintext)
}

func TestEncryptCommandArity(t *testing.T) {
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "password"}`)

	for _, args := range [][]string{{}, {"one", "two"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			stdout, _, err := run(t, args, "plaintext\n")
			// ExactArgs(1) must reject the call before RunE runs, so this must
			// not be one of our own errors.
			require.Error(t, err)
			assert.NotErrorIs(t, err, wwenc.ErrUnknownLabel)
			assert.NotErrorIs(t, err, wwenc.ErrPasswordSource)
			assert.Empty(t, stdout)
			assert.NotContains(t, stdout, "Usage:")
		})
	}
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

func TestEncryptCommandPrompt(t *testing.T) {
	clearPasswordSources(t)

	var gotLabel string
	var gotConfirm bool
	stdout, stderr, err := runWithPrompt(t, func(label string, confirm bool) (string, error) {
		gotLabel, gotConfirm = label, confirm
		return "prompt password", nil
	}, []string{"production"}, "s3cret\n")
	require.NoError(t, err)

	assert.Equal(t, "production", gotLabel)
	assert.True(t, gotConfirm, "encrypt must confirm the password")
	assert.Contains(t, stderr, "Enter plaintext:")
	assert.NotContains(t, stderr, "Using the password for encryption label",
		"the prompt is not a configured source")

	plaintext, err := wwenc.Decrypt(strings.TrimSuffix(stdout, "\n"),
		map[string]string{"production": "prompt password"})
	require.NoError(t, err)
	assert.Equal(t, "s3cret", plaintext)
}

func TestEncryptCommandPromptError(t *testing.T) {
	clearPasswordSources(t)

	sentinel := errors.New("prompt failed")
	stdout, _, err := runWithPrompt(t, func(string, bool) (string, error) {
		return "", sentinel
	}, []string{"production"}, "s3cret\n")
	require.ErrorIs(t, err, sentinel)
	assert.Empty(t, stdout)
}

func TestEncryptCommandRejectsInvalidLabelBeforePrompt(t *testing.T) {
	clearPasswordSources(t)

	var prompted bool
	stdout, _, err := runWithPrompt(t, func(string, bool) (string, error) {
		prompted = true
		return "prompt password", nil
	}, []string{"bad[label]"}, "s3cret\n")
	require.ErrorIs(t, err, wwenc.ErrInvalidLabel)
	assert.False(t, prompted, "an invalid label must fail before the password prompt")
	assert.Empty(t, stdout)
}

func TestEncryptCommandVerboseKeepsPayloadClean(t *testing.T) {
	const password = "correct horse battery staple"
	t.Setenv(wwenc.PasswordsEnvVar, `{"production": "`+password+`"}`)

	oldLevel := wwlog.GetLogLevel()
	wwlog.SetLogLevel(wwlog.VERBOSE)
	t.Cleanup(func() { wwlog.SetLogLevel(oldLevel) })

	stdout, stderr, err := run(t, []string{"production"}, "s3cret\n")
	require.NoError(t, err)

	assert.True(t, strings.HasPrefix(stdout, wwenc.Prefix),
		"stdout must carry only the ciphertext, got %q", stdout)
	assert.NotContains(t, stdout, "OUT    : ", "verbose logging must not prefix the ciphertext")
	assert.Equal(t, 1, strings.Count(stdout, "\n"))
	assert.Contains(t, stderr, "Using the password for encryption label")
}

func TestReadPlaintextLineTerminal(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "plaintext")
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })

	oldIsTerminal, oldRead := plaintextIsTerminal, readHiddenPlaintext
	plaintextIsTerminal = func(*os.File) bool { return true }
	readHiddenPlaintext = func(int) ([]byte, error) { return []byte("s3cret\r"), nil }
	t.Cleanup(func() {
		plaintextIsTerminal, readHiddenPlaintext = oldIsTerminal, oldRead
	})

	var out bytes.Buffer
	got, err := readPlaintextLine(&out, file)
	require.NoError(t, err)
	assert.Equal(t, "s3cret", got, "the line ending must be stripped")
	assert.Equal(t, "\n", out.String(), "hidden input must end with a newline")
}

func TestReadPlaintextLinePipe(t *testing.T) {
	var out bytes.Buffer
	got, err := readPlaintextLine(&out, strings.NewReader("s3cret\n"))
	require.NoError(t, err)
	assert.Equal(t, "s3cret", got)
	assert.Empty(t, out.String(), "a pipe needs no newline after the prompt")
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
