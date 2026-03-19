package introspect

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
)

type GoParser struct{}

func (g *GoParser) Language() string      { return "go" }
func (g *GoParser) Extensions() []string  { return []string{".go"} }

func (g *GoParser) ParseFile(path string, content []byte) (*FileAnalysis, error) {
	if strings.HasSuffix(path, "_test.go") {
		return &FileAnalysis{Path: path, Language: "go", RoleHints: []string{"test"}}, nil
	}

	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Base(path), content, parser.ParseComments)
	if err != nil {
		f, err = parser.ParseFile(fset, filepath.Base(path), content, 0)
		if err != nil {
			return nil, err
		}
	}

	analysis := &FileAnalysis{
		Path:     path,
		Language: "go",
		Package:  f.Name.Name,
	}

	for _, imp := range f.Imports {
		importPath := strings.Trim(imp.Path.Value, `"`)
		alias := ""
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		analysis.Imports = append(analysis.Imports, ImportInfo{Path: importPath, Alias: alias})
	}

	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			kind := "function"
			if d.Recv != nil {
				kind = "method"
			}
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{
				Name:       d.Name.Name,
				Kind:       kind,
				IsExported: d.Name.IsExported(),
			})

		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					kind := "type"
					switch s.Type.(type) {
					case *ast.StructType:
						kind = "struct"
					case *ast.InterfaceType:
						kind = "interface"
					}
					analysis.Symbols = append(analysis.Symbols, SymbolInfo{
						Name:       s.Name.Name,
						Kind:       kind,
						IsExported: s.Name.IsExported(),
					})

				case *ast.ValueSpec:
					kind := "var"
					if d.Tok == token.CONST {
						kind = "const"
					}
					for _, name := range s.Names {
						if name.Name == "_" {
							continue
						}
						analysis.Symbols = append(analysis.Symbols, SymbolInfo{
							Name:       name.Name,
							Kind:       kind,
							IsExported: name.IsExported(),
						})
					}
				}
			}
		}
	}

	analysis.RoleHints = inferGoRoleHints(f.Name.Name, analysis.Imports)
	return analysis, nil
}

func inferGoRoleHints(pkgName string, imports []ImportInfo) []string {
	var hints []string
	if pkgName == "main" {
		hints = append(hints, "executable")
	}
	for _, imp := range imports {
		switch {
		case strings.Contains(imp.Path, "net/http"):
			hints = append(hints, "http")
		case strings.Contains(imp.Path, "database/sql"):
			hints = append(hints, "database")
		case strings.Contains(imp.Path, "grpc"):
			hints = append(hints, "grpc")
		case strings.Contains(imp.Path, "cobra") || strings.Contains(imp.Path, "urfave/cli"):
			hints = append(hints, "cli")
		case strings.Contains(imp.Path, "bubbletea") || strings.Contains(imp.Path, "tview"):
			hints = append(hints, "tui")
		case strings.Contains(imp.Path, "gin-gonic") || strings.Contains(imp.Path, "gofiber") || strings.Contains(imp.Path, "echo"):
			hints = append(hints, "web-framework")
		case strings.Contains(imp.Path, "prometheus") || strings.Contains(imp.Path, "opentelemetry"):
			hints = append(hints, "observability")
		}
	}
	return hints
}
