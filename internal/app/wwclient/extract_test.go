package wwclient

import (
	"bytes"
	"compress/gzip"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/cavaliergopher/cpio"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// member is one entry of a test archive.
type member struct {
	name     string
	mode     cpio.FileMode
	body     string
	linkname string
	links    int
	inode    int64
}

func dirMember(name string, perm cpio.FileMode) member {
	return member{name: name, mode: cpio.TypeDir | perm}
}

func fileMember(name string, perm cpio.FileMode, body string) member {
	return member{name: name, mode: cpio.TypeReg | perm, body: body}
}

func symlinkMember(name, target string) member {
	return member{name: name, mode: cpio.TypeSymlink | 0o777, linkname: target}
}

var testMtime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// archive returns a gzip-compressed newc cpio archive of members.
func archive(t *testing.T, members ...member) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	w := cpio.NewWriter(gz)
	for i, m := range members {
		hdr := &cpio.Header{
			Name:    m.name,
			Mode:    m.mode,
			Uid:     os.Getuid(),
			Guid:    os.Getgid(),
			ModTime: testMtime,
			Links:   max(m.links, 1),
			Inode:   m.inode,
		}
		if hdr.Inode == 0 {
			hdr.Inode = int64(1000 + i)
		}
		body := m.body
		if m.mode&cpio.ModeType == cpio.TypeSymlink {
			body = m.linkname
		}
		hdr.Size = int64(len(body))
		require.NoError(t, w.WriteHeader(hdr))
		_, err := w.Write([]byte(body))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

// assertEmptyDir asserts that dir has no entries.
func assertEmptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries, "nothing may be written to %s", dir)
}

func TestExtractOverlay(t *testing.T) {
	dir := t.TempDir()
	data := archive(t,
		dirMember(".", 0o755),
		dirMember("etc", 0o750),
		fileMember("etc/config", 0o640, "config"),
		fileMember("./etc/dotted", 0o644, "dotted"),
		symlinkMember("etc/link", "config"),
		symlinkMember("etc/absolute", "/etc/hostname"),
		fileMember("usr/bin/tool", 0o4755, "tool"),
		// GNU cpio stores a hard-link set's data with its last member.
		member{name: "etc/hard1", mode: cpio.TypeReg | 0o644, links: 2, inode: 7},
		member{name: "etc/hard2", mode: cpio.TypeReg | 0o644, links: 2, inode: 7, body: "shared"},
		member{name: "dev/null", mode: cpio.TypeChar | 0o666},
		fileMember("etc/config", 0o600, "replaced"),
		dirMember("readonly", 0o555),
		fileMember("readonly/file", 0o444, "in read-only dir"),
	)
	require.NoError(t, extractOverlay(bytes.NewReader(data), dir))

	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		return string(b)
	}
	mode := func(name string) os.FileMode {
		info, err := os.Lstat(filepath.Join(dir, name))
		require.NoError(t, err)
		return info.Mode()
	}

	assert.Equal(t, "replaced", read("etc/config"))
	assert.Equal(t, os.FileMode(0o600), mode("etc/config"))
	assert.Equal(t, "dotted", read("etc/dotted"))
	assert.Equal(t, os.ModeDir|0o750, mode("etc"))
	assert.Equal(t, os.ModeSetuid|0o755, mode("usr/bin/tool"))
	assert.Equal(t, "in read-only dir", read("readonly/file"))
	assert.Equal(t, os.ModeDir|0o555, mode("readonly"))

	link, err := os.Readlink(filepath.Join(dir, "etc/link"))
	require.NoError(t, err)
	assert.Equal(t, "config", link)
	link, err = os.Readlink(filepath.Join(dir, "etc/absolute"))
	require.NoError(t, err)
	assert.Equal(t, "/etc/hostname", link, "symlinks are created as given, not followed")

	assert.Equal(t, "shared", read("etc/hard1"))
	assert.Equal(t, "shared", read("etc/hard2"))
	h1, err := os.Stat(filepath.Join(dir, "etc/hard1"))
	require.NoError(t, err)
	h2, err := os.Stat(filepath.Join(dir, "etc/hard2"))
	require.NoError(t, err)
	assert.True(t, os.SameFile(h1, h2), "hard links share an inode")

	info, err := os.Stat(filepath.Join(dir, "etc/config"))
	require.NoError(t, err)
	assert.True(t, testMtime.Equal(info.ModTime()))
	info, err = os.Stat(filepath.Join(dir, "etc"))
	require.NoError(t, err)
	assert.True(t, testMtime.Equal(info.ModTime()), "directory mtime is set after its contents")

	_, err = os.Lstat(filepath.Join(dir, "dev/null"))
	assert.ErrorIs(t, err, os.ErrNotExist, "device nodes are skipped")

	// Let t.TempDir clean up the read-only directory.
	require.NoError(t, os.Chmod(filepath.Join(dir, "readonly"), 0o755))
}

