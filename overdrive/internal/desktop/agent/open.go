package agent

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"overdrive/internal/core/browser"
	"overdrive/internal/core/cli"
	"overdrive/internal/desktop/agent/accounts"
)

func (env *Env) browsers() []browser.Browser {
	r := env.Roots
	return browser.Find([]string{
		filepath.Join(r.Data, "applications"), filepath.Join(r.Data, "flatpak/exports/share/applications"),
		r.SysPath("var/lib/flatpak/exports/share/applications"), r.SysPath("usr/local/share/applications"), r.SysPath("usr/share/applications"),
	}, r.Config, filepath.Join(r.Home, ".var/app"))
}

// pickBrowser is the browser of an account, nil when it is not installed, and the profile, "" when it is gone: Chrome
// would make a new one. how says it in words.
func pickBrowser(all []browser.Browser, a accounts.Account) (b *browser.Browser, profile, how string) {
	i := slices.IndexFunc(all, func(b browser.Browser) bool { return b.ID == a.Browser })
	if i < 0 {
		return nil, "", a.Browser + " is not installed any more"
	}
	b = &all[i]
	if a.Profile == "" {
		return b, "", b.Name
	}
	for _, p := range b.Profiles {
		if p.ID == a.Profile {
			return b, p.ID, b.Name + ", profile " + p.Name
		}
	}
	return b, "", b.Name + " does not have the profile " + a.Profile + " any more"
}

// setBrowser changes what is not "".
func (env *Env) setBrowser(a *accounts.Account, name, profile string) error {
	switch name {
	case "":
	case "default":
		a.Browser, a.Profile = "", ""
	default:
		all := env.browsers()
		if !slices.ContainsFunc(all, func(b browser.Browser) bool { return b.ID == name }) {
			var ids []string
			for _, b := range all {
				ids = append(ids, b.ID)
			}
			return fmt.Errorf("no browser %q is installed (%s)", name, strings.Join(ids, ", "))
		}
		if a.Browser != name {
			a.Browser, a.Profile = name, ""
		}
	}
	switch profile {
	case "":
		return nil
	case "last":
		a.Profile = ""
		return nil
	}
	b, _, _ := pickBrowser(env.browsers(), *a)
	if b == nil {
		return errors.New("choose a browser that is installed first: --browser NAME")
	}
	var names []string
	for _, p := range b.Profiles {
		if p.ID == profile || p.Name == profile {
			a.Profile = p.ID
			return nil
		}
		names = append(names, p.Name)
	}
	if len(names) == 0 {
		return fmt.Errorf("the profiles of %s are not known", b.Name)
	}
	return fmt.Errorf("%s has no profile %q (%s)", b.Name, profile, strings.Join(names, ", "))
}

// agentOpen opens an address in the browser of an account, as both a personal and a work GitHub are at github.com.
func agentOpen(env *Env, args []string) int {
	fl := env.Flags("agent open")
	account := fl.String("account", "", "whose browser; without it the default one")
	words, code, ok := parseMixed(fl, args)
	if !ok {
		return code
	}
	if len(words) != 1 {
		return env.agentUsage("open [--account NAME] URL")
	}
	o := env.Out
	fail := func(code int, err error) int {
		o.Note("error", "%v", err)
		return o.Finish(code, nil)
	}
	u, err := url.Parse(words[0])
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" {
		return fail(cli.ExitUsage, fmt.Errorf("not the address of a page: %q", words[0]))
	}
	c, err := env.agentConfig()
	if err != nil {
		return fail(cli.ExitFailed, err)
	}
	address, trouble := u.String(), ""
	command := []string{"xdg-open", address}
	if a := c.Accounts[*account]; a.Browser != "" {
		b, profile, how := pickBrowser(env.browsers(), a)
		if b != nil {
			command = b.Command(profile, address)
		}
		if b == nil || profile != a.Profile {
			trouble = how
		}
	}
	if env.Global.DryRun {
		o.Printf("would run: %s\n", strings.Join(command, " "))
		return o.Finish(cli.ExitOK, nil)
	}
	err = env.Launch(command[0], command[1:]...)
	if command[0] != "xdg-open" && (errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist)) {
		trouble = command[0] + " is not installed any more"
		err = env.Launch("xdg-open", address)
	}
	if err != nil {
		return fail(cli.ExitFailed, fmt.Errorf("the page could not be opened: %w", err))
	}
	if trouble != "" {
		o.Note("warning", "%s", trouble)
		// the window that asked shows only failures
		if _, err := env.IPC().Output(env.Ctx, "notify-send", "-a", "overdrive", "--", "This page may ask you to sign in", trouble+". Choose the browser of "+*account+" again under AGENT ACCOUNTS."); err != nil {
			o.Note("warning", "notify-send: %v", err)
		}
	}
	return o.Finish(cli.ExitOK, nil)
}
