//go:build ignore

// This file documents how to integrate tree-sitter based parsers into AxoFlow.
// It is not compiled by default (//go:build ignore).
//
// PREREQUISITES
//
//   1. CGO must be enabled (CGO_ENABLED=1)
//   2. A C compiler (gcc/clang) must be in PATH
//   3. Add the tree-sitter Go binding to go.mod:
//        go get github.com/smacker/go-tree-sitter
//   4. Add language grammars:
//        go get github.com/smacker/go-tree-sitter/golang
//        go get github.com/smacker/go-tree-sitter/typescript
//        go get github.com/smacker/go-tree-sitter/python
//        go get github.com/smacker/go-tree-sitter/rust
//        go get github.com/smacker/go-tree-sitter/javascript
//
// IMPLEMENTATION PATTERN
//
// Create a file like `parser_treesitter_go.go` with a build tag:
//
//     //go:build treesitter
//
// Implement the LanguageParser interface using tree-sitter queries:
//
//     type TreeSitterGoParser struct{}
//
//     func (p *TreeSitterGoParser) Language() string    { return "go" }
//     func (p *TreeSitterGoParser) Extensions() []string { return []string{".go"} }
//
//     func (p *TreeSitterGoParser) ParseFile(path string, content []byte) (*FileAnalysis, error) {
//         parser := sitter.NewParser()
//         parser.SetLanguage(golang.GetLanguage())
//         tree, _ := parser.ParseCtx(context.Background(), nil, content)
//         root := tree.RootNode()
//
//         analysis := &FileAnalysis{Path: path, Language: "go"}
//
//         // Use tree-sitter queries to extract symbols, imports, etc.
//         // Example: query for function declarations
//         q, _ := sitter.NewQuery([]byte(`(function_declaration name: (identifier) @name)`), golang.GetLanguage())
//         qc := sitter.NewQueryCursor()
//         qc.Exec(q, root)
//         for {
//             m, ok := qc.NextMatch()
//             if !ok { break }
//             for _, c := range m.Captures {
//                 name := c.Node.Content(content)
//                 analysis.Symbols = append(analysis.Symbols, SymbolInfo{
//                     Name: name, Kind: "function", IsExported: name[0] >= 'A' && name[0] <= 'Z',
//                 })
//             }
//         }
//         return analysis, nil
//     }
//
// REGISTRATION
//
// In an init() function (also build-tagged):
//
//     //go:build treesitter
//
//     func init() {
//         registry := NewParserRegistry()
//         registry.RegisterBackend("go", BackendTreeSitter, &TreeSitterGoParser{})
//         registry.SetActive("go", BackendTreeSitter)
//     }
//
// Or register at startup in app initialization when tree-sitter is desired.
//
// BUILD
//
//     go build -tags treesitter ./...
//
// Without -tags treesitter, the native CGO-free parsers remain active.
// The ParserRegistry.BackendTreeSitter constant and registration API exist
// in the default build; only the actual parser implementations require CGO.
//
// SUPPORTED LANGUAGES
//
// Tree-sitter grammars exist for 100+ languages. For AxoFlow, the most useful are:
//   - Go (github.com/smacker/go-tree-sitter/golang)
//   - TypeScript/JavaScript (github.com/smacker/go-tree-sitter/typescript)
//   - Python (github.com/smacker/go-tree-sitter/python)
//   - Rust (github.com/smacker/go-tree-sitter/rust)
//   - Dart (community grammar)
//   - Java (github.com/smacker/go-tree-sitter/java)
//   - C/C++ (github.com/smacker/go-tree-sitter/c, /cpp)
//
// ADVANTAGES OVER NATIVE PARSERS
//
//   - Full AST instead of regex/line-based extraction
//   - Accurate scope resolution
//   - Method receiver extraction for Go
//   - Nested class/function detection
//   - Decorator/attribute extraction
//   - More reliable import path parsing
//   - Comment/doc extraction

package introspect
