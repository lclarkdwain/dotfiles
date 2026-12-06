package root

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var forbiddenPrefixes = []string{"/etc", "/proc", "/sys", "/usr", "/var", "/home", "/boot", "/run"}

// Packages whose calls take filesystem paths or commands; a literal system path passed to them
// bypasses the sandbox. Paths in messages and data comparisons are fine.
var pathPackages = map[string]bool{"os": true, "filepath": true, "syscall": true, "unix": true, "exec": true, "fs": true, "ioutil": true}

func checkPathLiterals(t *testing.T, fset *token.FileSet, expr ast.Expr) {
	ast.Inspect(expr, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		for _, p := range forbiddenPrefixes {
			if s == p || strings.HasPrefix(s, p+"/") {
				t.Errorf("%s: literal %q: resolve system paths with Roots.SysPath", fset.Position(lit.Pos()), s)
			}
		}
		return true
	})
}

// TestOnlyRootTouchesTheMachine keeps every path resolution in this package, so --root
// sandboxes everything.
func TestOnlyRootTouchesTheMachine(t *testing.T) {
	moduleRoot := filepath.Join("..", "..", "..")
	fset := token.NewFileSet()
	err := filepath.WalkDir(moduleRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "vendor" || d.Name() == "testdata" || filepath.Clean(path) == filepath.Join(moduleRoot, "internal", "core", "root") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			if pathPackages[pkg.Name] {
				for _, arg := range call.Args {
					checkPathLiterals(t, fset, arg)
				}
			}
			if pkg.Name == "os" {
				switch sel.Sel.Name {
				case "UserHomeDir", "UserConfigDir", "UserCacheDir":
					t.Errorf("%s: os.%s: use Roots", fset.Position(call.Pos()), sel.Sel.Name)
				case "Getenv", "LookupEnv":
					if len(call.Args) == 1 {
						if lit, ok := call.Args[0].(*ast.BasicLit); ok {
							name, _ := strconv.Unquote(lit.Value)
							if name == "HOME" || strings.HasPrefix(name, "XDG_") {
								t.Errorf("%s: os.%s(%q): use Roots", fset.Position(call.Pos()), sel.Sel.Name, name)
							}
						}
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
