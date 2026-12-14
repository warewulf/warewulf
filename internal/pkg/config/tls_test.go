package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTLSEnabledDefault(t *testing.T) {
	yes, no := true, false
	assert.True(t, WarewulfConf{}.TLSEnabled(), "TLS is enabled when warewulf:tls is unset")
	assert.True(t, WarewulfConf{TLSEnabledP: &yes}.TLSEnabled())
	assert.False(t, WarewulfConf{TLSEnabledP: &no}.TLSEnabled())
	assert.False(t, APIConf{}.TLSEnabled(), "api:tls keeps its default of false")
}
