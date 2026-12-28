package util

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"go.yaml.in/yaml/v4"
)

func TestEncodeYamlWithComments(t *testing.T) {
	type doc struct {
		Kept    map[string]string `yaml:"kept"`
		Renamed string            `yaml:"renamed,omitempty"`
	}
	src := `# top

kept:
  # a
  a: "1"
  # b
  b: "2" # line
# old name
old: x
`
	var parsed yaml.Node
	assert.NoError(t, yaml.Unmarshal([]byte(src), &parsed))

	out, dropped, err := EncodeYamlWithComments(doc{Kept: map[string]string{"a": "1", "c": "3"}, Renamed: "x"}, &parsed)
	assert.NoError(t, err)
	assert.Equal(t, `# top

kept:
  # a
  a: "1"
  c: "3"
renamed: x
`, string(out))
	assert.Equal(t, []string{"kept.b: # b", "kept.b: # line", "old: # old name"}, dropped)
}

func TestEncodeYamlWithCommentsNil(t *testing.T) {
	v := map[string][]string{"a": {"x", "y"}}
	want, err := EncodeYaml(v)
	assert.NoError(t, err)
	out, dropped, err := EncodeYamlWithComments(v, nil)
	assert.NoError(t, err)
	assert.Nil(t, dropped)
	assert.Equal(t, string(want), string(out))
}

func TestYamlPathChild(t *testing.T) {
	assert.Equal(t, "nodes", yamlPathChild("", "nodes"))
	assert.Equal(t, `nodes."n1.cluster"`, yamlPathChild("nodes", "n1.cluster"))
	assert.Equal(t, `nodes.""`, yamlPathChild("nodes", ""))
}

func TestEncodeYamlWithCommentsLists(t *testing.T) {
	type entry struct {
		Name string `yaml:"name"`
	}
	type doc struct {
		Overlays []string `yaml:"overlays"`
		Mounts   []entry  `yaml:"mounts"`
	}
	src := `overlays:
  - site # local customizations
  - hosts
  # retired
  - generic
mounts:
  # first mount
  - name: a
  - name: b # second mount
`
	var parsed yaml.Node
	assert.NoError(t, yaml.Unmarshal([]byte(src), &parsed))

	out, dropped, err := EncodeYamlWithComments(doc{
		Overlays: []string{"hosts", "ssh", "site"},
		Mounts:   []entry{{Name: "c"}, {Name: "d"}},
	}, &parsed)
	assert.NoError(t, err)
	assert.Equal(t, `overlays:
  - hosts
  - ssh
  - site # local customizations
mounts:
  # first mount
  - name: c
  - name: d # second mount
`, string(out))
	assert.Equal(t, []string{"overlays[2]: # retired"}, dropped)
}

func TestEncodeYamlWithCommentsListMappings(t *testing.T) {
	type export struct {
		Path    string `yaml:"path"`
		Options string `yaml:"options,omitempty"`
	}
	type doc struct {
		Exports []export `yaml:"exports"`
	}
	tests := map[string]struct {
		src     string
		v       doc
		want    string
		dropped []string
	}{
		"inserted entry": {
			src: "exports:\n  # scratch\n  - path: /scratch\n    options: rw\n",
			v:   doc{Exports: []export{{Path: "/home"}, {Path: "/scratch", Options: "rw"}}},
			want: `exports:
  - path: /home
  # scratch
  - path: /scratch
    options: rw
`,
		},
		"changed entry, same length": {
			src:  "exports:\n  # home\n  - path: /home\n",
			v:    doc{Exports: []export{{Path: "/export/home"}}},
			want: "exports:\n  # home\n  - path: /export/home\n",
		},
		"matched entry is not taken by position": {
			src:     "exports:\n  # scratch\n  - path: /scratch\n  # home\n  - path: /home\n",
			v:       doc{Exports: []export{{Path: "/home"}, {Path: "/opt"}}},
			want:    "exports:\n  # home\n  - path: /home\n  - path: /opt\n",
			dropped: []string{"exports[0]: # scratch"},
		},
		"changed entry, new length": {
			src:     "exports:\n  # home\n  - path: /home\n",
			v:       doc{Exports: []export{{Path: "/opt"}, {Path: "/export/home"}}},
			want:    "exports:\n  - path: /opt\n  - path: /export/home\n",
			dropped: []string{"exports[0]: # home"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var parsed yaml.Node
			assert.NoError(t, yaml.Unmarshal([]byte(tt.src), &parsed))
			out, dropped, err := EncodeYamlWithComments(tt.v, &parsed)
			assert.NoError(t, err)
			assert.Equal(t, tt.want, string(out))
			assert.Equal(t, tt.dropped, dropped)
		})
	}
}

