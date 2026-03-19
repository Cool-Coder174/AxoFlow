package introspect

import (
	"regexp"
	"strings"
)

var (
	dartImportRe  = regexp.MustCompile(`^import\s+['"]([^'"]+)['"]`)
	dartExportRe  = regexp.MustCompile(`^export\s+['"]([^'"]+)['"]`)
	dartPartRe    = regexp.MustCompile(`^part\s+(?:of\s+)?['"]([^'"]+)['"]`)
	dartClassRe   = regexp.MustCompile(`^(?:abstract\s+)?class\s+(\w+)`)
	dartMixinRe   = regexp.MustCompile(`^(?:base\s+)?mixin\s+(\w+)`)
	dartEnumRe    = regexp.MustCompile(`^enum\s+(\w+)`)
	dartExtRe     = regexp.MustCompile(`^extension\s+(\w+)`)
	dartTypedefRe = regexp.MustCompile(`^typedef\s+(\w+)`)
	dartFuncRe    = regexp.MustCompile(`^(?:[\w<>,?\s]+\s+)?(\w+)\s*[<(]`)
	dartSealedRe  = regexp.MustCompile(`^sealed\s+class\s+(\w+)`)
)

type DartParser struct{}

func (d *DartParser) Language() string     { return "dart" }
func (d *DartParser) Extensions() []string { return []string{".dart"} }

func (d *DartParser) ParseFile(path string, content []byte) (*FileAnalysis, error) {
	text := string(content)
	analysis := &FileAnalysis{
		Path:     path,
		Language: "dart",
	}

	inClass := false
	braceDepth := 0

	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}

		braceDepth += strings.Count(trimmed, "{") - strings.Count(trimmed, "}")
		if inClass && braceDepth <= 0 {
			inClass = false
		}

		if m := dartImportRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Imports = append(analysis.Imports, ImportInfo{Path: m[1]})
			continue
		}
		if m := dartExportRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Imports = append(analysis.Imports, ImportInfo{Path: m[1], Alias: "export"})
			continue
		}
		if m := dartPartRe.FindStringSubmatch(trimmed); len(m) > 1 {
			continue
		}

		isPublic := len(trimmed) > 0 && trimmed[0] != '_'

		if m := dartSealedRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: m[1], Kind: "class", IsExported: !strings.HasPrefix(m[1], "_")})
			inClass = true
			continue
		}
		if m := dartClassRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: m[1], Kind: "class", IsExported: !strings.HasPrefix(m[1], "_")})
			inClass = true
			continue
		}
		if m := dartMixinRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: m[1], Kind: "class", IsExported: !strings.HasPrefix(m[1], "_")})
			continue
		}
		if m := dartEnumRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: m[1], Kind: "enum", IsExported: !strings.HasPrefix(m[1], "_")})
			continue
		}
		if m := dartExtRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: m[1], Kind: "type", IsExported: !strings.HasPrefix(m[1], "_")})
			continue
		}
		if m := dartTypedefRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: m[1], Kind: "type", IsExported: !strings.HasPrefix(m[1], "_")})
			continue
		}

		if !inClass && braceDepth <= 1 {
			if m := dartFuncRe.FindStringSubmatch(trimmed); len(m) > 1 {
				name := m[1]
				if !isReservedDartKeyword(name) && isPublic {
					analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: name, Kind: "function", IsExported: !strings.HasPrefix(name, "_")})
				}
			}
		}
	}

	analysis.RoleHints = inferDartRoleHints(analysis.Imports)
	return analysis, nil
}

func isReservedDartKeyword(name string) bool {
	reserved := map[string]bool{
		"if": true, "else": true, "for": true, "while": true, "do": true,
		"switch": true, "case": true, "break": true, "continue": true,
		"return": true, "try": true, "catch": true, "throw": true,
		"new": true, "var": true, "final": true, "const": true,
		"void": true, "class": true, "extends": true, "implements": true,
		"with": true, "this": true, "super": true, "import": true,
		"export": true, "library": true, "part": true, "get": true,
		"set": true, "operator": true, "static": true, "abstract": true,
	}
	return reserved[name]
}

func inferDartRoleHints(imports []ImportInfo) []string {
	var hints []string
	for _, imp := range imports {
		switch {
		case strings.Contains(imp.Path, "flutter"):
			hints = append(hints, "flutter")
		case strings.Contains(imp.Path, "test"):
			hints = append(hints, "test")
		case strings.Contains(imp.Path, "http"):
			hints = append(hints, "http")
		case strings.Contains(imp.Path, "riverpod") || strings.Contains(imp.Path, "bloc") || strings.Contains(imp.Path, "provider"):
			hints = append(hints, "state-management")
		}
	}
	return hints
}
