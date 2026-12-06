package main

import (
	"os"

	"overdrive/internal/core/cli"

	// Built-in desktop components register their commands and checks (ADR 0018).
	_ "overdrive/internal/desktop/hypr"
	_ "overdrive/internal/desktop/kitty"
	_ "overdrive/internal/desktop/sddm"
	_ "overdrive/internal/desktop/session"
	_ "overdrive/internal/desktop/wallpaper"
	_ "overdrive/internal/desktop/zen"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
