package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"overdrive/internal/core/fsops"
	"overdrive/internal/core/priv"
	"overdrive/internal/core/run"
)

func init() {
	RegisterPriv("home-networks", privHomeNetworks)
	RegisterPriv("nsswitch-mdns", privNsswitchMDNS)
	RegisterPriv("sshd-check", privSSHDCheck)
}

const (
	homeNetworksFile = "etc/overdrive/home-networks"
	homeHook         = "usr/lib/NetworkManager/dispatcher.d/50-overdrive-home"
	sshdDropIn       = "etc/ssh/sshd_config.d/10-overdrive.conf"
)

// nmConnection is one NetworkManager connection profile.
type nmConnection struct {
	Name   string `json:"name"`
	UUID   string `json:"uuid"`
	Type   string `json:"type"`
	Device string `json:"device,omitempty"` // set while active
	Home   bool   `json:"home"`
}

// homeTypes are the connection types server mode accepts as home: no VPNs, bridges or containers.
var homeTypes = []string{"802-11-wireless", "802-3-ethernet"}

// splitTerse splits one `nmcli -t` line, where ':' in a value is escaped as '\:'.
func splitTerse(line string) []string {
	var out []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line):
			i++
			cur.WriteByte(line[i])
		case line[i] == ':':
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(line[i])
		}
	}
	return append(out, cur.String())
}

// homeUUIDs reads the home-networks list, which every user may read.
func (env *Env) homeUUIDs() []string {
	b, _ := os.ReadFile(env.Roots.SysPath(homeNetworksFile))
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 0 && priv.ValidUUID(f[0]) {
			out = append(out, f[0])
		}
	}
	return out
}

// connections lists Wi-Fi and Ethernet profiles, active ones first.
func (env *Env) connections() ([]nmConnection, error) {
	out, err := env.Run.Output(env.Ctx, "nmcli", "-t", "-f", "NAME,UUID,TYPE,DEVICE", "connection", "show")
	if err != nil {
		return nil, fmt.Errorf("nmcli: %w", err)
	}
	home := env.homeUUIDs()
	var active, rest []nmConnection
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		f := splitTerse(l)
		if len(f) < 4 || !slices.Contains(homeTypes, f[2]) {
			continue
		}
		c := nmConnection{Name: f[0], UUID: f[1], Type: f[2], Device: f[3], Home: slices.Contains(home, f[1])}
		if c.Device != "" {
			active = append(active, c)
		} else {
			rest = append(rest, c)
		}
	}
	return append(active, rest...), nil
}

type sshServerData struct {
	Names     bool           `json:"names_module"` // optional/mdns: home networks and .local names
	Installed bool           `json:"installed"`    // optional/sshd: the hardening drop-in is here
	SSHD      string         `json:"sshd"`         // systemctl is-active
	Avahi     string         `json:"avahi"`
	MDNSNames bool           `json:"mdns_names"` // nsswitch resolves .local
	Networks  []nmConnection `json:"networks"`
	Reachable bool           `json:"reachable"` // a home connection is up now
	Laptop    bool           `json:"laptop"`
}

// sshServer shows server mode's state; `home` marks networks, `names` turns on .local lookups,
// `check` validates and reloads sshd (ADR 0019).
func sshServer(env *Env, args []string) int {
	if len(args) > 0 {
		switch args[0] {
		case "home":
			return sshServerHome(env, args[1:])
		case "names":
			return sshServerNames(env, args[1:])
		case "check":
			return env.Out.Finish(env.privStep("sshd-check"), nil)
		}
	}
	fs := env.Flags("ssh server")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if fs.NArg() > 0 {
		return UnknownSub(env, "ssh server", fs.Args(), "home", "names", "check")
	}
	o := env.Out
	active := func(unit string) string {
		out, _ := env.Run.Output(env.Ctx, "systemctl", "is-active", unit)
		return strings.TrimSpace(out)
	}
	d := sshServerData{Names: env.mdnsInstalled(), Installed: fileExists(env.Roots.SysPath(sshdDropIn)), SSHD: active("sshd.service"), Avahi: active("avahi-daemon.service")}
	if b, err := os.ReadFile(env.Roots.SysPath("etc/nsswitch.conf")); err == nil {
		d.MDNSNames = strings.Contains(string(b), "mdns4_minimal")
	}
	if b, err := os.ReadFile(env.Roots.SysPath("sys/class/dmi/id/chassis_type")); err == nil {
		d.Laptop = slices.Contains([]string{"8", "9", "10", "11", "14", "30", "31", "32"}, strings.TrimSpace(string(b)))
	}
	conns, err := env.connections()
	if err != nil {
		o.Note("warn", "%v", err)
	}
	d.Networks = conns
	if d.Networks == nil {
		d.Networks = []nmConnection{}
	}
	for _, c := range conns {
		d.Reachable = d.Reachable || (c.Home && c.Device != "")
	}
	if !o.JSON() {
		switch {
		case !d.Names:
			o.Printf("off: enable system/optional/mdns (find machines by name) or system/optional/sshd (server mode), then overdrive apply\n")
		case !d.Installed:
			o.Printf("sshd     %s\navahi    %s\n", o.paint(dim, "off (system/optional/sshd)"), d.Avahi)
		default:
			o.Printf("sshd     %s\navahi    %s\n", d.SSHD, d.Avahi)
		}
		if d.Names {
			names := "on: this machine answers as its hostname.local"
			if !d.MDNSNames {
				names = o.paint(yellow, "off: overdrive ssh server names")
			}
			o.Printf("names    %s\n", names)
		}
		for i, c := range conns {
			label := "networks"
			if i > 0 {
				label = "        "
			}
			mark := ""
			if c.Home {
				mark = "  home"
			}
			state := o.paint(dim, "inactive")
			if c.Device != "" {
				state = "on " + c.Device
			}
			o.Printf("%s %-24s %s%s\n", label, c.Name, state, mark)
		}
		switch {
		case d.Installed && !d.Reachable:
			o.Printf("%s\n", o.paint(yellow, "not reachable now: no home network is up (overdrive ssh server home add)"))
		case d.Names && !d.Reachable:
			o.Printf("%s\n", o.paint(dim, ".local names work on home networks only; none is up"))
		}
	}
	if d.Installed && d.Laptop {
		o.Note("warn", "server mode is meant for a machine that stays home; this one is a laptop")
	}
	return o.Finish(ExitOK, d)
}

