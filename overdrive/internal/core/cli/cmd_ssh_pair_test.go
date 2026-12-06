package cli

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/run"
	"overdrive/internal/core/ssh"
)

func testEdLine(t *testing.T) (line, blob string) {
	t.Helper()
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	lp := func(b []byte) []byte { return append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...) }
	blob = base64.StdEncoding.EncodeToString(append(lp([]byte("ssh-ed25519")), lp(pub)...))
	return "ssh-ed25519 " + blob + " laptop-machines", blob
}

// Two sandboxes pair over loopback, each answering through the --json question protocol.
func TestSSHPairEndToEnd(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	oldPort, oldHost, oldOK := pairPort, hostname, pairAddrOK
	pairPort, hostname = port, func() (string, error) { return "box", nil }
	pairAddrOK = func(_, _ net.IP, _ []net.IP) bool { return true }
	t.Cleanup(func() { pairPort, hostname, pairAddrOK = oldPort, oldHost, oldOK })

	_, hostBlob := testEdLine(t)
	clientLine, _ := testEdLine(t)
	desk := t.TempDir()
	os.MkdirAll(filepath.Join(desk, "sysroot", "etc/ssh/sshd_config.d"), 0o755)
	os.WriteFile(filepath.Join(desk, "sysroot", sshdDropIn), []byte("x\n"), 0o644)
	os.MkdirAll(filepath.Join(desk, "sysroot", "etc/overdrive"), 0o755)
	os.WriteFile(filepath.Join(desk, "sysroot", homeNetworksFile), []byte("0b7c1b8e-1111-4a3b-9c2d-123456789abc Home\n"), 0o644)
	lap, lapDir := sshSandbox(t, map[string]string{"id_ed25519_machines": "k", "id_ed25519_machines.pub": clientLine + "\n"})

	withFake(t, &run.Fake{Outputs: map[string]string{
		"nmcli -t -f NAME,UUID,TYPE,DEVICE connection show": "Home:0b7c1b8e-1111-4a3b-9c2d-123456789abc:802-3-ethernet:lo\n",
		"ssh-keyscan -T 10 -t ed25519 127.0.0.1":            "127.0.0.1 ssh-ed25519 " + hostBlob + "\n",
	}})

	deskOut, deskOutW := io.Pipe()
	lapIn, lapInW := io.Pipe()
	codeCh, numCh := make(chan string, 1), make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(deskOut)
		for sc.Scan() {
			var ev struct{ Event, Message string }
			json.Unmarshal(sc.Bytes(), &ev)
			switch ev.Event {
			case "code":
				f := strings.Fields(ev.Message)
				codeCh <- f[2] + f[3]
			case "number":
				numCh <- ev.Message[strings.LastIndex(ev.Message, "Number: ")+8:]
			}
		}
	}()
	deskDone := make(chan int)
	var deskErr strings.Builder
	go func() {
		code := Main([]string{"--root", desk, "--json", "ssh", "pair", "--allow"}, strings.NewReader(`{"answer":"y"}`+"\n"), deskOutW, &deskErr)
		deskOutW.Close()
		deskDone <- code
	}()
	go func() {
		fmt.Fprintf(lapInW, "{\"answer\":%q}\n", <-codeCh)
		fmt.Fprintf(lapInW, "{\"answer\":%q}\n", <-numCh)
		fmt.Fprintf(lapInW, "{\"answer\":\"later\"}\n")
	}()
	var lapOut, lapErr strings.Builder
	lapCode := Main([]string{"--root", lap, "--json", "ssh", "pair", "127.0.0.1"}, lapIn, &lapOut, &lapErr)
	if d := <-deskDone; d != ExitOK || lapCode != ExitOK {
		t.Fatalf("desktop %d %s\nlaptop %d\n%s%s", d, deskErr.String(), lapCode, lapOut.String(), lapErr.String())
	}
	auth, _ := os.ReadFile(filepath.Join(desk, "home/.ssh/authorized_keys"))
	if !strings.Contains(string(auth), `from="10.0.0.0/8`) || !strings.Contains(string(auth), "overdrive:box:") {
		t.Fatalf("authorized_keys:\n%s", auth)
	}
	own, _ := os.ReadFile(filepath.Join(lapDir, ssh.OwnFile))
	known, _ := os.ReadFile(filepath.Join(lapDir, "known_hosts"))
	if !strings.Contains(string(own), "Host box\n  HostName box.local\n") || !strings.Contains(string(own), "StrictHostKeyChecking yes") ||
		string(known) != "box ssh-ed25519 "+hostBlob+"\n" {
		t.Fatalf("own:\n%s\nknown:\n%s", own, known)
	}
	if pin := ssh.LoadState(filepath.Join(lap, "home/.local/state/overdrive/ssh.json")).Pins["box"]; !strings.HasPrefix(pin, "ssh-ed25519 SHA256:") {
		t.Fatalf("pin %q", pin)
	}
}
