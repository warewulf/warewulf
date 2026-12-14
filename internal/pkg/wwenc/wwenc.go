// Package wwenc implements the password-based encryption format used to store
// secrets in Warewulf configuration and overlay templates. The workflow is
// inspired by Ansible Vault; the format is Warewulf's own and is not
// interoperable with it.
//
// A ciphertext has the form WWENC[<version>:<encryption label>:<base64 payload>].
// The payload layout is version-specific, and the version and label are
// authenticated as additional data.
package wwenc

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
	formatPrefix = "WWENC["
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

// HasCiphertextPrefix reports whether s begins with the WWENC prefix. Such a
// value is either a ciphertext or a truncated one; callers must not treat it
// as plaintext. IsCiphertext additionally requires the closing bracket.
func HasCiphertextPrefix(s string) bool {
	return strings.HasPrefix(s, formatPrefix)
}

// IsCiphertext reports whether s has the WWENC prefix and suffix. It does not
// validate the payload; Decrypt does that.
func IsCiphertext(s string) bool {
	return HasCiphertextPrefix(s) && strings.HasSuffix(s, formatSuffix)
}

// ValidateCiphertext reports whether s is a well-formed ciphertext. It checks
// the envelope, version, label, base64 payload, and the version-specific
// minimum payload length without decrypting.
func ValidateCiphertext(s string) error {
	env, err := parse(s)
	if err != nil {
		return err
	}
	return versions[env.version].Validate(env.payload)
}

var (
	// ErrMalformedCiphertext reports a ciphertext that does not match the
	// WWENC[...] syntax or that carries invalid base64.
	ErrMalformedCiphertext = errors.New("malformed ciphertext")

	// ErrUnsupportedVersion reports a format version this build cannot read.
	ErrUnsupportedVersion = errors.New("unsupported format version")

	// ErrInvalidLabel reports a label that is empty or contains a
	// delimiter used by the ciphertext format.
	ErrInvalidLabel = errors.New("invalid encryption label")

	// ErrUnknownLabel reports a label for which no password is configured.
	ErrUnknownLabel = errors.New("no password for encryption label")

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
	label   string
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

	// Validate reports whether payload is structurally valid for this version.
	// It does not derive a key or authenticate the payload.
	Validate(payload []byte) error
}

// versions holds the payload codecs this build can read, keyed by the version
// string in the envelope. Adding or removing a version is a format change.
var versions = map[string]payloadCodec{
	versionV1: v1Codec{},
}

// ValidateLabel reports whether label can be used in a ciphertext. A label is
// non-empty, printable, and free of the delimiters used by the format.
func ValidateLabel(label string) error {
	if !validLabel(label) {
		return fmt.Errorf("%w: %q must be non-empty, printable, and free of '[', ':', and ']'",
			ErrInvalidLabel, label)
	}
	return nil
}

// Encrypt encrypts plaintext under the password configured for label and
// returns a ciphertext in the current default format version. A fresh salt and
// nonce are generated on every call, so encrypting the same plaintext twice
// produces different ciphertexts.
func Encrypt(label, plaintext string, passwords map[string]string) (string, error) {
	if err := ValidateLabel(label); err != nil {
		return "", err
	}

	password, ok := passwords[label]
	if !ok {
		return "", unknownLabel(label, passwords)
	}
	if password == "" {
		return "", fmt.Errorf("%w for encryption label %q", ErrInvalidPassword, label)
	}

	// The default version must have a registered codec.
	codec, ok := versions[defaultVersion]
	if !ok {
		return "", fmt.Errorf("encrypting: %w: %q", ErrUnsupportedVersion, defaultVersion)
	}

	payload, err := codec.Encode(password, plaintext, aad(defaultVersion, label))
	if err != nil {
		return "", err
	}

	return formatPrefix + defaultVersion + ":" + label + ":" +
		base64.StdEncoding.EncodeToString(payload) + formatSuffix, nil
}

// Decrypt parses ciphertext, looks up the password for the label it carries,
// and delegates to the codec for its format version.
func Decrypt(ciphertext string, passwords map[string]string) (string, error) {
	env, err := parse(ciphertext)
	if err != nil {
		return "", err
	}

	password, ok := passwords[env.label]
	if !ok {
		return "", unknownLabel(env.label, passwords)
	}
	if password == "" {
		return "", fmt.Errorf("%w for encryption label %q", ErrInvalidPassword, env.label)
	}

	// parse guarantees the version is registered, so the lookup cannot fail.
	codec := versions[env.version]

	plaintext, err := codec.Decode(password, env.payload, aad(env.version, env.label))
	if err != nil {
		if errors.Is(err, ErrAuthentication) {
			return "", fmt.Errorf("%w for encryption label %q", ErrAuthentication, env.label)
		}
		return "", err
	}
	return plaintext, nil
}

// Label returns the label carried by ciphertext without decrypting it.
func Label(ciphertext string) (string, error) {
	env, err := parse(ciphertext)
	if err != nil {
		return "", err
	}
	return env.label, nil
}

// unknownLabel names a missing password and the configured labels, which are
// already visible in every ciphertext.
func unknownLabel(label string, passwords map[string]string) error {
	if len(passwords) == 0 {
		return fmt.Errorf("%w %q", ErrUnknownLabel, label)
	}
	return fmt.Errorf("%w %q; configured labels: %s",
		ErrUnknownLabel, label, strings.Join(slices.Sorted(maps.Keys(passwords)), ", "))
}

// parse splits and validates the envelope of a ciphertext without deriving a
// key or checking the payload length.
func parse(ciphertext string) (envelope, error) {
	s := ciphertext
	if !strings.HasPrefix(s, formatPrefix) || !strings.HasSuffix(s, formatSuffix) {
		return envelope{}, fmt.Errorf("%w: expected %s<version>:<encryption label>:<base64>%s",
			ErrMalformedCiphertext, formatPrefix, formatSuffix)
	}

	inner := s[len(formatPrefix) : len(s)-len(formatSuffix)]
	parts := strings.SplitN(inner, ":", 3)
	if len(parts) != 3 {
		return envelope{}, fmt.Errorf("%w: expected <version>:<encryption label>:<base64> in %q",
			ErrMalformedCiphertext, inner)
	}
	version, label, encoded := parts[0], parts[1], parts[2]

	// Checked before decoding: a version this build cannot read may use a
	// different payload layout, so its bytes must not be interpreted with any
	// layout we do know.
	if _, ok := versions[version]; !ok {
		return envelope{}, fmt.Errorf("%w: %q (supported: %s)",
			ErrUnsupportedVersion, version,
			strings.Join(slices.Sorted(maps.Keys(versions)), ", "))
	}
	if !validLabel(label) {
		return envelope{}, fmt.Errorf("%w: %q", ErrInvalidLabel, label)
	}

	payload, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return envelope{}, fmt.Errorf("%w: base64: %w", ErrMalformedCiphertext, err)
	}

	return envelope{version: version, label: label, payload: payload}, nil
}

// aad binds the version and label to the ciphertext, so neither can be
// altered without detection.
func aad(version, label string) []byte {
	return []byte(formatPrefix + version + ":" + label + formatSuffix)
}

// validLabel reports whether label is non-empty, printable, and contains
// none of the delimiters used by the ciphertext format.
func validLabel(label string) bool {
	if label == "" || strings.ContainsAny(label, "[]:") {
		return false
	}
	for _, r := range label {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}
