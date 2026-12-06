package ssh

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"overdrive/internal/core/run"
)

// Published are the host key fingerprints git hosts publish in their documentation, by key type;
// a scanned key is trusted only when it matches (ADR 0015). Checked 2026-12-06 against
// docs.github.com, docs.gitlab.com and docs.codeberg.org.
var Published = map[string]map[string]string{
	"github.com": {
		"ssh-ed25519":         "SHA256:+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU",
		"ecdsa-sha2-nistp256": "SHA256:p2QAMXNIC1TJYWeIOttrVc98/R1BUFWu3/LiyKgUfQM",
		"ssh-rsa":             "SHA256:uNiVztksCsDhcc0u9e8BujQXVUpKZIDTMczCvj3tD2s",
	},
	"gitlab.com": {
		"ssh-ed25519":         "SHA256:eUXGGm1YGsMAS7vkcx6JOJdOGHPem5gQp4taiCfCLB8",
		"ecdsa-sha2-nistp256": "SHA256:HbW3g8zUjNSksFbqTiUWPWg2Bq1x8xdGUrliXFzSnUw",
		"ssh-rsa":             "SHA256:ROQFvPThGrW4RuWLoL9tq9I9zJ42fK4XywyRtbOz/EQ",
	},
	"codeberg.org": {
		"ssh-ed25519":         "SHA256:mIlxA9k46MmM6qdJOdMnAQpzGxF4WIVVL+fj+wZbw0g",
		"ecdsa-sha2-nistp256": "SHA256:T9FYDEHELhVkulEKKwge5aVhVTbqCW0MIRwAfpARs/E",
		"ssh-rsa":             "SHA256:6QQmYi4ppFS4/+zSZ5S4IU+4sa6rwvQ4PbhCtPEBekQ",
	},
}

// GitHost reports whether host is a git host Overdrive knows: its greeting and published keys.
func GitHost(host string) bool {
	_, ok := Published[host]
	return ok
}

// HostKey is one key a host presented.
type HostKey struct {
	Type        string `json:"type"`
	Key         string `json:"key"` // base64 blob
	Fingerprint string `json:"fingerprint"`
}

// Fingerprint is the SHA256 fingerprint of a base64 key blob, as ssh-keygen -l prints it.
func Fingerprint(blob string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(blob)
	if err != nil {
		return "", fmt.Errorf("key is not base64: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:]), nil
}

// KnownName is how known_hosts names a host: "host", or "[host]:port" off port 22.
func KnownName(host string, port int) string {
	if port == 0 || port == 22 {
		return host
	}
	return "[" + host + "]:" + strconv.Itoa(port)
}

// Scan fetches a host's ed25519 key with ssh-keyscan.
func Scan(ctx context.Context, r run.Runner, host string, port int) (HostKey, error) {
	args := []string{"-T", "10", "-t", "ed25519"}
	if port != 0 && port != 22 {
		args = append(args, "-p", strconv.Itoa(port))
	}
	out, err := r.Output(ctx, "ssh-keyscan", append(args, host)...)
	if err != nil {
		return HostKey{}, err
	}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || strings.HasPrefix(f[0], "#") {
			continue
		}
		fp, err := Fingerprint(f[2])
		if err != nil {
			return HostKey{}, err
		}
		return HostKey{Type: f[1], Key: f[2], Fingerprint: fp}, nil
	}
	return HostKey{}, fmt.Errorf("%s presented no ed25519 host key", host)
}

// Verify checks a scanned key against the host's published fingerprint. ok is false with no error
// when the host publishes none, so the user must confirm it.
func Verify(host string, k HostKey) (ok bool, err error) {
	want, known := Published[host][k.Type]
	switch {
	case !known:
		return false, nil
	case want != k.Fingerprint:
		return false, fmt.Errorf("%s presented %s, but %s publishes %s; not trusted", host, k.Fingerprint, host, want)
	}
	return true, nil
}

// Known reports whether known_hosts already holds a key for name.
func Known(ctx context.Context, r run.Runner, file, name string) bool {
	out, err := r.Output(ctx, "ssh-keygen", "-F", name, "-f", file)
	return err == nil && strings.TrimSpace(out) != ""
}

// KnownLine is the known_hosts line for a verified key.
func KnownLine(name string, k HostKey) string {
	return name + " " + k.Type + " " + k.Key + "\n"
}

// Judge reads `ssh -T` output from a git host: success is its greeting, not the exit code, which
// is 1 on success for GitHub. account is who the host says the key belongs to, when it says.
func Judge(out string) (ok bool, account string) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Hi there, ") && strings.Contains(line, "successfully authenticated"):
			name, _, _ := strings.Cut(strings.TrimPrefix(line, "Hi there, "), "!")
			return true, name
		case strings.HasPrefix(line, "Hi ") && strings.Contains(line, "successfully authenticated"):
			name, _, _ := strings.Cut(strings.TrimPrefix(line, "Hi "), "!")
			return true, name
		case strings.HasPrefix(line, "Welcome to GitLab, "):
			name := strings.TrimSuffix(strings.TrimPrefix(line, "Welcome to GitLab, "), "!")
			return true, strings.TrimPrefix(name, "@")
		}
	}
	return false, ""
}
