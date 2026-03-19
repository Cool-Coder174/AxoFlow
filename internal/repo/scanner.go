package repo

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/axoflow/axoflow/internal/models"
	"github.com/google/uuid"
)

var langSignals = map[string][]string{
	"Go":         {"go.mod", "go.sum", "*.go"},
	"TypeScript": {"tsconfig.json", "*.ts", "*.tsx"},
	"JavaScript": {"package.json", "*.js", "*.jsx"},
	"Python":     {"pyproject.toml", "setup.py", "requirements.txt", "*.py"},
	"Rust":       {"Cargo.toml", "*.rs"},
	"Java":       {"pom.xml", "build.gradle", "*.java"},
	"C#":         {"*.csproj", "*.sln", "*.cs"},
	"Ruby":       {"Gemfile", "*.rb"},
	"PHP":        {"composer.json", "*.php"},
	"Swift":      {"Package.swift", "*.swift"},
}

var frameworkSignals = map[string][]string{
	"React":      {"react", "next", "gatsby"},
	"Vue":        {"vue", "nuxt"},
	"Angular":    {"@angular/core"},
	"Express":    {"express"},
	"FastAPI":    {"fastapi"},
	"Django":     {"django"},
	"Flask":      {"flask"},
	"Rails":      {"rails"},
	"Spring":     {"spring-boot"},
	"Gin":        {"gin-gonic"},
	"Fiber":      {"gofiber"},
	"Cobra":      {"spf13/cobra"},
	"BubbleTea":  {"charmbracelet/bubbletea"},
}

var packageManagers = map[string]string{
	"package-lock.json": "npm",
	"yarn.lock":         "yarn",
	"pnpm-lock.yaml":   "pnpm",
	"bun.lockb":        "bun",
	"go.sum":           "go modules",
	"Cargo.lock":       "cargo",
	"Pipfile.lock":     "pipenv",
	"poetry.lock":      "poetry",
	"Gemfile.lock":     "bundler",
	"composer.lock":    "composer",
}

var monorepoSignals = []string{
	"lerna.json", "pnpm-workspace.yaml", "nx.json", "turbo.json",
	"rush.json", "packages", "apps",
}

var interestingFiles = []string{
	"README.md", "LICENSE", "Makefile", "Dockerfile", "docker-compose.yml",
	".env.example", ".github", ".gitignore", "CONTRIBUTING.md",
	"Taskfile.yml", "justfile", ".editorconfig", ".prettierrc",
	".eslintrc.json", "biome.json",
}

func Scan(dir string) (models.RepoProfile, error) {
	profile := models.RepoProfile{
		ID:        uuid.New().String(),
		Path:      dir,
		Name:      filepath.Base(dir),
		ScannedAt: time.Now(),
	}

	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		profile.IsGit = true
		profile.GitRemote = detectGitRemote(dir)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return profile, fmt.Errorf("read dir: %w", err)
	}

	var topNames []string
	for _, e := range entries {
		topNames = append(topNames, e.Name())
	}

	profile.Languages = detectLanguages(dir, topNames)
	profile.Frameworks = detectFrameworks(dir, topNames)
	profile.PackageManager = detectPackageManager(topNames)
	profile.IsMonorepo = detectMonorepo(dir, topNames)
	profile.TopFiles = detectInterestingFiles(topNames)
	profile.BuildCmd = inferBuildCmd(dir, topNames, profile.Languages)
	profile.TestCmd = inferTestCmd(dir, topNames, profile.Languages)
	profile.LintCmd = inferLintCmd(dir, topNames, profile.Languages)
	profile.DevCmd = inferDevCmd(dir, topNames)
	profile.Fingerprint = stableFingerprint(dir, topNames, profile.GitRemote)

	return profile, nil
}

