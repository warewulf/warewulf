package util_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/warewulf/warewulf/internal/pkg/testenv"
	"github.com/warewulf/warewulf/internal/pkg/util"
)

func Test_FindFiles(t *testing.T) {
	tests := map[string]struct {
		createFiles []string
		findFiles   []string
	}{
		"no files": {
			createFiles: []string{},
			findFiles:   nil,
		},
		"single file": {
			createFiles: []string{"testfile"},
			findFiles:   []string{"testfile"},
		},
		"nested file": {
			createFiles: []string{"testdir/testfile"},
			findFiles:   []string{"testdir/", "testdir/testfile"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			env.MkdirAll("/test")
			for _, file_ := range tt.createFiles {
				env.CreateFile(filepath.Join("/test", file_))
			}

			files := util.FindFiles(env.GetPath("/test"))
			assert.Equal(t, tt.findFiles, files)
		})
	}
}

func Test_FindFilterFiles(t *testing.T) {
	tests := map[string]struct {
		createFiles []string
		createLinks []string
		include     []string
		exclude     []string
		findFiles   []string
	}{
		"no files": {
			createFiles: []string{},
			include:     []string{"*"},
			findFiles:   nil,
		},
		"single file": {
			createFiles: []string{"testfile"},
			include:     []string{"*"},
			findFiles:   []string{"testfile"},
		},
		"nested file": {
			createFiles: []string{"testdir/testfile"},
			include:     []string{"*"},
			findFiles:   []string{"testdir", "testdir/testfile"},
		},
		"multiple files": {
			createFiles: []string{"test1/testfile", "test2/testfile"},
			include:     []string{"*"},
			findFiles:   []string{"test1", "test1/testfile", "test2", "test2/testfile"},
		},
		"excluded files": {
			createFiles: []string{"test1/test1", "test1/test2", "test2/test1", "test2/test2"},
			include:     []string{"*"},
			exclude:     []string{"test1/*2", "test2"},
			findFiles:   []string{"test1", "test1/test1"},
		},
		"excluded files and symlinks at the top level": {
			createFiles: []string{"test1", "test2", "test3/test1"},
			createLinks: []string{"link1", "link2"},
			include:     []string{"*"},
			exclude:     []string{"/test1", "/link1"},
			findFiles:   []string{"link2", "test2", "test3", "test3/test1"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			env := testenv.New(t)
			defer env.RemoveAll()
			env.MkdirAll("/test")
			for _, file_ := range tt.createFiles {
				env.CreateFile(filepath.Join("/test", file_))
			}
			for _, link := range tt.createLinks {
				env.Symlink("test3", filepath.Join("/test", link))
			}

			files, err := util.FindFilterFiles(env.GetPath("/test"), tt.include, tt.exclude, true)
			assert.NoError(t, err)
			assert.Equal(t, tt.findFiles, files)
		})
	}
}
