package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"overdrive/internal/core/devcheck"
	"overdrive/internal/core/extapi"
	"overdrive/internal/core/manifest"
)

func init() {
	Register(Command{Name: "extension", Summary: "work with extensions (list, add, remove, check)", Run: cmdExtension})
}

func cmdExtension(env *Env, args []string) int {
	switch {
	case len(args) > 0 && args[0] == "check":
		return extensionCheck(env, args[1:])
	case len(args) > 0 && args[0] == "add":
		return extensionAdd(env, args[1:])
	case len(args) > 0 && args[0] == "list":
		return extensionList(env, args[1:])
	case len(args) > 0 && args[0] == "remove":
		return extensionRemove(env, args[1:])
	}
	return UnknownSub(env, "extension", args, "list", "add", "remove", "check")
}

type extCheckData struct {
	Name     string           `json:"name"`
	Path     string           `json:"path"`
	API      int              `json:"api"`
	Needs    int              `json:"needs"` // the lowest api its capabilities need
	Modules  []extCheckModule `json:"modules"`
	Warnings []string         `json:"warnings"`
	Errors   []string         `json:"errors"`
	Lint     devcheck.Result  `json:"lint"`
}

type extCheckModule struct {
	ID   string   `json:"id"`
	Uses []string `json:"uses"`
}

// extensionByName turns the name of an extension the host file lists into its folder; a path,
// or a name the host file does not list, is returned as given.
func (env *Env) extensionByName(arg string) string {
	if strings.ContainsRune(arg, os.PathSeparator) || arg == "." || arg == ".." {
		return arg
	}
	h, err := manifest.LoadHost(env.hostPath())
	if err != nil {
		return arg
	}
	if e, ok := h.Extensions[arg]; ok {
		return env.extensionPath(arg, e)
	}
	return arg
}

// extensionCheck loads an extension against this Overdrive, as apply would, and lints its files,
// for its author to run before pushing (ADR 0016).
func extensionCheck(env *Env, args []string) int {
	fset := env.Flags("extension check")
	if code, ok := Parse(fset, args); !ok {
		return code
	}
	if fset.NArg() > 1 {
		fmt.Fprintln(env.Stderr, "overdrive extension check: give at most one NAME or PATH")
		return ExitUsage
	}
	dir := "."
	if fset.NArg() == 1 {
		dir = env.extensionByName(fset.Arg(0))
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		fmt.Fprintf(env.Stderr, "overdrive extension check: %v\n", err)
		return ExitUsage
	}
	o := env.Out
	ef, err := manifest.ReadExtensionFile(filepath.Base(dir), dir)
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}
	data := extCheckData{Name: ef.Name, Path: env.Roots.ContractVars(dir), API: ef.API, Modules: []extCheckModule{}, Errors: []string{}}
	repo, checkout, err := env.publicModules()
	if err != nil {
		o.Note("error", "%v", err)
		return o.Finish(ExitFailed, nil)
	}
	data.Warnings, err = repo.AddExtension(ef.Name, dir)
	if err == nil {
		err = env.checkExtensions(repo, checkout, []string{dir})
	}
	if err != nil {
		data.Errors = strings.Split(err.Error(), "\n")
	}
	var ids []string
	for id, m := range repo.Modules {
		if m.Origin == ef.Name {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		uses := manifest.Uses(repo.Modules[id])
		for _, u := range uses {
			if c, ok := extapi.Lookup(u); ok && c.Since > data.Needs {
				data.Needs = c.Since
			}
		}
		data.Modules = append(data.Modules, extCheckModule{ID: id, Uses: uses})
	}
	data.Lint = devcheck.Check(env.Ctx, env.Run, devcheck.Options{Repo: dir, Files: extensionFiles(dir)})

	o.Printf("extension %s (api %d) at %s\n", data.Name, data.API, data.Path)
	for _, m := range data.Modules {
		o.Printf("  %-24s %s\n", m.ID, strings.Join(m.Uses, ", "))
	}
	for _, w := range data.Warnings {
		o.Printf("warn: %s\n", w)
	}
	for _, e := range data.Errors {
		o.Printf("error: %s\n", e)
	}
	for _, p := range data.Lint.Problems {
		o.Printf("%s\n", p)
	}
	lintErrs := data.Lint.Count(devcheck.SevError)
	o.Printf("lint: %d files, %d errors, %d warnings\n", data.Lint.Checked, lintErrs, data.Lint.Count(devcheck.SevWarn))
	code := ExitOK
	if len(data.Errors) > 0 || lintErrs > 0 {
		code = ExitFailed
	}
	return o.Finish(code, data)
}

// publicModules loads only Overdrive's own modules, from the dev checkout or the installed tree.
func (env *Env) publicModules() (*manifest.Repo, string, error) {
	dir, checkout := env.Roots.SysPath("usr/share/overdrive"), ""
	if h, err := manifest.LoadHost(filepath.Join(env.Roots.Config, "overdrive", "host.toml")); err == nil && h.Mode == "dev" {
		checkout = h.Checkout
		if rest, ok := strings.CutPrefix(checkout, "~/"); ok {
			checkout = filepath.Join(env.Roots.Home, rest)
		}
		dir = checkout
	}
	repo, err := env.readModules(dir)
	if err == nil {
		env.noteSkippedKeys(repo)
	}
	return repo, checkout, err
}

// extensionFiles lists an extension's files relative to dir, without .git.
func extensionFiles(dir string) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out
}
