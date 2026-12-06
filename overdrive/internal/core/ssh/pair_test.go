package ssh

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"strings"
	"testing"
)

func edLine(t *testing.T, comment string) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	blob := append(lp([]byte("ssh-ed25519")), lp(pub)...)
	return strings.TrimSpace("ssh-ed25519 " + base64.StdEncoding.EncodeToString(blob) + " " + comment)
}

type pairRun struct {
	srvErr, cliErr error
	res            PairResult
	authorized     string
	shown          string
}

// runPair pairs over an in-memory connection; mid, when set, sits between the two.
func runPair(t *testing.T, srv PairServer, cli PairClient, typeIt func(shown string) string) pairRun {
	t.Helper()
	a, b := net.Pipe()
	var r pairRun
	shown := make(chan string, 1)
	srv.Show = func(n, _, _ string) { shown <- n }
	if srv.Confirm == nil {
		srv.Confirm = func() bool { return true }
	}
	srv.Authorize = func(k, d string) error { r.authorized = d; return nil }
	cli.Type = func() (string, error) {
		n := <-shown
		r.shown = n
		return typeIt(n), nil
	}
	done := make(chan error)
	go func() { err := srv.Serve(a); a.Close(); done <- err }()
	r.res, r.cliErr = cli.Pair(b)
	b.Close()
	r.srvErr = <-done
	return r
}

func TestPairHappy(t *testing.T) {
	host, client := edLine(t, ""), edLine(t, "laptop")
	r := runPair(t, PairServer{Code: "123456", HostKey: host, User: "me", Device: "desk"},
		PairClient{Code: "123456", ClientKey: client, Device: "laptop"}, func(n string) string { return n })
	if r.srvErr != nil || r.cliErr != nil {
		t.Fatalf("server %v, client %v", r.srvErr, r.cliErr)
	}
	if r.res.HostKey != host || r.res.User != "me" || r.res.Device != "desk" || r.authorized != "laptop" || len(r.shown) != 7 {
		t.Fatalf("%+v %q %q", r.res, r.authorized, r.shown)
	}
}

func TestPairWrongCode(t *testing.T) {
	r := runPair(t, PairServer{Code: "123456", HostKey: edLine(t, ""), User: "me", Device: "desk"},
		PairClient{Code: "654321", ClientKey: edLine(t, ""), Device: "laptop"}, func(n string) string { return n })
	if !errors.Is(r.srvErr, ErrWrongCode) || r.cliErr == nil || r.authorized != "" {
		t.Fatalf("server %v, client %v", r.srvErr, r.cliErr)
	}
}

func TestPairNumberMismatchWritesNothing(t *testing.T) {
	r := runPair(t, PairServer{Code: "1", HostKey: edLine(t, ""), User: "me", Device: "desk"},
		PairClient{Code: "1", ClientKey: edLine(t, ""), Device: "laptop"}, func(string) string { return "000 000" })
	if r.cliErr == nil || r.srvErr == nil || r.authorized != "" || r.res.HostKey != "" {
		t.Fatalf("server %v, client %v, authorized %q", r.srvErr, r.cliErr, r.authorized)
	}
}

func TestPairDesktopRefuses(t *testing.T) {
	r := runPair(t, PairServer{Code: "1", HostKey: edLine(t, ""), User: "me", Device: "desk", Confirm: func() bool { return false }},
		PairClient{Code: "1", ClientKey: edLine(t, ""), Device: "laptop"}, func(n string) string { return n })
	if r.cliErr == nil || r.authorized != "" || r.res.HostKey != "" {
		t.Fatalf("client %v, authorized %q", r.cliErr, r.authorized)
	}
}

// A reveal that differs from the commitment, here only the device name, is refused.
func TestPairCommitCoversDevice(t *testing.T) {
	key := edLine(t, "")
	blob, _ := ed25519Blob(key)
	nonce := make([]byte, nonceLen)
	commit := PairCommit(blob, nonce, "laptop")
	a, b := net.Pipe()
	done := make(chan error)
	go func() {
		done <- PairServer{Code: "1", HostKey: edLine(t, ""), User: "me", Device: "desk",
			Show: func(_, _, _ string) {}, Confirm: func() bool { return true }, Authorize: func(string, string) error { return nil }}.Serve(a)
		a.Close()
	}()
	p := newPairConn(b)
	p.send(pairHello{V: 1, Code: "1", Commit: commit})
	var off pairOffer
	if err := p.recv(&off, PairMsgTime); err != nil {
		t.Fatal(err)
	}
	p.send(pairReveal{ClientKey: key, Nonce: nonce, Device: "laptop2"})
	b.Close()
	if err := <-done; err == nil || !strings.Contains(err.Error(), "committed") {
		t.Fatalf("server took a changed reveal: %v", err)
	}
}

// The laptop refuses a desktop whose fields would inject config, before showing anything.
func TestPairChecksPeerFields(t *testing.T) {
	for _, off := range []pairOffer{
		{V: 1, User: "me", Device: "desk\n  ProxyCommand x"},
		{V: 1, User: "me\nx", Device: "desk"},
		{V: 1, User: "me", Device: "desk", HostKey: "ssh-rsa AAAA"},
	} {
		a, b := net.Pipe()
		go func() {
			p := newPairConn(a)
			var h pairHello
			p.recv(&h, PairMsgTime)
			if off.HostKey == "" {
				off.HostKey = edLine(t, "")
			}
			off.Nonce = make([]byte, nonceLen)
			p.send(off)
			a.Close()
		}()
		typed := false
		_, err := PairClient{Code: "1", ClientKey: edLine(t, ""), Device: "laptop", Type: func() (string, error) { typed = true; return "", nil }}.Pair(b)
		b.Close()
		if err == nil || typed {
			t.Errorf("%+v accepted (typed %v)", off, typed)
		}
	}
}

func TestPairNumber(t *testing.T) {
	n := PairNumber([]byte("c"), []byte("k"), []byte("n"), "l", []byte("h"), []byte("s"), "u", "d")
	if len(n) != 7 || n[3] != ' ' || !SameNumber(strings.ReplaceAll(n, " ", ""), n) || SameNumber("000000", n) && n != "000 000" {
		t.Fatalf("%q", n)
	}
	if PairNumber([]byte("c"), []byte("k"), []byte("n"), "l", []byte("h"), []byte("s"), "u", "e") == n {
		t.Error("the desktop's name does not reach the number")
	}
	if !PrivateIP(net.ParseIP("192.168.1.2")) || !PrivateIP(net.ParseIP("fe80::1")) || !PrivateIP(net.ParseIP("fd00::1")) ||
		PrivateIP(net.ParseIP("8.8.8.8")) || PrivateIP(net.ParseIP("2001:db8::1")) || PrivateIP(net.ParseIP("100.64.0.1")) {
		t.Error("PrivateIP")
	}
}
