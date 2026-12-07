package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"overdrive/internal/core/devcheck"
	"overdrive/internal/core/manifest"
)

func init() {
	Register(Command{Name: "dev", Summary: "developer checks: check, commit-msg", Run: cmdDev})
}

func cmdDev(env *Env, args []string) int {
	if len(args) == 0 {
		return UnknownSub(env, "dev", args, "check", "commit-msg")
	}
	switch args[0] {
	case "check":
		return devCheck(env, args[1:])
	case "commit-msg":
		return devCommitMsg(env, args[1:])
	}
	return UnknownSub(env, "dev", args, "check", "commit-msg")
}

func devCheck(env *Env, args []string) int {
	fset := env.Flags("dev check")
	staged := fset.Bool("staged", false, "check staged files and scan the staged diff")
	strict := fset.Bool("strict", false, "a missing tool is an error (CI)")
	rng := fset.String("range", "", "scan the added lines of git diff A..B")
	if code, ok := Parse(fset, args); !ok {
		return code
	}
	repo, err := devcheck.TopLevel(env.Ctx, env.Run)
	if err != nil || repo == "" {
		fmt.Fprintf(env.Errw(), "overdrive dev check: not inside a git repository: %v\n", err)
		return ExitFailed
	}

	var files []string
	switch {
	case fset.NArg() > 0:
		files, err = expand(repo, fset.Args())
		if err != nil {
			fmt.Fprintf(env.Errw(), "overdrive dev check: %v\n", err)
			return ExitUsage
		}
	case *staged:
		files, err = devcheck.StagedFiles(env.Ctx, env.Run, repo)
	default:
		files, err = devcheck.TrackedFiles(env.Ctx, env.Run, repo)
	}
	if err != nil {
		fmt.Fprintf(env.Errw(), "overdrive dev check: listing files: %v\n", err)
		return ExitFailed
	}

	opts := devcheck.Options{Repo: repo, Files: files, Strict: *strict}
	if qt6 := env.Roots.SysPath("usr/lib/qt6/bin/qmllint"); env.Run.LookPath(qt6) {
		opts.QMLLint = qt6
	}
	res := devcheck.Check(env.Ctx, env.Run, opts)
	// The installed build skips unknown keys in Overdrive's manifests (readModules), so this is
	// where a typo in one is caught. Like the linters, it reads the working tree.
	if slices.ContainsFunc(files, func(f string) bool {
		return path.Base(f) == "module.toml" || f == "extension.toml" || (path.Dir(f) == "profiles" && strings.HasSuffix(f, ".toml"))
	}) {
		if err := env.checkManifests(repo); err != nil {
			for _, l := range strings.Split(err.Error(), "\n") {
				res.Problems = append(res.Problems, devcheck.Problem{Tool: "manifest", Severity: devcheck.SevError, Message: l})
			}
		}
	}
	if *staged || *rng != "" {
		diff, err := devcheck.Diff(env.Ctx, env.Run, repo, *rng)
		if err != nil {
			fmt.Fprintf(env.Errw(), "overdrive dev check: reading the diff: %v\n", err)
			return ExitFailed
		}
		res.Problems = append(res.Problems, devcheck.ScanDiff(diff, devcheck.Denylist(env.Ctx, env.Run, repo))...)
	}

	o := env.Out
	for _, p := range res.Problems {
		o.Printf("%s\n", p)
	}
	errs, warns := res.Count(devcheck.SevError), res.Count(devcheck.SevWarn)
	o.Printf("checked %d files: %d errors, %d warnings\n", res.Checked, errs, warns)
	code := ExitOK
	if errs > 0 {
		code = ExitFailed
	}
	return o.Finish(code, res)
}

// expand turns paths and directories into repo-relative file paths.
func expand(repo string, paths []string) ([]string, error) {
	var out []string
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(repo, abs)
		if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
			return nil, fmt.Errorf("%s is outside the repository", p)
		}
		err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			r, _ := filepath.Rel(repo, path)
			out = append(out, r)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func devCommitMsg(env *Env, args []string) int {
	fset := env.Flags("dev commit-msg")
	if code, ok := Parse(fset, args); !ok {
		return code
	}
	if fset.NArg() != 1 {
		fmt.Fprintln(env.Errw(), "usage: overdrive dev commit-msg FILE")
		return ExitUsage
	}
	b, err := os.ReadFile(fset.Arg(0))
	if err != nil {
		fmt.Fprintf(env.Errw(), "overdrive dev commit-msg: %v\n", err)
		return ExitFailed
	}
	reasons := devcheck.CommitMsg(string(b))
	for _, r := range reasons {
		env.Out.Note("error", "commit message: %s", r)
	}
	code := ExitOK
	if len(reasons) > 0 {
		code = ExitFailed
	}
	if reasons == nil {
		reasons = []string{}
	}
	return env.Out.Finish(code, struct {
		OK      bool     `json:"ok"`
		Reasons []string `json:"reasons"`
	}{len(reasons) == 0, reasons})
}

// checkManifests loads repo's manifests strictly: Overdrive's own tree, or, in an extension's
// repo, the extension against Overdrive's modules.
func (env *Env) checkManifests(repo string) error {
	if !fileExists(filepath.Join(repo, "extension.toml")) {
		_, err := manifest.LoadRepo(repo)
		return err
	}
	ef, err := manifest.ReadExtensionFile(filepath.Base(repo), repo)
	if err != nil {
		return err
	}
	public, _, err := env.publicModules()
	if err != nil {
		return fmt.Errorf("loading Overdrive's modules to check the extension against: %w", err)
	}
	_, err = public.AddExtension(ef.Name, repo)
	return err
}
