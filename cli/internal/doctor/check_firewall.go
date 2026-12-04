package doctor

func init() {
	Register(Check{ID: "firewall.active", Category: "firewall", Run: checkFirewall, Fix: fixFirewall})
}

func checkFirewall(env *Env) []Finding {
	for _, u := range []string{"nftables.service", "firewalld.service", "ufw.service"} {
		if active(env, false, u) {
			return ok("Firewall active: " + u)
		}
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
