package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"overdrive/internal/core/fsops"
	"overdrive/internal/desktop/wallpaper"
)

func init() {
	register(command{name: "wallpaper", summary: "set, restore or build thumbnails for the wallpaper", run: cmdWallpaper})
}

// wallpaperFolder is the picker's folder: $OVERDRIVE_WALLPAPERS, else ~/Pictures/Wallpapers.
func (env *Env) wallpaperFolder() string {
	if d := os.Getenv("OVERDRIVE_WALLPAPERS"); filepath.IsAbs(d) {
		return d
	}
	return filepath.Join(env.Roots.Home, "Pictures", "Wallpapers")
}

// sddmSyncHook copies the wallpaper to the login screen. A no-op until the root-side SDDM sync
// (system/core/sddm, C8) exists.
var sddmSyncHook = func(env *Env) error { return nil }

func cmdWallpaper(env *Env, args []string) int {
	subs := []string{"set", "restore", "thumbs"}
	if len(args) == 0 {
		return unknownSub(env, "wallpaper", args, subs...)
	}
	fs := env.flags("wallpaper " + args[0])
	if code, ok := parse(fs, args[1:]); !ok {
		return code
	}
	o := env.Out
	if err := env.liveWritable("desktop/session"); err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitRefused, nil)
	}
	fail := func(err error) int {
		o.Note("error", "wallpaper %s: %v", args[0], err)
		return o.Finish(ExitFailed, nil)
	}
	switch args[0] {
	case "set":
		if fs.NArg() != 1 {
			fmt.Fprintln(env.Stderr, "overdrive wallpaper set: name one image")
			return ExitUsage
		}
		img, err := wallpaper.Set(env.Roots, fs.Arg(0))
		if err != nil {
			return fail(err)
		}
		if err := sddmSyncHook(env); err != nil {
			o.Note("warn", "login screen not updated: %v", err)
		}
		// The dynamic scheme follows the wallpaper.
		if err := env.themeRenderIfDynamic(); err != nil {
			o.Note("warn", "dynamic theme not rendered: %v", err)
		}
		if err := wallpaper.Apply(env.Ctx, env.ipc(), img, time.Sleep); err != nil {
			return fail(err)
		}
		return o.Finish(ExitOK, map[string]string{"wallpaper": env.Roots.ContractVars(img)})
	case "restore":
		img, err := wallpaper.Saved(env.Roots)
		if err != nil {
			return fail(err)
		}
		if err := wallpaper.Apply(env.Ctx, env.ipc(), img, time.Sleep); err != nil {
			return fail(err)
		}
		return o.Finish(ExitOK, map[string]string{"wallpaper": env.Roots.ContractVars(img)})
	case "thumbs":
		folder := env.wallpaperFolder()
		n, err := wallpaper.Thumbs(env.Ctx, env.ipc(), folder, wallpaper.ThumbsDir(env.Roots), 4)
		if errors.Is(err, os.ErrNotExist) {
			return fail(fmt.Errorf("no wallpaper folder at %s", env.Roots.ContractVars(folder)))
		}
		o.Printf("built %d thumbnails\n", n)
		if err != nil {
			return fail(err)
		}
		return o.Finish(ExitOK, map[string]int{"built": n})
	}
	return unknownSub(env, "wallpaper", args, subs...)
}

func mkdirAll(dir string) error {
	_, err := fsops.MkdirAll(dir, 0o700)
	return err
}
