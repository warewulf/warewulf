package vault

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Exercise the codec directly so its methods stay reachable for deadcode and
// the wire layout can be asserted without the envelope.

func TestV1Parameters(t *testing.T) {
	// Pinned literally: committed WWVAULT values were produced with these, so
	// a change here is a format change, not an implementation detail.
	assert.Equal(t, 16, v1SaltSize)
	assert.Equal(t, 12, v1NonceSize)
	assert.Equal(t, 32, v1KeySize)
	assert.Equal(t, 16, v1TagSize)
	assert.Equal(t, 600_000, v1Iterations)
}

func TestV1CodecLayout(t *testing.T) {
	codec := v1Codec{}
	additional := aad(versionV1, "production")

	const plaintext = "s3cret-v4lue"
	payload, err := codec.Encode("password", plaintext, additional)
	require.NoError(t, err)

	assert.Len(t, payload, v1SaltSize+v1NonceSize+len(plaintext)+v1TagSize)

	decoded, err := codec.Decode("password", payload, additional)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decoded)
}

func TestV1CodecTruncated(t *testing.T) {
	codec := v1Codec{}
	minimum := v1SaltSize + v1NonceSize + v1TagSize

	for _, size := range []int{0, 1, minimum - 1} {
		t.Run(fmt.Sprintf("%d bytes", size), func(t *testing.T) {
			_, err := codec.Decode("password", make([]byte, size), nil)
			assert.ErrorIs(t, err, ErrTruncatedCiphertext)
		})
	}
}

func TestV1CodecWrongAdditionalData(t *testing.T) {
	codec := v1Codec{}

	payload, err := codec.Encode("password", "s3cret", aad(versionV1, "production"))
	require.NoError(t, err)

	// Same key, different envelope: only the additional data differs, so this
	// isolates the AAD binding from the password.
	_, err = codec.Decode("password", payload, aad(versionV1, "staging"))
	assert.ErrorIs(t, err, ErrAuthentication)
}

func TestV1AEAD(t *testing.T) {
	aead, err := v1AEAD("password", make([]byte, v1SaltSize))
	require.NoError(t, err)

	assert.Equal(t, v1NonceSize, aead.NonceSize())
	assert.Equal(t, v1TagSize, aead.Overhead())
}
