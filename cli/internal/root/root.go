// Package root resolves every path overdrive touches. It is the only package allowed to read
// $HOME, the XDG variables or absolute system paths; everything else goes through Roots, so a
// sandbox (--root) redirects all of it.
package root

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrLiveWrite is returned when a write targets the live system without leave to.
var ErrLiveWrite = errors.New("writing to the live system is not allowed here: pass --root DIR to use a sandbox")

type Roots struct {
	Sandbox bool   // true when --root was given
	Home    string // $HOME
	Config  string // $XDG_CONFIG_HOME
	Data    string // $XDG_DATA_HOME
	State   string // $XDG_STATE_HOME
	Cache   string // $XDG_CACHE_HOME
	Runtime string // $XDG_RUNTIME_DIR
	Sys     string // the system root, "/" when live
}

// Resolve returns the live roots when dir is empty, else a sandbox under dir.
func Resolve(dir string) (Roots, error) {
	if dir == "" {
		return live()
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Roots{}, err
	}
	if abs == "/" {
		return Roots{}, fmt.Errorf("--root %s: the sandbox cannot be the filesystem root", dir)
	}
	home := filepath.Join(abs, "home")
	return Roots{
		Sandbox: true,
		Home:    home,
		Config:  filepath.Join(home, ".config"),
		Data:    filepath.Join(home, ".local", "share"),
		State:   filepath.Join(home, ".local", "state"),
		Cache:   filepath.Join(home, ".cache"),
		Runtime: filepath.Join(abs, "run"),
		Sys:     filepath.Join(abs, "sysroot"),
	}, nil
}

func live() (Roots, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Roots{}, err
	}
	xdg := func(name, fallback string) string {
		if v := os.Getenv(name); filepath.IsAbs(v) {
			return v
		}
		return filepath.Join(home, fallback)
	}
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(runtime) {
		runtime = filepath.Join("/run/user", fmt.Sprint(os.Getuid()))
	}
	return Roots{
		Home:    home,
		Config:  xdg("XDG_CONFIG_HOME", ".config"),
		Data:    xdg("XDG_DATA_HOME", ".local/share"),
		State:   xdg("XDG_STATE_HOME", ".local/state"),
		Cache:   xdg("XDG_CACHE_HOME", ".cache"),
		Runtime: runtime,
		Sys:     "/",
	}, nil
}

// SysPath joins a system path ("etc/pacman.conf" or "/etc/pacman.conf") onto the system root.
func (r Roots) SysPath(p string) string {
	return filepath.Join(r.Sys, strings.TrimPrefix(p, "/"))
}

// CheckWrite refuses any write outside a sandbox; the engine lifts it once a host file exists.
func (r Roots) CheckWrite() error {
	if r.Sandbox {
		return nil
	}
	return ErrLiveWrite
}

// Contract returns p with the home directory replaced by $HOME, for output and state files.
func (r Roots) Contract(p string) string {
	if p == r.Home {
		return "$HOME"
	}
	if rest, ok := strings.CutPrefix(p, r.Home+string(filepath.Separator)); ok {
		return "$HOME/" + rest
	}
	return p
}

// vars lists each root with its variable name, most specific first.
func (r Roots) vars() [][2]string {
	return [][2]string{
		{"$XDG_CONFIG_HOME", r.Config},
		{"$XDG_DATA_HOME", r.Data},
		{"$XDG_STATE_HOME", r.State},
		{"$XDG_CACHE_HOME", r.Cache},
		{"$XDG_RUNTIME_DIR", r.Runtime},
		{"$HOME", r.Home},
	}
}

// ContractVars writes an absolute path in variable form ("$XDG_CONFIG_HOME/btop/btop.conf"), so
// state files hold no username. Paths under no root are returned unchanged.
func (r Roots) ContractVars(p string) string {
	for _, v := range r.vars() {
		if p == v[1] {
			return v[0]
		}
		if rest, ok := strings.CutPrefix(p, v[1]+string(filepath.Separator)); ok {
			return v[0] + "/" + rest
		}
	}
	return p
}

// ExpandVars reverses ContractVars.
func (r Roots) ExpandVars(s string) (string, error) {
	if !strings.HasPrefix(s, "$") {
		if !filepath.IsAbs(s) {
			return "", fmt.Errorf("path %q is neither absolute nor variable-led", s)
		}
		return s, nil
	}
	name, rest, _ := strings.Cut(s, "/")
	for _, v := range r.vars() {
		if v[0] == name {
			return filepath.Join(v[1], rest), nil
		}
	}
	return "", fmt.Errorf("path %q: unknown variable %s", s, name)
}
