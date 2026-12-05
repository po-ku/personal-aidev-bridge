package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestList(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, root, "foo", "---\ndescription: Foo skill\n---\n\n# Foo\n")
	writeSkill(t, root, "bar", "# Bar\n\nbody\n")

	got, err := List(root)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len=%d want 2: %+v", len(got), got)
	}
	if got[0].Name != "bar" || got[0].Description != "Bar" {
		t.Fatalf("first = %+v", got[0])
	}
	if got[1].Name != "foo" || got[1].Description != "Foo skill" {
		t.Fatalf("second = %+v", got[1])
	}
}

func TestList_MissingSkillsDir(t *testing.T) {
	got, err := List(t.TempDir())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestList_RejectsRelative(t *testing.T) {
	if _, err := List("relative/ws"); err == nil {
		t.Fatal("expected error")
	}
}

func writeSkill(t *testing.T, root, name, body string) {
	t.Helper()
	dir := filepath.Join(root, ".cursor", "skills", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
