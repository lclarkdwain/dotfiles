package cli

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"overdrive/internal/core/ssh"
)

var (
	// hostname, pairPort and pairAddrOK are variables so tests can pair over loopback.
	hostname   = os.Hostname
	pairPort   = ssh.PairPort
	pairAddrOK = func(local, remote net.IP, homeIPs []net.IP) bool {
		return ssh.PrivateIP(local) && ssh.PrivateIP(remote) && slices.ContainsFunc(homeIPs, local.Equal)
	}
)

// deviceName is this machine's hostname as a device label.
func deviceName() (string, error) {
	h, err := hostname()
	if err != nil {
		return "", err
	}
	h, _, _ = strings.Cut(strings.ToLower(h), ".")
	if !ssh.ValidDevice(h) {
		return "", fmt.Errorf("the hostname %q is not a plain label; set one with hostnamectl", h)
	}
	return h, nil
}

// sshPair pairs this machine with another of the owner's: `--allow` on the machine in server mode,
// `pair HOST` on the one that will log in (ADR 0019).
func sshPair(env *Env, args []string) int {
	fs := env.Flags("ssh pair")
	allow := fs.Bool("allow", false, "accept a pairing here, for five minutes")
	if code, ok := Parse(fs, reorderFlags(fs, args)); !ok {
		return code
	}
	if err := env.sshWritable(); err != nil {
		return env.RefuseOrFail(err)
	}
	if *allow {
		if fs.NArg() != 0 {
			fmt.Fprintln(env.Errw(), "overdrive ssh pair --allow takes no HOST")
			return ExitUsage
		}
		return env.pairAllow()
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(env.Errw(), "overdrive ssh pair: give HOST (the other machine, e.g. desk.local), or --allow on it")
		return ExitUsage
	}
	return env.pairWith(fs.Arg(0))
}

// homeIPs are the addresses of the interfaces of home connections that are up.
func (env *Env) homeIPs() ([]net.IP, error) {
	conns, err := env.connections()
	if err != nil {
		return nil, err
	}
	var ips []net.IP
	for _, c := range conns {
		if !c.Home || c.Device == "" {
			continue
		}
		ifc, err := net.InterfaceByName(c.Device)
		if err != nil {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				ips = append(ips, n.IP)
			}
		}
	}
	return ips, nil
}

func ipOf(a net.Addr) net.IP {
	if t, ok := a.(*net.TCPAddr); ok {
		return t.IP
	}
	return nil
}

func (env *Env) pairAllow() int {
	o := env.Out
	if !fileExists(env.Roots.SysPath(sshdDropIn)) {
		return env.RefuseOrFail(errors.New("server mode is off here: enable system/optional/sshd, then overdrive apply"))
	}
	homeIPs, err := env.homeIPs()
	if err != nil {
		return env.RefuseOrFail(err)
	}
	if len(homeIPs) == 0 {
		return env.RefuseOrFail(errors.New("no home network is up, so nothing could reach this machine (overdrive ssh server home add)"))
	}
	k, err := ssh.Scan(env.Ctx, env.Run, "127.0.0.1", 22)
	if err != nil {
		return env.RefuseOrFail(fmt.Errorf("reading the host key sshd serves: %w (is sshd running?)", err))
	}
	u, err := user.Current()
	if err != nil {
		return env.RefuseOrFail(err)
	}
	if !ssh.PairUserRe.MatchString(u.Username) {
		return env.RefuseOrFail(fmt.Errorf("the login name %q is not one pairing can carry", u.Username))
	}
	device, err := deviceName()
	if err != nil {
		return env.RefuseOrFail(err)
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return env.RefuseOrFail(err)
	}
	code := fmt.Sprintf("%06d", n.Int64())
	ln, err := net.Listen("tcp", ":"+strconv.Itoa(pairPort))
	if err != nil {
		return env.RefuseOrFail(err)
	}
	defer ln.Close()
	end := time.Now().Add(ssh.PairWindow)
	_ = ln.(*net.TCPListener).SetDeadline(end)
	env.event("code", "Pairing code: %s %s\nOn the other machine: overdrive ssh pair %s.local   (open for %d minutes)", code[:3], code[3:], device, int(ssh.PairWindow.Minutes()))
	srv := ssh.PairServer{
		Code: code, HostKey: "ssh-ed25519 " + k.Key, User: u.Username, Device: device,
		Show: func(number, peer, dev string) {
			env.event("number", "%s at %s asks to log in here as %s.\nNumber: %s", dev, peer, u.Username, number)
		},
		Confirm: func() bool {
			ok, err := env.askYes("confirm", "Does the other machine show the same number, and may it log in here?", false)
			return err == nil && ok
		},
		Authorize: func(clientKey, dev string) error {
			pk, err := ssh.ParsePubKey(clientKey)
			if err != nil {
				return err
			}
			_, err = ssh.Authorize(env.authorizedFile(), pk, dev, time.Now())
			return err
		},
	}
	for wrong := 0; wrong < ssh.PairMaxWrong; {
		c, err := ln.Accept()
		if err != nil {
			return env.RefuseOrFail(errors.New("the pairing window closed; nothing written"))
		}
		if !pairAddrOK(ipOf(c.LocalAddr()), ipOf(c.RemoteAddr()), homeIPs) {
			c.Close()
			wrong++
			continue
		}
		err = srv.Serve(c)
		c.Close()
		switch {
		case err == nil:
			if !o.JSON() {
				o.Printf("paired: the other machine may log in here as %s\n", u.Username)
			}
			return o.Finish(ExitOK, map[string]string{"user": u.Username, "device": device})
		case errors.Is(err, ssh.ErrWrongCode):
			wrong++
			env.event("wrong", "a connection from %s gave a wrong code", c.RemoteAddr())
		default:
			return env.RefuseOrFail(fmt.Errorf("pairing ended: %w", err))
		}
	}
	return env.RefuseOrFail(errors.New("someone else tried codes; the window is closed. Start again with overdrive ssh pair --allow"))
}

