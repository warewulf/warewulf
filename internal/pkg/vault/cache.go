// Key derivation is expensive, so derived AEADs are cached per process. A
// cached AEAD is safe to share between goroutines as long as nonces are not
// reused, which the format guarantees.

package vault

import (
	"crypto/cipher"
	"crypto/sha256"
	"sync"
)

// maxCachedKeys bounds the cache. The working set is one entry per distinct
// ciphertext being rendered.
const maxCachedKeys = 256

// keyCache memoizes derived AEADs so a ciphertext shared by many nodes is
// derived once per process. A per-node ciphertext still pays one derivation.
type keyCache struct {
	mu      sync.Mutex
	entries map[keyCacheKey]cipher.AEAD
}

// keyCacheKey identifies a derived key. version stands in for the KDF
// parameters, and passwordHash avoids holding the password in the map.
type keyCacheKey struct {
	version      string
	salt         string
	passwordHash [sha256.Size]byte
}

func newKeyCache() *keyCache {
	return &keyCache{entries: make(map[keyCacheKey]cipher.AEAD)}
}

func (c *keyCache) get(key keyCacheKey) (cipher.AEAD, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	aead, ok := c.entries[key]
	return aead, ok
}

func (c *keyCache) put(key keyCacheKey, aead cipher.AEAD) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= maxCachedKeys {
		// Drop everything rather than track recency: the working set is tiny
		// and refilling it costs one derivation per distinct ciphertext.
		clear(c.entries)
	}
	c.entries[key] = aead
}

// reset empties the cache. Tests use it to force a cold derivation.
func (c *keyCache) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
}

// derivedKeys is process-wide: buildTemplateFuncMap runs once per rendered
// template, so a closure-local cache would not carry across nodes.
var derivedKeys = newKeyCache()
