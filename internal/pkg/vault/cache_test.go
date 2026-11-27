package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// testAEAD returns a cheap AEAD so cache tests do not pay for a derivation.
// The parameter is testing.TB so benchmarks can use it too.
func testAEAD(tb testing.TB) cipher.AEAD {
	tb.Helper()

	block, err := aes.NewCipher(make([]byte, v1KeySize))
	require.NoError(tb, err)

	aead, err := cipher.NewGCM(block)
	require.NoError(tb, err)
	return aead
}

func testCacheKey(version, password, salt string) keyCacheKey {
	return keyCacheKey{
		version:      version,
		salt:         salt,
		passwordHash: sha256.Sum256([]byte(password)),
	}
}

func TestKeyCacheHit(t *testing.T) {
	cache := newKeyCache()
	aead := testAEAD(t)
	key := testCacheKey(versionV1, "password", "salt")

	cache.put(key, aead)
	got, ok := cache.get(key)
	require.True(t, ok)
	require.Same(t, aead, got, "cached AEAD was replaced")
}

func TestKeyCacheMisses(t *testing.T) {
	cache := newKeyCache()
	cache.put(testCacheKey(versionV1, "password", "salt"), testAEAD(t))

	tests := map[string]keyCacheKey{
		"different salt":     testCacheKey(versionV1, "password", "other salt"),
		"different password": testCacheKey(versionV1, "other password", "salt"),
		"different version":  testCacheKey("v2", "password", "salt"),
	}

	for name, key := range tests {
		t.Run(name, func(t *testing.T) {
			_, ok := cache.get(key)
			require.False(t, ok, "unexpected cache hit")
		})
	}
}

func TestKeyCacheEvictsWhenFull(t *testing.T) {
	cache := newKeyCache()
	aead := testAEAD(t)

	first := testCacheKey(versionV1, "password", "salt-0")
	cache.put(first, aead)
	for i := 1; i < maxCachedKeys; i++ {
		cache.put(testCacheKey(versionV1, "password", fmt.Sprintf("salt-%d", i)), aead)
	}

	_, ok := cache.get(first)
	require.True(t, ok, "entry evicted before the cache was full")

	extra := testCacheKey(versionV1, "password", "salt-extra")
	cache.put(extra, aead)

	_, ok = cache.get(first)
	require.False(t, ok, "oldest entry survived eviction")
	_, ok = cache.get(extra)
	require.True(t, ok, "new entry missing after eviction")
	require.Len(t, cache.entries, 1)
}

func TestKeyCacheReset(t *testing.T) {
	cache := newKeyCache()
	key := testCacheKey(versionV1, "password", "salt")
	cache.put(key, testAEAD(t))

	cache.reset()

	_, ok := cache.get(key)
	require.False(t, ok, "reset left an entry behind")
}

// TestKeyCacheConcurrent is meaningful only under -race, which is why the vault
// package should be tested with it: the cache is process-wide.
func TestKeyCacheConcurrent(t *testing.T) {
	cache := newKeyCache()
	aead := testAEAD(t)

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			key := testCacheKey(versionV1, "password", fmt.Sprintf("salt-%d", i%2))
			for range 100 {
				cache.put(key, aead)
				cache.get(key)
			}
		}()
	}
	wg.Wait()
}

// TestDecryptPopulatesCache checks that Decrypt stores its key in the
// process-wide cache.
func TestDecryptPopulatesCache(t *testing.T) {
	derivedKeys.reset()
	t.Cleanup(derivedKeys.reset)

	const password = "correct horse battery staple"
	passwords := map[string]string{"production": password}

	ciphertext, err := Encrypt("production", "s3cret", passwords)
	require.NoError(t, err)

	env, err := parse(ciphertext)
	require.NoError(t, err)

	key := testCacheKey(env.version, password, string(env.payload[:v1SaltSize]))

	derivedKeys.reset()
	_, ok := derivedKeys.get(key)
	require.False(t, ok, "cache warm before Decrypt")

	plaintext, err := Decrypt(ciphertext, passwords)
	require.NoError(t, err)
	require.Equal(t, "s3cret", plaintext)

	_, ok = derivedKeys.get(key)
	require.True(t, ok, "Decrypt did not cache the derived key")
}

// BenchmarkKeyCacheReset measures only the clear; the refill stays outside the
// timed region.
func BenchmarkKeyCacheReset(b *testing.B) {
	cache := newKeyCache()
	aead := testAEAD(b)
	key := testCacheKey(versionV1, "password", "salt")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		cache.put(key, aead)
		b.StartTimer()

		cache.reset()
	}
}
