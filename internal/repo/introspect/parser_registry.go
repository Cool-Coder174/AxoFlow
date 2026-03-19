package introspect

import (
	"fmt"
	"sync"
)

// ParserBackend identifies a parser implementation strategy.
type ParserBackend string

const (
	// BackendNative uses Go's go/ast for Go and regex/structural parsers for other languages.
	// This is the default CGO-free backend.
	BackendNative ParserBackend = "native"

	// BackendTreeSitter uses tree-sitter bindings for richer parsing.
	// Requires CGO and optional tree-sitter dependencies.
	// To add tree-sitter support:
	//   1. Import a tree-sitter Go binding (e.g., github.com/smacker/go-tree-sitter)
	//   2. Implement LanguageParser for each language using tree-sitter queries
	//   3. Register via ParserRegistry.RegisterBackend("go", BackendTreeSitter, parser)
	//   4. Activate via ParserRegistry.SetActive("go", BackendTreeSitter)
	BackendTreeSitter ParserBackend = "tree-sitter"
)

// ParserRegistry manages language parser backends with hot-swappable selection.
// Each language can have multiple backends registered. The active backend is used
// by the ASTIntrospector at parse time.
type ParserRegistry struct {
	mu       sync.RWMutex
	backends map[string]map[ParserBackend]LanguageParser // language -> backend -> parser
	active   map[string]ParserBackend                    // language -> active backend
}

// NewParserRegistry creates a registry pre-loaded with native/regex parsers.
func NewParserRegistry() *ParserRegistry {
	r := &ParserRegistry{
		backends: make(map[string]map[ParserBackend]LanguageParser),
		active:   make(map[string]ParserBackend),
	}

	// Register all built-in native parsers
	nativeParsers := []LanguageParser{
		&GoParser{},
		&TypeScriptParser{},
		&RustParser{},
		&PythonParser{},
		&DartParser{},
	}
	for _, p := range nativeParsers {
		r.RegisterBackend(p.Language(), BackendNative, p)
		r.active[p.Language()] = BackendNative
	}

	return r
}

// RegisterBackend adds a parser implementation for a language+backend pair.
func (r *ParserRegistry) RegisterBackend(language string, backend ParserBackend, parser LanguageParser) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.backends[language] == nil {
		r.backends[language] = make(map[ParserBackend]LanguageParser)
	}
	r.backends[language][backend] = parser
}

// SetActive switches the active backend for a given language.
func (r *ParserRegistry) SetActive(language string, backend ParserBackend) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.backends[language] == nil || r.backends[language][backend] == nil {
		return fmt.Errorf("no %s backend registered for language %s", backend, language)
	}
	r.active[language] = backend
	return nil
}

// GetParser returns the active parser for a language.
func (r *ParserRegistry) GetParser(language string) LanguageParser {
	r.mu.RLock()
	defer r.mu.RUnlock()
	backend := r.active[language]
	if backend == "" {
		backend = BackendNative
	}
	if m := r.backends[language]; m != nil {
		return m[backend]
	}
	return nil
}

// GetParserForExt finds the active parser that handles a given file extension.
func (r *ParserRegistry) GetParserForExt(ext string) LanguageParser {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for lang, backend := range r.active {
		if p := r.backends[lang][backend]; p != nil {
			for _, e := range p.Extensions() {
				if e == ext {
					return p
				}
			}
		}
	}
	return nil
}

// Languages returns all languages with registered parsers.
func (r *ParserRegistry) Languages() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	langs := make([]string, 0, len(r.backends))
	for lang := range r.backends {
		langs = append(langs, lang)
	}
	return langs
}

// BackendsFor returns available backends for a language.
func (r *ParserRegistry) BackendsFor(language string) []ParserBackend {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []ParserBackend
	for b := range r.backends[language] {
		out = append(out, b)
	}
	return out
}

// ActiveBackend returns the active backend for a language.
func (r *ParserRegistry) ActiveBackend(language string) ParserBackend {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.active[language]
}

// AllParsers returns active parsers for all languages.
func (r *ParserRegistry) AllParsers() []LanguageParser {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []LanguageParser
	for lang, backend := range r.active {
		if p := r.backends[lang][backend]; p != nil {
			out = append(out, p)
		}
	}
	return out
}
