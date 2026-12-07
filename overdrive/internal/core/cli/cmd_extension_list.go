package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"overdrive/internal/core/manifest"
)

type extRow struct {
	Name     string   `json:"name"`
	URL      string   `json:"url"`
	Path     string   `json:"path"`
	Cloned   bool     `json:"cloned"`
	Modules  []string `json:"modules"`
	Incoming int      `json:"incoming"` // commits behind its upstream at the last fetch
}

// extensionList shows the host's extensions; it reads only, and fetches nothing.
func extensionList(env *Env, args []string) int {
	fs := env.Flags("extension list")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	s, code := env.load(false, true)
	if s == nil {
		return code
	}
	rows := []extRow{}
	for name, e := range s.host.Extensions {
		r := extRow{Name: name, URL: e.URL, Path: env.extensionPath(name, e), Modules: []string{}}
		_, err := os.Stat(r.Path)
		r.Cloned = err == nil
		for id, m := range s.repo.Modules {
			if m.Origin == name {
				r.Modules = append(r.Modules, id)
			}
		}
		sort.Strings(r.Modules)
		if r.Cloned {
			out, _ := env.Run.Output(env.Ctx, "git", "-C", r.Path, "rev-list", "--count", "HEAD..@{u}")
			r.Incoming, _ = strconv.Atoi(strings.TrimSpace(out))
		}
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	o := env.Out
	if len(rows) == 0 {
		o.Printf("no extensions (overdrive extension add URL)\n")
	}
	for _, r := range rows {
		state := fmt.Sprintf("%d modules", len(r.Modules))
		if !r.Cloned {
			state = o.paint(yellow, "not cloned yet: overdrive apply clones it")
		} else if r.Incoming > 0 {
			state += o.paint(yellow, fmt.Sprintf(", %d incoming", r.Incoming))
		}
		o.Printf("%-12s %s  %s\n", r.Name, env.Roots.ContractVars(r.Path), state)
	}
	return o.Finish(ExitOK, rows)
}

// extensionRemove drops an extension from the host file; its modules leave with the apply. The
// clone stays unless --delete-clone, which needs the name typed.
func extensionRemove(env *Env, args []string) int {
	fs := env.Flags("extension remove")
	planOnly := fs.Bool("plan", false, "show the change and its plan, write nothing")
	delClone := fs.Bool("delete-clone", false, "also delete the extension's clone")
	confirm := fs.String("confirm", "", "the extension's name, typed (with --delete-clone)")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Stderr, "overdrive extension remove: name one extension")
		return ExitUsage
	}
	name := fs.Arg(0)
	var clone string
	code := env.changeHost(func(s *setup, data []byte) ([]byte, []string, error) {
		e, ok := s.host.Extensions[name]
		if !ok {
			return nil, nil, fmt.Errorf("the host file lists no extension %s", name)
		}
		clone = env.extensionPath(name, e)
		out, err := manifest.DeleteHostTable(data, "extensions."+name)
		if err != nil {
			return nil, nil, err
		}
		changes := []string{"extensions: drop " + name}
		ours := func(id string) bool { return strings.HasPrefix(id, name+"/") }
		for key, list := range map[string][]string{"enable": s.host.Enable, "disable": s.host.Disable} {
			if !slices.ContainsFunc(list, ours) {
				continue
			}
			left := slices.DeleteFunc(slices.Clone(list), ours)
			if out, err = manifest.SetHostKey(out, key, manifest.TOMLList(left)); err != nil {
				return nil, nil, err
			}
			changes = append(changes, key+": drop "+name+"/…")
		}
		if *delClone {
			// Only clones Overdrive made: a path the user named may be a project of theirs, or $HOME.
			base := filepath.Join(env.Roots.Data, "overdrive", "extensions") + string(filepath.Separator)
			if !strings.HasPrefix(clone, base) {
				return nil, nil, fmt.Errorf("--delete-clone only deletes clones under %s; %s is yours to delete", env.Roots.ContractVars(base), env.Roots.ContractVars(clone))
			}
			if err := env.typed(*confirm, name, "its clone "+env.Roots.ContractVars(clone)+" is deleted, with any commits not pushed"); err != nil {
				return nil, nil, err
			}
		}
		return out, changes, nil
	}, *planOnly, false)
	if code != ExitOK || !*delClone || clone == "" {
		return code
	}
	if err := os.RemoveAll(clone); err != nil {
		fmt.Fprintf(env.Stderr, "deleting the clone: %v\n", err)
		return ExitFailed
	}
	if !env.Out.JSON() {
		fmt.Fprintf(env.Stdout, "deleted %s\n", env.Roots.ContractVars(clone))
	}
	return code
}
