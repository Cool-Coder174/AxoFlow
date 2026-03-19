package introspect

import (
	"regexp"
	"strings"
)

var (
	rustUseRe    = regexp.MustCompile(`^(?:pub\s+)?use\s+([^;{]+)`)
	rustFnRe     = regexp.MustCompile(`^(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?(?:unsafe\s+)?(?:extern\s+"[^"]*"\s+)?fn\s+(\w+)`)
	rustStructRe = regexp.MustCompile(`^(?:pub(?:\([^)]*\))?\s+)?struct\s+(\w+)`)
	rustEnumRe   = regexp.MustCompile(`^(?:pub(?:\([^)]*\))?\s+)?enum\s+(\w+)`)
	rustTraitRe  = regexp.MustCompile(`^(?:pub(?:\([^)]*\))?\s+)?trait\s+(\w+)`)
	rustImplRe   = regexp.MustCompile(`^impl(?:<[^>]*>)?\s+(\w+)`)
	rustModRe    = regexp.MustCompile(`^(?:pub(?:\([^)]*\))?\s+)?mod\s+(\w+)`)
	rustTypeRe   = regexp.MustCompile(`^(?:pub(?:\([^)]*\))?\s+)?type\s+(\w+)`)
	rustConstRe  = regexp.MustCompile(`^(?:pub(?:\([^)]*\))?\s+)?(?:const|static)\s+(\w+)`)
	rustMacroRe  = regexp.MustCompile(`^(?:pub(?:\([^)]*\))?\s+)?macro_rules!\s+(\w+)`)
)

type RustParser struct{}

func (r *RustParser) Language() string     { return "rust" }
func (r *RustParser) Extensions() []string { return []string{".rs"} }

func (r *RustParser) ParseFile(path string, content []byte) (*FileAnalysis, error) {
	text := string(content)
	analysis := &FileAnalysis{
		Path:     path,
		Language: "rust",
	}

	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}

		isPub := strings.HasPrefix(trimmed, "pub ")

		if m := rustUseRe.FindStringSubmatch(trimmed); len(m) > 1 {
			usePath := strings.TrimSpace(m[1])
			usePath = strings.TrimRight(usePath, ";")
			analysis.Imports = append(analysis.Imports, ImportInfo{Path: usePath})
			continue
		}

		if m := rustFnRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: m[1], Kind: "function", IsExported: isPub})
			continue
		}
		if m := rustStructRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: m[1], Kind: "struct", IsExported: isPub})
			continue
		}
		if m := rustEnumRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: m[1], Kind: "enum", IsExported: isPub})
			continue
		}
		if m := rustTraitRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: m[1], Kind: "trait", IsExported: isPub})
			continue
		}
		if m := rustTypeRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: m[1], Kind: "type", IsExported: isPub})
			continue
		}
		if m := rustConstRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: m[1], Kind: "const", IsExported: isPub})
			continue
		}
		if m := rustMacroRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.Symbols = append(analysis.Symbols, SymbolInfo{Name: m[1], Kind: "function", IsExported: isPub})
			continue
		}
		if m := rustModRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.RoleHints = append(analysis.RoleHints, "mod:"+m[1])
			continue
		}
		if m := rustImplRe.FindStringSubmatch(trimmed); len(m) > 1 {
			analysis.RoleHints = append(analysis.RoleHints, "impl:"+m[1])
		}
	}

	for _, imp := range analysis.Imports {
		switch {
		case strings.HasPrefix(imp.Path, "actix") || strings.HasPrefix(imp.Path, "axum") || strings.HasPrefix(imp.Path, "rocket"):
			analysis.RoleHints = append(analysis.RoleHints, "web-framework")
		case strings.HasPrefix(imp.Path, "tokio") || strings.HasPrefix(imp.Path, "async_std"):
			analysis.RoleHints = append(analysis.RoleHints, "async-runtime")
		case strings.HasPrefix(imp.Path, "serde"):
			analysis.RoleHints = append(analysis.RoleHints, "serialization")
		case strings.HasPrefix(imp.Path, "clap") || strings.HasPrefix(imp.Path, "structopt"):
			analysis.RoleHints = append(analysis.RoleHints, "cli")
		case strings.Contains(imp.Path, "test"):
			analysis.RoleHints = append(analysis.RoleHints, "test")
		}
	}

	return analysis, nil
}
