package introspect

import (
	"regexp"
	"strings"
)

var (
	tsImportFromRe = regexp.MustCompile(`^import\s+.*?\s+from\s+['"]([^'"]+)['"]`)
	tsImportPlain  = regexp.MustCompile(`^import\s+['"]([^'"]+)['"]`)
	tsRequireRe    = regexp.MustCompile(`require\(\s*['"]([^'"]+)['"]\s*\)`)
	tsFuncRe       = regexp.MustCompile(`^(?:export\s+)?(?:default\s+)?(?:async\s+)?function\s+(\w+)`)
	tsArrowRe      = regexp.MustCompile(`^(?:export\s+)?(?:const|let|var)\s+(\w+)\s*=\s*(?:async\s+)?(?:\([^)]*\)|[^=])\s*=>`)
	tsClassRe      = regexp.MustCompile(`^(?:export\s+)?(?:default\s+)?(?:abstract\s+)?class\s+(\w+)`)
	tsInterfaceRe  = regexp.MustCompile(`^(?:export\s+)?interface\s+(\w+)`)
	tsTypeRe       = regexp.MustCompile(`^(?:export\s+)?type\s+(\w+)\s*[=<{]`)
	tsEnumRe       = regexp.MustCompile(`^(?:export\s+)?(?:const\s+)?enum\s+(\w+)`)
	tsConstRe      = regexp.MustCompile(`^(?:export\s+)?(?:const|let|var)\s+(\w+)\s*(?::\s*\w[^=]*)?=`)
)

type TypeScriptParser struct{}

func (t *TypeScriptParser) Language() string { return "typescript" }
func (t *TypeScriptParser) Extensions() []string {
	return []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"}
}

func (t *TypeScriptParser) ParseFile(path string, content []byte) (*FileAnalysis, error) {
	text := string(content)
	analysis := &FileAnalysis{
		Path:     path,
		Language: "typescript",
	}

	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "*") {
			continue
		}

		t.extractImports(trimmed, analysis)
		t.extractDeclarations(trimmed, analysis)
	}

	analysis.RoleHints = inferTSRoleHints(analysis.Imports, analysis.Symbols)
	return analysis, nil
}

func (t *TypeScriptParser) extractImports(line string, a *FileAnalysis) {
	if m := tsImportFromRe.FindStringSubmatch(line); len(m) > 1 {
		a.Imports = append(a.Imports, ImportInfo{Path: m[1]})
		return
	}
	if m := tsImportPlain.FindStringSubmatch(line); len(m) > 1 {
		a.Imports = append(a.Imports, ImportInfo{Path: m[1]})
		return
	}
	if matches := tsRequireRe.FindAllStringSubmatch(line, -1); len(matches) > 0 {
		for _, m := range matches {
			a.Imports = append(a.Imports, ImportInfo{Path: m[1]})
		}
	}
}

func (t *TypeScriptParser) extractDeclarations(line string, a *FileAnalysis) {
	isExported := strings.HasPrefix(line, "export ")

	if m := tsFuncRe.FindStringSubmatch(line); len(m) > 1 {
		a.Symbols = append(a.Symbols, SymbolInfo{Name: m[1], Kind: "function", IsExported: isExported})
		return
	}
	if m := tsClassRe.FindStringSubmatch(line); len(m) > 1 {
		a.Symbols = append(a.Symbols, SymbolInfo{Name: m[1], Kind: "class", IsExported: isExported})
		return
	}
	if m := tsInterfaceRe.FindStringSubmatch(line); len(m) > 1 {
		a.Symbols = append(a.Symbols, SymbolInfo{Name: m[1], Kind: "interface", IsExported: isExported})
		return
	}
	if m := tsTypeRe.FindStringSubmatch(line); len(m) > 1 {
		a.Symbols = append(a.Symbols, SymbolInfo{Name: m[1], Kind: "type", IsExported: isExported})
		return
	}
	if m := tsEnumRe.FindStringSubmatch(line); len(m) > 1 {
		a.Symbols = append(a.Symbols, SymbolInfo{Name: m[1], Kind: "enum", IsExported: isExported})
		return
	}
	if m := tsArrowRe.FindStringSubmatch(line); len(m) > 1 {
		a.Symbols = append(a.Symbols, SymbolInfo{Name: m[1], Kind: "function", IsExported: isExported})
		return
	}
	if m := tsConstRe.FindStringSubmatch(line); len(m) > 1 && !tsArrowRe.MatchString(line) {
		a.Symbols = append(a.Symbols, SymbolInfo{Name: m[1], Kind: "const", IsExported: isExported})
	}
}

func inferTSRoleHints(imports []ImportInfo, symbols []SymbolInfo) []string {
	var hints []string
	for _, imp := range imports {
		switch {
		case strings.Contains(imp.Path, "react"):
			hints = append(hints, "react")
		case strings.Contains(imp.Path, "express") || strings.Contains(imp.Path, "fastify") || strings.Contains(imp.Path, "hono"):
			hints = append(hints, "http-server")
		case strings.Contains(imp.Path, "jest") || strings.Contains(imp.Path, "vitest") || strings.Contains(imp.Path, "mocha"):
			hints = append(hints, "test")
		case strings.Contains(imp.Path, "prisma") || strings.Contains(imp.Path, "typeorm") || strings.Contains(imp.Path, "drizzle"):
			hints = append(hints, "database")
		case strings.Contains(imp.Path, "graphql"):
			hints = append(hints, "graphql")
		}
	}
	return hints
}
