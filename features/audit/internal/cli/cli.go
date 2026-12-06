package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/po-ku/personal-aidev-bridge/features/audit/internal/store"
)

// Main runs the audit CLI.
func Main(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, `{"ok":false,"error":"usage: audit <command>","help":"audit help"}`)
		return 2
	}
	switch args[0] {
	case "help":
		topic := ""
		if len(args) > 1 {
			topic = args[1]
		}
		fmt.Fprint(stdout, helpMarkdown(topic))
		return 0
	case "append":
		return runAppend(args[1:], stdout, stderr)
	case "list":
		return runList(args[1:], stdout, stderr)
	case "status":
		return runStatus(args[1:], stdout, stderr)
	case "distill":
		return runDistill(args[1:], stdout, stderr)
	case "pack":
		return runPack(args[1:], stdout, stderr)
	case "dump", "merge":
		enc := json.NewEncoder(stdout)
		_ = enc.Encode(map[string]any{"ok": true, "command": args[0], "stub": true})
		return 0
	default:
		fmt.Fprintf(stderr, `{"ok":false,"error":"unknown command %q","help":"audit help"}`+"\n", args[0])
		return 2
	}
}

func runAppend(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("append", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	branch := fs.String("branch", "", "")
	path := fs.String("path", "", "")
	category := fs.String("category", "", "")
	decision := fs.String("decision", "", "")
	note := fs.String("note", "", "")
	root := fs.String("root", "", "")
	copied := fs.Bool("copied", false, "")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
		return 2
	}
	s, err := openStore(*root)
	if err != nil {
		return fail(stderr, err)
	}
	ev, err := s.Append(store.AuditEvent{
		Branch:   *branch,
		Path:     *path,
		Category: *category,
		Decision: *decision,
		Copied:   *copied,
		Note:     *note,
	})
	if err != nil {
		return fail(stderr, err)
	}
	return writeJSON(stdout, map[string]any{"ok": true, "event": ev})
}

func runList(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	branch := fs.String("branch", "", "")
	root := fs.String("root", "", "")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
		return 2
	}
	s, err := openStore(*root)
	if err != nil {
		return fail(stderr, err)
	}
	list, err := s.List(*branch)
	if err != nil {
		return fail(stderr, err)
	}
	return writeJSON(stdout, map[string]any{"ok": true, "events": list})
}

func openStore(root string) (*store.Store, error) {
	if root == "" {
		out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			cwd, _ := os.Getwd()
			root = filepath.Join(cwd, "shared", "kdb", "audit")
		} else {
			root = filepath.Join(strings.TrimSpace(string(out)), "shared", "kdb", "audit")
		}
	}
	return store.Open(root)
}

func runStatus(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("root", "", "")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
		return 2
	}
	s, err := openStore(*root)
	if err != nil {
		return fail(stderr, err)
	}
	st, err := s.Status()
	if err != nil {
		return fail(stderr, err)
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
	fs := flag.NewFlagSet("distill", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("root", "", "")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
		return 2
	}
	s, err := openStore(*root)
	if err != nil {
		return fail(stderr, err)
	}
	if err := s.Distill(); err != nil {
		return fail(stderr, err)
	}
	return writeJSON(stdout, map[string]any{"ok": true, "command": "distill"})
}

func runPack(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("pack", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("root", "", "")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
		return 2
	}
	s, err := openStore(*root)
	if err != nil {
		return fail(stderr, err)
	}
	if err := s.Pack(); err != nil {
		return fail(stderr, err)
	}
	return writeJSON(stdout, map[string]any{"ok": true, "command": "pack"})
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
	return 1
}

func writeJSON(w io.Writer, v any) int {
	if err := json.NewEncoder(w).Encode(v); err != nil {
		return 1
	}
	return 0
}

func helpMarkdown(topic string) string {
	switch topic {
	case "append":
		return `# audit append

## Purpose

Append one audit event.

## When to use

After deciding whether a path was copied or skipped.

## When not to use

Do not update past events; append only.

## Preconditions

--branch, --path, --category, --decision required.

## Input and output

Optional: --copied, --note, --root.
Success JSON: {"ok":true,"event":{...}}.

## Exit codes

0 success
1 business error
2 usage error

## Read next

audit help list
`
	default:
		return `# audit

## Purpose

Gate for the audit knowledge DB (append-only facts).

## When to use

When recording what happened during an operation.

## When not to use

Do not store next-time rules; use the policy CLI.

## Preconditions

None for help.

## Input and output

Commands: help, append, list, status, distill, dump, merge, pack.

## Exit codes

0 success
1 business error
2 usage error

## Read next

audit help append
`
	}
}
