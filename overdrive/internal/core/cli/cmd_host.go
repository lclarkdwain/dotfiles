package cli

import (
	"fmt"
	"sort"
	"strconv"

	"overdrive/internal/core/hw"
	"overdrive/internal/core/manifest"
)

func init() {
	Register(Command{Name: "host", Summary: "this machine's host file (show, profile, fix)", Run: cmdHost})
}

func cmdHost(env *Env, args []string) int {
	switch {
	case len(args) > 0 && args[0] == "show":
		return hostShow(env, args[1:])
	case len(args) > 0 && args[0] == "profile":
		return hostProfile(env, args[1:])
	case len(args) > 0 && args[0] == "fix":
		return hostFix(env, args[1:])
	}
	return UnknownSub(env, "host", args, "show", "profile", "fix")
}

type hostShowData struct {
	File       string   `json:"file"`
	Profile    string   `json:"profile"`
	Mode       string   `json:"mode"`
	Checkout   string   `json:"checkout,omitempty"`
	Enable     []string `json:"enable"`
	Disable    []string `json:"disable"`
	Extensions []string `json:"extensions"`
	Hardware   hw.Info  `json:"hardware"`
	Detected   bool     `json:"hardware_detected"` // no [hardware] in the file: detection is used
	Profiles   []string `json:"profiles"`
}

// hostShow prints the host file as the engine reads it.
func hostShow(env *Env, args []string) int {
	fs := env.Flags("host show")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	s, code := env.load(false, true)
	if s == nil {
		return code
	}
	d := hostShowData{File: env.Roots.ContractVars(env.hostPath()), Profile: s.host.Profile, Mode: s.host.Mode, Checkout: s.host.Checkout,
		Enable: append([]string{}, s.host.Enable...), Disable: append([]string{}, s.host.Disable...), Extensions: []string{},
		Hardware: env.hardware(s), Detected: s.host.Hardware == nil}
	for name := range s.repo.Profiles {
		d.Profiles = append(d.Profiles, name)
	}
	sort.Strings(d.Profiles)
	o := env.Out
	field := func(k, v string) { o.Printf("%-10s %s\n", k, v) }
	field("file", d.File)
	field("profile", s.host.Profile)
	field("mode", s.host.Mode)
	if s.host.Checkout != "" {
		field("checkout", s.host.Checkout)
	}
	field("enable", manifest.TOMLList(s.host.Enable))
	field("disable", manifest.TOMLList(s.host.Disable))
	h := d.Hardware
	src := "from the host file"
	if d.Detected {
		src = "detected"
	}
	field("hardware", fmt.Sprintf("gpu %v · %s · %s · root %s · battery %s  %s", h.GPU, orNone(h.Chassis), orNone(h.Vendor), orNone(h.RootFS), strconv.FormatBool(h.Battery), o.paint(dim, "("+src+")")))
	for n := range s.host.Extensions {
		d.Extensions = append(d.Extensions, n)
	}
	sort.Strings(d.Extensions)
	field("extensions", manifest.TOMLList(d.Extensions))
	return o.Finish(ExitOK, d)
}

// hostProfile sets the machine's profile.
func hostProfile(env *Env, args []string) int {
	fs := env.Flags("host profile")
	planOnly := fs.Bool("plan", false, "show the change and its plan, write nothing")
	noApply := fs.Bool("no-apply", false, "write the host file without applying")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Errw(), "overdrive host profile: name one profile")
		return ExitUsage
	}
	name := fs.Arg(0)
	return env.changeHost(func(s *setup, data []byte) ([]byte, []string, error) {
		if _, ok := s.repo.Profiles[name]; !ok {
			known := make([]string, 0, len(s.repo.Profiles))
			for n := range s.repo.Profiles {
				known = append(known, n)
			}
			sort.Strings(known)
			return nil, nil, fmt.Errorf("no profile %s; there are: %v", name, known)
		}
		if s.host.Profile == name {
			return data, nil, nil
		}
		out, err := manifest.SetHostKey(data, "profile", strconv.Quote(name))
		return out, []string{"profile: " + s.host.Profile + " → " + name}, err
	}, *planOnly, *noApply)
}
