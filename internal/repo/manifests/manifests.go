package manifests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/axoflow/axoflow/internal/models"
	"github.com/google/uuid"
)

type ManifestScanner interface {
	Ecosystem() models.Ecosystem
	DetectModules(repoRoot string) ([]models.ModuleNode, []models.DependencyEdge)
}

func AllScanners() []ManifestScanner {
	return []ManifestScanner{
		&GoScanner{},
		&RustScanner{},
		&NodeScanner{},
		&DartScanner{},
		&PythonScanner{},
	}
}

// --- Go ---

type GoScanner struct{}

func (s *GoScanner) Ecosystem() models.Ecosystem { return models.EcosystemGo }

func (s *GoScanner) DetectModules(repoRoot string) ([]models.ModuleNode, []models.DependencyEdge) {
	var modules []models.ModuleNode
	var edges []models.DependencyEdge

	_ = filepath.Walk(repoRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			if info != nil && info.IsDir() && shouldSkip(info.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Name() != "go.mod" {
			return nil
		}
		dir := filepath.Dir(path)
		relPath, _ := filepath.Rel(repoRoot, dir)
		if relPath == "" {
			relPath = "."
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		content := string(data)
		modName := extractGoModuleName(content)
		node := models.ModuleNode{
			ID:           uuid.New().String(),
			Name:         modName,
			Path:         relPath,
			Ecosystem:    models.EcosystemGo,
			ManifestPath: filepath.Join(relPath, "go.mod"),
			BuildCmd:     "go build ./...",
			TestCmd:      "go test ./...",
			LintCmd:      "golangci-lint run",
			Version:      extractGoVersion(content),
		}
		if relPath == "." {
			node.IsWorkspace = true
			node.Role = "root module"
		}
		modules = append(modules, node)
		return nil
	})

	return modules, edges
}

func extractGoModuleName(content string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module"))
		}
	}
	return "unknown"
}

func extractGoVersion(content string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "go ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "go"))
		}
	}
	return ""
}

// --- Rust ---

type RustScanner struct{}

func (s *RustScanner) Ecosystem() models.Ecosystem { return models.EcosystemRust }

func (s *RustScanner) DetectModules(repoRoot string) ([]models.ModuleNode, []models.DependencyEdge) {
	var modules []models.ModuleNode
	var edges []models.DependencyEdge

	_ = filepath.Walk(repoRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			if info != nil && info.IsDir() && shouldSkip(info.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Name() != "Cargo.toml" {
			return nil
		}
		dir := filepath.Dir(path)
		relPath, _ := filepath.Rel(repoRoot, dir)
		if relPath == "" {
			relPath = "."
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		content := string(data)
		name := extractTOMLValue(content, "name")
		version := extractTOMLValue(content, "version")
		isWorkspace := strings.Contains(content, "[workspace]")

		node := models.ModuleNode{
			ID:           uuid.New().String(),
			Name:         name,
			Path:         relPath,
			Ecosystem:    models.EcosystemRust,
			ManifestPath: filepath.Join(relPath, "Cargo.toml"),
			BuildCmd:     "cargo build",
			TestCmd:      "cargo test",
			LintCmd:      "cargo clippy",
			Version:      version,
			IsWorkspace:  isWorkspace,
		}

		if isWorkspace {
			node.Role = "workspace root"
			members := extractWorkspaceMembers(content)
			for _, member := range members {
				memberPath := filepath.Join(relPath, member)
				edges = append(edges, models.DependencyEdge{
					From:    relPath,
					To:      memberPath,
					Kind:    "workspace_member",
					IsLocal: true,
				})
			}
		}

		pathDeps := extractRustPathDeps(content)
		for depName, depPath := range pathDeps {
			resolved := filepath.Join(relPath, depPath)
			edges = append(edges, models.DependencyEdge{
				From:    relPath,
				To:      resolved,
				Kind:    "path_dependency:" + depName,
				IsLocal: true,
			})
		}

		modules = append(modules, node)
		return nil
	})

	return modules, edges
}

func extractWorkspaceMembers(content string) []string {
	var members []string
	inMembers := false
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "members") && strings.Contains(line, "=") {
			inMembers = true
			if idx := strings.Index(line, "["); idx >= 0 {
				line = line[idx:]
			}
		}
		if inMembers {
			line = strings.Trim(line, "[] \t,")
			for _, part := range strings.Split(line, ",") {
				part = strings.Trim(strings.TrimSpace(part), "\"'")
				if part != "" && part != "members" && !strings.Contains(part, "=") {
					members = append(members, part)
				}
			}
			if strings.Contains(line, "]") {
				inMembers = false
			}
		}
	}
	return members
}

