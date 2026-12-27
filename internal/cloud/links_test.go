package cloud

import "testing"

func TestNamedLinks(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"Movie 2026.mkv", "Movie%202026.mkv"},
		{"a/b\\c?#.pdf", "a_b_c%3F%23.pdf"},
		{"..", "file"},
		{"", "file"},
		{"हिंदी.txt", "%E0%A4%B9%E0%A4%BF%E0%A4%82%E0%A4%A6%E0%A5%80.txt"},
	} {
		f := File{ID: 17, Name: tc.name}
		if got := FilePath(f); got != "/cloud/file/17/"+tc.want {
			t.Errorf("FilePath(%q) = %q", tc.name, got)
		}
		if got := SharePath("example-token", f); got != "/cloud/share/example-token/"+tc.want {
			t.Errorf("SharePath(%q) = %q", tc.name, got)
		}
	}
}
