package repo

import (
	"bufio"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const rootModulePath = "github.com/po-ku/personal-aidev-bridge"

// repoRoot returns the repository root. Tests run in tests/integration/repo.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("resolve repository root: %v", err)
	}
	return root
}

// modulePathOf reads the module line of a go.mod file without a modfile dependency.
func modulePathOf(t *testing.T, goModPath string) string {
	t.Helper()
	f, err := os.Open(goModPath)
	if err != nil {
		t.Fatalf("open %s: %v", goModPath, err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if rest, ok := strings.CutPrefix(line, "module "); ok {
			return strings.TrimSpace(rest)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read %s: %v", goModPath, err)
	}
	t.Fatalf("%s has no module line", goModPath)
	return ""
}

// TestRepoModuleLayout checks the module path declared by the root and tests go.mod files.
// Feature modules are checked in Part3 (features/web still has its legacy module path).
func TestRepoModuleLayout(t *testing.T) {
	root := repoRoot(t)

	cases := map[string]string{
		filepath.Join(root, "go.mod"):          rootModulePath,
		filepath.Join(root, "tests", "go.mod"): rootModulePath + "/tests",
	}
	for goMod, want := range cases {
		if got := modulePathOf(t, goMod); got != want {
			t.Errorf("%s: module = %q, want %q", goMod, got, want)
		}
	}
}

// importViolation describes one import that breaks the dependency direction.
type importViolation struct {
	file   string
	imp    string
	reason string
}

// areaOf returns "shared" for files under shared/libs/go, "features/<name>" for files
// under features/<name>, and "" for everything else.
func areaOf(rel string) string {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	switch {
	case len(parts) >= 3 && parts[0] == "shared" && parts[1] == "libs" && parts[2] == "go":
		return "shared"
	case len(parts) >= 2 && parts[0] == "features":
		return "features/" + parts[1]
	default:
		return ""
	}
}

// featureOfImport returns the feature name for an import of this repository's features, or "".
func featureOfImport(imp string) string {
	rest, ok := strings.CutPrefix(imp, rootModulePath+"/features/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return "features/" + name
}

// TestRepoDependencyDirection parses the imports of every .go file under shared/libs/go and features/.
// Rules: shared must not import features; a feature must not import another feature.
func TestRepoDependencyDirection(t *testing.T) {
	root := repoRoot(t)

	// The cursor adapter must exist, so the dependency rules are checked against real code.
	cursorDir := filepath.Join(root, "shared", "libs", "go", "codingagent", "cursor")
	goFiles, err := filepath.Glob(filepath.Join(cursorDir, "*.go"))
	if err != nil {
		t.Fatalf("glob %s: %v", cursorDir, err)
	}
	if len(goFiles) == 0 {
		t.Fatalf("no .go files in %s: the cursor adapter package is missing", cursorDir)
	}

	var files []string
	for _, dir := range []string{"shared", "features"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			if !d.IsDir() && strings.HasSuffix(path, ".go") {
				files = append(files, path)
			}
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
	if len(files) == 0 {
		t.Fatalf("no .go files found under shared/ and features/")
	}

	var violations []importViolation
	fset := token.NewFileSet()
	for _, path := range files {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatalf("relative path for %s: %v", path, err)
		}
		area := areaOf(rel)
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse imports of %s: %v", rel, err)
		}
		for _, spec := range file.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", rel, err)
			}
			target := featureOfImport(imp)
			if target == "" {
				continue
			}
			switch {
			case area == "shared":
				violations = append(violations, importViolation{rel, imp, "shared must not import features"})
			case area != target:
				violations = append(violations, importViolation{rel, imp, area + " must not import " + target})
			}
		}
	}

	for _, v := range violations {
		t.Errorf("dependency violation in %s: import %q (%s)", v.file, v.imp, v.reason)
	}
}
