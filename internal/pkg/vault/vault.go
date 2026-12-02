// Package vault implements the password-based encryption format used to store
// secrets in Warewulf overlay templates. The workflow is inspired by Ansible
// Vault; the format is Warewulf's own and is not interoperable with it.
//
// A ciphertext has the form WWVAULT[<version>:<vault ID>:<base64 payload>].
// The payload layout is version-specific, and the version and vault ID are
// authenticated as additional data.
package vault

import (
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
)

const (
	formatPrefix = "WWVAULT["
	formatSuffix = "]"

	// versionV1 is the original ciphertext version.
	versionV1 = "v1"

	// defaultVersion is the version Encrypt writes. It may lag behind the
	// newest readable version when a new format is introduced but not yet
	// adopted for new values.
	defaultVersion = versionV1
)

// Prefix is the literal every ciphertext begins with. Exported so callers can
// recognise an encrypted template without duplicating the format.
const Prefix = formatPrefix

// IsCiphertext reports whether s has the WWVAULT prefix and suffix. It does not
// validate the payload; Decrypt does that.
func IsCiphertext(s string) bool {
	return strings.HasPrefix(s, formatPrefix) && strings.HasSuffix(s, formatSuffix)
}

var (
	// ErrMalformedCiphertext reports a ciphertext that does not match the
	// WWVAULT[...] syntax or that carries invalid base64.
	ErrMalformedCiphertext = errors.New("malformed ciphertext")

	// ErrUnsupportedVersion reports a format version this build cannot read.
	ErrUnsupportedVersion = errors.New("unsupported format version")

	// ErrInvalidVaultID reports a vault ID that is empty or contains a
	// delimiter used by the ciphertext format.
	ErrInvalidVaultID = errors.New("invalid vault ID")

	// ErrUnknownVaultID reports a vault ID for which no password is configured.
	ErrUnknownVaultID = errors.New("no password for vault ID")

	// ErrInvalidPassword reports a configured but empty password.
	ErrInvalidPassword = errors.New("empty password")

	// ErrTruncatedCiphertext reports a payload too short to hold a salt, a
	// nonce, and an authentication tag.
	ErrTruncatedCiphertext = errors.New("truncated ciphertext")

	// ErrAuthentication reports that a ciphertext failed authentication. A
	// wrong password and a modified ciphertext are indistinguishable, and
	// distinguishing them would assist an attacker.
	ErrAuthentication = errors.New("authentication failed (wrong password or corrupted ciphertext)")
)

// envelope is a parsed ciphertext string.
type envelope struct {
	version string
	vaultID string
	payload []byte // version-specific; for v1, salt || nonce || sealed
}

// payloadCodec seals and opens the version-specific payload of a ciphertext.
// The envelope and additional data are handled by Encrypt and Decrypt.
type payloadCodec interface {
	// Encode seals plaintext into the payload bytes for this version.
	Encode(password, plaintext string, additional []byte) ([]byte, error)

	// Decode opens payload bytes. It must return ErrAuthentication when the
	// payload fails authentication, and some other error when it is malformed;
	// Decrypt relies on that distinction to attach context to one and not the
	// other.
	Decode(password string, payload, additional []byte) (string, error)
}

// versions holds the payload codecs this build can read, keyed by the version
// string in the envelope. Adding or removing a version is a format change.
var versions = map[string]payloadCodec{
	versionV1: v1Codec{},
}

// Encrypt encrypts plaintext under the password configured for vaultID and
// returns a ciphertext in the current default format version. A fresh salt and
// nonce are generated on every call, so encrypting the same plaintext twice
// produces different ciphertexts.
func Encrypt(vaultID, plaintext string, passwords map[string]string) (string, error) {
	if !validVaultID(vaultID) {
		return "", fmt.Errorf("%w: %q must be non-empty, printable, and free of '[', ':', and ']'",
			ErrInvalidVaultID, vaultID)
	}

	password, ok := passwords[vaultID]
	if !ok {
		return "", unknownVaultID(vaultID, passwords)
	}
	if password == "" {
		return "", fmt.Errorf("%w for vault ID %q", ErrInvalidPassword, vaultID)
	}

	// The default version must have a registered codec.
	codec, ok := versions[defaultVersion]
	if !ok {
		return "", fmt.Errorf("encrypting: %w: %q", ErrUnsupportedVersion, defaultVersion)
	}

	payload, err := codec.Encode(password, plaintext, aad(defaultVersion, vaultID))
	if err != nil {
		return "", err
	}

	return formatPrefix + defaultVersion + ":" + vaultID + ":" +
		base64.StdEncoding.EncodeToString(payload) + formatSuffix, nil
}

