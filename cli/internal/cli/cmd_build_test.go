package cli

import (
	"errors"
	"strings"
	"testing"
)

func TestBuildVersion(t *testing.T) {
	const sum = "0123456789abcdef"
	fakeGit := func(out map[string]string) func(...string) (string, error) {
		return func(args ...string) (string, error) {
			if v, ok := out[strings.Join(args, " ")]; ok {
				return v, nil
			}
			return "", errors.New("no such output")
		}
	}
	for _, c := range []struct {
		name string
		out  map[string]string
		want string
	}{
		{"untagged clean", map[string]string{"rev-list --count HEAD": "57\n", "status --porcelain": ""}, "0.0.0-dev.r57.gabc1234"},
		{"untagged dirty", map[string]string{"rev-list --count HEAD": "57\n", "status --porcelain": " M x\n"}, "0.0.0-dev.r57.gabc1234.d01234567"},
		{"tagged", map[string]string{"describe --tags --match v*": "v1.2.0-5-gabc1234\n", "status --porcelain": ""}, "1.2.0-5-gabc1234"},
		{"no history", map[string]string{}, "0.0.0-dev"},
	} {
		if got := buildVersion(fakeGit(c.out), "abc1234", sum); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
