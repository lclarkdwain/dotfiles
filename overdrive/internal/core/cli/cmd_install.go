package cli

import (
	"bufio"
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"overdrive/internal/core/doctor"
	"overdrive/internal/core/fsops"
	"overdrive/internal/core/hw"
	"overdrive/internal/core/manifest"
	"overdrive/internal/core/pkgbuild"
)

func init() {
	Register(Command{Name: "install", Summary: "take a fresh Arch machine to Overdrive", Run: cmdInstall})
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

type installData struct {
	Fresh     bool             `json:"fresh"`
	Preflight []doctor.Finding `json:"preflight"`
	Hardware  hw.Info          `json:"hardware"`
	HostFile  string           `json:"host_file"`
	Steps     []string         `json:"steps"`
	Apply     *applyData       `json:"apply,omitempty"`
}

func cmdInstall(env *Env, args []string) int {
	fs := env.Flags("install")
	profile := fs.String("profile", "desktop", "the profile this machine uses")
	checkout := fs.String("checkout", "", "the checkout to deploy from (dev mode)")
	var enable, disable multi
	fs.Var(&enable, "enable", "an opt-in module to enable (repeatable)")
	fs.Var(&disable, "disable", "a module to leave out (repeatable)")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	o := env.Out
	data := &installData{Fresh: env.fresh()}

	// Live, install only runs on a machine overdrive has never deployed to.
	if !env.Roots.Sandbox && !data.Fresh {
		o.Note("error", "this machine is already deployed: install is for fresh machines; use `overdrive apply`")
		return o.Finish(ExitRefused, data)
	}
	if !env.Roots.Sandbox && !env.Global.Yes && !IsTTY(env.Stdin) {
		o.Note("error", "not a terminal: pass --yes to accept detection and the plan")
		return o.Finish(ExitUsage, data)
	}

	// 1. Preflight.
	denv := &doctor.Env{Ctx: env.Ctx, Roots: env.Roots, Run: env.Run, Now: time.Now, UID: os.Getuid()}
	rep := doctor.Run(denv, doctor.Preflight(), nil)
	data.Preflight = rep.Findings
	for _, f := range rep.Findings {
		if f.Severity != doctor.OK || env.Global.Verbose > 0 {
			o.Printf("%s %s\n", o.severity(f.Severity), f.Title)
			if f.Remedy != "" && f.Severity != doctor.OK {
				o.Printf("%s\n", indent(o.paint(dim, "→ "+f.Remedy)))
			}
		}
	}
	if rep.Counts.Error > 0 {
		if !env.Roots.Sandbox {
			return o.Finish(ExitErrors, data)
		}
		o.Note("info", "sandbox: going on despite the preflight errors above")
	}

	// 2. Hardware and 3. the host file.
	data.Hardware = hw.Detect(env.Roots)
	h := data.Hardware
	o.Printf("hardware: gpu %s · %s · %s · root %s · battery %t\n",
		strings.Join(h.GPU, "+"), orNone(h.Chassis), orNone(h.Vendor), orNone(h.RootFS), h.Battery)
	hostPath := filepath.Join(env.Roots.Config, "overdrive", "host.toml")
	data.HostFile = env.Roots.ContractVars(hostPath)
	if _, err := os.Stat(hostPath); errors.Is(err, iofs.ErrNotExist) {
		if *checkout == "" {
			o.Note("error", "no host file yet: pass --checkout DIR (bootstrap/install.sh does)")
			return o.Finish(ExitUsage, data)
		}
		// Opt-in because not every machine boots GRUB; on one that does, its snapshot menu is
		// the way back from a bad update.
		const grubSnaps = "system/core/snapshots-grub"
		if h.RootFS == "btrfs" && fileExists(env.Roots.SysPath("boot/grub/grub.cfg")) &&
			!slices.Contains(enable, grubSnaps) && !slices.Contains(disable, grubSnaps) {
			enable = append(enable, grubSnaps)
			o.Printf("GRUB found: enabling %s\n", grubSnaps)
		}
		if !env.confirm("Use this hardware and profile " + *profile + "?") {
			return o.Finish(ExitRefused, data)
		}
		if err := writeHost(env, hostPath, *profile, *checkout, enable, disable, h); err != nil {
			o.Note("error", "%v", err)
			return o.Finish(ExitFailed, data)
		}
		o.Printf("wrote %s\n", data.HostFile)
	} else if len(enable)+len(disable) > 0 || fs.Lookup("profile").Value.String() != "desktop" {
		o.Note("error", "%s exists: edit it instead of passing --profile, --enable or --disable", data.HostFile)
		return o.Finish(ExitUsage, data)
	} else {
		o.Printf("using %s\n", data.HostFile)
	}

	// 4. Build, 5. plan, 6. apply.
	s, code := env.load(true, false)
	if s == nil {
		return o.Finish(code, data)
	}
	defer s.unlock()
	s.eng.AllowLive = data.Fresh
	info := h
	if s.host.Hardware != nil {
		info = *s.host.Hardware
	}
	res, err := s.repo.Resolve(s.host, info)
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, data)
	}
	pkgs, aur, code := env.buildPackages(s, res)
	if code != 0 {
		return o.Finish(code, data)
	}
	data.Apply = &applyData{Hardware: info}
	for _, m := range res.Enabled {
		data.Apply.Modules = append(data.Apply.Modules, m.ID)
	}
	if data.Apply.Plan, err = s.eng.Plan(res.Enabled); err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, data)
	}
	desk, err := manifest.MergeDesktop(res.Enabled)
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, data)
	}
	// pacman's own settings first: the include enables multilib, which the rest may need, and a
	// newly enabled repository needs a sync before anything installs from it.
	first, rest := splitPackages(pkgs, "overdrive", "overdrive-pacman")
	if enabled(res, "system/core/pacman") {
		if len(first) > 0 { // none when both are installed at their version already
			data.Steps = append(data.Steps, "sudo pacman -U --needed "+strings.Join(first, " "))
		}
		data.Steps = append(data.Steps, "sudo overdrive priv pacman-include", "sudo pacman -Syu")
	} else {
		rest = pkgs
	}
	if len(aur) > 0 && !env.Run.LookPath("paru") {
		steps, err := env.paruBootstrap(s)
		if err != nil {
			o.Note("error", "%v", err)
			return o.Finish(ExitFailed, data)
		}
		data.Steps = append(data.Steps, steps...)
	}
	if len(aur) > 0 {
		data.Steps = append(data.Steps, "paru -S --needed --asdeps "+strings.Join(aur, " "))
	}
	if len(rest) > 0 {
		data.Steps = append(data.Steps, "sudo pacman -U --needed "+strings.Join(rest, " "))
	}
	// The repo is public and a fresh clone has its commit-scanning hooks off.
	if s.host.Mode == "dev" {
		data.Steps = append(data.Steps, "git -C "+s.checkout+" config core.hooksPath .githooks")
	}
	// A preset cannot name the user, so the login screen's sync is enabled here.
	if enabled(res, "system/core/sddm") {
		u, err := user.Current()
		if err != nil {
			o.Note("error", "%v", err)
			return o.Finish(ExitFailed, data)
		}
		data.Steps = append(data.Steps, "sudo systemctl enable --now overdrive-sddm-sync@"+u.Username+".path")
	}
	o.Printf("\nsteps:\n")
	for i, st := range data.Steps {
		o.Printf("  %d. %s\n", i+1, st)
	}
	o.Printf("  %d. deploy %d user files\n", len(data.Steps)+1, data.Apply.Plan.Changes())
	if env.Global.DryRun || !env.confirm("Run these steps?") {
		return o.Finish(ExitPending, data)
	}
	if !env.sameHands(s, aur) {
		o.Note("error", "AUR packages that modules need were not accepted: %s", strings.Join(aur, ", "))
		return o.Finish(ExitRefused, data)
	}
	for _, st := range data.Steps {
		if env.Roots.Sandbox {
			o.Printf("%s %s\n", o.paint(dim, "sandbox, not run:"), st)
			continue
		}
		if f := strings.Fields(st); f[0] == "git" && f[1] == "clone" {
			os.RemoveAll(f[len(f)-1]) // our cache dir, left by an earlier attempt
		}
		if err := env.interactive(st); err != nil {
			o.Note("error", "%s: %v", st, err)
			return o.Finish(ExitFailed, data)
		}
	}
	if code := env.deploy(s, data.Apply, false); code != ExitOK {
		return code
	}
	env.writeDesktop(desk)
	// The deployed templates hold defaults until a scheme is rendered; the greeter syncs from it.
	if enabled(res, "desktop/theme") {
		if _, err := env.renderTheme(env.selectedScheme(), false); err != nil {
			o.Note("warn", "theme not rendered: %v; run `overdrive theme render`", err)
		}
	}
	o.Printf("done: reboot to start the system units and SDDM\n")
	return ExitOK
}

