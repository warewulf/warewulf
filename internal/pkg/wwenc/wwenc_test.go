package wwenc

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testPasswords has the same shape as the WW_ENCRYPTION_PASSWORDS JSON. The
// empty entry exercises ErrInvalidPassword.
var testPasswords = map[string]string{
	"production":  "correct horse battery staple",
	"development": "dev password",
	"42":          "numeric label password",
	"001":         "leading-zero label password",
	"empty":       "",
}

// samePassword maps two labels to the same password, so that a relabelled
// ciphertext derives the same key. Any failure is then attributable to the
// additional authenticated data alone rather than to a different password.
var samePassword = map[string]string{
	"production": "shared password",
	"staging":    "shared password",
}

func TestHasCiphertextPrefix(t *testing.T) {
	ciphertext, err := Encrypt("production", "s3cret", testPasswords)
	require.NoError(t, err)
	truncated := strings.TrimSuffix(ciphertext, "]")

	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{name: "plaintext", value: "s3cret"},
		{name: "empty", value: ""},
		{name: "ciphertext", value: ciphertext, want: true},
		{name: "truncated", value: truncated, want: true},
		{name: "prefix only", value: Prefix, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, HasCiphertextPrefix(tt.value))
		})
	}

	assert.False(t, IsCiphertext(truncated))
}

func TestValidateCiphertext(t *testing.T) {
	valid, err := Encrypt("production", "s3cret", testPasswords)
	require.NoError(t, err)
	require.NoError(t, ValidateCiphertext(valid))

	tests := []struct {
		name       string
		ciphertext string
		wantErr    error
	}{
		{name: "malformed", ciphertext: "WWENC[broken]", wantErr: ErrMalformedCiphertext},
		{
			name:       "truncated payload",
			ciphertext: "WWENC[v1:production:" + base64.StdEncoding.EncodeToString(make([]byte, 43)) + "]",
			wantErr:    ErrTruncatedCiphertext,
		},
		{
			name:       "empty payload",
			ciphertext: "WWENC[v1:production:]",
			wantErr:    ErrTruncatedCiphertext,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.ErrorIs(t, ValidateCiphertext(tt.ciphertext), tt.wantErr)
		})
	}
}

func TestEncryptDecrypt(t *testing.T) {
	tests := []struct {
		name      string
		label     string
		plaintext string
	}{
		{name: "production", label: "production", plaintext: "s3cret-v4lue"},
		{name: "numeric label", label: "42", plaintext: "numeric secret"},
		{name: "leading zero label", label: "001", plaintext: "another secret"},
		{name: "empty plaintext", label: "production", plaintext: ""},
		{name: "newlines", label: "production", plaintext: "line one\nline two\n"},
		{name: "whitespaces", label: "production", plaintext: "a password with whitespace"},
		{name: "unicode", label: "production", plaintext: "pässwörd-密码"},
		{name: "long", label: "production", plaintext: strings.Repeat("a", 4096)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ciphertext, err := Encrypt(tt.label, tt.plaintext, testPasswords)
			require.NoError(t, err)
			assert.Contains(t, ciphertext, "v1:"+tt.label+":")

			plaintext, err := Decrypt(ciphertext, testPasswords)
			require.NoError(t, err)
			assert.Equal(t, tt.plaintext, plaintext)
		})
	}
}

func TestEncryptDecryptBinary(t *testing.T) {
	tests := []struct {
		name      string
		plaintext string
	}{
		{name: "null bytes", plaintext: "before\x00middle\x00after"},
		{name: "arbitrary binary", plaintext: binaryPlaintext(64 << 10)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ciphertext, err := Encrypt("production", tt.plaintext, testPasswords)
			require.NoError(t, err)

			plaintext, err := Decrypt(ciphertext, testPasswords)
			require.NoError(t, err)
			assert.True(t, plaintext == tt.plaintext,
				"binary plaintext must round trip: got %d bytes, want %d",
				len(plaintext), len(tt.plaintext))
		})
	}
}

func TestEncryptPayloadLayout(t *testing.T) {
	const plaintext = "x"
	ciphertext, err := Encrypt("production", plaintext, testPasswords)
	require.NoError(t, err)

	env, err := parse(ciphertext)
	require.NoError(t, err)
	assert.Equal(t, "v1", env.version)
	assert.Equal(t, "production", env.label)

	// 16-byte salt + 12-byte nonce + 16-byte GCM tag = 44 bytes overhead.
	// Written literally: committed WWENC values depend on it staying fixed.
	assert.Len(t, env.payload, len(plaintext)+44)
}