func extractRustPathDeps(content string) map[string]string {
	deps := make(map[string]string)
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "path") && strings.Contains(line, "=") && !strings.HasPrefix(line, "#") {
			if idx := strings.Index(line, "="); idx > 0 {
				key := strings.TrimSpace(line[:idx])
				if key == "path" {
					continue
				}
			}
			if strings.Contains(line, "path =") || strings.Contains(line, "path=") {
				pathPart := extractInlineValue(line, "path")
				namePart := line
				if idx := strings.Index(namePart, "="); idx > 0 {
					namePart = strings.TrimSpace(namePart[:idx])
				}
				if pathPart != "" && namePart != "" {
					deps[namePart] = pathPart
				}
			}
		}
	}
	return deps
}

func extractInlineValue(line, key string) string {
	idx := strings.Index(line, key)
	if idx < 0 {
		return ""
	}
	rest := line[idx+len(key):]
	rest = strings.TrimLeft(rest, " =")
	rest = strings.Trim(rest, "\"' ,}")
	return rest
}

// --- Node / TypeScript ---

type NodeScanner struct{}

func (s *NodeScanner) Ecosystem() models.Ecosystem { return models.EcosystemNode }

func (s *NodeScanner) DetectModules(repoRoot string) ([]models.ModuleNode, []models.DependencyEdge) {
	var modules []models.ModuleNode
	var edges []models.DependencyEdge

	_ = filepath.Walk(repoRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			if info != nil && info.IsDir() && shouldSkip(info.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Name() != "package.json" {
			return nil
		}
		dir := filepath.Dir(path)
		relPath, _ := filepath.Rel(repoRoot, dir)
		if relPath == "" {
			relPath = "."
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		var pkg map[string]interface{}
		if err := json.Unmarshal(data, &pkg); err != nil {
			return nil
		}
		name, _ := pkg["name"].(string)
		version, _ := pkg["version"].(string)
		description, _ := pkg["description"].(string)

		eco := models.EcosystemNode
		if hasTSConfig(dir) {
			eco = models.EcosystemTypeScript
		}

		node := models.ModuleNode{
			ID:           uuid.New().String(),
			Name:         name,
			Path:         relPath,
			Ecosystem:    eco,
			ManifestPath: filepath.Join(relPath, "package.json"),
			Version:      version,
			Description:  description,
		}

		if scripts, ok := pkg["scripts"].(map[string]interface{}); ok {
			if _, ok := scripts["build"]; ok {
				node.BuildCmd = "npm run build"
			}
			if _, ok := scripts["test"]; ok {
				node.TestCmd = "npm test"
			}
			if _, ok := scripts["lint"]; ok {
				node.LintCmd = "npm run lint"
			}
		}

		if _, ok := pkg["workspaces"]; ok {
			node.IsWorkspace = true
			node.Role = "workspace root"
		}

		localDeps := extractNodeLocalDeps(pkg)
		for depName, depPath := range localDeps {
			resolved := filepath.Join(relPath, depPath)
			edges = append(edges, models.DependencyEdge{
				From:    relPath,
				To:      resolved,
				Kind:    "dependency:" + depName,
				IsLocal: true,
			})
		}

		modules = append(modules, node)
		return nil
	})

	return modules, edges
}

func hasTSConfig(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "tsconfig.json"))
	return err == nil
}

func extractNodeLocalDeps(pkg map[string]interface{}) map[string]string {
	localDeps := make(map[string]string)
	for _, field := range []string{"dependencies", "devDependencies"} {
		if deps, ok := pkg[field].(map[string]interface{}); ok {
			for name, ver := range deps {
				if v, ok := ver.(string); ok {
					if strings.HasPrefix(v, "file:") || strings.HasPrefix(v, "link:") || strings.HasPrefix(v, "workspace:") {
						path := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(v, "file:"), "link:"), "workspace:")
						if path == "*" || path == "^" {
							continue
						}
						localDeps[name] = path
					}
				}
			}
		}
	}
	return localDeps
}

// --- Dart / Flutter ---

type DartScanner struct{}

func (s *DartScanner) Ecosystem() models.Ecosystem { return models.EcosystemDart }

