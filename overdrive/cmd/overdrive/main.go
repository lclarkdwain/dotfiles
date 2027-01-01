package main

import (
	"os"
	"path/filepath"

	"overdrive/internal/core/cli"

	// Built-in desktop components register their commands and checks (ADR 0018).
	_ "overdrive/internal/desktop/agent"
	_ "overdrive/internal/desktop/hypr"
	_ "overdrive/internal/desktop/kitty"
	_ "overdrive/internal/desktop/sddm"
	_ "overdrive/internal/desktop/session"
	_ "overdrive/internal/desktop/wallpaper"
	_ "overdrive/internal/desktop/zen"
)

func main() {
	args := os.Args[1:]
	// SSH_ASKPASS names a program, not a command line: overdrive-askpass is a link to this binary.
	if filepath.Base(os.Args[0]) == "overdrive-askpass" {
		args = append([]string{"askpass", "ask"}, args...)
	}
	os.Exit(cli.Main(args, os.Stdin, os.Stdout, os.Stderr))
}
