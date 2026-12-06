package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/hw"
	"overdrive/internal/core/ledger"
	"overdrive/internal/core/manifest"
	"overdrive/internal/core/root"
	"overdrive/internal/core/theme"
)

func init() {
	Register(Command{Name: "theme", Summary: "colour schemes: list, set, new, render", Run: cmdTheme})
}

var themeSubs = []string{"list", "set", "new", "render"}

func cmdTheme(env *Env, args []string) int {
	if len(args) == 0 {
		return UnknownSub(env, "theme", args, themeSubs...)
	}
	switch args[0] {
	case "list":
		return themeList(env, args[1:])
	case "set":
		return themeSet(env, args[1:])
	case "new":
		return themeNew(env, args[1:])
	case "render":
		return themeRenderCmd(env, args[1:])
	}
	return UnknownSub(env, "theme", args, themeSubs...)
}

func (env *Env) themeDir() string { return filepath.Join(env.Roots.Config, "overdrive") }

func (env *Env) schemePath(name string) string {
	return filepath.Join(env.themeDir(), "schemes", name+".toml")
}

// themeWritable is the sandbox gate every writing subcommand passes first; --dry-run writes nothing.
func (env *Env) themeWritable() error {
	if env.Global.DryRun {
		return nil
	}
	return env.LiveWritable("desktop/theme")
}

// liveWritable allows a live write for a module the host file enables.
func (env *Env) LiveWritable(module string) error {
	if env.Roots.CheckWrite() == nil {
		return nil
	}
	mods, _ := env.enabledModules()
	if !slices.ContainsFunc(mods, func(m *manifest.Module) bool { return m.ID == module }) {
		return fmt.Errorf("%w (%s is not enabled for this host)", root.ErrLiveWrite, module)
	}
	return nil
}

func (env *Env) RefuseOrFail(err error) int {
	env.Out.Note("error", "%v", err)
	if errors.Is(err, root.ErrLiveWrite) {
		return env.Out.Finish(ExitRefused, nil)
	}
	return env.Out.Finish(ExitFailed, nil)
}

// schemeNames lists schemes/*.toml by name, sorted, then "dynamic", as overdrive-theme --list did.
func (env *Env) schemeNames() []string {
	entries, _ := os.ReadDir(filepath.Join(env.themeDir(), "schemes"))
	var names []string
	for _, e := range entries {
		if n, ok := strings.CutSuffix(e.Name(), ".toml"); ok && !e.IsDir() {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	if !slices.Contains(names, "dynamic") {
		names = append(names, "dynamic")
	}
	return names
}

// selectedScheme is shell.json's style.scheme, "signal" when it cannot be read.
func (env *Env) selectedScheme() string {
	b, err := os.ReadFile(filepath.Join(env.themeDir(), "shell.json"))
	if err != nil {
		return "signal"
	}
	var cfg struct {
		Style struct {
			Scheme any `json:"scheme"`
		} `json:"style"`
	}
	if json.Unmarshal(b, &cfg) != nil {
		return "signal"
	}
	if s, ok := cfg.Style.Scheme.(string); ok {
		return s
	}
	return "signal"
}

type themeListData struct {
	Schemes []string `json:"schemes"`
	Current string   `json:"current"`
}

func themeList(env *Env, args []string) int {
	fs := env.Flags("theme list")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	d := themeListData{Schemes: env.schemeNames(), Current: env.selectedScheme()}
	for _, n := range d.Schemes {
		if n == d.Current {
			env.Out.Printf("%s\n", env.Out.paint(green, "* "+n))
		} else {
			env.Out.Printf("  %s\n", n)
		}
	}
	return env.Out.Finish(ExitOK, d)
}

func themeSet(env *Env, args []string) int {
	fs := env.Flags("theme set")
	noReload := fs.Bool("no-reload", false, "render only; do not reload Hyprland, kitty or Zen")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Stderr, "overdrive theme set: name exactly one scheme (see theme list)")
		return ExitUsage
	}
	if err := env.themeWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	name := fs.Arg(0)
	if name != "dynamic" {
		if st, err := os.Stat(env.schemePath(name)); err != nil || !st.Mode().IsRegular() {
			env.Out.Note("error", "no scheme %s (see theme list)", name)
			return env.Out.Finish(ExitFailed, nil)
		}
	}
	if err := env.setShellScheme(name); err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	return env.themeRenderReport(name, !*noReload)
}

