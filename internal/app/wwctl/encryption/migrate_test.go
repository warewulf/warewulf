package encryption

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/wwenc"
)

const testPassword = "test password"

func writePasswords(t *testing.T, passwords map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "passwords.json")
	data, err := json.Marshal(passwords)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
	return path
}

func readRegistry(t *testing.T, path string) node.NodesYaml {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	registry, err := node.Parse(data)
	require.NoError(t, err)
	return registry
}

func decryptProduction(t *testing.T, ciphertext string) string {
	t.Helper()
	plaintext, err := wwenc.Decrypt(ciphertext, map[string]string{"production": testPassword})
	require.NoError(t, err)
	return plaintext
}

func TestMigrateNodesEncryptsSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nodes.conf")
	require.NoError(t, os.WriteFile(path, []byte(`
nodeprofiles: {}
nodes:
  n1:
    tags:
      db_password: plain-tag
    ipmi:
      username: admin
      password: plain-ipmi
      tags:
        rack: plain-ipmi-tag
    network devices:
      default:
        tags:
          vlan: plain-net-tag
    resources:
      secret: plain-resource
      fstab:
        - file: /home
`), 0o644))

	err := MigrateNodes(MigrateOptions{
		InputPath:    path,
		OutputPath:   path,
		PasswordFile: writePasswords(t, map[string]string{"production": testPassword}),
		FieldWithLabel: []string{
			"Tags[db_password]:production",
			"Ipmi.Password:production",
			"Ipmi.Tags[rack]:production",
			"NetDevs[default].Tags[vlan]:production",
			"Resources[secret]:production",
		},
		ErrOut: io.Discard,
	})
	require.NoError(t, err)

	registry := readRegistry(t, path)
	n := registry.Nodes["n1"]
	require.NotNil(t, n)

	assert.Equal(t, "plain-tag", decryptProduction(t, n.Tags["db_password"]))
	assert.Equal(t, "plain-ipmi", decryptProduction(t, n.Ipmi.Password))
	assert.Equal(t, "plain-ipmi-tag", decryptProduction(t, n.Ipmi.Tags["rack"]))
	assert.Equal(t, "plain-net-tag", decryptProduction(t, n.NetDevs["default"].Tags["vlan"]))

	resource, ok := n.Resources["secret"].(string)
	require.True(t, ok)
	assert.Equal(t, "plain-resource", decryptProduction(t, resource))

	// A resource that is not selected is left alone, including its structure.
	require.Contains(t, n.Resources, "fstab")
	_, structured := n.Resources["fstab"].(string)
	assert.False(t, structured)
}

func TestMigrateNodesLeavesProfileValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nodes.conf")
	original := []byte(`
nodeprofiles:
  p1:
    tags:
      db_password: plain
nodes:
  n1:
    profiles:
      - p1
`)
	require.NoError(t, os.WriteFile(path, original, 0o644))

	err := MigrateNodes(MigrateOptions{
		InputPath:      path,
		OutputPath:     path,
		PasswordFile:   writePasswords(t, map[string]string{"production": testPassword}),
		FieldWithLabel: []string{"Tags[db_password]:production"},
		ErrOut:         io.Discard,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "wwctl profile encrypt")

	current, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, original, current)
	_, statErr := os.Stat(path + "-old")
	assert.True(t, errors.Is(statErr, os.ErrNotExist))
}

func TestMigrateProfilesEncryptsProfileValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nodes.conf")
	require.NoError(t, os.WriteFile(path, []byte(`
nodeprofiles:
  p1:
    tags:
      db_password: plain
nodes:
  n1:
    profiles:
      - p1
`), 0o644))

	err := MigrateProfiles(MigrateOptions{
		InputPath:      path,
		OutputPath:     path,
		PasswordFile:   writePasswords(t, map[string]string{"production": testPassword}),
		FieldWithLabel: []string{"Tags[db_password]:production"},
		ErrOut:         io.Discard,
	})
	require.NoError(t, err)

	registry := readRegistry(t, path)
	p := registry.NodeProfiles["p1"]
	require.NotNil(t, p)
	assert.Equal(t, "plain", decryptProduction(t, p.Tags["db_password"]))
	assert.Empty(t, registry.Nodes["n1"].Tags)
}

func TestMigrateNodesKeepsFirstBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nodes.conf")
	original := []byte(`
nodeprofiles: {}
nodes:
  n1:
    tags:
      first: one
      second: two
`)
	require.NoError(t, os.WriteFile(path, original, 0o644))

	opts := MigrateOptions{
		InputPath:    path,
		OutputPath:   path,
		PasswordFile: writePasswords(t, map[string]string{"production": testPassword}),
		ErrOut:       io.Discard,
	}

	opts.FieldWithLabel = []string{"Tags[first]:production"}
	require.NoError(t, MigrateNodes(opts))

	backup, err := os.ReadFile(path + "-old")
	require.NoError(t, err)
	assert.Equal(t, original, backup)
	info, err := os.Stat(path + "-old")
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	opts.FieldWithLabel = []string{"Tags[second]:production"}
	require.NoError(t, MigrateNodes(opts))

	backup, err = os.ReadFile(path + "-old")
	require.NoError(t, err)
	assert.Equal(t, original, backup)

	registry := readRegistry(t, path)
	assert.Equal(t, "one", decryptProduction(t, registry.Nodes["n1"].Tags["first"]))
	assert.Equal(t, "two", decryptProduction(t, registry.Nodes["n1"].Tags["second"]))

	// An already encrypted value is skipped and the file is not rewritten.
	opts.FieldWithLabel = []string{"Tags[first]:production"}
	require.NoError(t, MigrateNodes(opts))
	backup, err = os.ReadFile(path + "-old")
	require.NoError(t, err)
	assert.Equal(t, original, backup)
}