// machinesKey is the one key this machine logs in to the owner's other machines with.
func (env *Env) machinesKey(device string) (string, error) {
	key := filepath.Join(env.sshDir(), "id_ed25519_machines")
	if !fileExists(key) {
		if env.Out.JSON() || !IsTTY(env.Stdin) {
			return "", errors.New("the first pairing makes a key and needs a terminal for its passphrase")
		}
		env.event("key", "Making %s, the key for your machines", env.Roots.ContractVars(key))
		if code := env.Passthrough("ssh-keygen", "-t", "ed25519", "-a", "100", "-f", key, "-C", device+"-machines"); code != ExitOK {
			return "", errors.New("ssh-keygen did not make the key")
		}
	}
	b, err := os.ReadFile(key + ".pub")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func (env *Env) pairWith(host string) int {
	o := env.Out
	device, err := deviceName()
	if err != nil {
		return env.RefuseOrFail(err)
	}
	pub, err := env.machinesKey(device)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	code, err := env.ask(question{ID: "code", Prompt: "The pairing code the other machine shows:"})
	if err != nil {
		return env.RefuseOrFail(err)
	}
	c, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(pairPort)), ssh.PairMsgTime)
	if err != nil {
		return env.RefuseOrFail(fmt.Errorf("cannot reach %s: %v. Is `overdrive ssh pair --allow` running there, and is it on a home network?", host, err))
	}
	defer c.Close()
	if !pairAddrOK(ipOf(c.LocalAddr()), ipOf(c.RemoteAddr()), []net.IP{ipOf(c.LocalAddr())}) {
		return env.RefuseOrFail(fmt.Errorf("%s is at %s, not a private or link-local address; pairing is for home networks", host, c.RemoteAddr()))
	}
	res, err := ssh.PairClient{Code: strings.ReplaceAll(code, " ", ""), ClientKey: pub, Device: device,
		Type: func() (string, error) {
			return env.ask(question{ID: "number", Prompt: "Type the number the other machine shows:"})
		}}.Pair(c)
	if err != nil {
		return env.RefuseOrFail(err)
	}
	if err := env.writePeer(host, res); err != nil {
		return env.RefuseOrFail(fmt.Errorf("%w; the other machine already lets this one in: write the alias by hand, or `overdrive ssh revoke %s` there", err, device))
	}
	env.event("paired", "paired: `ssh %s` logs in to %s as %s", res.Device, res.Device, res.User)
	if ok, _, detail := env.sshTest(res.Device); ok {
		env.event("tested", "%s", detail)
	} else {
		o.Note("warn", "the first login did not work yet: %s", detail)
	}
	return o.Finish(ExitOK, map[string]string{"alias": res.Device, "user": res.User})
}

// writePeer writes the paired machine's alias, its known_hosts entry under that alias, and the pin.
func (env *Env) writePeer(host string, res ssh.PairResult) error {
	dir := env.sshDir()
	hostBlob := strings.Fields(res.HostKey)[1]
	fp, err := ssh.Fingerprint(hostBlob)
	if err != nil {
		return err
	}
	st := ssh.LoadState(env.sshStateFile())
	if pin, ok := st.Pins[res.Device]; ok && pin != "ssh-ed25519 "+fp {
		return fmt.Errorf("%s was paired before with another host key (%s); forget it first", res.Device, pin)
	}
	names, err := ssh.HostNames(filepath.Join(dir, "config"), dir)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(names, func(h ssh.HostName) bool { return h.Name == res.Device }) {
		hn := host
		if net.ParseIP(host) != nil {
			hn = res.Device + ".local"
		}
		block := fmt.Sprintf("Host %s\n  HostName %s\n  User %s\n  IdentityFile ~/.ssh/id_ed25519_machines\n  IdentitiesOnly yes\n  HostKeyAlias %s\n  HostKeyAlgorithms ssh-ed25519\n  StrictHostKeyChecking yes\n  UpdateHostKeys no\n  CheckHostIP no\n",
			res.Device, hn, res.User, res.Device)
		if err := ssh.AddIncludes(filepath.Join(dir, "config")); err != nil {
			return err
		}
		if err := ssh.AppendText(dir, block); err != nil {
			return err
		}
	}
	known := filepath.Join(dir, "known_hosts")
	if !ssh.Known(env.Ctx, env.Run, known, res.Device) {
		f, err := os.OpenFile(known, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = f.WriteString(ssh.KnownLine(res.Device, ssh.HostKey{Type: "ssh-ed25519", Key: hostBlob}))
		f.Close()
		if err != nil {
			return err
		}
	}
	st.Pins[res.Device] = "ssh-ed25519 " + fp
	return st.Save(env.sshStateFile())
}