// setShellScheme writes style.scheme into shell.json, where the shell keeps it. The shell
// writes the file sorted with four-space indents, and so does this; it reloads on change.
func (env *Env) setShellScheme(name string) error {
	path := filepath.Join(env.themeDir(), "shell.json")
	cfg := map[string]any{}
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber() // keeps 0.92 as written
		if err := dec.Decode(&cfg); err != nil {
			return fmt.Errorf("%s: %w", env.Roots.ContractVars(path), err)
		}
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}
	style, _ := cfg["style"].(map[string]any)
	if style == nil {
		style = map[string]any{}
		cfg["style"] = style
	}
	style["scheme"] = name
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetIndent("", "    ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(cfg); err != nil {
		return err
	}
	if env.Global.DryRun {
		env.Out.Printf("would set style.scheme = %s in %s\n", name, env.Roots.ContractVars(path))
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsops.WriteInPlace(theme.WriteThrough(path), out.Bytes(), fileMode(path))
}

var schemeName = regexp.MustCompile(`^[a-z0-9-]+$`)

func themeNew(env *Env, args []string) int {
	fs := env.Flags("theme new")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	a := fs.Args()
	if len(a) != 2 && len(a) != 3 || !schemeName.MatchString(a[0]) {
		fmt.Fprintln(env.Stderr, "usage: overdrive theme new NAME HUE|mono [BASE_HUE]  (NAME: a-z, 0-9, -)")
		return ExitUsage
	}
	// dynamic.toml would never be read, and signal is the base every scheme derives from
	if a[0] == "dynamic" || a[0] == "signal" {
		fmt.Fprintf(env.Stderr, "overdrive theme new: %s is reserved; pick another name\n", a[0])
		return ExitUsage
	}
	var accent, baseHue *float64
	if a[1] != "mono" {
		v, err := parseHue(a[1])
		if err != nil {
			fmt.Fprintf(env.Stderr, "overdrive theme new: HUE: %v\n", err)
			return ExitUsage
		}
		accent = &v
	}
	if len(a) == 3 {
		v, err := parseHue(a[2])
		if err != nil {
			fmt.Fprintf(env.Stderr, "overdrive theme new: BASE_HUE: %v\n", err)
			return ExitUsage
		}
		baseHue = &v
		if accent == nil {
			env.Out.Note("warn", "mono ignores BASE_HUE")
		}
	}
	if err := env.themeWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	base, err := theme.LoadScheme(env.schemePath("signal"))
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	s, err := theme.Derive(base, accent, baseHue)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, nil)
	}
	path := env.schemePath(a[0])
	data := map[string]string{"scheme": a[0], "path": env.Roots.ContractVars(path)}
	if env.Global.DryRun {
		env.Out.Printf("would write %s\n", data["path"])
		return env.Out.Finish(ExitOK, data)
	}
	if err := fsops.WriteInPlace(theme.WriteThrough(path), s.Marshal(a[0]), fileMode(path)); err != nil {
		env.Out.Note("error", "%v", err)
		return env.Out.Finish(ExitFailed, data)
	}
	env.Out.Printf("wrote %s\n", data["path"])
	return env.Out.Finish(ExitOK, data)
}

func parseHue(s string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%q is not a number of degrees", s)
	}
	return v, nil
}

func themeRenderCmd(env *Env, args []string) int {
	fs := env.Flags("theme render")
	noReload := fs.Bool("no-reload", false, "render only; do not reload Hyprland, kitty or Zen")
	scheme := fs.String("scheme", "", "render this scheme without saving the choice (the shell saves its own)")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(env.Stderr, "overdrive theme render: unexpected argument %q (theme set NAME picks a scheme)\n", fs.Arg(0))
		return ExitUsage
	}
	if err := env.themeWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	name := *scheme
	if name == "" {
		name = env.selectedScheme()
	}
	return env.themeRenderReport(name, !*noReload)
}

// themeRenderIfDynamic re-renders after the wallpaper changed, when the scheme follows it.
func (env *Env) ThemeRenderIfDynamic() error {
	if env.selectedScheme() != "dynamic" {
		return nil
	}
	_, err := env.renderTheme("dynamic", true)
	return err
}

type themeOutput struct {
	Template string `json:"template"`
	Dest     string `json:"dest"`
	src      string
	base     string // the root the dest hangs from; broken links below it are cleared
	origin   string // the extension it comes from, or ""
	module   string // the module that declares it; "" for the legacy targets
}