// mdnsInstalled reports whether optional/mdns, which owns the home networks, is on this machine.
func (env *Env) mdnsInstalled() bool { return fileExists(env.Roots.SysPath(homeHook)) }

var errNoMDNS = errors.New("home networks and .local names come with system/optional/mdns: enable it, then overdrive apply")

// sshServerHome lists, adds or removes home networks; changes are one printed sudo step each.
func sshServerHome(env *Env, args []string) int {
	o := env.Out
	if len(args) > 0 && args[0] != "list" && !env.mdnsInstalled() {
		return env.RefuseOrFail(errNoMDNS)
	}
	if len(args) == 0 || args[0] == "list" {
		conns, err := env.connections()
		if err != nil {
			return env.RefuseOrFail(err)
		}
		home := []nmConnection{}
		for _, c := range conns {
			if c.Home {
				home = append(home, c)
				if !o.JSON() {
					o.Printf("%s  %s\n", c.Name, o.paint(dim, c.UUID))
				}
			}
		}
		if len(home) == 0 && !o.JSON() {
			o.Printf("no home networks\n")
		}
		return o.Finish(ExitOK, home)
	}
	remove := args[0] == "remove"
	if args[0] != "add" && !remove {
		return UnknownSub(env, "ssh server home", args, "list", "add", "remove")
	}
	conns, err := env.connections()
	if err != nil {
		return env.RefuseOrFail(err)
	}
	var c *nmConnection
	switch {
	case len(args) > 1:
		for i := range conns {
			if conns[i].Name == args[1] || conns[i].UUID == args[1] {
				c = &conns[i]
				break
			}
		}
		if c == nil {
			return env.RefuseOrFail(fmt.Errorf("no Wi-Fi or Ethernet connection %q; overdrive ssh server lists them", args[1]))
		}
	case remove:
		return env.RefuseOrFail(errors.New("give the connection to remove"))
	default:
		for i := range conns {
			if conns[i].Device != "" {
				c = &conns[i]
				break
			}
		}
		if c == nil {
			return env.RefuseOrFail(errors.New("no Wi-Fi or Ethernet connection is up; give one by name"))
		}
	}
	if !remove {
		what := ".local names will be answered on it"
		if fileExists(env.Roots.SysPath(sshdDropIn)) {
			what = "sshd and pairing will be reachable from it"
		}
		ok, err := env.askYes("go", fmt.Sprintf("Mark %q as a home network? %s", c.Name, what), true)
		if err != nil || !ok {
			return env.RefuseOrFail(errors.New("cancelled; nothing changed"))
		}
		return o.Finish(env.privStep("home-networks", "--add", c.UUID, "--name", c.Name), nil)
	}
	return o.Finish(env.privStep("home-networks", "--remove", c.UUID), nil)
}

func sshServerNames(env *Env, args []string) int {
	fs := env.Flags("ssh server names")
	off := fs.Bool("off", false, "stop resolving .local names")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if !*off && !env.mdnsInstalled() {
		return env.RefuseOrFail(errNoMDNS)
	}
	a := []string{}
	if *off {
		a = append(a, "--remove")
	}
	return env.Out.Finish(env.privStep("nsswitch-mdns", a...), nil)
}