// fresh reports a machine overdrive has never deployed to.
func (env *Env) fresh() bool {
	_, err := os.Stat(filepath.Join(env.Roots.State, "overdrive", "ledger.json"))
	return err != nil
}

func writeHost(env *Env, path, profile, checkout string, enable, disable []string, h hw.Info) error {
	if err := env.Roots.CheckWrite(); err != nil && !env.fresh() {
		return err
	}
	abs, err := filepath.Abs(checkout)
	if err != nil {
		return err
	}
	if rest, ok := strings.CutPrefix(abs, env.Roots.Home+string(filepath.Separator)); ok {
		abs = "~/" + rest
	}
	list := func(v []string) string {
		q := make([]string, len(v))
		for i, s := range v {
			q[i] = fmt.Sprintf("%q", s)
		}
		return "[" + strings.Join(q, ", ") + "]"
	}
	text := fmt.Sprintf(`# This machine's Overdrive settings, written by overdrive install. Never tracked.
schema   = 1
profile  = %q
mode     = "dev"
checkout = %q

enable  = %s
disable = %s

# Detected at install; edit if detection is wrong.
[hardware]
gpu     = %s
chassis = %q
vendor  = %q
root_fs = %q
battery = %t
`, profile, abs, list(enable), list(disable), list(h.GPU), h.Chassis, h.Vendor, h.RootFS, h.Battery)
	if _, err := manifest.LoadHostBytes([]byte(text)); err != nil {
		return fmt.Errorf("the host file install would write does not load: %w", err)
	}
	if _, err := fsops.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsops.WriteFile(path, []byte(text), 0o644)
}

