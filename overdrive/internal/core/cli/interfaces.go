package cli

import (
	"errors"
	"fmt"
	"strings"

	"overdrive/internal/core/interfaces"
	"overdrive/internal/core/manifest"
)

// Handler is a built-in component's implementation of one interface member (ADR 0018).
type Handler struct {
	// Run handles `overdrive <interface> <member> [args]` and finishes the output. When nil, the
	// command calls Do.
	Run func(env *Env, args []string) int
	// Do is the member called from inside Overdrive, without output of its own.
	Do func(env *Env, args ...string) error
}

// ErrNotRunning is what a Do returns when its program is not running: nothing to act on.
var ErrNotRunning = errors.New("not running")

var handlers = map[string]map[string]Handler{}

// Provide registers a built-in component's handler for a member of an interface. Naming a member
// the interface files do not define is a programming error.
func Provide(iface, member string, h Handler) {
	i, ok := interfaces.Lookup(iface)
	if !ok {
		panic("overdrive: no interface " + iface)
	}
	if _, ok := i.Member(member); !ok {
		panic("overdrive: interface " + iface + " has no member " + member)
	}
	if h.Run == nil && h.Do == nil {
		panic("overdrive: empty handler for " + iface + " " + member)
	}
	if handlers[iface] == nil {
		handlers[iface] = map[string]Handler{}
	}
	if _, dup := handlers[iface][member]; dup {
		panic("overdrive: " + iface + " " + member + " provided twice")
	}
	handlers[iface][member] = h
}

// Call runs a member from inside Overdrive. With no provider it fails, naming the interface.
func (env *Env) Call(iface, member string, args ...string) error {
	h, ok := handlers[iface][member]
	switch {
	case !ok && len(handlers[iface]) == 0:
		return fmt.Errorf("no provider for %s", iface)
	case !ok:
		return fmt.Errorf("the %s provider has no %s", iface, member)
	case h.Do == nil:
		return fmt.Errorf("%s %s cannot be called from inside Overdrive", iface, member)
	}
	return h.Do(env, args...)
}

// interfaceCommand is `overdrive <interface> <member>`: it runs the provider's handler.
func interfaceCommand(i interfaces.Interface) Command {
	var names []string
	for _, m := range i.Members {
		names = append(names, m.Name)
	}
	run := func(env *Env, args []string) int {
		member := i.Default
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			member, args = args[0], args[1:]
		}
		if _, ok := i.Member(member); !ok {
			var given []string
			if member != "" {
				given = []string{member}
			}
			return UnknownSub(env, i.Name, given, names...)
		}
		h, ok := handlers[i.Name][member]
		if !ok {
			env.Out.Note("error", "no provider for %s %s", i.Name, member)
			return env.Out.Finish(ExitFailed, nil)
		}
		if h.Run != nil {
			return h.Run(env, args)
		}
		fs := env.Flags(i.Name + " " + member)
		if code, ok := Parse(fs, args); !ok {
			return code
		}
		err := h.Do(env, fs.Args()...)
		if errors.Is(err, ErrNotRunning) {
			env.Out.Note("error", "%s: its provider is not running", i.Name)
			return env.Out.Finish(ExitFailed, nil)
		}
		if err != nil {
			env.Out.Note("error", "%s %s: %v", i.Name, member, err)
			return env.Out.Finish(ExitFailed, nil)
		}
		return env.Out.Finish(ExitOK, nil)
	}
	return Command{Name: i.Name, Summary: i.Name + " interface: " + strings.Join(names, ", "), Run: run}
}

func init() {
	Register(Command{Name: "interfaces", Summary: "what the desktop's components provide and use", Run: cmdInterfaces})
}

type interfaceInfo struct {
	interfaces.Interface
	Providers []manifest.Provider `json:"providers"`
	// BuiltIn lists the members this binary implements.
	BuiltIn []string `json:"built_in"`
}

func cmdInterfaces(env *Env, args []string) int {
	fs := env.Flags("interfaces")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	mods, _ := env.enabledModules()
	provs := manifest.Providers(mods)
	var out []interfaceInfo
	o := env.Out
	for _, i := range interfaces.All() {
		info := interfaceInfo{Interface: i, Providers: provs[i.Name], BuiltIn: []string{}}
		if info.Providers == nil {
			info.Providers = []manifest.Provider{}
		}
		for _, m := range i.Members {
			if _, ok := handlers[i.Name][m.Name]; ok {
				info.BuiltIn = append(info.BuiltIn, m.Name)
			}
		}
		out = append(out, info)

		count := "one provider at a time"
		if i.Providers == "many" {
			count = "any number of providers"
		}
		o.Printf("%s@%d  %s\n  %s\n", i.Name, i.Version, i.Summary, count)
		for _, m := range i.Members {
			mark := " "
			if _, ok := handlers[i.Name][m.Name]; !ok {
				mark = "-"
			}
			o.Printf("  %s %-4s %-8s %s\n", mark, m.Kind, m.Name, m.Summary)
		}
		var by []string
		for _, p := range info.Providers {
			by = append(by, p.Module)
		}
		if len(by) == 0 {
			by = []string{"no enabled module"}
		}
		o.Printf("  provided by %s\n\n", strings.Join(by, ", "))
	}
	o.Printf("- marks a member this binary does not implement\n")
	return o.Finish(ExitOK, out)
}