func detectLanguages(dir string, topNames []string) []string {
	seen := make(map[string]bool)
	nameSet := toSet(topNames)

	for lang, signals := range langSignals {
		for _, sig := range signals {
			if strings.Contains(sig, "*") {
				pattern := filepath.Join(dir, sig)
				matches, _ := filepath.Glob(pattern)
				if len(matches) > 0 {
					seen[lang] = true
					break
				}
			} else if nameSet[sig] {
				seen[lang] = true
				break
			}
		}
	}

	var langs []string
	for l := range seen {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	return langs
}

func detectFrameworks(dir string, topNames []string) []string {
	var frameworks []string
	nameSet := toSet(topNames)

	pkgContent := ""
	if nameSet["package.json"] {
		data, err := os.ReadFile(filepath.Join(dir, "package.json"))
		if err == nil {
			pkgContent = string(data)
		}
	}

	goModContent := ""
	if nameSet["go.mod"] {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil {
			goModContent = string(data)
		}
	}

	reqContent := ""
	if nameSet["requirements.txt"] {
		data, err := os.ReadFile(filepath.Join(dir, "requirements.txt"))
		if err == nil {
			reqContent = string(data)
		}
	}

	pyprojectContent := ""
	if nameSet["pyproject.toml"] {
		data, err := os.ReadFile(filepath.Join(dir, "pyproject.toml"))
		if err == nil {
			pyprojectContent = string(data)
		}
	}

	combined := pkgContent + goModContent + reqContent + pyprojectContent

	for fw, keywords := range frameworkSignals {
		for _, kw := range keywords {
			if strings.Contains(strings.ToLower(combined), strings.ToLower(kw)) {
				frameworks = append(frameworks, fw)
				break
			}
		}
	}

	sort.Strings(frameworks)
	return frameworks
}

func detectPackageManager(topNames []string) string {
	nameSet := toSet(topNames)
	for file, pm := range packageManagers {
		if nameSet[file] {
			return pm
		}
	}
	return ""
}

func detectMonorepo(dir string, topNames []string) bool {
	nameSet := toSet(topNames)
	for _, sig := range monorepoSignals {
		if nameSet[sig] {
			return true
		}
	}
	if nameSet["packages"] {
		info, err := os.Stat(filepath.Join(dir, "packages"))
		if err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

func detectInterestingFiles(topNames []string) []string {
	nameSet := toSet(topNames)
	var found []string
	for _, f := range interestingFiles {
		if nameSet[f] {
			found = append(found, f)
		}
	}
	return found
}

func inferBuildCmd(dir string, topNames []string, langs []string) string {
	nameSet := toSet(topNames)
	if nameSet["Makefile"] {
		return "make build"
	}
	for _, l := range langs {
		switch l {
		case "Go":
			return "go build ./..."
		case "TypeScript", "JavaScript":
			if nameSet["package.json"] {
				return "npm run build"
			}
		case "Rust":
			return "cargo build"
		case "Python":
			return "python -m build"
		}
	}
	return ""
}

func inferTestCmd(dir string, topNames []string, langs []string) string {
	nameSet := toSet(topNames)
	if nameSet["Makefile"] {
		return "make test"
	}
	for _, l := range langs {
		switch l {
		case "Go":
			return "go test ./..."
		case "TypeScript", "JavaScript":
			return "npm test"
		case "Rust":
			return "cargo test"
		case "Python":
			return "pytest"
		}
	}
	return ""
}

func inferLintCmd(dir string, topNames []string, langs []string) string {
	nameSet := toSet(topNames)
	if nameSet["biome.json"] {
		return "npx biome check"
	}
	if nameSet[".eslintrc.json"] || nameSet[".eslintrc.js"] {
		return "npx eslint ."
	}
	for _, l := range langs {
		switch l {
		case "Go":
			return "golangci-lint run"
		case "Rust":
			return "cargo clippy"
		case "Python":
			return "ruff check ."
		}
	}
	return ""
}

func inferDevCmd(dir string, topNames []string) string {
	nameSet := toSet(topNames)
	if nameSet["package.json"] {
		return "npm run dev"
	}
	return ""
}

func detectGitRemote(dir string) string {
	configPath := filepath.Join(dir, ".git", "config")
	data, err := os.ReadFile(configPath)
	if err != nil {
		return ""
	}
	inOrigin := false
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == `[remote "origin"]` {
			inOrigin = true
			continue
		}
		if inOrigin && strings.HasPrefix(trimmed, "[") {
			break
		}
		if inOrigin && strings.HasPrefix(trimmed, "url = ") {
			return strings.TrimPrefix(trimmed, "url = ")
		}
	}
	return ""
}

func stableFingerprint(dir string, topNames []string, gitRemote string) string {
	h := sha256.New()
	if gitRemote != "" {
		h.Write([]byte("remote:" + gitRemote))
	} else {
		h.Write([]byte("path:" + dir))
	}
	manifests := []string{
		"go.mod", "Cargo.toml", "package.json", "pubspec.yaml",
		"pyproject.toml", "setup.py", "Makefile",
	}
	sort.Strings(topNames)
	for _, n := range topNames {
		for _, m := range manifests {
			if n == m {
				h.Write([]byte("manifest:" + n))
				break
			}
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:16]
}

func toSet(names []string) map[string]bool {
	s := make(map[string]bool, len(names))
	for _, n := range names {
		s[n] = true
	}
	return s
}

func FormatProfile(p models.RepoProfile) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("  Repository:  %s\n", p.Name))
	b.WriteString(fmt.Sprintf("  Path:        %s\n", p.Path))
	b.WriteString(fmt.Sprintf("  Git:         %v\n", p.IsGit))
	if p.GitRemote != "" {
		b.WriteString(fmt.Sprintf("  Remote:      %s\n", p.GitRemote))
	}
	if len(p.Languages) > 0 {
		b.WriteString(fmt.Sprintf("  Languages:   %s\n", strings.Join(p.Languages, ", ")))
	}
	if len(p.Frameworks) > 0 {
		b.WriteString(fmt.Sprintf("  Frameworks:  %s\n", strings.Join(p.Frameworks, ", ")))
	}
	if p.PackageManager != "" {
		b.WriteString(fmt.Sprintf("  Pkg Manager: %s\n", p.PackageManager))
	}
	if p.BuildCmd != "" {
		b.WriteString(fmt.Sprintf("  Build:       %s\n", p.BuildCmd))
	}
	if p.TestCmd != "" {
		b.WriteString(fmt.Sprintf("  Test:        %s\n", p.TestCmd))
	}
	if p.LintCmd != "" {
		b.WriteString(fmt.Sprintf("  Lint:        %s\n", p.LintCmd))
	}
	if p.IsMonorepo {
		b.WriteString("  Monorepo:    yes\n")
	}
	if len(p.TopFiles) > 0 {
		b.WriteString(fmt.Sprintf("  Key files:   %s\n", strings.Join(p.TopFiles, ", ")))
	}
	b.WriteString(fmt.Sprintf("  Fingerprint: %s\n", p.Fingerprint))
	return b.String()
}