func (s *DartScanner) DetectModules(repoRoot string) ([]models.ModuleNode, []models.DependencyEdge) {
	var modules []models.ModuleNode
	var edges []models.DependencyEdge

	_ = filepath.Walk(repoRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			if info != nil && info.IsDir() && shouldSkip(info.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Name() != "pubspec.yaml" {
			return nil
		}
		dir := filepath.Dir(path)
		relPath, _ := filepath.Rel(repoRoot, dir)
		if relPath == "" {
			relPath = "."
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		content := string(data)
		name := extractYAMLValue(content, "name")
		version := extractYAMLValue(content, "version")
		description := extractYAMLValue(content, "description")

		isFlutter := strings.Contains(content, "flutter:") && strings.Contains(content, "sdk: flutter")

		node := models.ModuleNode{
			ID:           uuid.New().String(),
			Name:         name,
			Path:         relPath,
			Ecosystem:    models.EcosystemDart,
			ManifestPath: filepath.Join(relPath, "pubspec.yaml"),
			Version:      version,
			Description:  description,
		}

		if isFlutter {
			node.Tags = append(node.Tags, "flutter")
			node.BuildCmd = "flutter build"
			node.TestCmd = "flutter test"
		} else {
			node.BuildCmd = "dart compile"
			node.TestCmd = "dart test"
		}
		node.LintCmd = "dart analyze"

		pathDeps := extractDartPathDeps(content)
		for depName, depPath := range pathDeps {
			resolved := filepath.Join(relPath, depPath)
			edges = append(edges, models.DependencyEdge{
				From:    relPath,
				To:      resolved,
				Kind:    "path_dependency:" + depName,
				IsLocal: true,
			})
		}

		modules = append(modules, node)
		return nil
	})

	return modules, edges
}

func extractDartPathDeps(content string) map[string]string {
	deps := make(map[string]string)
	lines := strings.Split(content, "\n")
	inDeps := false
	currentDep := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "dependencies:" || trimmed == "dev_dependencies:" {
			inDeps = true
			continue
		}
		if inDeps && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") && trimmed != "" {
			inDeps = false
			continue
		}
		if !inDeps {
			continue
		}
		if strings.Contains(trimmed, ":") && !strings.HasPrefix(trimmed, "path:") {
			parts := strings.SplitN(trimmed, ":", 2)
			currentDep = strings.TrimSpace(parts[0])
		}
		if strings.HasPrefix(trimmed, "path:") && currentDep != "" {
			pathVal := strings.TrimSpace(strings.TrimPrefix(trimmed, "path:"))
			deps[currentDep] = pathVal
			currentDep = ""
		}
	}
	return deps
}

// --- Python ---

type PythonScanner struct{}

func (s *PythonScanner) Ecosystem() models.Ecosystem { return models.EcosystemPython }

func (s *PythonScanner) DetectModules(repoRoot string) ([]models.ModuleNode, []models.DependencyEdge) {
	var modules []models.ModuleNode
	var edges []models.DependencyEdge

	manifestNames := []string{"pyproject.toml", "setup.py", "setup.cfg"}

	_ = filepath.Walk(repoRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			if info != nil && info.IsDir() && shouldSkip(info.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		found := false
		for _, m := range manifestNames {
			if info.Name() == m {
				found = true
				break
			}
		}
		if !found {
			return nil
		}
		dir := filepath.Dir(path)
		relPath, _ := filepath.Rel(repoRoot, dir)
		if relPath == "" {
			relPath = "."
		}
		for _, existing := range modules {
			if existing.Path == relPath {
				return nil
			}
		}

		data, _ := os.ReadFile(path)
		content := string(data)
		name := extractTOMLValue(content, "name")
		if name == "" {
			name = filepath.Base(dir)
		}
		version := extractTOMLValue(content, "version")

		node := models.ModuleNode{
			ID:           uuid.New().String(),
			Name:         name,
			Path:         relPath,
			Ecosystem:    models.EcosystemPython,
			ManifestPath: filepath.Join(relPath, info.Name()),
			Version:      version,
			TestCmd:      "pytest",
			LintCmd:      "ruff check .",
		}
		if _, err := os.Stat(filepath.Join(dir, "requirements.txt")); err == nil {
			node.Tags = append(node.Tags, "requirements.txt")
		}
		modules = append(modules, node)
		return nil
	})

	return modules, edges
}

// --- Helpers ---

func extractTOMLValue(content, key string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, key) && strings.Contains(line, "=") {
			parts := strings.SplitN(line, "=", 2)
			if strings.TrimSpace(parts[0]) == key {
				return strings.Trim(strings.TrimSpace(parts[1]), "\"'")
			}
		}
	}
	return ""
}

func extractYAMLValue(content, key string) string {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, key+":") {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, key+":"))
			return strings.Trim(val, "\"'")
		}
	}
	return ""
}

func shouldSkip(name string) bool {
	skip := map[string]bool{
		".git": true, "node_modules": true, ".dart_tool": true,
		"target": true, "vendor": true, "__pycache__": true,
		".venv": true, "venv": true, ".axoflow": true,
		"build": true, "dist": true, ".next": true,
		".nuxt": true, "coverage": true, ".cache": true,
	}
	return skip[name]
}
