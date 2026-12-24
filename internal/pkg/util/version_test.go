package util

import "testing"

func TestParseVersion(t *testing.T) {
	tests := map[string]struct {
		path     string
		expected string
	}{
		"el9_4 module path":             {"/lib/modules/5.14.0-427.37.1.el9_4.aarch64/vmlinuz", "5.14.0-427.37.1"},
		"el8_6 boot path":               {"/boot/vmlinuz-4.18.0-372.13.1.el8_6.x86_64", "4.18.0-372.13.1"},
		"el10_2 with suffix after dist": {"/lib/modules/6.12.0-211.16.1.el10_2.0.1.x86_64/vmlinuz", "6.12.0-211.16.1"},
		"el9_8 with suffix after dist":  {"/lib/modules/5.14.0-687.10.1.el9_8.0.1.x86_64/vmlinuz", "5.14.0-687.10.1"},
		"el9_8 plain dist tag":          {"/lib/modules/5.14.0-687.10.1.el9_8.x86_64/vmlinuz", "5.14.0-687.10.1"},
		"el9_7 respin suffix (#2199)":   {"/boot/vmlinuz-5.14.0-611.55.1.el9_7.0.3.x86_64", "5.14.0-611.55.1"},
		"boot path with .gz":            {"/boot/vmlinuz-5.14.0-427.24.1.el9_4.x86_64.gz", "5.14.0-427.24.1"},
		"leap16":                        {"/lib/modules/6.12.0-160000.33-default/vmlinuz", "6.12.0-160000.33"},
		"no version in path":            {"/boot/vmlinuz-linux", ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got := ""
			if v := ParseVersion(tt.path); v != nil {
				got = v.String()
			}
			if got != tt.expected {
				t.Errorf("ParseVersion(%q) = %q, want %q", tt.path, got, tt.expected)
			}
		})
	}
}

func TestHasVersionPrefix(t *testing.T) {
	tests := []struct {
		version string
		prefix  string
		match   bool
	}{
		{"5.14.0-427.3.1", "5.14.0-427.3.1", true},
		{"5.14.0-427.3.1", "5.14.0-427.3", true},
		{"5.14.0-427.31.1", "5.14.0-427.3", false},
		{"5.14.0-427.31.1", "5.14.0-427", true},
		{"5.14.0-427.31.1", "5.14.0-42", false},
		{"5.14.0-427.31.1", "5.14.0", true},
		{"5.14.0-427.31.1", "5.14.0-", true},
		{"5.14.0-427.31.1", "5.14.0-427.", true},
		{"5.14.0-427.31.1", "5.1", false},
		{"5.14.0-427.31.1", "5", true},
		{"5.14.0-427.31.1", "", true},
		{"5.14.0-427.3.10", "5.14.0-427.3.1", false},
		{"5.14.0", "5.14.0-427", false},
		{"", "5.14.0", false},
	}
	for _, tt := range tests {
		t.Run(tt.version+" "+tt.prefix, func(t *testing.T) {
			if got := HasVersionPrefix(tt.version, tt.prefix); got != tt.match {
				t.Errorf("HasVersionPrefix(%q, %q) = %v, want %v", tt.version, tt.prefix, got, tt.match)
			}
		})
	}
}
