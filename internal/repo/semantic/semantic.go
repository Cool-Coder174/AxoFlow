package semantic

import (
	"path/filepath"
	"strings"

	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/repo/introspect"
)

// Symbol represents a code symbol with its location and metadata.
type Symbol struct {
	Name       string
	Kind       string // function, struct, interface, class, type, etc.
	File       string
	Package    string
	ModulePath string
	Exported   bool
}

// Reference represents a cross-file or cross-module relationship.
type Reference struct {
	FromModule string
	ToModule   string
	Kind       string // import, call_hint, implements, extends
	Evidence   string
}

// PackageBoundary marks a package/module namespace boundary.
type PackageBoundary struct {
	ModulePath string
	Package    string
	Files      []string
	Exports    []string
}

// SymbolGraph aggregates per-file analysis into a repo-level semantic index.
// This is NOT a full compiler; it provides practical cross-file linking using
// imports, exports, and heuristic symbol matching.
type SymbolGraph struct {
	Symbols    []Symbol
	References []Reference
	Packages   []PackageBoundary

	symbolIndex   map[string][]int // symbol name -> indices into Symbols
	moduleExports map[string][]string
	moduleImports map[string][]string
}

// Build constructs a SymbolGraph from module introspection results and the module graph.
func Build(introspections map[string]*introspect.ModuleIntrospection, graph *models.ModuleGraph) *SymbolGraph {
	sg := &SymbolGraph{
		symbolIndex:   make(map[string][]int),
		moduleExports: make(map[string][]string),
		moduleImports: make(map[string][]string),
	}

	for modPath, intro := range introspections {
		sg.indexModule(modPath, intro)
	}

	if graph != nil {
		sg.resolveReferences(graph, introspections)
	}

	return sg
}

func (sg *SymbolGraph) indexModule(modPath string, intro *introspect.ModuleIntrospection) {
	// Index exported symbols
	for _, sym := range intro.ExportedSymbols {
		idx := len(sg.Symbols)
		sg.Symbols = append(sg.Symbols, Symbol{
			Name:       sym.Name,
			Kind:       sym.Kind,
			ModulePath: modPath,
			Exported:   sym.IsExported,
		})
		sg.symbolIndex[sym.Name] = append(sg.symbolIndex[sym.Name], idx)
		sg.moduleExports[modPath] = append(sg.moduleExports[modPath], sym.Name)
	}

	sg.moduleImports[modPath] = intro.AllImports

	// Build package boundaries
	for _, pkg := range intro.Packages {
		sg.Packages = append(sg.Packages, PackageBoundary{
			ModulePath: modPath,
			Package:    pkg,
		})
	}
}

func (sg *SymbolGraph) resolveReferences(graph *models.ModuleGraph, introspections map[string]*introspect.ModuleIntrospection) {
	// Build import path -> module path mapping for local resolution
	importToModule := make(map[string]string)
	for _, m := range graph.Modules {
		switch m.Ecosystem {
		case models.EcosystemGo:
			// Go import paths typically contain the module name
			importToModule[m.Name] = m.Path
			// Also map sub-packages
			for _, intro := range introspections {
				if intro.ModulePath == m.Path {
					for _, pkg := range intro.Packages {
						importToModule[pkg] = m.Path
					}
				}
			}
		default:
			// For JS/TS/Python: use relative import heuristics
			importToModule[m.Name] = m.Path
			importToModule["./"+m.Path] = m.Path
			importToModule["../"+filepath.Base(m.Path)] = m.Path
		}
	}

	// Resolve cross-module references via import matching
	for modPath, imports := range sg.moduleImports {
		for _, imp := range imports {
			targetMod := resolveImportToModule(imp, importToModule, graph)
			if targetMod != "" && targetMod != modPath {
				sg.References = append(sg.References, Reference{
					FromModule: modPath,
					ToModule:   targetMod,
					Kind:       "import",
					Evidence:   imp,
				})
			}
		}
	}

	// Infer interface/implementation hints for Go modules
	sg.inferImplementationHints(introspections)
}

