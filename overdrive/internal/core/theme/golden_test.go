package theme

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"overdrive/internal/core/manifest"
)

// The expected outputs come from the Python overdrive-theme (tests/golden/generate.sh), run on
// the repo's templates and schemes; regenerate them with `just golden` after changing either.
var (
	golden = filepath.Join("..", "..", "..", "..", "tests", "golden")
	source = filepath.Join("..", "..", "..", "..", "desktop", "theme", "config", "overdrive")
)

type goldenCase struct {
	name    string
	palette func(t *testing.T, base *Scheme) (*Scheme, string)
}

func newCase(scheme string, accent, base *float64) func(*testing.T, *Scheme) (*Scheme, string) {
	return func(t *testing.T, signal *Scheme) (*Scheme, string) {
		s, err := Derive(signal, accent, base)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(golden, "expected", t.Name()[len("TestGolden/"):], "scheme.toml"))
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Marshal(scheme); string(got) != string(want) {
			t.Errorf("scheme file differs:\n%s\nwant:\n%s", got, want)
		}
		// rendered as Python renders the file it wrote, so read back what we wrote
		back, err := ParseScheme(s.Marshal(scheme))
		if err != nil {
			t.Fatal(err)
		}
		return back, scheme
	}
}

func f(v float64) *float64 { return &v }

type target struct{ template, src, out string }

// moduleTargets is every public module's [[theme]] output, as a path under the golden home.
func moduleTargets(t *testing.T) []target {
	t.Helper()
	repo, err := manifest.LoadRepo(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var out []target
	owner := map[string]string{}
	for id, m := range repo.Modules {
		for _, th := range m.Theme {
			rel, ok := strings.CutPrefix(th.Dest, "$XDG_CONFIG_HOME/")
			if !ok {
				t.Fatalf("%s: %s is outside $XDG_CONFIG_HOME, which the golden set covers", id, th.Dest)
			}
			if o := owner[th.Template]; o != "" && o != id {
				t.Fatalf("template %s is in both %s and %s", th.Template, o, id)
			}
			owner[th.Template] = id
			out = append(out, target{th.Template, filepath.Join(m.Dir, "theme", th.Template), ".config/" + rel})
		}
	}
	if len(out) < 25 {
		t.Fatalf("found %d theme outputs; Overdrive's own modules have 25", len(out))
	}
	return out
}

func TestGolden(t *testing.T) {
	signal, err := LoadScheme(filepath.Join(source, "schemes", "signal.toml"))
	if err != nil {
		t.Fatal(err)
	}
	targets := moduleTargets(t)

	var cases []goldenCase
	schemes, _ := filepath.Glob(filepath.Join(source, "schemes", "*.toml"))
	for _, p := range schemes {
		name := strings.TrimSuffix(filepath.Base(p), ".toml")
		cases = append(cases, goldenCase{"scheme-" + name, func(t *testing.T, _ *Scheme) (*Scheme, string) {
			s, err := LoadScheme(p)
			if err != nil {
				t.Fatal(err)
			}
			return s, name
		}})
	}
	hists, _ := filepath.Glob(filepath.Join(golden, "histograms", "*.txt"))
	for _, p := range hists {
		cases = append(cases, goldenCase{"dynamic-" + strings.TrimSuffix(filepath.Base(p), ".txt"), func(t *testing.T, base *Scheme) (*Scheme, string) {
			h, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			s, err := Dynamic(string(h), base)
			if err != nil {
				t.Fatal(err)
			}
			return s, "dynamic"
		}})
	}
	cases = append(cases,
		goldenCase{"new-0", newCase("hue0", f(0), nil)},
		goldenCase{"new-95", newCase("hue95", f(95.5), nil)},
		goldenCase{"new-200-base180", newCase("hue200", f(200), f(180))},
		goldenCase{"new-330", newCase("hue330", f(330), nil)},
		goldenCase{"new-mono", newCase("greys", nil, nil)},
	)
	if len(schemes) < 7 || len(hists) < 3 {
		t.Fatalf("found %d schemes and %d histograms; the golden set needs at least 7 and 3", len(schemes), len(hists))
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			want := readSums(t, filepath.Join(golden, "expected", c.name, "sha256"))
			palette, name := c.palette(t, signal)
			got := map[string]string{}
			for _, tg := range targets {
				tmpl, err := ReadTemplate(tg.src)
				if err != nil {
					t.Fatal(err)
				}
				text, err := Render(tmpl, palette, tg.template)
				if err != nil {
					t.Fatal(err)
				}
				got[tg.out] = sum([]byte(text))
			}
			pj := palette.PaletteJSON(name)
			got[".local/state/overdrive/palette.json"] = sum(pj)
			if wantPJ, err := os.ReadFile(filepath.Join(golden, "expected", c.name, "palette.json")); err != nil {
				t.Fatal(err)
			} else if string(pj) != string(wantPJ) {
				t.Errorf("palette.json differs:\n%s\nwant:\n%s", pj, wantPJ)
			}
			for path, w := range want {
				if got[path] != w {
					t.Errorf("%s differs from the Python output", path)
				}
			}
			if len(got) != len(want) {
				t.Errorf("rendered %d files, Python wrote %d", len(got), len(want))
			}
		})
	}
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func readSums(t *testing.T, path string) map[string]string {
	t.Helper()
	fh, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		h, p, ok := strings.Cut(sc.Text(), "  ")
		if !ok {
			t.Fatalf("%s: bad line %q", path, sc.Text())
		}
		out[p] = h
	}
	if len(out) == 0 {
		t.Fatalf("%s: empty", path)
	}
	return out
}
