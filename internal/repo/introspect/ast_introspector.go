package introspect

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/axoflow/axoflow/internal/models"
)

const (
	maxFilesPerModule = 200
	maxFileSizeBytes  = 512 * 1024
)

// ASTIntrospector dispatches to language-specific parsers to extract structural
// information from source files and enrich module metadata.
type ASTIntrospector struct {
	parsers map[string]LanguageParser // extension -> parser
}

func NewASTIntrospector() *ASTIntrospector {
	a := &ASTIntrospector{parsers: make(map[string]LanguageParser)}
	for _, p := range []LanguageParser{
		&GoParser{},
		&TypeScriptParser{},
		&RustParser{},
		&PythonParser{},
		&DartParser{},
	} {
		for _, ext := range p.Extensions() {
			a.parsers[ext] = p
		}
	}
	return a
}

func (a *ASTIntrospector) Name() string { return "ast-introspector" }

func (a *ASTIntrospector) SupportedEcosystems() []models.Ecosystem {
	return []models.Ecosystem{
		models.EcosystemGo, models.EcosystemRust, models.EcosystemNode,
		models.EcosystemTypeScript, models.EcosystemPython, models.EcosystemDart,
	}
}

// IntrospectModule performs structural analysis on all source files in a module.
func (a *ASTIntrospector) IntrospectModule(repoRoot string, module *models.ModuleNode) (*ModuleIntrospection, error) {
	absPath := filepath.Join(repoRoot, module.Path)
	result := &ModuleIntrospection{
		ModulePath:   module.Path,
		SymbolCounts: make(map[string]int),
	}

	importSet := make(map[string]bool)
	pkgSet := make(map[string]bool)
	hintSet := make(map[string]bool)
	filesAnalyzed := 0

	err := filepath.Walk(absPath, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if info.IsDir() {
			if shouldSkipDir(info.Name()) && path != absPath {
				return filepath.SkipDir
			}
			return nil
		}
		if filesAnalyzed >= maxFilesPerModule {
			return filepath.SkipAll
		}
		if info.Size() > maxFileSizeBytes || info.Size() == 0 {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		parser, ok := a.parsers[ext]
		if !ok {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			result.FilesFailed++
			return nil
		}

		relPath, _ := filepath.Rel(repoRoot, path)
		analysis, err := parser.ParseFile(relPath, content)
		if err != nil {
			result.FilesFailed++
			return nil
		}

		filesAnalyzed++
		if result.ParserUsed == "" {
			result.ParserUsed = parserLabel(parser)
			result.Language = parser.Language()
		}

		if analysis.Package != "" {
			pkgSet[analysis.Package] = true
		}
		for _, imp := range analysis.Imports {
			importSet[imp.Path] = true
		}
		for _, sym := range analysis.Symbols {
			result.SymbolCounts[sym.Kind]++
			if sym.IsExported {
				result.ExportedSymbols = append(result.ExportedSymbols, sym)
			}
		}
		for _, hint := range analysis.RoleHints {
			hintSet[hint] = true
		}

		return nil
	})

	result.FilesAnalyzed = filesAnalyzed
	for p := range importSet {
		result.AllImports = append(result.AllImports, p)
	}
	sort.Strings(result.AllImports)
	for p := range pkgSet {
		result.Packages = append(result.Packages, p)
	}
	sort.Strings(result.Packages)
	for h := range hintSet {
		result.RoleHints = append(result.RoleHints, h)
	}
	sort.Strings(result.RoleHints)

	if err != nil {
		return result, nil
	}
	return result, nil
}

// EnrichModule runs introspection and applies the results to the module's metadata.
func (a *ASTIntrospector) EnrichModule(repoRoot string, module *models.ModuleNode) error {
	intro, err := a.IntrospectModule(repoRoot, module)
	if err != nil || intro.FilesAnalyzed == 0 {
		return nil
	}
	a.EnrichModuleFromResult(module, intro)
	return nil
}

// EnrichModuleFromResult applies pre-computed introspection results to a module.
func (a *ASTIntrospector) EnrichModuleFromResult(module *models.ModuleNode, intro *ModuleIntrospection) {
	if intro == nil || intro.FilesAnalyzed == 0 {
		return
	}

	if intro.ParserUsed != "" {
		addTag(module, "introspection:"+intro.ParserUsed)
	}

	exports := topSymbolNames(intro.ExportedSymbols, 20)
	if len(exports) > 0 {
		addTag(module, "exports:"+strings.Join(exports, ","))
	}

	for _, hint := range intro.RoleHints {
		if !strings.HasPrefix(hint, "mod:") && !strings.HasPrefix(hint, "impl:") {
			addTag(module, "role-hint:"+hint)
		}
	}

	if module.Role == "" || module.Role == "library" {
		if inferred := inferRoleFromHints(intro.RoleHints); inferred != "" {
			module.Role = inferred
		}
	}

	if len(intro.SymbolCounts) > 0 {
		var parts []string
		for kind, count := range intro.SymbolCounts {
			parts = append(parts, kind+":"+itoa(count))
		}
		sort.Strings(parts)
		addTag(module, "symbols:"+strings.Join(parts, ","))
	}
}

func topSymbolNames(symbols []SymbolInfo, max int) []string {
	seen := make(map[string]bool)
	var names []string
	priority := []string{"struct", "interface", "class", "trait", "enum", "type", "function"}
	for _, kind := range priority {
		for _, s := range symbols {
			if s.Kind == kind && !seen[s.Name] {
				seen[s.Name] = true
				names = append(names, s.Name)
				if len(names) >= max {
					return names
				}
			}
		}
	}
	for _, s := range symbols {
		if !seen[s.Name] {
			seen[s.Name] = true
			names = append(names, s.Name)
			if len(names) >= max {
				return names
			}
		}
	}
	return names
}

func inferRoleFromHints(hints []string) string {
	hintSet := make(map[string]bool)
	for _, h := range hints {
		hintSet[h] = true
	}
	switch {
	case hintSet["executable"] && hintSet["cli"]:
		return "CLI application"
	case hintSet["executable"]:
		return "executable"
	case hintSet["http"] || hintSet["http-server"] || hintSet["web-framework"]:
		return "API service"
	case hintSet["tui"]:
		return "TUI application"
	case hintSet["grpc"]:
		return "gRPC service"
	case hintSet["database"]:
		return "data layer"
	case hintSet["test"]:
		return "test suite"
	case hintSet["react"] || hintSet["flutter"]:
		return "frontend application"
	}
	return ""
}

func parserLabel(p LanguageParser) string {
	switch p.Language() {
	case "go":
		return "go/ast"
	default:
		return "pattern/" + p.Language()
	}
}

func shouldSkipDir(name string) bool {
	skip := map[string]bool{
		".git": true, "node_modules": true, ".dart_tool": true,
		"target": true, "vendor": true, "__pycache__": true,
		".venv": true, "venv": true, ".axoflow": true,
		"build": true, "dist": true, ".next": true,
		".nuxt": true, "coverage": true, ".cache": true,
		".idea": true, ".vscode": true, ".settings": true,
		"gen": true, "generated": true,
	}
	return skip[name]
}
