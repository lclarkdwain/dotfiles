package sddm

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"overdrive/internal/core/cli"
	"overdrive/internal/core/fsops"
)

func init() {
	cli.RegisterPriv("sddm-sync", privSddmSync)
}

// source is where one user's colours and wallpaper are read from.
type source struct {
	colours, wallpaper string
	read               func(path string) ([]byte, error)
}

// privSddmSync rebuilds /var/lib/overdrive/sddm from a user's theme colours and wallpaper.
// Run by overdrive-sddm-sync@<user>.service when either changes.
func privSddmSync(env *cli.Env, args []string) int {
	fs := env.Flags("priv sddm-sync")
	if code, ok := cli.Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Stderr, "overdrive priv sddm-sync: name the user")
		return cli.ExitUsage
	}
	o := env.Out
	src, err := readSource(env, fs.Arg(0))
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(cli.ExitFailed, nil)
	}
	dir := env.Roots.SysPath("var/lib/overdrive/sddm")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		o.Note("error", "%v", err)
		return o.Finish(cli.ExitFailed, nil)
	}
	wrote := map[string]bool{}
	write := func(name string, data []byte) error {
		p := filepath.Join(dir, name)
		if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, data) {
			return nil
		}
		wrote[name] = true
		if env.Global.DryRun {
			return nil
		}
		return fsops.WriteFile(p, data, 0o644)
	}

	// A missing or unreadable source keeps what the greeter has; a bad one is reported.
	if raw, err := src.read(src.colours); err != nil {
		o.Note("warn", "colours kept: %v", err)
	} else {
		conf, skipped := ThemeConf(raw)
		for _, k := range skipped {
			o.Note("warn", "colours: dropped %q", k)
		}
		if err := write("theme.conf.user", conf); err != nil {
			o.Note("error", "%v", err)
			return o.Finish(cli.ExitFailed, nil)
		}
	}
	if raw, err := src.read(src.wallpaper); err != nil {
		o.Note("warn", "wallpaper kept: %v", err)
	} else if img, err := Reencode(bytes.NewReader(raw)); err != nil {
		o.Note("warn", "wallpaper kept: %v", err)
	} else if err := write("background", img); err != nil {
		o.Note("error", "%v", err)
		return o.Finish(cli.ExitFailed, nil)
	}
	for _, n := range []string{"theme.conf.user", "background"} {
		if wrote[n] {
			o.Printf("%s updated\n", n)
		}
	}
	return o.Finish(cli.ExitOK, wrote)
}

// readSource reads as the user, never as root, so a link to a file only root can read fails.
func readSource(env *cli.Env, name string) (*source, error) {
	if env.Roots.Sandbox {
		return &source{
			colours:   filepath.Join(env.Roots.Config, "overdrive", "conf"),
			wallpaper: filepath.Join(env.Roots.State, "overdrive", "wallpaper"),
			read: func(p string) ([]byte, error) {
				f, err := os.Open(p)
				if err != nil {
					return nil, err
				}
				defer f.Close()
				return io.ReadAll(io.LimitReader(f, MaxImageBytes+1))
			},
		}, nil
	}
	u, err := user.Lookup(name)
	if err != nil {
		return nil, err
	}
	uid, err1 := strconv.ParseUint(u.Uid, 10, 32)
	gid, err2 := strconv.ParseUint(u.Gid, 10, 32)
	if err := errors.Join(err1, err2); err != nil || uid == 0 {
		return nil, fmt.Errorf("user %s: not a login user", name)
	}
	var groups []uint32
	if ids, err := u.GroupIds(); err == nil {
		for _, g := range ids {
			if n, err := strconv.ParseUint(g, 10, 32); err == nil {
				groups = append(groups, uint32(n))
			}
		}
	}
	cred := &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid), Groups: groups}
	// The same paths overdrive-sddm-sync@.path watches.
	return &source{
		colours:   filepath.Join(u.HomeDir, ".config", "overdrive", "conf"),
		wallpaper: filepath.Join(u.HomeDir, ".local", "state", "overdrive", "wallpaper"),
		read:      func(p string) ([]byte, error) { return readAs(env.Ctx, env.Roots.SysPath("usr/bin/cat"), cred, p) },
	}, nil
}

// readAs runs cat as cred and keeps at most MaxImageBytes+1 bytes of its output.
func readAs(ctx context.Context, cat string, cred *syscall.Credential, path string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cat, "--", path)
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: cred}
	cmd.Env = []string{}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	data, rerr := io.ReadAll(io.LimitReader(out, MaxImageBytes+1))
	if len(data) > MaxImageBytes {
		_ = cmd.Process.Kill() // /dev/zero and friends never end
	}
	werr := cmd.Wait()
	if len(data) > MaxImageBytes {
		return data, nil // Reencode reports the size
	}
	if err := errors.Join(rerr, werr); err != nil {
		if msg := bytes.TrimSpace(stderr.Bytes()); len(msg) > 0 {
			return nil, errors.New(string(msg))
		}
		return nil, err
	}
	return data, nil
}
