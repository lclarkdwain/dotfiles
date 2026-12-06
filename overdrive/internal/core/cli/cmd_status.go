package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"overdrive/internal/core/hw"
	"overdrive/internal/core/version"
)

func init() {
	Register(Command{Name: "status", Summary: "show mode, host, hardware and the shell", Run: cmdStatus})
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
	// Reboot lists why the machine needs a reboot; empty when it does not.
	Reboot []string `json:"reboot"`
}

func cmdStatus(env *Env, args []string) int {
	fs := env.Flags("status")
	if code, ok := Parse(fs, args); !ok {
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
		Reboot:   env.rebootReasons(),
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
	if len(st.Reboot) == 0 {
		o.Printf("reboot    not needed\n")
	}
	for _, r := range st.Reboot {
		o.Printf("reboot    needed: %s\n", r)
	}
	return o.Finish(ExitOK, st)
}

// deployMode reports how the desktop config is deployed today.
func deployMode(env *Env) string {
	if _, err := os.Stat(filepath.Join(env.Roots.State, "overdrive", "ledger.json")); err == nil {
		return "overdrive"
	}
	return "unmanaged"
}

// shellState reads the shell's unit.
func shellState(env *Env) shellStatus {
	const unit = "overdrive-shell.service"
	if env.Roots.Sandbox {
		return shellStatus{Unit: "overdrive-shell", State: "n/a in a sandbox"}
	}
	out, _ := env.Run.Output(env.Ctx, "systemctl", "--user", "show", unit, "-p", "ActiveState,LoadState,MemoryPeak,MemoryMax")
	props := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			props[k] = v
		}
	}
	if props["LoadState"] != "loaded" && props["ActiveState"] != "active" {
		return shellStatus{Unit: "overdrive-shell", State: "not found"}
	}
	peak, _ := strconv.ParseUint(props["MemoryPeak"], 10, 64)
	memMax, _ := strconv.ParseUint(props["MemoryMax"], 10, 64)
	return shellStatus{Unit: unit, State: props["ActiveState"], MemoryPeak: peak, MemoryMax: memMax}
}

func mib(b uint64) string { return strconv.FormatUint(b>>20, 10) + " MiB" }

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
