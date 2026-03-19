package introspect

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/axoflow/axoflow/internal/models"
)

type CodeIntrospector interface {
	Name() string
	SupportedEcosystems() []models.Ecosystem
	EnrichModule(repoRoot string, module *models.ModuleNode) error
}

type WorkspaceResolver interface {
	ResolveWorkspace(repoRoot string, modules []models.ModuleNode) []models.ModuleNode
}

type ManifestEnricher struct{}

func NewManifestEnricher() *ManifestEnricher {
	return &ManifestEnricher{}
}

func (e *ManifestEnricher) Name() string { return "manifest-enricher" }

func (e *ManifestEnricher) SupportedEcosystems() []models.Ecosystem {
	return []models.Ecosystem{
		models.EcosystemGo, models.EcosystemRust, models.EcosystemNode,
		models.EcosystemTypeScript, models.EcosystemPython, models.EcosystemDart,
	}
}

func (e *ManifestEnricher) EnrichModule(repoRoot string, module *models.ModuleNode) error {
	absPath := filepath.Join(repoRoot, module.Path)

	entries, err := os.ReadDir(absPath)
	if err != nil {
		return err
	}

	var sourceFiles int
	var testFiles int
	var dirs []string

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			dirs = append(dirs, name)
			continue
		}
		ext := filepath.Ext(name)
		if isSourceExt(ext, module.Ecosystem) {
			sourceFiles++
			if isTestFile(name, module.Ecosystem) {
				testFiles++
			}
		}
	}

	if module.Description == "" {
		module.Description = inferDescription(module, sourceFiles, testFiles, dirs)
	}

	enrichTags(module, dirs, sourceFiles, testFiles)

	return nil
}

func isSourceExt(ext string, eco models.Ecosystem) bool {
	exts := map[models.Ecosystem][]string{
		models.EcosystemGo:         {".go"},
		models.EcosystemRust:       {".rs"},
		models.EcosystemNode:       {".js", ".jsx", ".mjs", ".cjs"},
		models.EcosystemTypeScript: {".ts", ".tsx", ".js", ".jsx"},
		models.EcosystemPython:     {".py"},
		models.EcosystemDart:       {".dart"},
	}
	for _, e := range exts[eco] {
		if ext == e {
			return true
		}
	}
	return false
}

func isTestFile(name string, eco models.Ecosystem) bool {
	nameLower := strings.ToLower(name)
	switch eco {
	case models.EcosystemGo:
		return strings.HasSuffix(nameLower, "_test.go")
	case models.EcosystemRust:
		return strings.Contains(nameLower, "test")
	case models.EcosystemPython:
		return strings.HasPrefix(nameLower, "test_") || strings.HasSuffix(nameLower, "_test.py")
	default:
		return strings.Contains(nameLower, "test") || strings.Contains(nameLower, "spec")
	}
}

func inferDescription(m *models.ModuleNode, sources, tests int, dirs []string) string {
	parts := []string{}
	if sources > 0 {
		parts = append(parts, strings.Repeat("", 0)+string(m.Ecosystem)+" module")
	}
	if sources > 0 {
		s := "s"
		if sources == 1 {
			s = ""
		}
		parts = append(parts, itoa(sources)+" source file"+s)
	}
	if tests > 0 {
		parts = append(parts, itoa(tests)+" test files")
	}
	hasLib := false
	for _, d := range dirs {
		if d == "src" || d == "lib" {
			hasLib = true
			break
		}
	}
	if hasLib {
		parts = append(parts, "with src/lib structure")
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, ", ")
}

func enrichTags(m *models.ModuleNode, dirs []string, sources, tests int) {
	dirSet := make(map[string]bool)
	for _, d := range dirs {
		dirSet[strings.ToLower(d)] = true
	}

	if dirSet["src"] || dirSet["lib"] {
		addTag(m, "has-src")
	}
	if dirSet["test"] || dirSet["tests"] || dirSet["spec"] {
		addTag(m, "has-tests")
	}
	if dirSet["bin"] || dirSet["cmd"] {
		addTag(m, "has-binary")
	}
	if dirSet["docs"] || dirSet["doc"] {
		addTag(m, "has-docs")
	}
	if dirSet["examples"] || dirSet["example"] {
		addTag(m, "has-examples")
	}
	if tests > 0 && sources > 0 {
		addTag(m, "tested")
	}
}

func addTag(m *models.ModuleNode, tag string) {
	for _, t := range m.Tags {
		if t == tag {
			return
		}
	}
	m.Tags = append(m.Tags, tag)
}

func itoa(n int) string {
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

type StructureScanner struct{}

func NewStructureScanner() *StructureScanner {
	return &StructureScanner{}
}

func (s *StructureScanner) Name() string { return "structure-scanner" }

func (s *StructureScanner) SupportedEcosystems() []models.Ecosystem {
	return []models.Ecosystem{
		models.EcosystemGo, models.EcosystemRust, models.EcosystemNode,
		models.EcosystemTypeScript, models.EcosystemPython, models.EcosystemDart,
	}
}

func (s *StructureScanner) EnrichModule(repoRoot string, module *models.ModuleNode) error {
	absPath := filepath.Join(repoRoot, module.Path)

	switch module.Ecosystem {
	case models.EcosystemGo:
		return s.enrichGo(absPath, module)
	case models.EcosystemRust:
		return s.enrichRust(absPath, module)
	default:
		return nil
	}
}

func (s *StructureScanner) enrichGo(absPath string, module *models.ModuleNode) error {
	var exports []string
	_ = filepath.Walk(absPath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "func ") && !strings.HasPrefix(line, "func (") {
				if name := extractGoFuncName(line); name != "" && isExported(name) {
					exports = append(exports, name)
				}
			}
			if strings.HasPrefix(line, "type ") && (strings.Contains(line, "struct") || strings.Contains(line, "interface")) {
				if name := extractGoTypeName(line); name != "" && isExported(name) {
					exports = append(exports, name)
				}
			}
		}
		return nil
	})

	if len(exports) > 0 {
		limit := 10
		if len(exports) < limit {
			limit = len(exports)
		}
		addTag(module, "exports:"+strings.Join(exports[:limit], ","))
	}

	return nil
}

func (s *StructureScanner) enrichRust(absPath string, module *models.ModuleNode) error {
	if _, err := os.Stat(filepath.Join(absPath, "src", "lib.rs")); err == nil {
		addTag(module, "rust-lib")
	}
	if _, err := os.Stat(filepath.Join(absPath, "src", "main.rs")); err == nil {
		addTag(module, "rust-bin")
	}
	return nil
}

func extractGoFuncName(line string) string {
	line = strings.TrimPrefix(line, "func ")
	if idx := strings.Index(line, "("); idx > 0 {
		return strings.TrimSpace(line[:idx])
	}
	return ""
}

func extractGoTypeName(line string) string {
	line = strings.TrimPrefix(line, "type ")
	fields := strings.Fields(line)
	if len(fields) > 0 {
		return fields[0]
	}
	return ""
}

func isExported(name string) bool {
	if len(name) == 0 {
		return false
	}
	return name[0] >= 'A' && name[0] <= 'Z'
}
