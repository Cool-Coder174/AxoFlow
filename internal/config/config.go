package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/axoflow/axoflow/internal/models"
)

const (
	ConfigDir  = ".axoflow"
	ConfigFile = "config.json"
	DBFile     = "axoflow.db"
)

type Config struct {
	Version         string           `json:"version"`
	DefaultAdapter  string           `json:"default_adapter"`
	Policy          models.Policy    `json:"policy"`
	ScanOnInit      bool             `json:"scan_on_init"`
	LLM             LLMConfig        `json:"llm"`
	Workspaces      []WorkspaceEntry `json:"workspaces,omitempty"`
	PlannerStrategy string           `json:"planner_strategy,omitempty"`
	StemmerType     string           `json:"stemmer,omitempty"`
}

// LLMConfig holds LLM provider settings.
type LLMConfig struct {
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	Endpoint string `json:"endpoint,omitempty"`
}

// WorkspaceEntry is a saved workspace path.
type WorkspaceEntry struct {
	Path       string    `json:"path"`
	Name       string    `json:"name"`
	AddedAt    time.Time `json:"added_at"`
	LastUsedAt time.Time `json:"last_used_at"`
}

func DefaultConfig() Config {
	return Config{
		Version:         "0.3.0",
		DefaultAdapter:  "cursor-agent",
		ScanOnInit:      true,
		PlannerStrategy: "deterministic",
		StemmerType:     "simple",
		LLM: LLMConfig{
			Endpoint: "http://localhost:11434",
		},
		Policy: models.Policy{
			RequireApproval:  true,
			BlockDestructive: true,
			LocalOnly:        true,
		},
	}
}

func ConfigDirPath(repoRoot string) string {
	return filepath.Join(repoRoot, ConfigDir)
}

func ConfigFilePath(repoRoot string) string {
	return filepath.Join(repoRoot, ConfigDir, ConfigFile)
}

func DBPath(repoRoot string) string {
	return filepath.Join(repoRoot, ConfigDir, DBFile)
}

func Load(repoRoot string) (Config, error) {
	path := ConfigFilePath(repoRoot)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultConfig(), nil
		}
		return Config{}, err
	}
	cfg := DefaultConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func Save(repoRoot string, cfg Config) error {
	dir := ConfigDirPath(repoRoot)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ConfigFilePath(repoRoot), data, 0o644)
}

func Exists(repoRoot string) bool {
	_, err := os.Stat(ConfigFilePath(repoRoot))
	return err == nil
}

func FindRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	wd, _ := os.Getwd()
	return wd, nil
}