type themeRender struct {
	Scheme   string        `json:"scheme"`
	Targets  string        `json:"targets"` // "modules" or "legacy"
	Outputs  []themeOutput `json:"outputs"`
	Palette  string        `json:"palette"`
	Reloaded []string      `json:"reloaded"`
	Hooks    []string      `json:"hooks,omitempty"` // render hooks that ran, by module
	DryRun   bool          `json:"dry_run,omitempty"`
}

func (env *Env) themeRenderReport(name string, reload bool) int {
	r, err := env.renderTheme(name, reload)
	if r != nil {
		verb := ""
		if r.DryRun {
			verb = "would write "
		}
		for _, o := range r.Outputs {
			env.Out.Printf("%s%s -> %s\n", verb, o.Template, o.Dest)
		}
	}
	if err != nil {
		return env.RefuseOrFail(err)
	}
	return env.Out.Finish(ExitOK, r)
}

// renderTheme renders every template for the named scheme, writes palette.json, then reloads
// the apps unless told not to or in a sandbox. Every template renders before anything is
// written, so an error leaves the old theme whole.
func (env *Env) renderTheme(name string, reload bool) (*themeRender, error) {
	if err := env.themeWritable(); err != nil {
		return nil, err
	}
	base, err := theme.LoadScheme(env.schemePath("signal"))
	if err != nil {
		return nil, err
	}
	palette, name, err := env.schemePalette(name, base)
	if err != nil {
		return nil, err
	}
	targets, hooks, source, err := env.themeTargets()
	if err != nil {
		return nil, err
	}
	texts := make([][]byte, len(targets))
	cache := map[string]string{}
	for i, t := range targets {
		text, ok := cache[t.src]
		if !ok {
			tmpl, err := theme.ReadTemplate(t.src)
			if err != nil {
				return nil, err
			}
			if text, err = theme.Render(tmpl, palette, t.Template); err != nil {
				return nil, err
			}
			cache[t.src] = text
		}
		texts[i] = []byte(text)
	}
	palettePath := filepath.Join(env.Roots.State, "overdrive", "palette.json")
	r := &themeRender{Scheme: name, Targets: source, Palette: env.Roots.ContractVars(palettePath),
		Reloaded: []string{}, DryRun: env.Global.DryRun}
	var written []themeOutput
	defer func() {
		if err := env.recordGenerated(written); err != nil {
			env.Out.Note("warn", "theme outputs not recorded in the ledger: %v", err)
		}
	}()
	for i, t := range targets {
		if !env.Global.DryRun {
			if err := env.writeThemeFile(t, texts[i]); err != nil {
				if t.origin == "" {
					return r, err
				}
				// one extension's bad output must not half-apply the theme for the rest
				env.Out.Note("warn", "%v", err)
				continue
			}
		}
		r.Outputs = append(r.Outputs, themeOutput{Template: t.Template, Dest: env.Roots.ContractVars(t.Dest)})
		if t.module != "" && !env.Global.DryRun {
			written = append(written, t)
		}
	}
	if env.Global.DryRun {
		return r, nil
	}
	if err := env.writeThemeFile(themeOutput{Dest: palettePath, base: env.Roots.State}, palette.PaletteJSON(name)); err != nil {
		return r, err
	}
	if reload && !env.Roots.Sandbox {
		r.Reloaded = env.themeReload(palette)
	}
	r.Hooks = env.runRenderHooks(hooks, name, palettePath)
	return r, nil
}

// recordGenerated puts the module outputs a render wrote in the ledger, so a plan removes them
// with their module. A path the ledger gives to something else is left alone.
func (env *Env) recordGenerated(outs []themeOutput) error {
	if len(outs) == 0 {
		return nil
	}
	path := filepath.Join(env.Roots.State, "overdrive", "ledger.json")
	l, err := ledger.Load(path)
	if err != nil {
		return err
	}
	for _, o := range outs {
		p := env.Roots.ContractVars(o.Dest)
		if prev, ok := l.Get(p); ok && (prev.Kind != ledger.KindGenerated || prev.Module != o.module) {
			env.Out.Note("warn", "%s is also deployed by %s; not recorded for %s", p, prev.Module, o.module)
			continue
		}
		sum, err := fsops.HashFile(o.Dest)
		if err != nil {
			return err
		}
		l.Put(ledger.Entry{Path: p, Kind: ledger.KindGenerated, Module: o.module, SHA256: sum, WrittenAt: time.Now()})
	}
	return l.Save(path)
}

// renderHook is an enabled module's hooks.after_render.
type renderHook struct{ module, path string }

