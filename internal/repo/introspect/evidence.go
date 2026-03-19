package introspect

// FileAnalysis holds structural analysis results for a single source file.
type FileAnalysis struct {
	Path      string
	Language  string
	Package   string
	Imports   []ImportInfo
	Symbols   []SymbolInfo
	RoleHints []string
}

// ImportInfo represents a single import/use statement.
type ImportInfo struct {
	Path  string
	Alias string
}

// SymbolInfo represents a declared symbol found in source code.
type SymbolInfo struct {
	Name       string
	Kind       string // function, method, struct, interface, class, type, enum, const, var, trait
	IsExported bool
}

// ModuleIntrospection aggregates file-level analysis across all files in a module.
type ModuleIntrospection struct {
	ModulePath      string
	Language        string
	ParserUsed      string // "go/ast", "pattern/typescript", "pattern/rust", etc.
	FilesAnalyzed   int
	FilesFailed     int
	ExportedSymbols []SymbolInfo
	AllImports      []string // deduplicated import paths
	Packages        []string // deduplicated package/module names
	RoleHints       []string
	SymbolCounts    map[string]int // kind -> count
}

// LanguageParser extracts structural information from source files.
type LanguageParser interface {
	Language() string
	Extensions() []string
	ParseFile(path string, content []byte) (*FileAnalysis, error)
}
