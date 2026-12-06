package ssh

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"regexp"
	"strings"
	"time"
)

// Pairing (ADR 0019, revised 2026-12-06): commit-then-reveal, then a six-digit number the owner
// compares by typing it. These are the protocol's fixed values.
const (
	PairPort     = 47022
	PairWindow   = 5 * time.Minute
	PairMsgLimit = 8 << 10
	PairMsgTime  = 10 * time.Second
	PairHumanFor = 2 * time.Minute
	PairMaxWrong = 5
	nonceLen     = 32
)

var (
	// ErrWrongCode ends one connection; the window stays open for the next.
	ErrWrongCode = errors.New("wrong pairing code")
	PairUserRe   = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
)

// lp is a field with its 4-byte big-endian length in front.
func lp(b []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(len(b)))
	return append(out, b...)
}

func hashLP(fields ...[]byte) []byte {
	h := sha256.New()
	for _, f := range fields {
		h.Write(lp(f))
	}
	return h.Sum(nil)
}

// PairCommit is the laptop's commitment to everything it reveals later.
func PairCommit(clientBlob, nonceC []byte, laptop string) []byte {
	return hashLP([]byte("overdrive-pair-v1/commit"), clientBlob, nonceC, []byte(laptop))
}

// PairNumber is the comparison number both screens show, "123 456".
func PairNumber(commit, clientBlob, nonceC []byte, laptop string, hostBlob, nonceS []byte, user, desktop string) string {
	t := hashLP([]byte("overdrive-pair-v1/sas"), []byte("1"), commit, clientBlob, nonceC, []byte(laptop), hostBlob, nonceS, []byte(user), []byte(desktop))
	n := binary.BigEndian.Uint64(t[:8]) % 1_000_000
	s := fmt.Sprintf("%06d", n)
	return s[:3] + " " + s[3:]
}

// SameNumber compares what the owner typed with the number, ignoring spaces.
func SameNumber(typed, number string) bool {
	clean := func(s string) []byte { return []byte(strings.ReplaceAll(strings.TrimSpace(s), " ", "")) }
	return subtle.ConstantTimeCompare(clean(typed), clean(number)) == 1
}

// ed25519Blob checks a line is exactly one ssh-ed25519 key and returns its wire blob.
func ed25519Blob(line string) ([]byte, error) {
	f := strings.Fields(line)
	if len(f) < 2 || len(f) > 3 || f[0] != "ssh-ed25519" || strings.ContainsAny(line, "\r\n") {
		return nil, errors.New("not one ssh-ed25519 key")
	}
	raw, err := base64.StdEncoding.DecodeString(f[1])
	if err != nil || len(raw) < 4 {
		return nil, errors.New("not one ssh-ed25519 key")
	}
	n := binary.BigEndian.Uint32(raw)
	if uint64(n) > uint64(len(raw)-4) || string(raw[4:4+n]) != "ssh-ed25519" {
		return nil, errors.New("not one ssh-ed25519 key")
	}
	return raw, nil
}

// Messages, one JSON line each.
type (
	pairHello struct {
		V      int    `json:"v"`
		Code   string `json:"code"`
		Commit []byte `json:"commit"`
	}
	pairOffer struct {
		V       int    `json:"v"`
		HostKey string `json:"host_key"`
		User    string `json:"user"`
		Device  string `json:"device"`
		Nonce   []byte `json:"nonce"`
	}
	pairReveal struct {
		ClientKey string `json:"client_key"`
		Nonce     []byte `json:"nonce"`
		Device    string `json:"device"`
	}
	pairConfirm struct {
		Confirm bool `json:"confirm"`
	}
	pairOK struct {
		OK bool `json:"ok"`
	}
)

// pairConn reads and writes the protocol's lines with their limits.
type pairConn struct {
	c net.Conn
	r *bufio.Reader
}

func newPairConn(c net.Conn) *pairConn {
	return &pairConn{c: c, r: bufio.NewReaderSize(io.LimitReader(c, 8*PairMsgLimit), PairMsgLimit+1)}
}

func (p *pairConn) send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_ = p.c.SetWriteDeadline(time.Now().Add(PairMsgTime))
	_, err = p.c.Write(append(b, '\n'))
	return err
}

func (p *pairConn) recv(v any, within time.Duration) error {
	_ = p.c.SetReadDeadline(time.Now().Add(within))
	line, err := p.r.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		return errors.New("a message over 8 KiB")
	}
	if err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(line))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

func newNonce() ([]byte, error) {
	b := make([]byte, nonceLen)
	_, err := rand.Read(b)
	return b, err
}

// PairServer is the desktop's side: what it offers and how it asks its owner.
type PairServer struct {
	Code    string
	HostKey string // ssh-ed25519 line sshd serves
	User    string
	Device  string
	// Show puts the number, the peer's address and device on the desktop's screen.
	Show func(number, peer, device string)
	// Confirm asks the desktop's owner y/n with the number shown.
	Confirm func() bool
	// Authorize writes the laptop's key; it runs only after both confirmations.
	Authorize func(clientKey, device string) error
}

