package doctor

import "strings"

func init() {
	Register(Check{ID: "firewall.active", Category: "firewall", Run: checkFirewall, Fix: fixFirewall})
}

func checkFirewall(env *Env) []Finding {
	for _, u := range []string{"nftables.service", "firewalld.service", "ufw.service"} {
		if Active(env, false, u) {
			return Pass("Firewall active: " + u)
		}
	}
	if nftablesLoaded(env) {
		return Pass("Firewall active: nftables.service loaded its rules this boot")
	}
	if !env.Run.LookPath("nft") {
		return []Finding{{
			Severity: Warn,
			Title:    "No firewall installed",
			Remedy:   "Enable the system/core/firewall module and run `overdrive apply`",
		}}
	}
	return []Finding{{
		Severity: Warn,
		Title:    "No firewall active: inbound traffic is not filtered",
		Remedy:   "`sudo systemctl enable --now nftables.service`",
		Fixable:  true,
	}}
}

func fixFirewall(*Env, Finding) [][]string {
	return [][]string{{"sudo", "systemctl", "enable", "--now", "nftables.service"}}
}

// nftablesLoaded reports a successful run this boot: Arch's unit is a oneshot without
// RemainAfterExit, so it reads inactive while its rules stay loaded.
func nftablesLoaded(env *Env) bool {
	out, err := env.Run.Output(env.Ctx, "systemctl", "show", "nftables.service",
		"-p", "Result", "-p", "ExecMainStatus", "-p", "ExecMainStartTimestampMonotonic")
	if err != nil {
		return false
	}
	ran, good, exit0 := false, false, false
	for _, l := range Lines(out) {
		k, v, _ := strings.Cut(l, "=")
		switch k {
		case "Result":
			good = v == "success"
		case "ExecMainStatus":
			exit0 = v == "0"
		case "ExecMainStartTimestampMonotonic":
			ran = v != "" && v != "0"
		}
	}
	return ran && good && exit0
}
