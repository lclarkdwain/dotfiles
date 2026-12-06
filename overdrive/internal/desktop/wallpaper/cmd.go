package wallpaper

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"overdrive/internal/core/cli"
)

func init() {
	for _, m := range []string{"set", "restore", "thumbs"} {
		cli.Provide("wallpaper", m, cli.Handler{Run: func(env *cli.Env, args []string) int {
			return cmdWallpaper(env, append([]string{m}, args...))
		}})
	}
}

// folder is the picker's folder: $OVERDRIVE_WALLPAPERS, else ~/Pictures/Wallpapers.
func folder(env *cli.Env) string {
	if d := os.Getenv("OVERDRIVE_WALLPAPERS"); filepath.IsAbs(d) {
		return d
	}
	return filepath.Join(env.Roots.Home, "Pictures", "Wallpapers")
}

func cmdWallpaper(env *cli.Env, args []string) int {
	subs := []string{"set", "restore", "thumbs"}
	if len(args) == 0 {
		return cli.UnknownSub(env, "wallpaper", args, subs...)
	}
	fs := env.Flags("wallpaper " + args[0])
	if code, ok := cli.Parse(fs, args[1:]); !ok {
		return code
	}
	o := env.Out
	if err := env.LiveWritable("desktop/session"); err != nil {
		o.Note("error", "%v", err)
		return o.Finish(cli.ExitRefused, nil)
	}
	fail := func(err error) int {
		o.Note("error", "wallpaper %s: %v", args[0], err)
		return o.Finish(cli.ExitFailed, nil)
	}
	switch args[0] {
	case "set":
		if fs.NArg() != 1 {
			fmt.Fprintln(env.Stderr, "overdrive wallpaper set: name one image")
			return cli.ExitUsage
		}
		img, err := Set(env.Roots, fs.Arg(0))
		if err != nil {
			return fail(err)
		}
		// The dynamic scheme follows the wallpaper.
		if err := env.ThemeRenderIfDynamic(); err != nil {
			o.Note("warn", "dynamic theme not rendered: %v", err)
		}
		if err := Apply(env.Ctx, env.IPC(), img, time.Sleep); err != nil {
			return fail(err)
		}
		return o.Finish(cli.ExitOK, map[string]string{"wallpaper": env.Roots.ContractVars(img)})
	case "restore":
		img, err := Saved(env.Roots)
		if err != nil {
			return fail(err)
		}
		if err := Apply(env.Ctx, env.IPC(), img, time.Sleep); err != nil {
			return fail(err)
		}
		return o.Finish(cli.ExitOK, map[string]string{"wallpaper": env.Roots.ContractVars(img)})
	case "thumbs":
		dir := folder(env)
		n, err := Thumbs(env.Ctx, env.IPC(), dir, ThumbsDir(env.Roots), 4)
		if errors.Is(err, os.ErrNotExist) {
			return fail(fmt.Errorf("no wallpaper folder at %s", env.Roots.ContractVars(dir)))
		}
		o.Printf("built %d thumbnails\n", n)
		if err != nil {
			return fail(err)
		}
		return o.Finish(cli.ExitOK, map[string]int{"built": n})
	}
	return cli.UnknownSub(env, "wallpaper", args, subs...)
}
