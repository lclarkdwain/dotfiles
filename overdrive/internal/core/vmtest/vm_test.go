//go:build vm

// Package vmtest installs Overdrive on a fresh Arch VM and checks the result. Run with
// `just vm-test`; it needs qemu-system-x86_64, qemu-img, ssh and ssh-keygen.
package vmtest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"
)

type image struct {
	Version string `toml:"version"`
	URL     string `toml:"url"`
	SHA256  string `toml:"sha256"`
}

func TestFreshInstall(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Minute)
	defer cancel()
	for _, tool := range []string{"qemu-system-x86_64", "qemu-img", "ssh", "ssh-keygen", "git"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s is missing", tool)
		}
	}
	cache := os.Getenv("OVERDRIVE_VM_CACHE") // set by the justfile
	if cache == "" {
		t.Fatal("OVERDRIVE_VM_CACHE is not set; run through `just vm-test`")
	}
	checkout, _ := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	img := fetchImage(t, ctx, cache, checkout)

	work := t.TempDir()
	disk := filepath.Join(work, "disk.qcow2")
	must(t, cmd(ctx, "qemu-img", "create", "-q", "-f", "qcow2", "-F", "qcow2", "-b", img, disk, "30G"))
	key := filepath.Join(work, "id")
	must(t, cmd(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key))
	pub, _ := os.ReadFile(key + ".pub")

	seed := seedServer(t, string(pub))
	port := freePort(t)
	qemu := exec.CommandContext(ctx, "qemu-system-x86_64", "-enable-kvm", "-cpu", "host", "-m", "4096", "-smp", "4",
		"-nographic", "-drive", "file="+disk+",if=virtio",
		"-nic", fmt.Sprintf("user,model=virtio,hostfwd=tcp:127.0.0.1:%d-:22", port),
		"-smbios", fmt.Sprintf("type=1,serial=ds=nocloud;s=http://10.0.2.2:%d/", seed))
	console, _ := os.Create(filepath.Join(work, "console.log"))
	qemu.Stdout, qemu.Stderr = console, console
	must(t, qemu.Start())
	defer func() {
		qemu.Process.Kill()
		qemu.Wait()
		if t.Failed() {
			b, _ := os.ReadFile(console.Name())
			t.Logf("console tail:\n%s", tail(string(b), 60))
		}
	}()

	vm := &guest{t: t, ctx: ctx, key: key, port: port}
	vm.waitSSH(5 * time.Minute)
	vm.copyCheckout(checkout)

	if !t.Run("install", func(t *testing.T) {
		// The copy becomes a git repo, as a real bootstrap clone is: build lists files with git.
		vm.run(t, "sudo pacman -Syu --needed --noconfirm git && git -C overdrive init -q && git -C overdrive add -A")
		vm.run(t, "cd overdrive && OVERDRIVE_YES=1 sh bootstrap/install.sh --profile vm")
	}) {
		return
	}
	// The installer ends with "reboot to start the system units"; doctor judges the booted system.
	if !t.Run("reboot", func(t *testing.T) {
		before, err := vm.ssh("cat /proc/sys/kernel/random/boot_id").Output()
		if err != nil || len(before) == 0 {
			t.Fatalf("reading the boot id: %v", err)
		}
		// 255 is ssh losing the connection as the guest goes down; any other failure is real.
		var exit *exec.ExitError
		if err := vm.ssh("sudo systemctl --no-block reboot").Run(); err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 255) {
			t.Fatalf("reboot: %v", err)
		}
		for deadline := time.Now().Add(5 * time.Minute); time.Now().Before(deadline); time.Sleep(5 * time.Second) {
			if now, err := vm.ssh("cat /proc/sys/kernel/random/boot_id").Output(); err == nil && len(now) > 0 && string(now) != string(before) {
				return
			}
		}
		t.Fatal("the VM did not come back after the reboot")
	}) {
		return
	}
	t.Run("doctor", func(t *testing.T) { vm.run(t, "~/.cache/overdrive/bin/overdrive doctor --check") })
	t.Run("idempotent", func(t *testing.T) { vm.run(t, "~/.cache/overdrive/bin/overdrive apply --plan") })
	t.Run("pacman owns the drop-ins", func(t *testing.T) {
		vm.run(t, "pacman -Qo /usr/share/overdrive/nftables.conf | grep -q overdrive-firewall")
	})
	t.Run("presets enabled the units", func(t *testing.T) { vm.run(t, "systemctl is-enabled nftables.service") })
	t.Run("firewall is up and lets sshd in", func(t *testing.T) {
		vm.run(t, "systemctl is-active nftables.service && sudo nft list chain inet filter input | grep -qE 'dport (22|ssh) accept'"+
			" || { systemctl status nftables.service --no-pager; systemctl list-dependencies --reverse nftables.service --no-pager;"+
			" sudo journalctl -b --no-pager -u nftables.service; sudo journalctl -b --no-pager | grep -iE 'nftables|nft ' | tail -20; exit 1; }")
	})
	t.Run("login screen data is seeded and synced", func(t *testing.T) {
		vm.run(t, "systemctl is-enabled overdrive-sddm-sync@$USER.path && systemctl is-active overdrive-sddm-sync@$USER.path"+
			" && readlink -e /usr/share/sddm/themes/simple_sddm_2/theme.conf.user && readlink -e /usr/share/sddm/themes/simple_sddm_2/Backgrounds/overdrive")
		// install rendered the scheme, so the greeter no longer holds the packaged default.
		vm.run(t, "test -s ~/.local/state/overdrive/palette.json && test -s ~/.config/overdrive/sddm.conf"+
			" && ! cmp -s /var/lib/overdrive/sddm/theme.conf.user /usr/share/overdrive/sddm/theme.conf.user")
		vm.run(t, "f=~/.config/overdrive/sddm.conf; printf 'Font=\"Rajdhani\"\\nMainScript=\"x.qml\"\\n' > $f"+
			" && for i in $(seq 40); do [ \"$(systemctl show -P ExecMainExitTimestampMonotonic overdrive-sddm-sync@$USER.service)\" != 0 ] && break; sleep 0.5; done"+
			" && systemctl show -P Result overdrive-sddm-sync@$USER.service | grep -qx success"+
			" && grep -qx 'Font=\"Rajdhani\"' /var/lib/overdrive/sddm/theme.conf.user && ! grep -q MainScript /var/lib/overdrive/sddm/theme.conf.user"+
			" || { systemctl status overdrive-sddm-sync@$USER.service --no-pager; sudo journalctl -b --no-pager -u overdrive-sddm-sync@$USER.service; exit 1; }")
	})
	t.Run("pacman.conf includes", func(t *testing.T) {
		vm.run(t, "grep -qx 'Include = /etc/pacman.d/overdrive-options.conf' /etc/pacman.conf && pacman-conf >/dev/null")
	})
	t.Run("not in the input group", func(t *testing.T) { vm.run(t, "! id -nG | grep -qw input") })
}

