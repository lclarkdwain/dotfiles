package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/manifest"
)

// hostFix rewrites the host file for what the modules rename or no longer have (replaces): the
// fix for a checkout that already moved, which update otherwise offers before it pulls.
func hostFix(env *Env, args []string) int {
	fs := env.Flags("host fix")
	planOnly := fs.Bool("plan", false, "show the change and its plan, write nothing")
	noApply := fs.Bool("no-apply", false, "write the host file without applying")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(env.Stderr, "overdrive host fix: unexpected argument %q\n", fs.Arg(0))
		return ExitUsage
	}
	return env.changeHost(func(s *setup, data []byte) ([]byte, []string, error) {
		return fixedHost(s.repo, s.host, data, nil)
	}, *planOnly, *noApply)
}

// fixedHost is data with repo's HostFix applied, one key's line at a time.
func fixedHost(repo *manifest.Repo, h *manifest.Host, data []byte, keep func(string) bool) ([]byte, []string, error) {
	f, err := repo.FixHost(h, keep)
	if err != nil || len(f.Changes) == 0 {
		return data, nil, err
	}
	out := data
	for _, kv := range []struct {
		key      string
		old, now []string
	}{{"enable", h.Enable, f.Enable}, {"disable", h.Disable, f.Disable}} {
		if !slices.Equal(kv.old, kv.now) {
			if out, err = manifest.SetHostKey(out, kv.key, manifest.TOMLList(kv.now)); err != nil {
				return nil, nil, err
			}
		}
	}
	if f.Profile != h.Profile {
		if out, err = manifest.SetHostKey(out, "profile", strconv.Quote(f.Profile)); err != nil {
			return nil, nil, err
		}
	}
	return out, f.Changes, nil
}

// incomingTree extracts dir's rev into a temporary directory and returns it; swapped in tests.
var incomingTree = func(env *Env, dir, rev, name string) (string, error) {
	tmp, err := os.MkdirTemp("", "overdrive-incoming-")
	if err != nil {
		return "", err
	}
	tree, tar := filepath.Join(tmp, name), filepath.Join(tmp, "src.tar")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		os.RemoveAll(tmp)
		return "", err
	}
	for _, step := range [][]string{
		{"git", "-C", dir, "archive", "--format=tar", "-o", tar, rev},
		{"tar", "-xf", tar, "-C", tree},
	} {
		if out, err := env.Run.Output(env.Ctx, step[0], step[1:]...); err != nil {
			os.RemoveAll(tmp)
			return "", fmt.Errorf("%s: %v %s", step[0], err, out)
		}
	}
	os.Remove(tar)
	return tree, nil
}

// fixHostBeforePull checks the host file against the incoming commits before anything is
// snapshotted or pulled; stop says the run ends here with code.
func (env *Env) fixHostBeforePull(s *setup, u *updateRun, pulls []pull) (code int, stop bool) {
	dir := s.checkout
	saved := env.previews
	env.previews = map[string]string{}
	for k, v := range saved {
		env.previews[k] = v
	}
	var tmps []string
	defer func() {
		env.previews = saved
		for _, t := range tmps {
			os.RemoveAll(filepath.Dir(t))
		}
	}()
	for _, p := range pulls {
		name := p.Ext
		if name == "" {
			name = "overdrive"
		}
		tree, err := incomingTree(env, p.Dir, "@{u}", name)
		if err != nil {
			return u.finish(ExitFailed, "reading the incoming "+p.Name+": "+err.Error()), true
		}
		tmps = append(tmps, tree)
		if p.Ext == "" {
			dir = tree
		} else {
			env.previews[p.Ext] = tree
		}
	}
	return env.fixHostAgainst(s, u, dir, env.uncommittedModule(s), "Rewrite the host file and pull?", "nothing pulled")
}

// uncommittedModule reports modules that exist in the working tree but not in its HEAD: an
// incoming tree, which has commits only, lacks them, and that does not make them removed.
func (env *Env) uncommittedModule(s *setup) func(string) bool {
	return func(id string) bool {
		m := s.repo.Modules[id]
		if m == nil {
			return false
		}
		top := s.checkout
		if m.Origin != "" {
			top = env.extensionPath(m.Origin, s.host.Extensions[m.Origin])
		}
		top, err1 := filepath.EvalSymlinks(top)
		dir, err2 := filepath.EvalSymlinks(m.Dir)
		if err1 != nil || err2 != nil {
			return false
		}
		rel, err := filepath.Rel(top, filepath.Join(dir, "module.toml"))
		if err != nil || !filepath.IsLocal(rel) {
			return false
		}
		// empty output with no error is the one answer that means "not in HEAD"
		out, err := env.gitIn(top, "ls-tree", "--name-only", "HEAD", "--", filepath.ToSlash(rel))
		return err == nil && out == ""
	}
}

// fixHostAgainst asks to rewrite the host file for the modules in dir; on yes u.writeHost holds the write.
func (env *Env) fixHostAgainst(s *setup, u *updateRun, dir string, keep func(string) bool, question, declined string) (code int, stop bool) {
	repo, err := env.loadModules(s.host, dir, s.checkout, true)
	if err != nil {
		return u.finish(ExitFailed, "loading the incoming modules: "+err.Error()), true
	}
	path := env.hostPath()
	old, err := os.ReadFile(path)
	if err != nil {
		return u.finish(ExitFailed, err.Error()), true
	}
	text, changes, err := fixedHost(repo, s.host, old, keep)
	if err != nil {
		return u.finish(ExitRefused, err.Error()+"; "+declined), true
	}
	if len(changes) == 0 {
		return 0, false
	}
	o := env.Out
	o.Printf("the incoming commits rename or remove what the host file names:\n%s\n", indent(strings.Join(changes, "\n")))
	ok, err := env.askYes("host-fix", question, true)
	if err != nil {
		return u.finish(ExitRefused, err.Error()+"; "+declined), true
	}
	if !ok {
		return u.finish(ExitRefused, "host file not rewritten; "+declined), true
	}
	nh, err := manifest.LoadHostBytes(text)
	if err != nil {
		return u.finish(ExitFailed, "the rewrite would break the host file: "+err.Error()), true
	}
	s.host = nh
	u.writeHost = func() error {
		backup, err := env.backupHost(old)
		if err != nil {
			return err
		}
		st, err := os.Stat(path)
		if err == nil {
			err = fsops.WriteFile(path, text, st.Mode().Perm())
		}
		if err == nil {
			o.Printf("wrote %s (old copy: %s)\n", env.Roots.ContractVars(path), env.Roots.ContractVars(backup))
		}
		return err
	}
	return 0, false
}