// runRenderHooks runs each hook in turn with a time limit; a failing one is only a warning.
func (env *Env) runRenderHooks(hooks []renderHook, scheme, palette string) []string {
	var ran []string
	for _, h := range hooks {
		ctx, cancel := context.WithTimeout(env.Ctx, renderHookLimit)
		_, err := env.Run.Output(ctx, "/usr/bin/env", "OVERDRIVE_SCHEME="+scheme, "OVERDRIVE_PALETTE="+palette, h.path)
		cancel()
		if err != nil {
			env.Out.Note("warn", "%s: render hook failed: %v", h.module, err)
			continue
		}
		ran = append(ran, h.module)
	}
	return ran
}

const renderHookLimit = 30 * time.Second

// schemePalette resolves a scheme name to its colours, falling back to signal as the script did.
func (env *Env) schemePalette(name string, base *theme.Scheme) (*theme.Scheme, string, error) {
	if name == "dynamic" {
		link := filepath.Join(env.Roots.State, "overdrive", "wallpaper")
		wall, err := filepath.EvalSymlinks(link)
		if err == nil {
			var st os.FileInfo
			if st, err = os.Stat(wall); err == nil && !st.Mode().IsRegular() {
				err = errors.New("not a file")
			}
		}
		if err != nil {
			env.Out.Note("warn", "no wallpaper saved; using the signal scheme")
			return base, name, nil
		}
		out, err := env.Run.Output(env.Ctx, "magick", wall+"[0]", "-resize", "96x96^", "-colors", "10",
			"-depth", "8", "-format", "%c", "histogram:info:-")
		if err != nil {
			return nil, "", fmt.Errorf("magick: %w", err)
		}
		s, err := theme.Dynamic(out, base)
		return s, name, err
	}
	path := env.schemePath(name)
	if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
		s, err := theme.LoadScheme(path)
		return s, name, err
	}
	env.Out.Note("warn", "no scheme %s; using signal", name)
	return base, "signal", nil
}

// themeTargets are Overdrive's own targets, then the enabled extension modules'. Overdrive's
// come from its modules' [[theme]] entries, or until the theme module is cut over from the
// legacy targets.toml beside the schemes. Two targets may not share a destination.
func (env *Env) themeTargets() ([]themeOutput, []renderHook, string, error) {
	mods, hooks, err := env.moduleThemeTargets()
	if err != nil {
		return nil, nil, "", err
	}
	var own, ext []themeOutput
	for _, o := range mods {
		if o.origin == "" {
			own = append(own, o)
		} else {
			ext = append(ext, o)
		}
	}
	source := "modules"
	if len(own) == 0 {
		if own, err = env.legacyTargets(); err != nil {
			return nil, nil, "", err
		}
		source = "legacy"
	}
	out := append(own, ext...)
	seen := map[string]string{}
	for _, o := range out {
		if prev, dup := seen[o.Dest]; dup {
			return nil, nil, "", fmt.Errorf("%s is rendered from both %s and %s", env.Roots.ContractVars(o.Dest), prev, o.Template)
		}
		seen[o.Dest] = o.Template
	}
	return out, hooks, source, nil
}

func (env *Env) legacyTargets() ([]themeOutput, error) {
	dir := env.themeDir()
	b, err := os.ReadFile(filepath.Join(dir, "targets.toml"))
	if err != nil {
		return nil, err
	}
	legacy, err := theme.ParseLegacyTargets(b)
	if err != nil {
		return nil, err
	}
	var out []themeOutput
	for _, t := range legacy {
		for _, o := range t.Outputs {
			if !filepath.IsLocal(o) {
				return nil, fmt.Errorf("targets.toml: %s: %q must stay under $XDG_CONFIG_HOME", t.Template, o)
			}
			out = append(out, themeOutput{Template: t.Template, Dest: filepath.Join(env.Roots.Config, o),
				src: filepath.Join(dir, "templates", t.Template), base: env.Roots.Config})
		}
	}
	return out, nil
}