// confirm asks on the terminal; --yes answers for it.
func (env *Env) confirm(q string) bool {
	if env.Global.Yes {
		return true
	}
	if !IsTTY(env.Stdin) {
		return false
	}
	fmt.Fprintf(env.Stdout, "%s [Y/n] ", q)
	line, _ := bufio.NewReader(env.Stdin).ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "" || a == "y" || a == "yes"
}

// interactive runs one printed step with the terminal attached, so sudo and pacman can ask.
func (env *Env) interactive(step string) error {
	f := strings.Fields(step)
	if f[0] == "sudo" && len(f) > 1 && f[1] == "overdrive" {
		f[1] = env.Roots.SysPath("usr/bin/overdrive") // never a binary the user can write
	}
	fmt.Fprintf(env.Stdout, "==> %s\n", strings.Join(f, " "))
	run := env.trusted(f)
	c := exec.CommandContext(env.Ctx, run[0], run[1:]...)
	c.Stdin, c.Stdout, c.Stderr = env.Stdin, env.Stdout, env.Stderr
	// never paru: --noconfirm marks build scripts read that nobody saw. makepkg builds a reviewed commit.
	if env.Global.Yes && (f[0] == "makepkg" || (len(f) > 1 && f[1] == "pacman")) {
		c.Args = append(c.Args, "--noconfirm")
	}
	return c.Run()
}

func enabled(res *manifest.Resolution, id string) bool {
	for _, m := range res.Enabled {
		if m.ID == id {
			return true
		}
	}
	return false
}

// isTTY asks the terminal driver: /dev/null is a character device too, but not a terminal.
var IsTTY = func(r any) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&t)))
	return errno == 0
}

func orNone(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

// buildPackages builds the packages not installed at their version; a sandbox stops at the PKGBUILDs.
func (env *Env) buildPackages(s *setup, res *manifest.Resolution) (pkgs, aur []string, code int) {
	data, err := env.buildFor(s, res, !env.Roots.Sandbox, false)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return nil, nil, ExitFailed
	}
	if env.Roots.Sandbox { // not built: name what would be installed
		return data.Built, data.AUR, 0
	}
	return data.paths, data.AUR, 0
}

// paruBootstrap builds paru from the AUR commit the trust list reviewed: the AUR helper cannot
// install itself.
func (env *Env) paruBootstrap(s *setup) ([]string, error) {
	trust, err := pkgbuild.LoadTrust(filepath.Join(s.checkout, "packaging", "aur-trust.toml"))
	if err != nil {
		return nil, err
	}
	t, ok := trust["paru"]
	if !ok || t.Commit == "" {
		return nil, errors.New("AUR packages are needed but paru is missing, and aur-trust.toml has no reviewed commit for paru to build it from")
	}
	dir := filepath.Join(env.Roots.Cache, "overdrive", "paru-"+t.Commit[:12])
	return []string{
		"git clone --quiet https://aur.archlinux.org/paru.git " + dir,
		"git -C " + dir + " checkout --quiet " + t.Commit,
		"makepkg -D " + dir + " -si --needed",
	}, nil
}

// splitPackages separates the named packages (by package name, whether pkgs holds names or
// built files) from the rest.
func splitPackages(pkgs []string, names ...string) (picked, rest []string) {
	for _, p := range pkgs {
		base := filepath.Base(p)
		hit := false
		for _, n := range names {
			// a file is "<name>-<ver>-<rel>-<arch>.pkg.tar.zst"; the version starts with a digit
			if base == n || (strings.HasPrefix(base, n+"-") && len(base) > len(n)+1 && base[len(n)+1] >= '0' && base[len(n)+1] <= '9') {
				hit = true
			}
		}
		if hit {
			picked = append(picked, p)
		} else {
			rest = append(rest, p)
		}
	}
	return picked, rest
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
