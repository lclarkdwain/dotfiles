package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"strings"
	"testing"

	"overdrive/internal/core/run"
)

func withFake(t *testing.T, f *run.Fake) {
	t.Helper()
	prev := NewRunner
	NewRunner = func() run.Runner { return f }
	t.Cleanup(func() { NewRunner = prev })
}

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Main(args, strings.NewReader(""), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{{}, {"nope"}, {"--bogus-flag", "version"}, {"doctor", "extra"}} {
		if code, _, _ := runCLI(t, args...); code != ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, ExitUsage)
		}
	}
}

func TestVersionJSONEnvelope(t *testing.T) {
	code, out, _ := runCLI(t, "--json", "version")
	if code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	var env struct {
		Schema   int               `json:"schema"`
		Command  string            `json:"command"`
		Exit     int               `json:"exit"`
		Data     map[string]string `json:"data"`
		Messages []Message         `json:"messages"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	if env.Schema != 1 || env.Command != "version" || env.Data["go"] == "" || env.Messages == nil {
		t.Fatalf("envelope: %+v", env)
	}
}

func TestGlobalFlagsAfterCommand(t *testing.T) {
	code, out, _ := runCLI(t, "version", "--json")
	if code != ExitOK || !strings.HasPrefix(strings.TrimSpace(out), "{") {
		t.Fatalf("exit %d, out %q", code, out)
	}
}

func TestStatusInSandbox(t *testing.T) {
	code, out, _ := runCLI(t, "--root", t.TempDir(), "--json", "status")
	if code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	var env struct {
		Data status `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatal(err)
	}
	if !env.Data.Sandbox || env.Data.Host || env.Data.Mode != "unmanaged" {
		t.Fatalf("status: %+v", env.Data)
	}
}

func TestVerboseIsAFlagNotAnOption(t *testing.T) {
	g := &Global{}
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	g.register(fs)
	if err := fs.Parse([]string{"-v", "--verbose", "rest"}); err != nil {
		t.Fatal(err)
	}
	if g.Verbose != 2 || fs.Arg(0) != "rest" {
		t.Fatalf("Verbose = %d, args %v", g.Verbose, fs.Args())
	}
}

func TestJSONEnvelopeAlways(t *testing.T) {
	withFake(t, &run.Fake{})
	for _, c := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{"--json", "nope"}, ExitUsage, `unknown command "nope"`},
		{[]string{"--json", "--root", t.TempDir(), "apply", "--plan"}, ExitFailed, "host"},
		{[]string{"--json", "host", "bogus"}, ExitUsage, `unknown subcommand "bogus"`},
		{[]string{"--json", "doctor", "--no-such-flag"}, ExitUsage, "flag provided but not defined"},
		{[]string{"doctor", "--json", "extra"}, ExitUsage, `unexpected argument "extra"`},
		{[]string{"--json", "--bogus"}, ExitUsage, "flag provided but not defined"},
		{[]string{"--json"}, ExitUsage, "no command given"},
	} {
		code, out, _ := runCLI(t, c.args...)
		var env struct {
			Exit     int
			Messages []Message
		}
		if err := json.Unmarshal([]byte(out), &env); err != nil {
			t.Errorf("%v: no envelope: %v\n%s", c.args, err, out)
			continue
		}
		if code != c.code || env.Exit != c.code || len(env.Messages) == 0 || env.Messages[0].Level != "error" || !strings.Contains(env.Messages[0].Text, c.msg) {
			t.Errorf("%v: exit %d, envelope %+v", c.args, code, env)
		}
	}
}

func TestJSONHelpIsAnEnvelope(t *testing.T) {
	code, out, errOut := runCLI(t, "--json", "help")
	var env struct{ Exit int }
	if err := json.Unmarshal([]byte(out), &env); err != nil || code != ExitOK || !strings.Contains(errOut, "usage:") {
		t.Errorf("exit %d, %v\nstdout %s", code, err, out)
	}
}