func (env *Env) moduleThemeTargets() ([]themeOutput, []renderHook, error) {
	h, err := manifest.LoadHost(filepath.Join(env.themeDir(), "host.toml"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	dir, checkout := env.Roots.SysPath("usr/share/overdrive"), ""
	if h.Mode == "dev" {
		checkout = h.Checkout
		if rest, ok := strings.CutPrefix(checkout, "~/"); ok {
			checkout = filepath.Join(env.Roots.Home, rest)
		}
		dir = checkout
	}
	repo, err := env.loadModules(h, dir, checkout, true)
	if err != nil {
		return nil, nil, err
	}
	info := hw.Detect(env.Roots)
	if h.Hardware != nil {
		info = *h.Hardware
	}
	res, err := repo.Resolve(h, info)
	if err != nil {
		return nil, nil, err
	}
	var out []themeOutput
	var hooks []renderHook
	for _, m := range res.Enabled {
		for _, t := range m.Theme {
			dest, err := env.Roots.ExpandVars(t.Dest)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: theme %s: %w", m.ID, t.Template, err)
			}
			v, _, _ := strings.Cut(t.Dest, "/")
			base, err := env.Roots.ExpandVars(v)
			if err != nil {
				return nil, nil, err
			}
			out = append(out, themeOutput{Template: t.Template, Dest: dest,
				src: filepath.Join(m.Dir, "theme", t.Template), base: base, origin: m.Origin, module: m.ID})
		}
		if m.Hooks.AfterRender != "" {
			hooks = append(hooks, renderHook{m.ID, filepath.Join(m.Dir, filepath.FromSlash(m.Hooks.AfterRender))})
		}
	}
	return out, hooks, nil
}

// writeThemeFile writes through a symlinked output, and first clears dangling links on the way
// down from base: a folder that left the repo would otherwise block the mkdir. An extension's
// output is written only to a plain file, never through a link (ADR 0014).
func (env *Env) writeThemeFile(o themeOutput, data []byte) error {
	base, dest := o.base, o.Dest
	if st, err := os.Lstat(dest); o.origin != "" && err == nil && st.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%s is a link; extension %s writes theme files only to plain files", env.Roots.ContractVars(dest), o.origin)
	}
	if rel, err := filepath.Rel(base, dest); err == nil && filepath.IsLocal(rel) {
		p := base
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			p = filepath.Join(p, part)
			if st, err := os.Lstat(p); err == nil && st.Mode()&fs.ModeSymlink != 0 {
				if o.origin != "" && p != dest {
					return fmt.Errorf("%s is a link; extension %s writes theme files only below plain folders", env.Roots.ContractVars(p), o.origin)
				}
				if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
					if err := os.Remove(p); err != nil {
						return err
					}
					env.Out.Note("warn", "removed broken link %s", env.Roots.ContractVars(p))
				}
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if o.origin != "" {
		// replaced by rename, so a link put there after the check is replaced, not followed
		return fsops.WriteFile(dest, data, fileMode(dest))
	}
	return fsops.WriteInPlace(theme.WriteThrough(dest), data, fileMode(dest))
}

// fileMode keeps an existing file's permissions; new files are 0644.
func fileMode(path string) fs.FileMode {
	if st, err := os.Stat(path); err == nil {
		return st.Mode().Perm()
	}
	return 0o644
}

// themeReload makes the running apps pick up the new colours; each step is best effort.
func (env *Env) themeReload(palette *theme.Scheme) []string {
	var done []string
	if err := env.Call("compositor", "reload"); err == nil {
		done = append(done, "compositor")
	}
	// pkill exits 1 when no kitty runs
	if _, err := env.Run.Output(env.Ctx, "pkill", "-USR1", "-x", "kitty"); err == nil {
		done = append(done, "kitty")
	}
	zen := filepath.Join(env.Roots.Config, "zen")
	accent := ""
	if t := palette.Table("ui"); t != nil {
		accent, _ = t.Get("accent")
	}
	if _, err := os.Stat(filepath.Join(zen, "profiles.ini")); err == nil && accent != "" {
		_, notes, err := theme.StyleZen(zen, filepath.Join(env.themeDir(), "zen"), accent)
		for _, n := range notes {
			env.Out.Note("warn", "zen: %s", n)
		}
		if err != nil {
			env.Out.Note("warn", "zen: %v", err)
		} else {
			done = append(done, "zen")
		}
	}
	if done == nil {
		done = []string{}
	}
	return done
}

// renderNewTemplates renders the theme once when an enabled module's template has never been
// written, so a newly added one does not wait for the next scheme change.
func (env *Env) renderNewTemplates(res *manifest.Resolution) {
	for _, m := range res.Enabled {
		for _, t := range m.Theme {
			dest, err := env.Roots.ExpandVars(t.Dest)
			if err != nil {
				continue
			}
			if _, err := os.Lstat(dest); err == nil {
				continue
			}
			if _, err := env.renderTheme(env.selectedScheme(), true); err != nil {
				env.Out.Note("warn", "rendering the theme for new templates: %v", err)
			}
			return
		}
	}
}
