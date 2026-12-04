package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"overdrive/internal/devcheck"
)

func init() {
	register(command{name: "dev", summary: "developer checks: check, commit-msg", run: cmdDev})
}

func cmdDev(env *Env, args []string) int {
	if len(args) == 0 {
		return unknownSub(env, "dev", args, "check", "commit-msg", "cutover")
	}
	switch args[0] {
	case "check":
		return devCheck(env, args[1:])
	case "commit-msg":
		return devCommitMsg(env, args[1:])
	case "cutover":
		return devCutover(env, args[1:])
	}
	return unknownSub(env, "dev", args, "check", "commit-msg", "cutover")
}

func devCheck(env *Env, args []string) int {
	fset := env.flags("dev check")
	staged := fset.Bool("staged", false, "check staged files and scan the staged diff")
	strict := fset.Bool("strict", false, "a missing tool is an error (CI)")
	rng := fset.String("range", "", "scan the added lines of git diff A..B")
	if code, ok := parse(fset, args); !ok {
		return code
	}
	repo, err := devcheck.TopLevel(env.Ctx, env.Run)
	if err != nil || repo == "" {
		fmt.Fprintf(env.Stderr, "overdrive dev check: not inside a git repository: %v\n", err)
		return ExitFailed
	}

	var files []string
	switch {
	case fset.NArg() > 0:
		files, err = expand(repo, fset.Args())
		if err != nil {
			fmt.Fprintf(env.Stderr, "overdrive dev check: %v\n", err)
			return ExitUsage
		}
	case *staged:
		files, err = devcheck.StagedFiles(env.Ctx, env.Run, repo)
	default:
		files, err = devcheck.TrackedFiles(env.Ctx, env.Run, repo)
	}
	if err != nil {
		fmt.Fprintf(env.Stderr, "overdrive dev check: listing files: %v\n", err)
		return ExitFailed
	}

	opts := devcheck.Options{Repo: repo, Files: files, Strict: *strict}
	if qt6 := env.Roots.SysPath("usr/lib/qt6/bin/qmllint"); env.Run.LookPath(qt6) {
		opts.QMLLint = qt6
	}
	res := devcheck.Check(env.Ctx, env.Run, opts)
	if *staged || *rng != "" {
		diff, err := devcheck.Diff(env.Ctx, env.Run, repo, *rng)
		if err != nil {
			fmt.Fprintf(env.Stderr, "overdrive dev check: reading the diff: %v\n", err)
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
	fset := env.flags("dev commit-msg")
	if code, ok := parse(fset, args); !ok {
		return code
	}
	if fset.NArg() != 1 {
		fmt.Fprintln(env.Stderr, "usage: overdrive dev commit-msg FILE")
		return ExitUsage
	}
	b, err := os.ReadFile(fset.Arg(0))
	if err != nil {
		fmt.Fprintf(env.Stderr, "overdrive dev commit-msg: %v\n", err)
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
