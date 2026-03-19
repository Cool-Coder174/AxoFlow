package domains

import (
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/axoflow/axoflow/internal/models"
	"github.com/axoflow/axoflow/internal/repo/introspect"
)

// ScoredKeyword represents a domain keyword with confidence scoring and provenance.
type ScoredKeyword struct {
	Keyword    string
	Normalized string
	Score      float64
	Sources    []string // "path", "name", "symbol", "import", "manifest", "dependency"
	Evidence   int
}

// Extractor performs multi-signal domain keyword extraction with TF-IDF scoring.
type Extractor struct {
	stopwords map[string]bool
	stemmer   introspect.Stemmer
}

func NewExtractor() *Extractor {
	return &Extractor{stopwords: buildStopwords(), stemmer: introspect.ActiveStemmer}
}

// NewExtractorWithStemmer creates an extractor using the given stemmer implementation.
func NewExtractorWithStemmer(s introspect.Stemmer) *Extractor {
	return &Extractor{stopwords: buildStopwords(), stemmer: s}
}

// Extract analyzes all modules and returns scored domain keywords per module.
// moduleSymbols maps module path -> exported symbol names.
// moduleImports maps module path -> import paths.
func (e *Extractor) Extract(
	g models.ModuleGraph,
	moduleSymbols map[string][]string,
	moduleImports map[string][]string,
) map[string][]ScoredKeyword {
	moduleTokens := make(map[string]map[string]*tokenAccum)

	for _, m := range g.Modules {
		tokens := make(map[string]*tokenAccum)

		for _, tok := range e.tokenize(m.Name) {
			accumulate(tokens, tok, "name", 3.0)
		}
		for _, tok := range e.tokenize(m.Path) {
			accumulate(tokens, tok, "path", 2.0)
		}
		for _, tok := range e.tokenize(m.Description) {
			accumulate(tokens, tok, "manifest", 1.5)
		}

		if syms, ok := moduleSymbols[m.Path]; ok {
			for _, sym := range syms {
				for _, tok := range e.tokenize(sym) {
					accumulate(tokens, tok, "symbol", 2.5)
				}
			}
		}

		if imps, ok := moduleImports[m.Path]; ok {
			for _, imp := range imps {
				for _, tok := range e.tokenizeImport(imp) {
					accumulate(tokens, tok, "import", 1.5)
				}
			}
		}

		for _, dep := range m.Dependencies {
			for _, tok := range e.tokenize(dep) {
				accumulate(tokens, tok, "dependency", 1.0)
			}
		}

		moduleTokens[m.Path] = tokens
	}

	docFreq := computeDocumentFrequency(moduleTokens)
	totalDocs := float64(len(g.Modules))
	if totalDocs < 1 {
		totalDocs = 1
	}

	result := make(map[string][]ScoredKeyword)
	for modPath, tokens := range moduleTokens {
		var scored []ScoredKeyword
		for _, acc := range tokens {
			tf := acc.weight
			idf := math.Log(1 + totalDocs/float64(1+docFreq[acc.normalized]))
			score := tf * idf

			scored = append(scored, ScoredKeyword{
				Keyword:    acc.original,
				Normalized: acc.normalized,
				Score:      math.Round(score*100) / 100,
				Sources:    uniqueStrings(acc.sources),
				Evidence:   acc.count,
			})
		}

		scored = e.boostWithGraphContext(scored, modPath, g, moduleTokens)

		sort.Slice(scored, func(i, j int) bool {
			return scored[i].Score > scored[j].Score
		})

		limit := 20
		if len(scored) < limit {
			limit = len(scored)
		}
		result[modPath] = scored[:limit]
	}

	return result
}

// ExtractFlat returns just the top keyword strings per module (for backward compat).
func (e *Extractor) ExtractFlat(
	g models.ModuleGraph,
	moduleSymbols map[string][]string,
	moduleImports map[string][]string,
	max int,
) map[string][]string {
	scored := e.Extract(g, moduleSymbols, moduleImports)
	flat := make(map[string][]string)
	for path, kws := range scored {
		var names []string
		for _, kw := range kws {
			if len(names) >= max {
				break
			}
			names = append(names, kw.Normalized)
		}
		flat[path] = names
	}
	return flat
}

func (e *Extractor) boostWithGraphContext(
	scored []ScoredKeyword,
	modPath string,
	g models.ModuleGraph,
	allTokens map[string]map[string]*tokenAccum,
) []ScoredKeyword {
	mod := g.FindByPath(modPath)
	if mod == nil {
		return scored
	}

	neighborKeywords := make(map[string]int)
	neighbors := append(mod.Dependencies, mod.Dependents...)
	for _, nPath := range neighbors {
		if tokens, ok := allTokens[nPath]; ok {
			for _, tok := range tokens {
				neighborKeywords[tok.normalized]++
			}
		}
	}

	for i := range scored {
		if count, ok := neighborKeywords[scored[i].Normalized]; ok {
			boost := 1.0 + 0.15*float64(count)
			scored[i].Score *= boost
			scored[i].Score = math.Round(scored[i].Score*100) / 100
			scored[i].Sources = append(scored[i].Sources, "graph")
		}
	}

	return scored
}

type tokenAccum struct {
	original   string
	normalized string
	weight     float64
	count      int
	sources    []string
}

func accumulate(tokens map[string]*tokenAccum, tok string, source string, weight float64) {
	norm := strings.ToLower(tok)
	if acc, ok := tokens[norm]; ok {
		acc.weight += weight
		acc.count++
		acc.sources = append(acc.sources, source)
	} else {
		tokens[norm] = &tokenAccum{
			original:   tok,
			normalized: norm,
			weight:     weight,
			count:      1,
			sources:    []string{source},
		}
	}
}

