package update

// SplitTrusted separates pending AUR upgrades into the ones the trust list allows and the rest,
// which an update lists but never builds.
func SplitTrusted(pending []Pkg, trusted func(name string) bool) (ok, untrusted []Pkg) {
	for _, p := range pending {
		if trusted(p.Name) {
			ok = append(ok, p)
		} else {
			untrusted = append(untrusted, p)
		}
	}
	return ok, untrusted
}

func Names(pkgs []Pkg) []string {
	out := make([]string, len(pkgs))
	for i, p := range pkgs {
		out[i] = p.Name
	}
	return out
}