func TestEncodeYamlWithCommentsEntryLineComment(t *testing.T) {
	tests := map[string]struct {
		src  string
		v    map[string]map[string]string
		want string
	}{
		"empty to block": {
			src:  "n1: {} # spare\n",
			v:    map[string]map[string]string{"n1": {"comment": "x"}},
			want: "n1: # spare\n  comment: x\n",
		},
		"block to empty": {
			src:  "n1: # spare\n  comment: x\n",
			v:    map[string]map[string]string{"n1": {}},
			want: "n1: {} # spare\n",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var parsed yaml.Node
			assert.NoError(t, yaml.Unmarshal([]byte(tt.src), &parsed))
			out, dropped, err := EncodeYamlWithComments(tt.v, &parsed)
			assert.NoError(t, err)
			assert.Empty(t, dropped)
			assert.Equal(t, tt.want, string(out))
		})
	}
}

func TestEncodeYamlWithCommentsHeader(t *testing.T) {
	type kept struct {
		Kept int `yaml:"kept"`
	}
	type ab struct {
		A int `yaml:"a"`
		B int `yaml:"b"`
	}
	tests := map[string]struct {
		src  string
		v    interface{}
		want string
	}{
		"first key removed": {
			src:  "# header\nold: 1\nkept: 2\n",
			v:    kept{Kept: 2},
			want: "# header\n\nkept: 2\n",
		},
		"keys reordered": {
			src:  "# header\nb: 1\na: 2\n",
			v:    ab{A: 2, B: 1},
			want: "# header\n\na: 2\nb: 1\n",
		},
		"same first key": {
			src:  "# about a\na: 1\nb: 2\n",
			v:    ab{A: 1, B: 2},
			want: "# about a\na: 1\nb: 2\n",
		},
		"existing top comment": {
			src:  "# top\n\n# header\nold: 1\nkept: 2\n",
			v:    kept{Kept: 2},
			want: "# top\n\n# header\n\nkept: 2\n",
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var parsed yaml.Node
			assert.NoError(t, yaml.Unmarshal([]byte(tt.src), &parsed))
			out, dropped, err := EncodeYamlWithComments(tt.v, &parsed)
			assert.NoError(t, err)
			assert.Empty(t, dropped)
			assert.Equal(t, tt.want, string(out))
		})
	}
}

func TestParseYamlDocumentCommentsOnly(t *testing.T) {
	tests := map[string]struct {
		data string
		want string // "" for no document
	}{
		"comments only":  {data: "# site notes\n# managed by ops\n", want: "# site notes\n# managed by ops\n\na: 1\n"},
		"two paragraphs": {data: "# a\n\n\n# b\n", want: "# a\n\n# b\n\na: 1\n"},
		"empty":          {data: ""},
		"blank lines":    {data: "\n\n"},
		"with content":   {data: "# top\n\na: 2\n", want: "# top\n\na: 1\n"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			doc, err := ParseYamlDocument([]byte(tt.data))
			assert.NoError(t, err)
			if tt.want == "" {
				assert.Nil(t, doc)
				return
			}
			out, _, err := EncodeYamlWithComments(map[string]int{"a": 1}, doc)
			assert.NoError(t, err)
			assert.Equal(t, tt.want, string(out))
		})
	}
}