// Decrypt parses ciphertext, looks up the password for the vault ID it carries,
// and delegates to the codec for its format version.
func Decrypt(ciphertext string, passwords map[string]string) (string, error) {
	env, err := parse(ciphertext)
	if err != nil {
		return "", err
	}

	password, ok := passwords[env.vaultID]
	if !ok {
		return "", unknownVaultID(env.vaultID, passwords)
	}
	if password == "" {
		return "", fmt.Errorf("%w for vault ID %q", ErrInvalidPassword, env.vaultID)
	}

	// parse guarantees the version is registered, so the lookup cannot fail.
	codec := versions[env.version]

	plaintext, err := codec.Decode(password, env.payload, aad(env.version, env.vaultID))
	if err != nil {
		if errors.Is(err, ErrAuthentication) {
			return "", fmt.Errorf("%w for vault ID %q", ErrAuthentication, env.vaultID)
		}
		return "", err
	}
	return plaintext, nil
}

// VaultID returns the vault ID carried by ciphertext without decrypting it.
func VaultID(ciphertext string) (string, error) {
	env, err := parse(ciphertext)
	if err != nil {
		return "", err
	}
	return env.vaultID, nil
}

// unknownVaultID names a missing password and the configured IDs, which are
// already visible in every ciphertext.
func unknownVaultID(vaultID string, passwords map[string]string) error {
	if len(passwords) == 0 {
		return fmt.Errorf("%w %q", ErrUnknownVaultID, vaultID)
	}
	return fmt.Errorf("%w %q; configured vault IDs: %s",
		ErrUnknownVaultID, vaultID, strings.Join(slices.Sorted(maps.Keys(passwords)), ", "))
}

// parse splits and validates a ciphertext without deriving a key.
func parse(ciphertext string) (envelope, error) {
	s := ciphertext
	if !strings.HasPrefix(s, formatPrefix) || !strings.HasSuffix(s, formatSuffix) {
		return envelope{}, fmt.Errorf("%w: expected %s<version>:<vault ID>:<base64>%s",
			ErrMalformedCiphertext, formatPrefix, formatSuffix)
	}

	inner := s[len(formatPrefix) : len(s)-len(formatSuffix)]
	parts := strings.SplitN(inner, ":", 3)
	if len(parts) != 3 {
		return envelope{}, fmt.Errorf("%w: expected <version>:<vault ID>:<base64> in %q",
			ErrMalformedCiphertext, inner)
	}
	version, vaultID, encoded := parts[0], parts[1], parts[2]

	// Checked before decoding: a version this build cannot read may use a
	// different payload layout, so its bytes must not be interpreted with any
	// layout we do know.
	if _, ok := versions[version]; !ok {
		return envelope{}, fmt.Errorf("%w: %q (supported: %s)",
			ErrUnsupportedVersion, version,
			strings.Join(slices.Sorted(maps.Keys(versions)), ", "))
	}
	if !validVaultID(vaultID) {
		return envelope{}, fmt.Errorf("%w: %q", ErrInvalidVaultID, vaultID)
	}

	payload, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return envelope{}, fmt.Errorf("%w: base64: %w", ErrMalformedCiphertext, err)
	}

	return envelope{version: version, vaultID: vaultID, payload: payload}, nil
}

// aad binds the version and vault ID to the ciphertext, so neither can be
// altered without detection.
func aad(version, vaultID string) []byte {
	return []byte(formatPrefix + version + ":" + vaultID + formatSuffix)
}

// validVaultID reports whether vaultID is non-empty, printable, and contains
// none of the delimiters used by the ciphertext format.
func validVaultID(vaultID string) bool {
	if vaultID == "" || strings.ContainsAny(vaultID, "[]:") {
		return false
	}
	for _, r := range vaultID {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}