func TestExtractOverlayConfined(t *testing.T) {
	// Each case gets its own parent directory holding the extraction target
	// and a sibling "outside" directory, so a relative "../outside" escape
	// would land in it.
	tests := map[string]func(outside string) []member{
		"absolute member": func(outside string) []member {
			return []member{fileMember(filepath.Join(outside, "evil"), 0o644, "evil")}
		},
		"parent member": func(string) []member {
			return []member{fileMember("../evil", 0o644, "evil")}
		},
		"nested parent member": func(string) []member {
			return []member{dirMember("etc", 0o755), fileMember("etc/../../evil", 0o644, "evil")}
		},
		"write through absolute symlink": func(outside string) []member {
			return []member{symlinkMember("escape", outside), fileMember("escape/evil", 0o644, "evil")}
		},
		"write through relative symlink": func(string) []member {
			return []member{symlinkMember("escape", "../outside"), fileMember("escape/evil", 0o644, "evil")}
		},
		"directory through symlink": func(outside string) []member {
			return []member{symlinkMember("escape", outside), dirMember("escape/sub", 0o755)}
		},
		"hard link through symlink": func(outside string) []member {
			return []member{
				symlinkMember("escape", outside),
				member{name: "file", mode: cpio.TypeReg | 0o644, links: 2, inode: 9},
				member{name: "escape/evil", mode: cpio.TypeReg | 0o644, links: 2, inode: 9, body: "evil"},
			}
		},
		"file replaces directory": func(string) []member {
			return []member{
				dirMember("etc", 0o755),
				fileMember("etc/file", 0o644, "file"),
				fileMember("etc", 0o644, "not a directory"),
			}
		},
	}
	for name, members := range tests {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			outside := filepath.Join(parent, "outside")
			dir := filepath.Join(parent, "target")
			require.NoError(t, os.Mkdir(outside, 0o755))
			require.NoError(t, os.Mkdir(dir, 0o755))

			err := extractOverlay(bytes.NewReader(archive(t, members(outside)...)), dir)
			assert.Error(t, err)
			assertEmptyDir(t, outside)
			_, err = os.Lstat(filepath.Join(parent, "evil"))
			assert.ErrorIs(t, err, os.ErrNotExist)
		})
	}
}

func TestExtractOverlayInvalid(t *testing.T) {
	assert.Error(t, extractOverlay(bytes.NewReader([]byte("not gzip")), t.TempDir()))

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, err := gz.Write([]byte("not cpio"))
	require.NoError(t, err)
	require.NoError(t, gz.Close())
	assert.Error(t, extractOverlay(&buf, t.TempDir()))
}

func TestMemberName(t *testing.T) {
	for in, want := range map[string]string{
		".":            ".",
		"./":           ".",
		"etc":          "etc",
		"./etc/hosts":  "etc/hosts",
		"etc//hosts":   "etc/hosts",
		"etc/./hosts":  "etc/hosts",
		"etc/a/../b":   "etc/b",
		"etc/hosts/..": "etc",
	} {
		got, err := memberName(in)
		assert.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	for _, in := range []string{"/etc/hosts", "..", "../etc", "etc/../../x"} {
		_, err := memberName(in)
		assert.Error(t, err, in)
	}
}

// runtimeServer serves overlay as the runtime overlay.
func runtimeServer(t *testing.T, overlay []byte) updateOptions {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /runtime/{wwid}", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(overlay)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	savedClient := webclient
	webclient = srv.Client()
	t.Cleanup(func() { webclient = savedClient })

	host, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	require.NoError(t, err)
	p, err := strconv.Atoi(port)
	require.NoError(t, err)
	return updateOptions{scheme: "http", ipaddr: host, port: p, wwid: testWWID, localUUID: uuid.New()}
}

func TestUpdateSystemConfined(t *testing.T) {
	outside := t.TempDir()
	target := t.TempDir()

	// A malicious overlay is not applied at all.
	options := runtimeServer(t, archive(t,
		fileMember("etc/good", 0o644, "good"),
		fileMember(filepath.Join(outside, "evil"), 0o644, "evil"),
	))
	options.target = target
	require.NoError(t, updateSystem(options))
	assertEmptyDir(t, outside)
	assertEmptyDir(t, target)

	// A symlink applied by one overlay cannot redirect the next one in test
	// mode, because the test target is emptied before each apply.
	options = runtimeServer(t, archive(t, symlinkMember("etc", outside)))
	options.target = target
	require.NoError(t, updateSystem(options))
	link, err := os.Readlink(filepath.Join(target, "etc"))
	require.NoError(t, err)
	assert.Equal(t, outside, link)

	options = runtimeServer(t, archive(t, dirMember("etc", 0o755), fileMember("etc/evil", 0o644, "evil")))
	options.target = target
	require.NoError(t, updateSystem(options))
	assertEmptyDir(t, outside)
	b, err := os.ReadFile(filepath.Join(target, "etc/evil"))
	require.NoError(t, err)
	assert.Equal(t, "evil", string(b), "the second overlay is applied inside the target")
}
