package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/po-ku/personal-aidev-bridge/features/policy/internal/store"
)

// Main runs the policy CLI.
func Main(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, `{"ok":false,"error":"usage: policy <command>","help":"policy help"}`)
		return 2
	}
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "help":
		return runHelp(rest, stdout)
	case "lookup":
		return runLookup(rest, stdout, stderr)
	case "upsert":
		return runUpsert(rest, stdout, stderr)
	case "list":
		return runList(rest, stdout, stderr)
	case "status":
		return runStatus(rest, stdout, stderr)
	case "distill":
		return runDistill(rest, stdout, stderr)
	case "pack":
		return runPack(rest, stdout, stderr)
	case "dump", "merge":
		return writeJSON(stdout, map[string]any{"ok": true, "command": cmd, "stub": true})
	default:
		fmt.Fprintf(stderr, `{"ok":false,"error":"unknown command %q","help":"policy help"}`+"\n", cmd)
		return 2
	}
}

func runHelp(args []string, stdout io.Writer) int {
	topic := ""
	if len(args) > 0 {
		topic = args[0]
	}
	fmt.Fprint(stdout, helpMarkdown(topic))
	return 0
}

func runLookup(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("lookup")
	category := fs.String("category", "", "policy category")
	root := fs.String("root", "", "kdb root")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
		return 2
	}
	if *category == "" {
		fmt.Fprintln(stderr, `{"ok":false,"error":"--category is required","help":"policy help lookup"}`)
		return 2
	}
	s, err := openStore(*root)
	if err != nil {
		return fail(stderr, err, 1)
	}
	p, found, err := s.Lookup(*category)
	if err != nil {
		return fail(stderr, err, 1)
	}
	out := map[string]any{"ok": true, "found": found, "category": *category}
	if found {
		out["policy"] = p
	}
	return writeJSON(stdout, out)
}

func runUpsert(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("upsert")
	category := fs.String("category", "", "")
	pathGlob := fs.String("path-glob", "", "")
	action := fs.String("action", "", "")
	reason := fs.String("reason", "", "")
	root := fs.String("root", "", "")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
		return 2
	}
	if *category == "" || *action == "" {
		fmt.Fprintln(stderr, `{"ok":false,"error":"--category and --action are required","help":"policy help upsert"}`)
		return 2
	}
	s, err := openStore(*root)
	if err != nil {
		return fail(stderr, err, 1)
	}
	p, err := s.Upsert(store.PolicyRecord{
		Category: *category,
		PathGlob: *pathGlob,
		Action:   store.Action(*action),
		Reason:   *reason,
	})
	if err != nil {
		code := 1
		if strings.Contains(err.Error(), "invalid action") {
			code = 2
		}
		return fail(stderr, err, code)
	}
	return writeJSON(stdout, map[string]any{"ok": true, "policy": p})
}

func runList(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("list")
	root := fs.String("root", "", "")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
		return 2
	}
	s, err := openStore(*root)
	if err != nil {
		return fail(stderr, err, 1)
	}
	list, err := s.List()
	if err != nil {
		return fail(stderr, err, 1)
	}
	return writeJSON(stdout, map[string]any{"ok": true, "policies": list})
}

func runStatus(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("status")
	root := fs.String("root", "", "")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
		return 2
	}
	s, err := openStore(*root)
	if err != nil {
		return fail(stderr, err, 1)
	}
	st, err := s.Status()
	if err != nil {
		return fail(stderr, err, 1)
	}
	return writeJSON(stdout, map[string]any{
		"ok":    true,
		"dirty": st.Dirty,
		"data": map[string]any{
			"dirty":       st.Dirty,
			"corpus_hash": st.CorpusHash,
			"data_hash":   st.DataHash,
			"reasons":     st.Reasons,
		},
	})
}

func runDistill(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("distill")
	root := fs.String("root", "", "")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
		return 2
	}
	s, err := openStore(*root)
	if err != nil {
		return fail(stderr, err, 1)
	}
	if err := s.Distill(); err != nil {
		return fail(stderr, err, 1)
	}
	return writeJSON(stdout, map[string]any{"ok": true, "command": "distill"})
}

func runPack(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("pack")
	root := fs.String("root", "", "")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
		return 2
	}
	s, err := openStore(*root)
	if err != nil {
		return fail(stderr, err, 1)
	}
	if err := s.Pack(); err != nil {
		return fail(stderr, err, 1)
	}
	return writeJSON(stdout, map[string]any{"ok": true, "command": "pack"})
}

func openStore(root string) (*store.Store, error) {
	if root == "" {
		r, err := defaultRoot()
		if err != nil {
			return nil, err
		}
		root = r
	}
	return store.Open(root)
}

func defaultRoot() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		cwd, _ := os.Getwd()
		return filepath.Join(cwd, "shared", "kdb", "policy"), nil
	}
	return filepath.Join(strings.TrimSpace(string(out)), "shared", "kdb", "policy"), nil
}

func fail(stderr io.Writer, err error, code int) int {
	fmt.Fprintf(stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
	return code
}

func writeJSON(w io.Writer, v any) int {
	enc := json.NewEncoder(w)
	if err := enc.Encode(v); err != nil {
		return 1
	}
	return 0
}
