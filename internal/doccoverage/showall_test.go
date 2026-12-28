package doccoverage

import (
	"context"
	"testing"
)

// One Git process reads many files at a commit: each file the commit holds,
// byte for byte, and nothing for a path it does not hold or a folder.
func TestShowAllReadsEveryFileTheCommitHolds(t *testing.T) {
	t.Parallel()
	r := newRepository(t)
	first := r.commit(day, map[string]string{"docs/a.md": "first a\n", "docs/b.md": "b\nwith two lines\n", "docs/empty.md": ""})
	r.commit(day, map[string]string{"docs/a.md": "second a\n"})
	files, err := r.reader().ShowAll(context.Background(), first, []string{"docs/a.md", "docs/missing.md", "docs", "docs/b.md", "docs/empty.md"})
	if err != nil {
		t.Fatalf("ShowAll() error = %v", err)
	}
	want := map[string]string{"docs/a.md": "first a\n", "docs/b.md": "b\nwith two lines\n", "docs/empty.md": ""}
	if len(files) != len(want) {
		t.Fatalf("ShowAll() = %q, want %q", files, want)
	}
	for path, content := range want {
		if got, found := files[path]; !found || string(got) != content {
			t.Fatalf("ShowAll()[%s] = %q, %v, want %q", path, got, found, content)
		}
	}
}
