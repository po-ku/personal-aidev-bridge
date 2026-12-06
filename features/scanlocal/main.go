package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

func main() {
	fs := flag.NewFlagSet("scan-local-assets", flag.ContinueOnError)
	worktree := fs.String("worktree", "", "path to worktree")
	if err := fs.Parse(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
		os.Exit(2)
	}
	if *worktree == "" {
		fmt.Fprintln(os.Stderr, `{"ok":false,"error":"--worktree is required"}`)
		os.Exit(2)
	}
	cands, err := Scan(*worktree)
	if err != nil {
		fmt.Fprintf(os.Stderr, `{"ok":false,"error":%q}`+"\n", err.Error())
		os.Exit(1)
	}
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
		"ok":         true,
		"candidates": cands,
	})
}
