package overlay

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An unexported map field is read-only through reflection, and writing it
// would panic. decryptValue must leave it alone.
func Test_decryptValue_skipsUnexportedMap(t *testing.T) {
	type holder struct {
		values map[string]string
	}
	h := holder{values: map[string]string{"k": "WWENC[v1:key:AAAA]"}}
	v := reflect.ValueOf(&h).Elem().Field(0)
	require.False(t, v.CanSet(), "the test needs a read-only map")

	called := false
	decrypt := func(string) (string, bool, error) {
		called = true
		return "plain", true, nil
	}

	decrypted, err := decryptValue(v, decrypt)
	require.NoError(t, err)
	assert.False(t, decrypted)
	assert.False(t, called, "an unwritable map must be skipped")
}
