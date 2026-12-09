package wwinit

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// run-wwinit.d must stop at the first failing script and report the failure,
// as wwinit stops the boot when it does.
func Test_runWwinitD(t *testing.T) {
	tests := []struct {
		name    string
		scripts map[string]string
		wantErr bool
		wantRan bool
	}{
		{
			name: "failing script stops the run",
			scripts: map[string]string{
				"10-fail.sh":   "exit 1\n",
				"20-marker.sh": "touch \"${PREFIX}/ran\"\n",
			},
			wantErr: true,
			wantRan: false,
		},
		{
			name: "all scripts succeed",
			scripts: map[string]string{
				"10-ok.sh":     "exit 0\n",
				"20-marker.sh": "touch \"${PREFIX}/ran\"\n",
			},
			wantErr: false,
			wantRan: true,
		},
		{
			name:    "no wwinit.d directory",
			scripts: nil,
			wantErr: false,
			wantRan: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prefix := t.TempDir()
			if tt.scripts != nil {
				scriptdir := filepath.Join(prefix, "warewulf", "wwinit.d")
				require.NoError(t, os.MkdirAll(scriptdir, 0o755))
				for name, body := range tt.scripts {
					require.NoError(t, os.WriteFile(filepath.Join(scriptdir, name), []byte(body), 0o644))
				}
			}

			cmd := exec.Command("sh", "../rootfs/warewulf/run-wwinit.d")
			cmd.Env = append(os.Environ(), "PREFIX="+prefix)
			err := cmd.Run()
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			_, statErr := os.Stat(filepath.Join(prefix, "ran"))
			assert.Equal(t, tt.wantRan, statErr == nil)
		})
	}
}