func computeDocumentFrequency(allModuleTokens map[string]map[string]*tokenAccum) map[string]int {
	df := make(map[string]int)
	for _, tokens := range allModuleTokens {
		seen := make(map[string]bool)
		for _, tok := range tokens {
			if !seen[tok.normalized] {
				seen[tok.normalized] = true
				df[tok.normalized]++
			}
		}
	}
	return df
}

// tokenize splits an identifier or path into normalized tokens.
func (e *Extractor) tokenize(input string) []string {
	if input == "" {
		return nil
	}
	raw := splitIdentifier(input)
	var tokens []string
	for _, tok := range raw {
		tok = strings.ToLower(tok)
		if len(tok) < 3 || e.stopwords[tok] {
			continue
		}
		tok = e.stem(tok)
		if len(tok) < 3 || e.stopwords[tok] {
			continue
		}
		tokens = append(tokens, tok)
	}
	return tokens
}

// stem uses the configured stemmer or falls back to simpleStem.
func (e *Extractor) stem(word string) string {
	if e.stemmer != nil {
		return e.stemmer.Stem(word)
	}
	return simpleStem(word)
}

// tokenizeImport extracts meaningful tokens from import paths.
func (e *Extractor) tokenizeImport(importPath string) []string {
	importPath = strings.TrimPrefix(importPath, "@")
	parts := strings.FieldsFunc(importPath, func(r rune) bool {
		return r == '/' || r == '-' || r == '_' || r == '.' || r == ':'
	})
	var tokens []string
	for _, p := range parts {
		for _, tok := range splitCamelCase(p) {
			tok = strings.ToLower(tok)
			if len(tok) >= 3 && !e.stopwords[tok] {
				tokens = append(tokens, e.stem(tok))
			}
		}
	}
	return tokens
}

// splitIdentifier handles camelCase, PascalCase, snake_case, kebab-case, and path separators.
func splitIdentifier(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == '/' || r == '-' || r == '_' || r == '.' || r == '@' ||
			r == ':' || r == ' ' || r == '\\' || r == ',' || r == ';'
	})
	var result []string
	for _, p := range parts {
		result = append(result, splitCamelCase(p)...)
	}
	return result
}

// splitCamelCase splits "camelCase" -> ["camel", "Case"], "HTMLParser" -> ["HTML", "Parser"].
func splitCamelCase(s string) []string {
	if s == "" {
		return nil
	}
	var tokens []string
	start := 0
	runes := []rune(s)
	for i := 1; i < len(runes); i++ {
		if unicode.IsUpper(runes[i]) && !unicode.IsUpper(runes[i-1]) {
			tokens = append(tokens, string(runes[start:i]))
			start = i
		} else if i > 1 && unicode.IsUpper(runes[i-1]) && unicode.IsUpper(runes[i-2]) && !unicode.IsUpper(runes[i]) {
			tokens = append(tokens, string(runes[start:i-1]))
			start = i - 1
		}
	}
	tokens = append(tokens, string(runes[start:]))
	return tokens
}

// simpleStem applies basic suffix stripping for English plurals and common suffixes.
func simpleStem(word string) string {
	if len(word) <= 4 {
		return word
	}
	suffixes := []struct {
		suffix string
		minLen int
	}{
		{"ies", 5},
		{"ing", 5},
		{"tion", 6},
		{"ment", 6},
		{"ness", 6},
		{"able", 6},
		{"ible", 6},
		{"ous", 5},
		{"ers", 5},
		{"es", 5},
		{"ed", 5},
		{"ly", 5},
		{"er", 5},
		{"s", 5},
	}
	for _, sf := range suffixes {
		if len(word) >= sf.minLen && strings.HasSuffix(word, sf.suffix) {
			stem := strings.TrimSuffix(word, sf.suffix)
			if sf.suffix == "ies" && len(stem) > 0 {
				stem += "y"
			}
			if len(stem) >= 3 {
				return stem
			}
		}
	}
	return word
}

func uniqueStrings(ss []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, s := range ss {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func buildStopwords() map[string]bool {
	words := []string{
		"the", "and", "for", "not", "are", "but", "was", "all", "any", "can",
		"had", "her", "his", "how", "its", "may", "new", "now", "old", "our",
		"own", "say", "she", "too", "use", "who", "why", "will", "with",
		"app", "pkg", "lib", "src", "main", "core", "internal", "packages",
		"cmd", "bin", "tools", "scripts", "test", "tests", "spec", "specs",
		"index", "utils", "util", "helper", "helpers", "common", "shared",
		"config", "conf", "dist", "build", "out", "output", "tmp", "temp",
		"node", "modules", "vendor", "deps", "dependencies",
		"file", "files", "data", "info", "type", "types", "model", "models",
		"base", "default", "init", "setup", "global", "local", "public", "private",
		"get", "set", "run", "new", "err", "error", "errors", "result", "results",
		"value", "values", "item", "items", "list", "map", "string", "int",
		"bool", "byte", "func", "function", "method", "class", "struct",
		"interface", "enum", "const", "var", "let", "mut", "self", "this",
		"true", "false", "nil", "null", "none", "undefined",
		"import", "export", "return", "package", "module", "crate",
		"impl", "trait", "def", "async", "await", "pub", "super",
		"version", "name", "description", "author", "license",
	}
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}
