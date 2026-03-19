package introspect

import (
	"regexp"
	"strings"
)

var (
	pyImportRe     = regexp.MustCompile(`^import\s+(\S+)`)
	pyFromImportRe = regexp.MustCompile(`^from\s+(\S+)\s+import`)
	pyDefRe        = regexp.MustCompile(`^(?:async\s+)?def\s+(\w+)`)
	pyClassRe      = regexp.MustCompile(`^class\s+(\w+)`)
	pyAssignRe     = regexp.MustCompile(`^([A-Z][A-Z0-9_]+)\s*[=:]`)
	pyTypeAliasRe  = regexp.MustCompile(`^([A-Z]\w+)\s*=\s*(?:Union|Optional|List|Dict|Set|Tuple|Type|Callable)`)
)

type PythonParser struct{}

func (p *PythonParser) Language() string     { return "python" }
func (p *PythonParser) Extensions() []string { return []string{".py"} }

func (p *PythonParser) ParseFile(path string, content []byte) (*FileAnalysis, error) {
	text := string(content)
	analysis := &FileAnalysis{
		Path:     path,
		Language: "python",
	}

	inClass := false
	classIndent := 0

	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		indent := countIndent(line)
		if inClass && indent <= classIndent && trimmed != "" {
			inClass = false
		}

		if m := pyImportRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Imports = append(analysis.Imports, ImportInfo{Path: m[1]})
			continue
		}
		if m := pyFromImportRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Imports = append(analysis.Imports, ImportInfo{Path: m[1]})
			continue
		}

		if m := pyClassRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{
				Name:       m[1],
				Kind:       "class",
				IsExported: !strings.HasPrefix(m[1], "_"),
			})
			inClass = true
			classIndent = indent
			continue
		}

		if m := pyDefRe.FindStringSubmatch(trimmed); len(m) > 1 {
			kind := "function"
			if inClass && indent > classIndent {
				kind = "method"
			}
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{
				Name:       m[1],
				Kind:       kind,
				IsExported: !strings.HasPrefix(m[1], "_"),
			})
			continue
		}

		if indent == 0 {
			if m := pyTypeAliasRe.FindStringSubmatch(trimmed); len(m) > 1 {
				analysis.Symbols = append(analysis.Symbols, SymbolInfo{
					Name:       m[1],
					Kind:       "type",
					IsExported: true,
				})
				continue
			}
			if m := pyAssignRe.FindStringSubmatch(trimmed); len(m) > 1 {
				analysis.Symbols = append(analysis.Symbols, SymbolInfo{
					Name:       m[1],
					Kind:       "const",
					IsExported: true,
				})
			}
		}
	}

	analysis.RoleHints = inferPythonRoleHints(analysis.Imports, path)
	return analysis, nil
}

func countIndent(line string) int {
	n := 0
	for _, r := range line {
		if r == ' ' {
			n++
		} else if r == '\t' {
			n += 4
		} else {
			break
		}
	}
	return n
}

func inferPythonRoleHints(imports []ImportInfo, path string) []string {
	var hints []string
	for _, imp := range imports {
		switch {
		case strings.Contains(imp.Path, "fastapi") || strings.Contains(imp.Path, "flask") || strings.Contains(imp.Path, "django"):
			hints = append(hints, "web-framework")
		case strings.Contains(imp.Path, "pytest") || strings.Contains(imp.Path, "unittest"):
			hints = append(hints, "test")
		case strings.Contains(imp.Path, "sqlalchemy") || strings.Contains(imp.Path, "databases"):
			hints = append(hints, "database")
		case strings.Contains(imp.Path, "click") || strings.Contains(imp.Path, "typer") || strings.Contains(imp.Path, "argparse"):
			hints = append(hints, "cli")
		case strings.Contains(imp.Path, "torch") || strings.Contains(imp.Path, "tensorflow") || strings.Contains(imp.Path, "numpy"):
			hints = append(hints, "ml")
		}
	}
	return hints
}