// privHomeNetworks edits the home-networks list as root, then has the hook rebuild the set.
func privHomeNetworks(env *Env, args []string) int {
	fs := env.Flags("priv home-networks")
	add := fs.String("add", "", "connection UUID to add")
	name := fs.String("name", "", "its name, for people")
	remove := fs.String("remove", "", "connection UUID to remove")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	uuid := *add
	if *remove != "" {
		uuid = *remove
	}
	if (*add == "") == (*remove == "") {
		fmt.Fprintln(env.Errw(), "overdrive priv home-networks: --add UUID or --remove UUID")
		return ExitUsage
	}
	file := env.Roots.SysPath(homeNetworksFile)
	old, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return env.RefuseOrFail(err)
	}
	out, changed, err := priv.SetHomeNetwork(old, uuid, *name, *remove != "")
	if err != nil {
		return env.RefuseOrFail(err)
	}
	if changed && !env.Global.DryRun {
		if _, err := fsops.MkdirAll(env.Roots.SysPath("etc/overdrive"), 0o755); err != nil {
			return env.RefuseOrFail(err)
		}
		if err := fsops.WriteFile(file, out, 0o644); err != nil {
			return env.RefuseOrFail(err)
		}
	}
	if changed && !env.Roots.Sandbox && !env.Global.DryRun {
		_, _ = env.Run.Output(env.Ctx, "nft", "flush", "set", "inet", "filter", "overdrive_home")
		if _, err := env.Run.Output(env.Ctx, env.Roots.SysPath(homeHook)); err != nil {
			env.Out.Note("warn", "refilling the firewall's home set: %v (it refills when the network reconnects)", err)
		}
	}
	env.Out.Printf("home networks %s\n", map[bool]string{false: "already as wanted", true: "updated"}[changed])
	return env.Out.Finish(ExitOK, map[string]bool{"changed": changed})
}

func privNsswitchMDNS(env *Env, args []string) int {
	fs := env.Flags("priv nsswitch-mdns")
	remove := fs.Bool("remove", false, "take the mdns entry out")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	file := env.Roots.SysPath("etc/nsswitch.conf")
	data, err := os.ReadFile(file)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	out, changed, err := priv.SetMDNS(data, *remove)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	if changed && !env.Global.DryRun {
		fi, err := os.Stat(file)
		if err == nil {
			err = fsops.WriteFile(file, out, fi.Mode().Perm())
		}
		if err != nil {
			return env.RefuseOrFail(err)
		}
	}
	for _, l := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "hosts:") {
			env.Out.Printf("%s\n", l)
		}
	}
	return env.Out.Finish(ExitOK, map[string]bool{"changed": changed})
}

// sshdKeys are the effective settings server mode cares about, as `sshd -T` prints them.
var sshdKeys = []string{"authenticationmethods", "passwordauthentication", "kbdinteractiveauthentication",
	"permitrootlogin", "allowgroups", "pubkeyacceptedalgorithms", "logingracetime", "x11forwarding",
	"allowagentforwarding", "maxauthtries"}

// privSSHDCheck validates sshd's config, shows the settings that matter, and reloads a running
// sshd only when the config is valid.
func privSSHDCheck(env *Env, args []string) int {
	fs := env.Flags("priv sshd-check")
	if code, ok := Parse(fs, args); !ok {
		return code
	}
	if env.Roots.Sandbox {
		env.Out.Printf("sandbox: sshd -t not run\n")
		return env.Out.Finish(ExitOK, nil)
	}
	// sshd makes its host keys on first start (sshdgenkeys.service); server mode only enables it
	if keys, _ := filepath.Glob(env.Roots.SysPath("etc/ssh/ssh_host_*_key")); len(keys) == 0 && !env.Global.DryRun {
		if _, err := env.Run.Output(env.Ctx, "ssh-keygen", "-A"); err != nil {
			return env.RefuseOrFail(fmt.Errorf("making the host keys: %w", err))
		}
		env.Out.Printf("made the host keys (ssh-keygen -A)\n")
	}
	if out, err := env.Run.Output(env.Ctx, "sshd", "-t"); err != nil {
		var ee *run.ExitError
		if errors.As(err, &ee) {
			out += "\n" + ee.Stderr
		}
		env.Out.Note("error", "sshd -t refused the config; sshd not reloaded: %s", strings.Join(strings.Fields(out), " "))
		return env.Out.Finish(ExitFailed, nil)
	}
	out, err := env.Run.Output(env.Ctx, "sshd", "-T")
	if err != nil {
		return env.RefuseOrFail(err)
	}
	settings := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(l), " ")
		if slices.Contains(sshdKeys, k) {
			settings[k] = v
			env.Out.Printf("%-30s %s\n", k, v)
		}
	}
	if st, _ := env.Run.Output(env.Ctx, "systemctl", "is-active", "sshd.service"); strings.TrimSpace(st) == "active" && !env.Global.DryRun {
		if _, err := env.Run.Output(env.Ctx, "systemctl", "reload", "sshd.service"); err != nil {
			return env.RefuseOrFail(fmt.Errorf("reloading sshd: %w", err))
		}
		env.Out.Printf("sshd reloaded\n")
	}
	return env.Out.Finish(ExitOK, settings)
}
