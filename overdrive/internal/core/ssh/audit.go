package ssh

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"os"
	"strings"
)

// Passphrase reads whether a private key is protected, from its header only: nothing is decrypted
// and nothing prompts. It is "yes", "no" or "unknown".
func Passphrase(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return "unknown"
	}
	s := string(b)
	const begin, end = "-----BEGIN OPENSSH PRIVATE KEY-----", "-----END OPENSSH PRIVATE KEY-----" // devcheck:allow private-key
	if i := strings.Index(s, begin); i >= 0 {
		body := s[i+len(begin):]
		if j := strings.Index(body, end); j >= 0 {
			body = body[:j]
		}
		raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(body), ""))
		magic := []byte("openssh-key-v1\x00")
		if err != nil || !bytes.HasPrefix(raw, magic) || len(raw) < len(magic)+4 {
			return "unknown"
		}
		raw = raw[len(magic):]
		n := binary.BigEndian.Uint32(raw)
		if uint64(n) > uint64(len(raw)-4) {
			return "unknown"
		}
		if string(raw[4:4+n]) == "none" {
			return "no"
		}
		return "yes"
	}
	if strings.Contains(s, "-----BEGIN ") && strings.Contains(s, "PRIVATE KEY-----") {
		if strings.Contains(s, "ENCRYPTED") {
			return "yes"
		}
		return "no"
	}
	return "unknown"
}

// Weakness is why a key should be replaced, or "": DSA is refused by current OpenSSH, and RSA under
// 3072 bits is below what NIST recommends past 2030.
func Weakness(k Key) string {
	switch strings.ToUpper(k.Type) {
	case "DSA":
		return "DSA keys no longer work with current OpenSSH; replace it"
	case "RSA":
		if k.Bits < 3072 {
			return "RSA under 3072 bits; replace it with ed25519"
		}
	}
	return ""
}