type guest struct {
	t    *testing.T
	ctx  context.Context
	key  string
	port int
}

func (g *guest) ssh(script string) *exec.Cmd {
	return exec.CommandContext(g.ctx, "ssh", "-i", g.key, "-p", fmt.Sprint(g.port),
		"-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-o", "LogLevel=ERROR",
		// QEMU's port forward keeps the host side open when the guest goes down; keep-alives notice.
		"-o", "ConnectTimeout=5", "-o", "ServerAliveInterval=5", "-o", "ServerAliveCountMax=3",
		"arch@127.0.0.1", script)
}

// run fails t, the calling (sub)test, so a failed step does not kill the parent from a subtest.
func (g *guest) run(t *testing.T, script string) {
	t.Helper()
	out, err := g.ssh(script).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", script, err, tail(string(out), 80))
	}
	t.Logf("%s:\n%s", script, tail(string(out), 20))
}

func (g *guest) waitSSH(limit time.Duration) {
	g.t.Helper()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if g.ssh("cloud-init status --wait >/dev/null; true").Run() == nil {
			return
		}
		time.Sleep(5 * time.Second)
	}
	g.t.Fatal("the VM did not come up over SSH")
}

// copyCheckout sends the tracked and untracked-but-not-ignored files, as the build does.
func (g *guest) copyCheckout(dir string) {
	g.t.Helper()
	list, err := exec.CommandContext(g.ctx, "git", "-C", dir, "ls-files", "-co", "--exclude-standard", "-z").Output()
	must(g.t, err)
	tar := exec.CommandContext(g.ctx, "tar", "-C", dir, "--null", "-T", "-", "-czf", "-")
	tar.Stdin = strings.NewReader(string(list))
	recv := g.ssh("mkdir -p overdrive && tar -C overdrive -xzf -")
	pipe, _ := tar.StdoutPipe()
	recv.Stdin = pipe
	must(g.t, recv.Start())
	must(g.t, tar.Run())
	must(g.t, recv.Wait())
}

func fetchImage(t *testing.T, ctx context.Context, cache, checkout string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(checkout, "tests", "vm", "image.toml"))
	must(t, err)
	var im image
	must(t, toml.Unmarshal(b, &im))
	path := filepath.Join(cache, "arch-"+im.Version+".qcow2")
	if sum, err := hashFile(path); err == nil && sum == im.SHA256 {
		return path
	}
	must(t, os.MkdirAll(cache, 0o755))
	t.Logf("downloading %s", im.URL)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, im.URL, nil)
	resp, err := http.DefaultClient.Do(req)
	must(t, err)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: %s", im.URL, resp.Status)
	}
	part := path + ".part"
	f, err := os.Create(part)
	must(t, err)
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), resp.Body)
	f.Close()
	must(t, err)
	if got := hex.EncodeToString(h.Sum(nil)); got != im.SHA256 {
		os.Remove(part)
		t.Fatalf("image sha256 %s, want %s", got, im.SHA256)
	}
	must(t, os.Rename(part, path))
	return path
}

// seedServer serves cloud-init's NoCloud data: one user with the test key and passwordless sudo.
func seedServer(t *testing.T, pub string) int {
	t.Helper()
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	must(t, err)
	userData := fmt.Sprintf(`#cloud-config
users:
  - name: arch
    sudo: ALL=(ALL) NOPASSWD:ALL
    groups: [wheel]
    shell: /bin/bash
    ssh_authorized_keys: [%q]
`, strings.TrimSpace(pub))
	mux := http.NewServeMux()
	mux.HandleFunc("/user-data", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, userData) })
	mux.HandleFunc("/meta-data", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "instance-id: overdrive-vm\n") })
	mux.HandleFunc("/vendor-data", func(w http.ResponseWriter, _ *http.Request) {})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return ln.Addr().(*net.TCPAddr).Port
}

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func cmd(ctx context.Context, name string, args ...string) error {
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %v: %s", name, err, out)
	}
	return nil
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func tail(s string, n int) string {
	l := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}
