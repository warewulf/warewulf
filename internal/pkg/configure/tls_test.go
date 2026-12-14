package configure

import (
	"bytes"
	"os"
	"path"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

func TestTLSDisabledWarns(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	conf := warewulfconf.Get()
	no := false
	conf.Warewulf.TLSEnabledP = &no

	logs := new(bytes.Buffer)
	wwlog.SetLogWriter(logs)
	defer wwlog.SetLogWriter(os.Stdout)

	created, err := TLS(false)
	require.NoError(t, err)
	assert.False(t, created)
	assert.Contains(t, logs.String(), warewulfconf.TLSDisabledWarning)
	assert.False(t, util.IsFile(path.Join(conf.Paths.Sysconfdir, "warewulf", "tls", "warewulf.key")))
}

func TestTLSCreatesKeysByDefault(t *testing.T) {
	env := testenv.New(t)
	defer env.RemoveAll()
	conf := warewulfconf.Get()
	conf.Warewulf.TLSEnabledP = nil

	logs := new(bytes.Buffer)
	wwlog.SetLogWriter(logs)
	defer wwlog.SetLogWriter(os.Stdout)

	created, err := TLS(false)
	require.NoError(t, err)
	assert.True(t, created, "keys are created when warewulf:tls is unset")
	keystore := path.Join(conf.Paths.Sysconfdir, "warewulf", "tls")
	assert.True(t, util.IsFile(path.Join(keystore, "warewulf.key")))
	assert.True(t, util.IsFile(path.Join(keystore, "warewulf.crt")))
	assert.NotContains(t, logs.String(), warewulfconf.TLSDisabledWarning)

	created, err = TLS(false)
	require.NoError(t, err)
	assert.False(t, created, "existing keys are kept")
}

func TestTLSKeepsALoneKeyOrCertificate(t *testing.T) {
	for _, existing := range []string{"warewulf.key", "warewulf.crt"} {
		t.Run(existing, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			conf := warewulfconf.Get()
			conf.Warewulf.TLSEnabledP = nil

			keystore := path.Join(conf.Paths.Sysconfdir, "warewulf", "tls")
			require.NoError(t, os.MkdirAll(keystore, 0755))
			existingPath := path.Join(keystore, existing)
			content := []byte("administrator-managed " + existing + "\n")
			require.NoError(t, os.WriteFile(existingPath, content, 0600))
			missing := "warewulf.crt"
			if existing == "warewulf.crt" {
				missing = "warewulf.key"
			}
			missingPath := path.Join(keystore, missing)

			created, err := TLS(false)
			require.Error(t, err, "TLS must not generate keys when only %s exists", existing)
			assert.Contains(t, err.Error(), missingPath, "the error names the missing file")
			assert.False(t, created)
			got, readErr := os.ReadFile(existingPath)
			require.NoError(t, readErr)
			assert.Equal(t, content, got, "the existing %s is unchanged", existing)
			assert.False(t, util.IsFile(missingPath), "the missing %s is not created", missing)

			created, err = TLS(true)
			require.NoError(t, err, "forced regeneration still replaces both files")
			assert.True(t, created)
			assert.True(t, util.IsFile(missingPath))
			got, readErr = os.ReadFile(existingPath)
			require.NoError(t, readErr)
			assert.NotEqual(t, content, got)
		})
	}
}
