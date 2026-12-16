package markdown

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func setMTime(t *testing.T, path string, mt time.Time) {
	t.Helper()
	if err := os.Chtimes(path, mt, mt); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

func listPaths(res ListResult) []string {
	out := make([]string, 0, len(res.Files))
	for _, f := range res.Files {
		out = append(out, f.Path)
	}
	return out
}

func TestList_FiltersAndSorts(t *testing.T) {
	root, _ := newRoot(t)
	now := time.Now()
	writeFile(t, filepath.Join(root, "docs", "b.md"), "# b\n")
	writeFile(t, filepath.Join(root, "docs", "c.MD"), "# c\n")
	setMTime(t, filepath.Join(root, "a.md"), now.Add(-3*time.Hour))
	setMTime(t, filepath.Join(root, "docs", "a.md"), now.Add(-2*time.Hour))
	setMTime(t, filepath.Join(root, "docs", "UPPER.MD"), now.Add(-4*time.Hour))
	setMTime(t, filepath.Join(root, "docs", "c.MD"), now.Add(-5*time.Hour))
	setMTime(t, filepath.Join(root, "docs", "b.md"), now.Add(-1*time.Hour))

	res, err := List(root)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []string{"docs/b.md", "docs/a.md", "a.md", "docs/UPPER.MD", "docs/c.MD"}
	if got := listPaths(res); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
	if res.Truncated {
		t.Fatal("Truncated = true, want false")
	}
	for _, f := range res.Files {
		if f.Size <= 0 {
			t.Fatalf("%s size = %d", f.Path, f.Size)
		}
		if _, err := time.Parse(time.RFC3339, f.ModTime); err != nil {
			t.Fatalf("%s mod_time %q: %v", f.Path, f.ModTime, err)
		}
	}
}

func TestList_SameMTimeSortedByPath(t *testing.T) {
	root := t.TempDir()
	mt := time.Now().Add(-time.Hour)
	for _, name := range []string{"z.md", "a.md", "m/b.md"} {
		p := filepath.Join(root, filepath.FromSlash(name))
		writeFile(t, p, "x\n")
		setMTime(t, p, mt)
	}
	res, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a.md", "m/b.md", "z.md"}
	if got := listPaths(res); !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
}

func TestList_Truncated(t *testing.T) {
	old := maxListEntries
	maxListEntries = 3
	t.Cleanup(func() { maxListEntries = old })

	root := t.TempDir()
	for _, name := range []string{"1.md", "2.md", "3.md", "4.md", "5.md"} {
		writeFile(t, filepath.Join(root, name), "x\n")
	}
	res, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 3 || !res.Truncated {
		t.Fatalf("len=%d truncated=%v, want 3/true", len(res.Files), res.Truncated)
	}
}

func TestList_EmptyAndMissingRoot(t *testing.T) {
	res, err := List(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if res.Files == nil || len(res.Files) != 0 {
		t.Fatalf("Files = %#v, want empty non-nil", res.Files)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"files":[],"truncated":false}` {
		t.Fatalf("json = %s", b)
	}

	if _, err := List(filepath.Join(t.TempDir(), "nope")); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing root err = %v, want ErrNotFound", err)
	}
}

func TestList_SkipsSymlinkDirs(t *testing.T) {
	root, _ := newRoot(t)
	res, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range listPaths(res) {
		if p == "linkdir/s.md" || p == "link-out.md" || p == "link-in.md" {
			t.Fatalf("symlink entry %q must not be listed", p)
		}
	}
}
