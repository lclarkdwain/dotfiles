package manifest

import (
	"fmt"
	"slices"
	"strings"
)

// HostFix is how a host file has to change to load against a repo: names a module or profile
// replaces become the new ones, and modules the repo no longer has leave the lists.
type HostFix struct {
	Changes []string // one line each
	Enable  []string
	Disable []string
	Profile string
}

// FixHost computes h's HostFix against r. A profile that is gone with nothing replacing it is an
// error: there is no right one to pick. IDs of extensions r did not load are left alone.
func (r *Repo) FixHost(h *Host) (*HostFix, error) {
	modNew := map[string]string{}
	for _, id := range sortedIDs(r.Modules) {
		for _, old := range r.Modules[id].Replaces {
			modNew[old] = id
		}
	}
	f := &HostFix{Profile: h.Profile}
	fix := func(key string, list, other []string) []string {
		var out []string
		for _, id := range list {
			_, known := r.Modules[id]
			switch to, renamed := modNew[id]; {
			case known || !r.namespaceLoaded(id):
				out = append(out, id)
			case renamed && (slices.Contains(list, to) || slices.Contains(other, to) || slices.Contains(out, to)):
				f.Changes = append(f.Changes, fmt.Sprintf("%s: drop %s (renamed to %s, already listed)", key, id, to))
			case renamed:
				out = append(out, to)
				f.Changes = append(f.Changes, fmt.Sprintf("%s: %s → %s (renamed)", key, id, to))
			default:
				f.Changes = append(f.Changes, fmt.Sprintf("%s: drop %s (removed upstream)", key, id))
			}
		}
		return out
	}
	f.Enable = fix("enable", h.Enable, h.Disable)
	f.Disable = fix("disable", h.Disable, h.Enable)
	if _, ok := r.Profiles[h.Profile]; !ok {
		to := r.profileReplacing(h.Profile)
		if to == "" {
			return nil, fmt.Errorf("profile %s no longer exists and nothing replaces it; pick one with overdrive host profile NAME", h.Profile)
		}
		f.Profile = to
		f.Changes = append(f.Changes, fmt.Sprintf("profile: %s → %s (renamed)", h.Profile, to))
	}
	return f, nil
}

// namespaceLoaded reports whether id's tree is in r: Overdrive's own, or an extension r loaded.
// An extension that is not cloned yet says nothing about its IDs.
func (r *Repo) namespaceLoaded(id string) bool {
	ns, _, _ := strings.Cut(id, "/")
	if ns == "desktop" || ns == "system" {
		return true
	}
	for _, m := range r.Modules {
		if m.Origin == ns {
			return true
		}
	}
	return false
}

func (r *Repo) profileReplacing(name string) string {
	for _, n := range sortedKeys(r.Profiles) {
		if slices.Contains(r.Profiles[n].Replaces, name) {
			return n
		}
	}
	return ""
}

func (r *Repo) moduleReplacing(id string) string {
	for _, n := range sortedIDs(r.Modules) {
		if slices.Contains(r.Modules[n].Replaces, id) {
			return n
		}
	}
	return ""
}

// validateReplaces keeps replaces unambiguous: the old name is gone, one module or profile
// claims it, and an extension's module only replaces its own extension's IDs.
func validateReplaces(r *Repo) []error {
	var errs []error
	by := map[string]string{}
	for _, id := range sortedIDs(r.Modules) {
		m := r.Modules[id]
		for _, old := range m.Replaces {
			ns, _, _ := strings.Cut(old, "/")
			switch {
			case r.Modules[old] != nil:
				errs = append(errs, fmt.Errorf("module %s: replaces %s, which still exists", id, old))
			case by[old] != "":
				errs = append(errs, fmt.Errorf("module %s: replaces %s, which %s replaces too", id, old, by[old]))
			case m.Origin != "" && ns != m.Origin:
				errs = append(errs, fmt.Errorf("module %s: replaces %s, outside extension %s", id, old, m.Origin))
			case m.Origin == "" && ns != "desktop" && ns != "system":
				errs = append(errs, fmt.Errorf("module %s: replaces %s, which is not one of Overdrive's IDs", id, old))
			}
			by[old] = id
		}
	}
	byProfile := map[string]string{}
	for _, n := range sortedKeys(r.Profiles) {
		for _, old := range r.Profiles[n].Replaces {
			switch {
			case r.Profiles[old] != nil:
				errs = append(errs, fmt.Errorf("profile %s: replaces %s, which still exists", n, old))
			case byProfile[old] != "":
				errs = append(errs, fmt.Errorf("profile %s: replaces %s, which %s replaces too", n, old, byProfile[old]))
			}
			byProfile[old] = n
		}
	}
	return errs
}
