package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"overdrive/internal/hw"
	"overdrive/internal/version"
)

func init() {
	register(command{name: "status", summary: "show mode, host, hardware and the shell", run: cmdStatus})
}

type shellStatus struct {
	Unit       string `json:"unit"`
	State      string `json:"state"`
	MemoryPeak uint64 `json:"memory_peak"`
	MemoryMax  uint64 `json:"memory_max"`
}

type status struct {
	Version  string      `json:"version"`
	Sandbox  bool        `json:"sandbox"`
	Mode     string      `json:"mode"`
	HostFile string      `json:"host_file"`
	Host     bool        `json:"host"`
	Hardware hw.Info     `json:"hardware"`
	Shell    shellStatus `json:"shell"`
}

func cmdStatus(env *Env, args []string) int {
	fs := env.flags("status")
	if code, ok := parse(fs, args); !ok {
		return code
	}
	hostFile := filepath.Join(env.Roots.Config, "overdrive", "host.toml")
	_, err := os.Stat(hostFile)
	st := status{
		Version:  version.Version,
		Sandbox:  env.Roots.Sandbox,
		Mode:     deployMode(env),
		HostFile: env.Roots.Contract(hostFile),
		Host:     err == nil,
		Hardware: hw.Detect(env.Roots),
		Shell:    shellState(env),
	}

	o := env.Out
	o.Printf("overdrive %s\n", st.Version)
	if st.Sandbox {
		o.Printf("sandbox   %s\n", env.Global.Root)
	}
	o.Printf("mode      %s\n", st.Mode)
	if st.Host {
		o.Printf("host      %s\n", st.HostFile)
	} else {
		o.Printf("host      none (%s is written by `overdrive install`)\n", st.HostFile)
	}
	h := st.Hardware
	o.Printf("hardware  gpu %s, %s, %s, root %s\n", orDash(strings.Join(h.GPU, "+")), orDash(h.Chassis), orDash(h.Vendor), orDash(h.RootFS))
	sh := st.Shell
	o.Printf("shell     %s %s", sh.Unit, sh.State)
	if sh.MemoryMax > 0 {
		o.Printf(", memory peak %s of %s", mib(sh.MemoryPeak), mib(sh.MemoryMax))
	}
	o.Printf("\n")
	return o.Finish(ExitOK, st)
}

// deployMode reports how the desktop config is deployed today.
func deployMode(env *Env) string {
	link, err := os.Readlink(filepath.Join(env.Roots.Config, "hypr"))
	if err == nil && strings.Contains(link, ".config/hypr") {
		return "stow (before the cutover)"
	}
	if _, err := os.Stat(filepath.Join(env.Roots.State, "overdrive", "ledger.json")); err == nil {
		return "overdrive"
	}
	return "unmanaged"
}

// shellState reads the shell's unit, falling back to the pre-cutover transient scope.
func shellState(env *Env) shellStatus {
	if env.Roots.Sandbox {
		return shellStatus{Unit: "overdrive-shell", State: "n/a in a sandbox"}
	}
	for _, unit := range []string{"overdrive-shell.service", "overdrive-shell.scope"} {
		out, _ := env.Run.Output(env.Ctx, "systemctl", "--user", "show", unit, "-p", "ActiveState,LoadState,MemoryPeak,MemoryMax")
		props := map[string]string{}
		for _, line := range strings.Split(out, "\n") {
			if k, v, ok := strings.Cut(line, "="); ok {
				props[k] = v
			}
		}
		if props["LoadState"] == "loaded" || props["ActiveState"] == "active" {
			peak, _ := strconv.ParseUint(props["MemoryPeak"], 10, 64)
			memMax, _ := strconv.ParseUint(props["MemoryMax"], 10, 64)
			return shellStatus{Unit: unit, State: props["ActiveState"], MemoryPeak: peak, MemoryMax: memMax}
		}
	}
	return shellStatus{Unit: "overdrive-shell", State: "not found"}
}

func mib(b uint64) string { return strconv.FormatUint(b>>20, 10) + " MiB" }

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
