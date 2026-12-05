package httpapi_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// The HTTP layer may depend on the service, never on the store or generated SQL.
// JSON and error envelopes are written in one place so their shape cannot drift.
func TestHTTPLayerStaysThin(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}

		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if p == "wada-feedback/internal/store" || strings.HasPrefix(p, "wada-feedback/internal/store/") {
				t.Errorf("%s imports %s; handlers must go through internal/service", name, p)
			}
		}

		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				switch pkg.Name + "." + sel.Sel.Name {
				case "json.NewEncoder":
					if name != "respond.go" {
						t.Errorf("%s encodes JSON directly; use writeJSON/writeError", name)
					}
				case "http.Error":
					if name != "spa.go" {
						t.Errorf("%s writes a plain-text HTTP error; use h.error/writeError", name)
					}
				}
			case *ast.CompositeLit:
				sel, ok := n.Type.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if ok && pkg.Name == "service" && sel.Sel.Name == "Error" && name != "respond.go" {
					t.Errorf("%s builds a service.Error; return it from the service instead", name)
				}
			}
			return true
		})
	}
}
