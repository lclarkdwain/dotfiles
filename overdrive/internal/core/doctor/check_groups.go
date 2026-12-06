package doctor

import (
	"bufio"
	"os"
	"strings"
)

func init() {
	Register(Check{ID: "security.groups", Category: "security", Run: checkGroups})
}

func checkGroups(env *Env) []Finding {
	groups := memberOf(env.Roots.SysPath("etc/group"), env.User)
	var out []Finding
	if groups["input"] {
		out = append(out, Finding{
			Severity: Warn,
			Title:    "You are in the input group",
			Detail:   "Members can read every keyboard and mouse directly, which is a keylogger permission; nothing in Overdrive needs it",
			Remedy:   "`sudo gpasswd -d $USER input`, then reboot (a logout leaves the user manager running with the old groups)",
		})
	}
	if groups["docker"] {
		f := Finding{
			Severity: Info,
			Title:    "You are in the docker group",
			Detail:   "Membership is root-equivalent: anyone running as you can become root through the Docker daemon",
		}
		if _, err := env.Run.Output(env.Ctx, "pacman", "-Q", "docker"); err != nil {
			f.Severity = Warn
			f.Detail = "Docker is not installed, but the group still grants root-equivalent access if it returns"
			f.Remedy = "`sudo gpasswd -d $USER docker`, then reboot (a logout leaves the user manager running with the old groups)"
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return Pass("No privileged group memberships")
	}
	return out
}

// memberOf returns the groups listing user as a member in an /etc/group-format file.
func memberOf(path, user string) map[string]bool {
	in := map[string]bool{}
	f, err := os.Open(path)
	if err != nil || user == "" {
		return in
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Split(sc.Text(), ":")
		if len(fields) < 4 {
			continue
		}
		for _, m := range strings.Split(fields[3], ",") {
			if m == user {
				in[fields[0]] = true
			}
		}
	}
	return in
}