func TestEncryptUsesFreshSaltAndNonce(t *testing.T) {
	first, err := Encrypt("production", "same plaintext", testPasswords)
	require.NoError(t, err)
	second, err := Encrypt("production", "same plaintext", testPasswords)
	require.NoError(t, err)

	assert.NotEqual(t, first, second, "identical ciphertexts")

	firstEnv, err := parse(first)
	require.NoError(t, err)
	secondEnv, err := parse(second)
	require.NoError(t, err)

	assert.NotEqual(t,
		firstEnv.payload[:v1SaltSize],
		secondEnv.payload[:v1SaltSize],
		"salt was reused")
	assert.NotEqual(t,
		firstEnv.payload[v1SaltSize:v1SaltSize+v1NonceSize],
		secondEnv.payload[v1SaltSize:v1SaltSize+v1NonceSize],
		"nonce was reused")

	for _, ciphertext := range []string{first, second} {
		plaintext, err := Decrypt(ciphertext, testPasswords)
		require.NoError(t, err)
		assert.Equal(t, "same plaintext", plaintext)
	}
}

func TestEncryptErrors(t *testing.T) {
	tests := []struct {
		name    string
		label   string
		wantErr error
	}{
		{name: "unknown label", label: "staging", wantErr: ErrUnknownLabel},
		{name: "empty label", label: "", wantErr: ErrInvalidLabel},
		{name: "colon in label", label: "pro:duction", wantErr: ErrInvalidLabel},
		{name: "opening bracket in label", label: "pro[duction", wantErr: ErrInvalidLabel},
		{name: "closing bracket in label", label: "pro]duction", wantErr: ErrInvalidLabel},
		{name: "newline in label", label: "pro\nduction", wantErr: ErrInvalidLabel},
		{name: "tab in label", label: "pro\tduction", wantErr: ErrInvalidLabel},
		{name: "empty password", label: "empty", wantErr: ErrInvalidPassword},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ciphertext, err := Encrypt(tt.label, "plaintext", testPasswords)
			assert.Empty(t, ciphertext)
			assert.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == ErrUnknownLabel || tt.wantErr == ErrInvalidPassword {
				assert.Contains(t, err.Error(), "label \""+tt.label+"\"")
			}
		})
	}
}

func TestUnknownLabelListsConfigured(t *testing.T) {
	_, err := Encrypt("staging", "plaintext", testPasswords)
	require.ErrorIs(t, err, ErrUnknownLabel)
	assert.Contains(t, err.Error(), "configured labels:")
	assert.Contains(t, err.Error(), "production")
}

func TestLabel(t *testing.T) {
	ciphertext, err := Encrypt("production", "plaintext", testPasswords)
	require.NoError(t, err)

	label, err := Label(ciphertext)
	require.NoError(t, err)
	assert.Equal(t, "production", label)

	_, err = Label("not a ciphertext")
	assert.ErrorIs(t, err, ErrMalformedCiphertext)
}

