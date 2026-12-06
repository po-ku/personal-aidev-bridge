package main

import (
	"os"

	"github.com/po-ku/personal-aidev-bridge/features/policy/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr))
}
