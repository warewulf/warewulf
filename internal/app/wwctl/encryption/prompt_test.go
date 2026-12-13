package encryption

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeTerminal captures the prompt and stands in for /dev/tty.
type fakeTerminal struct {
	bytes.Buffer
	closed bool
}

func (f *fakeTerminal) Fd() uintptr { return 0 }

func (f *fakeTerminal) Close() error {
	f.closed = true
	return nil
}

// stubPasswordReader makes the prompt use a fake terminal and the given
// responses, in order.
func stubPasswordReader(t *testing.T, responses ...string) *fakeTerminal {
	t.Helper()

	tty := &fakeTerminal{}
	oldOpen, oldRead := openTerminal, readPassword
	openTerminal = func() (terminal, error) { return tty, nil }
	readPassword = func(int) ([]byte, error) {
		if len(responses) == 0 {
			return nil, errors.New("no more password responses")
		}
		response := responses[0]
		responses = responses[1:]
		return []byte(response), nil
	}
	t.Cleanup(func() {
		openTerminal, readPassword = oldOpen, oldRead
	})
	return tty
}

func TestPromptPassword(t *testing.T) {
	tests := []struct {
		name      string
		confirm   bool
		responses []string
		want      string
		wantErr   string
	}{
		{
			name:      "single prompt",
			responses: []string{"s3cret"},
			want:      "s3cret",
		},
		{
			name:      "carriage return is stripped",
			responses: []string{"s3cret\r"},
			want:      "s3cret",
		},
		{
			name:      "confirmation matches",
			confirm:   true,
			responses: []string{"s3cret", "s3cret"},
			want:      "s3cret",
		},
		{
			name:      "confirmation mismatch is retried",
			confirm:   true,
			responses: []string{"one", "two", "s3cret", "s3cret"},
			want:      "s3cret",
		},
		{
			name:      "confirmation mismatch three times",
			confirm:   true,
			responses: []string{"one", "two", "one", "two", "one", "two"},
			wantErr:   "passwords do not match after 3 attempts",
		},
		{
			name:      "empty password",
			responses: []string{""},
			wantErr:   `password for encryption label "production" is empty`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tty := stubPasswordReader(t, tt.responses...)

			password, err := PromptPassword("production", tt.confirm)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				assert.True(t, tty.closed, "the terminal must be closed")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, password)
			assert.Equal(t, 1, strings.Count(tty.String(), "has no password configured"),
				"the explanation belongs to the first prompt only")
			if tt.confirm {
				assert.Contains(t, tty.String(), "Confirm password:")
			}
			assert.True(t, tty.closed, "the terminal must be closed")
			assert.True(t, strings.HasSuffix(tty.String(), "\n"), "each read must end the line")
		})
	}
}

func TestPromptPasswordReadError(t *testing.T) {
	stubPasswordReader(t)

	_, err := PromptPassword("production", false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading password")
}

func TestPromptPasswordNoTerminal(t *testing.T) {
	oldOpen, oldStdin := openTerminal, stdinIsTerminal
	openTerminal = func() (terminal, error) { return nil, errors.New("no tty") }
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() {
		openTerminal, stdinIsTerminal = oldOpen, oldStdin
	})

	_, err := PromptPassword("production", false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--password-file")
	assert.Contains(t, err.Error(), "WW_ENCRYPTION_PASSWORD_FILE")
	assert.Contains(t, err.Error(), "WW_ENCRYPTION_PASSWORDS")
}

func TestPromptPasswordFallsBackToStdin(t *testing.T) {
	oldOpen, oldStdin, oldRead := openTerminal, stdinIsTerminal, readPassword
	openTerminal = func() (terminal, error) { return nil, errors.New("no tty") }
	stdinIsTerminal = func() bool { return true }
	readPassword = func(int) ([]byte, error) { return []byte("s3cret"), nil }
	t.Cleanup(func() {
		openTerminal, stdinIsTerminal, readPassword = oldOpen, oldStdin, oldRead
	})

	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	oldStderr := os.Stderr
	os.Stderr = writer
	t.Cleanup(func() { os.Stderr = oldStderr })

	password, err := PromptPassword("production", false)
	require.NoError(t, err)
	assert.Equal(t, "s3cret", password)

	require.NoError(t, writer.Close())
	os.Stderr = oldStderr
	prompt, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Contains(t, string(prompt), "Enter password:")
}