func TestDecryptParseErrors(t *testing.T) {
	// Reuse one valid payload for the structural error cases.
	valid, err := Encrypt("production", "x", testPasswords)
	require.NoError(t, err)
	validEnv, err := parse(valid)
	require.NoError(t, err)
	validPayload := base64.StdEncoding.EncodeToString(validEnv.payload)

	tests := []struct {
		name       string
		ciphertext string
		wantErr    error
	}{
		{
			name:       "empty string",
			ciphertext: "",
			wantErr:    ErrMalformedCiphertext,
		},
		{
			name:       "missing prefix",
			ciphertext: "v1:production:" + validPayload + "]",
			wantErr:    ErrMalformedCiphertext,
		},
		{
			name:       "missing suffix",
			ciphertext: "WWENC[v1:production:" + validPayload,
			wantErr:    ErrMalformedCiphertext,
		},
		{
			name:       "too few fields",
			ciphertext: "WWENC[v1:production]",
			wantErr:    ErrMalformedCiphertext,
		},
		{
			name:       "invalid base64",
			ciphertext: "WWENC[v1:production:not base64!]",
			wantErr:    ErrMalformedCiphertext,
		},
		{
			name:       "unsupported version",
			ciphertext: "WWENC[v2:production:" + validPayload + "]",
			wantErr:    ErrUnsupportedVersion,
		},
		{
			name:       "empty label",
			ciphertext: "WWENC[v1::" + validPayload + "]",
			wantErr:    ErrInvalidLabel,
		},
		{
			// 43 bytes is one byte short of the 44-byte minimum for
			// salt + nonce + GCM tag.
			name: "truncated payload",
			ciphertext: "WWENC[v1:production:" +
				base64.StdEncoding.EncodeToString(make([]byte, 43)) + "]",
			wantErr: ErrTruncatedCiphertext,
		},
		{
			name:       "unknown label",
			ciphertext: relabel(t, valid, "staging"),
			wantErr:    ErrUnknownLabel,
		},
		{
			name:       "opening bracket in label",
			ciphertext: "WWENC[v1:pro[duction:" + validPayload + "]",
			wantErr:    ErrInvalidLabel,
		},
		{
			name:       "closing bracket in label",
			ciphertext: "WWENC[v1:pro]duction:" + validPayload + "]",
			wantErr:    ErrInvalidLabel,
		},
		{
			name:       "newline in label",
			ciphertext: "WWENC[v1:pro\nduction:" + validPayload + "]",
			wantErr:    ErrInvalidLabel,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plaintext, err := Decrypt(tt.ciphertext, testPasswords)
			assert.Empty(t, plaintext)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestDecryptAuthenticationFailures(t *testing.T) {
	ciphertext, err := Encrypt("production", "s3cret", samePassword)
	require.NoError(t, err)

	// Control: ensure the original ciphertext decrypts before checking
	// tampered variants.
	plaintext, err := Decrypt(ciphertext, samePassword)
	require.NoError(t, err)
	require.Equal(t, "s3cret", plaintext)

	tests := []struct {
		name         string
		ciphertext   string
		useWrongPass bool
	}{
		{
			name:         "wrong password",
			ciphertext:   ciphertext,
			useWrongPass: true,
		},
		{
			name: "modified salt",
			ciphertext: mutate(t, ciphertext, func(payload []byte) []byte {
				payload[0] ^= 0xff
				return payload
			}),
		},
		{
			name: "modified nonce",
			ciphertext: mutate(t, ciphertext, func(payload []byte) []byte {
				payload[v1SaltSize] ^= 0xff
				return payload
			}),
		},
		{
			name: "modified ciphertext",
			ciphertext: mutate(t, ciphertext, func(payload []byte) []byte {
				payload[v1SaltSize+v1NonceSize] ^= 0xff
				return payload
			}),
		},
		{
			name: "modified tag",
			ciphertext: mutate(t, ciphertext, func(payload []byte) []byte {
				payload[len(payload)-1] ^= 0xff
				return payload
			}),
		},
		{
			name:       "label substituted",
			ciphertext: relabel(t, ciphertext, "staging"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			passwords := samePassword
			if tt.useWrongPass {
				passwords = map[string]string{"production": "the wrong password"}
			}

			plaintext, err := Decrypt(tt.ciphertext, passwords)
			assert.Empty(t, plaintext)
			assert.ErrorIs(t, err, ErrAuthentication)
			assert.Contains(t, err.Error(), "for encryption label \"")
		})
	}
}

// TestDecryptFixedCiphertext checks that a committed v1 ciphertext still
// decrypts. The fixture cannot be regenerated deterministically; replace it
// only for a format change.
func TestDecryptFixedCiphertext(t *testing.T) {
	const ciphertext = "WWENC[v1:production:mUt+Bsmg361ZKKF6G2fZ71IFmk0VVP2ePVelWBODT0NxfsI7yw5fls/A3Wj5Jkb9I//Nu6CgSmsQvOtD]"

	plaintext, err := Decrypt(ciphertext, map[string]string{
		"production": "correct horse battery staple",
	})
	require.NoError(t, err)
	assert.Equal(t, "golden plaintext", plaintext)
}

func TestDecryptRejectsWhitespace(t *testing.T) {
	ciphertext, err := Encrypt("production", "s3cret", testPasswords)
	require.NoError(t, err)

	// The bare-stdin path of the CLI strips only the line ending, while file
	// input is trimmed. The format itself is strict, so a pasted value with
	// padding fails loudly here rather than decrypting something unintended.
	plaintext, err := Decrypt("  \n"+ciphertext+"\t\n", testPasswords)
	assert.Empty(t, plaintext)
	assert.ErrorIs(t, err, ErrMalformedCiphertext)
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

// mutate decodes the payload, applies fn to a copy, and re-encodes the
// ciphertext with the original version and label.
func mutate(t *testing.T, ciphertext string, fn func([]byte) []byte) string {
	t.Helper()

	env, err := parse(ciphertext)
	require.NoError(t, err)

	payload := fn(append([]byte(nil), env.payload...))
	return formatPrefix + env.version + ":" + env.label + ":" +
		base64.StdEncoding.EncodeToString(payload) + formatSuffix
}

// relabel rewrites the label without changing the encrypted payload.
func relabel(t *testing.T, ciphertext, label string) string {
	t.Helper()

	env, err := parse(ciphertext)
	require.NoError(t, err)

	return formatPrefix + env.version + ":" + label + ":" +
		base64.StdEncoding.EncodeToString(env.payload) + formatSuffix
}
