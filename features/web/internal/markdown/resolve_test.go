package markdown

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink %s -> %s: %v", link, target, err)
	}
}

// newRoot creates a work_dir and a sibling "outside" directory.
func newRoot(t *testing.T) (root, outside string) {
	t.Helper()
	base := t.TempDir()
	root = filepath.Join(base, "root")
	outside = filepath.Join(base, "outside")

	writeFile(t, filepath.Join(root, "a.md"), "# top\n")
	writeFile(t, filepath.Join(root, "docs", "a.md"), "# docs a\n")
	writeFile(t, filepath.Join(root, "docs", "UPPER.MD"), "# upper\n")
	writeFile(t, filepath.Join(root, "docs", "notes.txt"), "notes\n")
	writeFile(t, filepath.Join(root, "docs", "page.mdx"), "mdx\n")
	writeFile(t, filepath.Join(root, ".git", "x.md"), "git\n")
	writeFile(t, filepath.Join(root, "node_modules", "p", "README.md"), "nm\n")
	writeFile(t, filepath.Join(root, "docs", "node_modules", "x.md"), "nm2\n")
	if err := os.MkdirAll(filepath.Join(root, "dir.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "noext"), "x\n")

	writeFile(t, filepath.Join(outside, "secret.md"), "secret\n")
	writeFile(t, filepath.Join(outside, "sub", "s.md"), "secret sub\n")

	symlink(t, filepath.Join(outside, "secret.md"), filepath.Join(root, "link-out.md"))
	symlink(t, filepath.Join(outside, "sub"), filepath.Join(root, "linkdir"))
	symlink(t, filepath.Join(root, "docs", "a.md"), filepath.Join(root, "link-in.md"))
	symlink(t, filepath.Join(root, ".git", "x.md"), filepath.Join(root, "link-git.md"))
	symlink(t, filepath.Join(root, "docs", "notes.txt"), filepath.Join(root, "link-txt.md"))
	return root, outside
}

func TestResolve(t *testing.T) {
	root, _ := newRoot(t)

	tests := []struct {
		name    string
		rel     string
		wantRel string
		wantErr error
	}{
		{name: "ok_top", rel: "a.md", wantRel: "a.md"},
		{name: "ok_nested", rel: "docs/a.md", wantRel: "docs/a.md"},
		{name: "ok_cleaned", rel: "./docs/../docs/a.md", wantRel: "docs/a.md"},
		{name: "ok_upper_ext", rel: "docs/UPPER.MD", wantRel: "docs/UPPER.MD"},
		{name: "empty", rel: "", wantErr: ErrInvalidPath},
		{name: "dot", rel: ".", wantErr: ErrInvalidPath},
		{name: "absolute_etc", rel: "/etc/passwd", wantErr: ErrInvalidPath},
		{name: "absolute_inside_root", rel: filepath.Join(root, "a.md"), wantErr: ErrInvalidPath},
		{name: "dotdot", rel: "../a.md", wantErr: ErrInvalidPath},
		{name: "dotdot_nested", rel: "docs/../../a.md", wantErr: ErrInvalidPath},
		{name: "nul", rel: "a\x00.md", wantErr: ErrInvalidPath},
		{name: "not_md_txt", rel: "docs/notes.txt", wantErr: ErrInvalidPath},
		{name: "not_md_mdx", rel: "docs/page.mdx", wantErr: ErrInvalidPath},
		{name: "not_md_noext", rel: "noext", wantErr: ErrInvalidPath},
		{name: "excluded_git", rel: ".git/x.md", wantErr: ErrInvalidPath},
		{name: "excluded_node_modules", rel: "node_modules/p/README.md", wantErr: ErrInvalidPath},
		{name: "excluded_nested_node_modules", rel: "docs/node_modules/x.md", wantErr: ErrInvalidPath},
		{name: "missing", rel: "missing.md", wantErr: ErrNotFound},
		{name: "directory", rel: "dir.md", wantErr: ErrNotFound},
		{name: "symlink_file_out", rel: "link-out.md", wantErr: ErrOutsideRoot},
		{name: "symlink_dir_out", rel: "linkdir/s.md", wantErr: ErrOutsideRoot},
		{name: "symlink_in_ok", rel: "link-in.md", wantRel: "docs/a.md"},
		{name: "symlink_to_git", rel: "link-git.md", wantErr: ErrInvalidPath},
		{name: "symlink_to_txt", rel: "link-txt.md", wantErr: ErrInvalidPath},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Resolve(root, tc.rel)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("Resolve(%q) err = %v, want %v", tc.rel, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Resolve(%q): %v", tc.rel, err)
			}
			if got.Rel != tc.wantRel {
				t.Fatalf("Rel = %q, want %q", got.Rel, tc.wantRel)
			}
			wantAbs, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(tc.wantRel)))
			if err != nil {
				t.Fatal(err)
			}
			if got.Abs != wantAbs {
				t.Fatalf("Abs = %q, want %q", got.Abs, wantAbs)
			}
			if got.Size <= 0 {
				t.Fatalf("Size = %d, want > 0", got.Size)
			}
			if got.ModTime.IsZero() {
				t.Fatal("ModTime is zero")
			}
		})
	}
}

func TestResolve_RootIsSymlink(t *testing.T) {
	root, _ := newRoot(t)
	linkRoot := filepath.Join(t.TempDir(), "rootlink")
	symlink(t, root, linkRoot)

	got, err := Resolve(linkRoot, "a.md")
	if err != nil {
		t.Fatalf("Resolve via symlinked root: %v", err)
	}
	if got.Rel != "a.md" {
		t.Fatalf("Rel = %q, want a.md", got.Rel)
	}
}

func TestResolve_MissingRoot(t *testing.T) {
	_, err := Resolve(filepath.Join(t.TempDir(), "nope"), "a.md")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestResolve_SizeLimit(t *testing.T) {
	root, _ := newRoot(t)
	writeFile(t, filepath.Join(root, "max.md"), strings.Repeat("a", int(MaxFileBytes)))
	writeFile(t, filepath.Join(root, "big.md"), strings.Repeat("a", int(MaxFileBytes)+1))

	if _, err := Resolve(root, "max.md"); err != nil {
		t.Fatalf("exactly max: %v", err)
	}
	if _, err := Resolve(root, "big.md"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("big err = %v, want ErrTooLarge", err)
	}
}