func TestMigrateNodesRejectsStructuredResource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nodes.conf")
	original := []byte(`
nodeprofiles: {}
nodes:
  n1:
    resources:
      fstab:
        - file: /home
`)
	require.NoError(t, os.WriteFile(path, original, 0o644))

	err := MigrateNodes(MigrateOptions{
		InputPath:      path,
		OutputPath:     path,
		PasswordFile:   writePasswords(t, map[string]string{"production": testPassword}),
		FieldWithLabel: []string{"Resources[fstab]:production"},
		ErrOut:         io.Discard,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a string")
	assert.Contains(t, err.Error(), "wwctl node edit")

	current, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, original, current)
	_, statErr := os.Stat(path + "-old")
	assert.True(t, errors.Is(statErr, os.ErrNotExist))
}

func TestMigrateNodesRejectsInvalidCiphertext(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr error
	}{
		{name: "malformed", value: "WWENC[broken]", wantErr: wwenc.ErrMalformedCiphertext},
		{name: "truncated envelope", value: "WWENC[v1:production:AAAA", wantErr: wwenc.ErrMalformedCiphertext},
		{name: "truncated payload", value: "WWENC[v1:production:AAAA]", wantErr: wwenc.ErrTruncatedCiphertext},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "nodes.conf")
			original := []byte(`
nodeprofiles: {}
nodes:
  n1:
    tags:
      secret: '` + tt.value + `'
`)
			require.NoError(t, os.WriteFile(path, original, 0o644))

			err := MigrateNodes(MigrateOptions{
				InputPath:      path,
				OutputPath:     path,
				PasswordFile:   writePasswords(t, map[string]string{"production": testPassword}),
				FieldWithLabel: []string{"Tags[secret]:production"},
				ErrOut:         io.Discard,
			})
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Contains(t, err.Error(), "Tags[secret]")

			current, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			assert.Equal(t, original, current)
			_, statErr := os.Stat(path + "-old")
			assert.True(t, errors.Is(statErr, os.ErrNotExist))
		})
	}
}

func TestMigrateNodesRejectsStandardOutput(t *testing.T) {
	err := MigrateNodes(MigrateOptions{
		InputPath:      filepath.Join(t.TempDir(), "nodes.conf"),
		OutputPath:     "-",
		FieldWithLabel: []string{"Tags[secret]:production"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--output-path")
}

func TestParseFieldSelectors(t *testing.T) {
	selectors, labels, err := parseFieldSelectors([]string{
		"Tags[first]:production",
		"Tags[second]:production",
	})
	require.NoError(t, err)
	assert.Len(t, selectors, 2)
	assert.Equal(t, []string{"production"}, labels)

	_, _, err = parseFieldSelectors([]string{
		"Tags[first]:production",
		"Tags[first]:staging",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "selected more than once")
}

func TestParseFieldSelector(t *testing.T) {
	tests := []struct {
		name  string
		arg   string
		kind  fieldKind
		key1  string
		key2  string
		label string
	}{
		{name: "tag", arg: "Tags[db_password]:production", kind: fieldTag, key1: "db_password", label: "production"},
		{name: "ipmi tag", arg: "Ipmi.Tags[rack]:production", kind: fieldIpmiTag, key1: "rack", label: "production"},
		{name: "netdev tag", arg: "NetDevs[default].Tags[vlan]:production", kind: fieldNetdevTag, key1: "default", key2: "vlan", label: "production"},
		{name: "ipmi password", arg: "Ipmi.Password:production", kind: fieldIpmiPassword, label: "production"},
		{name: "resource", arg: "Resources[secret]:production", kind: fieldResource, key1: "secret", label: "production"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selector, err := parseFieldSelector(tt.arg)
			require.NoError(t, err)
			assert.Equal(t, tt.kind, selector.kind)
			assert.Equal(t, tt.key1, selector.key1)
			assert.Equal(t, tt.key2, selector.key2)
			assert.Equal(t, tt.label, selector.label)
		})
	}

	for _, arg := range []string{
		"Tags[db_password]",
		"Tags[db_password]:",
		":production",
		"Comment:production",
		"Tags[]:production",
		"Tags[db_password]:pro:duction",
	} {
		t.Run("invalid "+arg, func(t *testing.T) {
			_, err := parseFieldSelector(arg)
			assert.Error(t, err)
		})
	}
}
