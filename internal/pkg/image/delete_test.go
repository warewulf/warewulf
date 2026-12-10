package image

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
)

func TestDeleteImageRemoveErrors(t *testing.T) {
	for _, tt := range []struct {
		name     string
		readOnly bool
		suffix   string
		cause    error
	}{
		{name: "missing compressed image", suffix: ".gz", cause: fs.ErrNotExist},
		{name: "both removals denied", readOnly: true, cause: fs.ErrPermission},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.readOnly && os.Geteuid() == 0 {
				t.Skip("root bypasses directory permissions")
			}
			env := testenv.New(t)
			defer env.RemoveAll()
			dir := filepath.Join(testenv.WWProvisiondir, "images")
			img := filepath.Join(dir, "test.img")
			env.CreateFile(img)
			if tt.readOnly {
				env.CreateFile(img + ".gz")
				env.Chmod(dir, 0o555)
				defer env.Chmod(dir, 0o755)
			}

			err := DeleteImage("test")

			if !tt.readOnly {
				assert.NoFileExists(t, env.GetPath(img))
			}
			assert.ErrorIs(t, err, tt.cause)
			var pathErr *fs.PathError
			require.ErrorAs(t, err, &pathErr)
			wantPath := env.GetPath(img + tt.suffix)
			assert.Equal(t, wantPath, pathErr.Path)
			assert.Equal(t, "remove", pathErr.Op)
			assert.EqualError(t, err, fmt.Sprintf("problem deleting %s for image test: %s", wantPath, pathErr))
		})
	}
}
