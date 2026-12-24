package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"overdrive/internal/core/manifest"
	"overdrive/internal/core/pkgbuild"
	"overdrive/internal/core/update"
)

// aurTrust is the public AUR trust list with the cloned extensions' lists beside it. Where both
// name a package the public entry wins; an extension entry may not pin a commit.
func (env *Env) aurTrust(s *setup) (map[string]pkgbuild.Trust, error) {
	trust, err := pkgbuild.LoadTrust(filepath.Join(s.repo.Root, "packaging", "aur-trust.toml"))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(s.host.Extensions))
	for n := range s.host.Extensions {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		file := filepath.Join(env.extensionPath(n, s.host.Extensions[n]), "aur-trust.toml")
		if _, err := os.Stat(file); err != nil {
			continue
		}
		ext, err := pkgbuild.LoadTrust(file)
		if err != nil {
			env.Out.Note("warn", "extension %s: its AUR trust list is not used: %v", n, err)
			continue
		}
		for pkg, t := range ext {
			switch _, public := trust[pkg]; {
			case public:
			case t.Commit != "":
				env.Out.Note("warn", "extension %s: trust entry %s pins a commit, which only Overdrive's list may; ignored", n, pkg)
			default:
				trust[pkg] = t
			}
		}
	}
	return trust, nil
}

// extensionAUR lists the AUR packages enabled extension modules name that no system module does.
func extensionAUR(repo *manifest.Repo, res *manifest.Resolution) []string {
	system := map[string]bool{}
	for _, m := range repo.Modules {
		if m.Scope == manifest.System {
			for _, p := range m.Packages.AUR {
				system[p] = true
			}
		}
	}
	var out []string
	for _, m := range res.Enabled {
		for _, p := range m.Packages.AUR {
			if m.Origin != "" && !system[p] && !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	sort.Strings(out)
	return out
}

// sameHands asks before AUR packages that modules need are built, if one is no longer maintained
// by whoever it was reviewed under, or the AUR does not say. --yes never answers it.
func (env *Env) sameHands(s *setup, names []string) bool {
	if len(names) == 0 || env.Roots.Sandbox {
		return true
	}
	trust, err := env.aurTrust(s)
	if err != nil {
		env.Out.Note("error", "%v", err)
		return false
	}
	current, err := update.FetchMaintainers(env.Ctx, names)
	if err != nil {
		env.Out.Note("warn", "cannot ask the AUR who maintains %s now (%v)", strings.Join(names, ", "), err)
		return env.confirmYes("Go on to their build scripts?")
	}
	ok := true
	for _, n := range names {
		if was, now := trust[n].Maintainer, current[n]; now != was {
			env.Out.Note("warn", "%s is now maintained by %s, not by %s as reviewed", n, maintainerName(now), maintainerName(was))
			ok = false
		}
	}
	return ok || env.confirmYes("Go on to their build scripts?")
}

// offerAUR asks to install extensions' AUR packages that are missing. Only a typed yes installs,
// --yes never answers it, and paru runs with its own review (ADR 0014).
func (env *Env) offerAUR(repo *manifest.Repo, res *manifest.Resolution) {
	o := env.Out
	missing := env.missingPackages(extensionAUR(repo, res))
	if len(missing) == 0 || o.JSON() {
		return
	}
	list := strings.Join(missing, " ")
	o.Printf("extensions name AUR packages that are not installed: %s\n", list)
	if !IsTTY(env.Stdin) || env.Roots.Sandbox {
		o.Printf("to review and install them: paru -S %s\n", list)
		return
	}
	fmt.Fprintf(env.Stdout, "Review and install them with paru? [y/N] ")
	line, _ := bufio.NewReader(env.Stdin).ReadString('\n')
	if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
		return
	}
	if _, err := stepExec(env, append([]string{"paru", "-S"}, missing...), false); err != nil {
		o.Note("warn", "paru: %v", err)
	}
}