func resolveImportToModule(importPath string, importMap map[string]string, graph *models.ModuleGraph) string {
	// Direct match
	if mod, ok := importMap[importPath]; ok {
		return mod
	}

	// Prefix match: find the longest matching module prefix
	bestMatch := ""
	bestLen := 0
	for prefix, mod := range importMap {
		if strings.HasPrefix(importPath, prefix) && len(prefix) > bestLen {
			bestMatch = mod
			bestLen = len(prefix)
		}
	}
	if bestMatch != "" {
		return bestMatch
	}

	// Try matching against module paths directly
	for _, m := range graph.Modules {
		if strings.Contains(importPath, m.Name) || strings.Contains(importPath, m.Path) {
			return m.Path
		}
	}

	return ""
}

func (sg *SymbolGraph) inferImplementationHints(introspections map[string]*introspect.ModuleIntrospection) {
	// Collect interfaces and structs/classes across modules
	interfaces := make(map[string]string) // interface name -> module
	structs := make(map[string]string)    // struct/class name -> module

	for _, sym := range sg.Symbols {
		switch sym.Kind {
		case "interface", "trait":
			interfaces[sym.Name] = sym.ModulePath
		case "struct", "class":
			structs[sym.Name] = sym.ModulePath
		}
	}

	// Heuristic: if module A defines an interface and module B imports A
	// and defines structs, B likely implements A's interfaces
	for modPath, imports := range sg.moduleImports {
		for _, imp := range imports {
			for ifaceName, ifaceMod := range interfaces {
				if ifaceMod != modPath && strings.Contains(imp, filepath.Base(ifaceMod)) {
					sg.References = append(sg.References, Reference{
						FromModule: modPath,
						ToModule:   ifaceMod,
						Kind:       "implements_hint",
						Evidence:   ifaceName,
					})
				}
			}
		}
	}
}

// ExportsOf returns the exported symbol names for a module.
func (sg *SymbolGraph) ExportsOf(modulePath string) []string {
	return sg.moduleExports[modulePath]
}

// ImportsOf returns the import paths for a module.
func (sg *SymbolGraph) ImportsOf(modulePath string) []string {
	return sg.moduleImports[modulePath]
}

// ReferencesFrom returns all outgoing references from a module.
func (sg *SymbolGraph) ReferencesFrom(modulePath string) []Reference {
	var out []Reference
	for _, ref := range sg.References {
		if ref.FromModule == modulePath {
			out = append(out, ref)
		}
	}
	return out
}

// ReferencesTo returns all incoming references to a module.
func (sg *SymbolGraph) ReferencesTo(modulePath string) []Reference {
	var out []Reference
	for _, ref := range sg.References {
		if ref.ToModule == modulePath {
			out = append(out, ref)
		}
	}
	return out
}

// FindSymbol returns all symbols matching a name.
func (sg *SymbolGraph) FindSymbol(name string) []Symbol {
	indices := sg.symbolIndex[name]
	out := make([]Symbol, len(indices))
	for i, idx := range indices {
		out[i] = sg.Symbols[idx]
	}
	return out
}

// Summary returns a compact textual summary of cross-module relationships.
func (sg *SymbolGraph) Summary() string {
	var b strings.Builder
	b.WriteString("Symbol Graph Summary\n")
	b.WriteString(strings.Repeat("─", 40) + "\n")

	b.WriteString(formatInt(len(sg.Symbols)) + " symbols across " + formatInt(len(sg.Packages)) + " packages\n")
	b.WriteString(formatInt(len(sg.References)) + " cross-module references\n\n")

	// Group references by kind
	kindCounts := make(map[string]int)
	for _, ref := range sg.References {
		kindCounts[ref.Kind]++
	}
	for kind, count := range kindCounts {
		b.WriteString("  " + kind + ": " + formatInt(count) + "\n")
	}

	return b.String()
}

func formatInt(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
