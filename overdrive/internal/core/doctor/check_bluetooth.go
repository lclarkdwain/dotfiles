package doctor

import (
	"strings"
)

func init() {
	Register(Check{ID: "bluetooth.untrusted", Category: "bluetooth", Run: checkBTTrust, Fix: fixBTTrust})
}

// BlueZ pairs devices untrusted, and an untrusted device does not reconnect on its own.
// BlueZ has no trust-by-default setting, so each newly paired device needs this once.
func checkBTTrust(env *Env) []Finding {
	if !env.Run.LookPath("bluetoothctl") {
		return Pass("bluetoothctl not installed")
	}
	// Without bluetoothd, bluetoothctl waits forever.
	if !Active(env, false, "bluetooth.service") {
		return Pass("bluetooth.service not running")
	}
	out, err := env.Run.Output(env.Ctx, "bluetoothctl", "devices", "Paired")
	if err != nil {
		return []Finding{{Severity: Info, Title: "Cannot list paired Bluetooth devices", Detail: err.Error()}}
	}
	var names, macs []string
	for _, l := range Lines(out) {
		f := strings.Fields(l)
		if len(f) < 2 || f[0] != "Device" {
			continue
		}
		info, err := env.Run.Output(env.Ctx, "bluetoothctl", "info", f[1])
		if err != nil || !strings.Contains(info, "Trusted: no") {
			continue
		}
		macs = append(macs, f[1])
		names = append(names, strings.TrimSpace(strings.Join(f[2:], " ")+" "+f[1]))
	}
	if len(macs) == 0 {
		return Pass("Every paired Bluetooth device is trusted")
	}
	return []Finding{{
		Severity: Warn,
		Title:    "Paired Bluetooth device(s) not trusted: they will not reconnect on their own",
		Detail:   strings.Join(names, "\n"),
		Remedy:   "`bluetoothctl trust <mac>` for each",
		Fixable:  true,
		Evidence: macs,
	}}
}

func fixBTTrust(_ *Env, f Finding) [][]string {
	var cmds [][]string
	for _, mac := range f.Evidence {
		cmds = append(cmds, []string{"bluetoothctl", "trust", mac})
	}
	return cmds
}