// Serve runs one pairing over c. ErrWrongCode means only this connection failed.
func (s PairServer) Serve(c net.Conn) error {
	p := newPairConn(c)
	hostBlob, err := ed25519Blob(s.HostKey)
	if err != nil {
		return fmt.Errorf("this machine's host key: %w", err)
	}
	var hello pairHello
	if err := p.recv(&hello, PairMsgTime); err != nil {
		return fmt.Errorf("%w (%v)", ErrWrongCode, err)
	}
	if hello.V != 1 || subtle.ConstantTimeCompare([]byte(hello.Code), []byte(s.Code)) != 1 {
		return ErrWrongCode
	}
	if len(hello.Commit) != sha256.Size {
		return errors.New("a malformed commitment")
	}
	nonceS, err := newNonce()
	if err != nil {
		return err
	}
	if err := p.send(pairOffer{V: 1, HostKey: s.HostKey, User: s.User, Device: s.Device, Nonce: nonceS}); err != nil {
		return err
	}
	var rev pairReveal
	if err := p.recv(&rev, PairMsgTime); err != nil {
		return err
	}
	clientBlob, err := ed25519Blob(rev.ClientKey)
	switch {
	case err != nil:
		return fmt.Errorf("the laptop's key: %w", err)
	case len(rev.Nonce) != nonceLen:
		return errors.New("a nonce of the wrong length")
	case !ValidDevice(rev.Device):
		return errors.New("the laptop's device name is not a hostname label")
	case subtle.ConstantTimeCompare(PairCommit(clientBlob, rev.Nonce, rev.Device), hello.Commit) != 1:
		return errors.New("the laptop's key does not match what it committed to: someone is in the middle")
	}
	number := PairNumber(hello.Commit, clientBlob, rev.Nonce, rev.Device, hostBlob, nonceS, s.User, s.Device)
	s.Show(number, c.RemoteAddr().String(), rev.Device)
	deadline := time.Now().Add(PairHumanFor)
	if !s.Confirm() {
		return errors.New("not confirmed here")
	}
	var conf pairConfirm
	if err := p.recv(&conf, time.Until(deadline)); err != nil || !conf.Confirm {
		return errors.New("not confirmed on the laptop")
	}
	if err := s.Authorize(strings.TrimSpace(rev.ClientKey), rev.Device); err != nil {
		return err
	}
	return p.send(pairOK{OK: true})
}

// PairClient is the laptop's side.
type PairClient struct {
	Code      string
	ClientKey string // the machines key's .pub line
	Device    string
	// Type asks the owner to type the number the desktop shows; it returns what was typed.
	Type func() (string, error)
}

// PairResult is what the laptop learned, valid only when Pair returns nil.
type PairResult struct {
	HostKey, User, Device string
}

// ErrMaybeAuthorized is a pairing that failed after the laptop confirmed: the desktop may hold the
// key though the laptop wrote nothing.
var ErrMaybeAuthorized = errors.New("may be authorized on the desktop: run `overdrive ssh revoke` there, or pair again")

// Pair runs the laptop's side over c.
func (cl PairClient) Pair(c net.Conn) (PairResult, error) {
	p := newPairConn(c)
	clientBlob, err := ed25519Blob(cl.ClientKey)
	if err != nil {
		return PairResult{}, fmt.Errorf("the machines key: %w", err)
	}
	nonceC, err := newNonce()
	if err != nil {
		return PairResult{}, err
	}
	commit := PairCommit(clientBlob, nonceC, cl.Device)
	if err := p.send(pairHello{V: 1, Code: cl.Code, Commit: commit}); err != nil {
		return PairResult{}, err
	}
	var off pairOffer
	if err := p.recv(&off, PairMsgTime); err != nil {
		return PairResult{}, errors.New("no answer: a wrong code, or the desktop is not pairing")
	}
	hostBlob, err := ed25519Blob(off.HostKey)
	switch {
	case off.V != 1:
		return PairResult{}, fmt.Errorf("protocol version %d", off.V)
	case err != nil:
		return PairResult{}, fmt.Errorf("the desktop's host key: %w", err)
	case !ValidDevice(off.Device):
		return PairResult{}, errors.New("the desktop's device name is not a hostname label")
	case !PairUserRe.MatchString(off.User):
		return PairResult{}, errors.New("the desktop's user name is not a login name")
	case len(off.Nonce) != nonceLen:
		return PairResult{}, errors.New("a nonce of the wrong length")
	}
	if err := p.send(pairReveal{ClientKey: cl.ClientKey, Nonce: nonceC, Device: cl.Device}); err != nil {
		return PairResult{}, err
	}
	number := PairNumber(commit, clientBlob, nonceC, cl.Device, hostBlob, off.Nonce, off.User, off.Device)
	typed, err := cl.Type()
	if err != nil {
		return PairResult{}, err
	}
	if !SameNumber(typed, number) {
		_ = p.send(pairConfirm{Confirm: false})
		return PairResult{}, errors.New("the numbers differ: someone may be in the middle; nothing written")
	}
	if err := p.send(pairConfirm{Confirm: true}); err != nil {
		return PairResult{}, errors.New("the desktop ended the pairing before it heard the laptop's confirmation; nothing written")
	}
	var ok pairOK
	if err := p.recv(&ok, PairHumanFor); err != nil || !ok.OK {
		return PairResult{}, ErrMaybeAuthorized
	}
	return PairResult{HostKey: strings.TrimSpace(off.HostKey), User: off.User, Device: off.Device}, nil
}

// PrivateIP reports whether ip is in the ranges server mode lets in.
func PrivateIP(ip net.IP) bool {
	if ip4 := ip.To4(); ip4 != nil {
		return ip4.IsPrivate()
	}
	return ip.IsPrivate() || ip.IsLinkLocalUnicast()
}
