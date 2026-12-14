// v1 is AES-256-GCM with a key derived from the encryption password by
// PBKDF2-HMAC-SHA256. The parameters are a compatibility commitment:
// committed ciphertexts depend on them.

package wwenc

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
)

// v1 payload layout:
//
//	salt (16) || nonce (12) || AES-256-GCM sealed plaintext (includes 16-byte tag)
//
// The key is 32 bytes derived with PBKDF2-HMAC-SHA256 over 600,000 iterations.
type v1Codec struct{}

const (
	v1SaltSize   = 16
	v1NonceSize  = 12
	v1KeySize    = 32
	v1TagSize    = 16
	v1Iterations = 600_000
)

// Encode seals plaintext into a v1 payload using a fresh salt and nonce.
func (v1Codec) Encode(password, plaintext string, additional []byte) ([]byte, error) {
	salt := make([]byte, v1SaltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generating salt: %w", err)
	}

	aead, err := v1AEAD(password, salt)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, v1NonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generating nonce: %w", err)
	}

	sealed := aead.Seal(nil, nonce, []byte(plaintext), additional)

	payload := make([]byte, 0, v1SaltSize+v1NonceSize+len(sealed))
	payload = append(payload, salt...)
	payload = append(payload, nonce...)
	payload = append(payload, sealed...)
	return payload, nil
}

// Validate reports whether payload is long enough for the v1 layout.
func (v1Codec) Validate(payload []byte) error {
	return validateV1Payload(payload)
}

// validateV1Payload shares the length check between Validate and Decode.
func validateV1Payload(payload []byte) error {
	minimum := v1SaltSize + v1NonceSize + v1TagSize
	if len(payload) < minimum {
		return fmt.Errorf("%w: decoded payload is %d bytes, want at least %d",
			ErrTruncatedCiphertext, len(payload), minimum)
	}
	return nil
}

// Decode opens a v1 payload, returning ErrAuthentication if the tag check
// fails. A payload too short to hold the fixed-size fields is reported as
// truncated rather than as an authentication failure, because no key
// derivation is attempted.
func (v1Codec) Decode(password string, payload, additional []byte) (string, error) {
	if err := validateV1Payload(payload); err != nil {
		return "", err
	}

	salt := payload[:v1SaltSize]
	nonce := payload[v1SaltSize : v1SaltSize+v1NonceSize]
	sealed := payload[v1SaltSize+v1NonceSize:]

	aead, err := v1AEAD(password, salt)
	if err != nil {
		return "", err
	}

	plaintext, err := aead.Open(nil, nonce, sealed, additional)
	if err != nil {
		// Decrypt adds the label to the error.
		return "", ErrAuthentication
	}
	return string(plaintext), nil
}

// v1AEAD derives the AES-256 key for password and salt, using the process-wide
// cache when possible. See keyCache.
func v1AEAD(password string, salt []byte) (cipher.AEAD, error) {
	key := keyCacheKey{
		version:      versionV1,
		salt:         string(salt),
		passwordHash: sha256.Sum256([]byte(password)),
	}
	if aead, ok := derivedKeys.get(key); ok {
		return aead, nil
	}

	derived, err := pbkdf2.Key(sha256.New, password, salt, v1Iterations, v1KeySize)
	if err != nil {
		return nil, fmt.Errorf("deriving AES key: %w", err)
	}
	// aes.NewCipher copies the key into its expanded key schedule, so the
	// derived bytes can be wiped as soon as it returns. The schedule is what
	// the cache retains.
	defer clear(derived)

	block, err := aes.NewCipher(derived)
	if err != nil {
		return nil, fmt.Errorf("creating AES cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("creating GCM: %w", err)
	}

	derivedKeys.put(key, aead)
	return aead, nil
}
