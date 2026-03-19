package app

import (
	"fmt"
	"os"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/config"
	"github.com/axoflow/axoflow/internal/db"
	"github.com/axoflow/axoflow/internal/llm"
	"github.com/axoflow/axoflow/internal/workspace"
)

type App struct {
	Config       config.Config
	Store        *db.Store
	Registry     *adapters.Registry
	LLMRegistry  *llm.Registry
	WorkspaceMgr *workspace.Manager
	RepoRoot     string
}

func Initialize() (*App, error) {
	repoRoot, err := config.FindRepoRoot()
	if err != nil {
		return nil, fmt.Errorf("find repo root: %w", err)
	}

	cfg, err := config.Load(repoRoot)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	registry := adapters.DefaultRegistry()

	llmReg := llm.DefaultRegistry(llm.ProviderConfig{
		Type:     cfg.LLM.Provider,
		Model:    cfg.LLM.Model,
		Endpoint: cfg.LLM.Endpoint,
	})

	wsMgr := workspace.New(repoRoot)
	for _, ws := range cfg.Workspaces {
		_ = wsMgr.Add(ws.Path)
	}

	a := &App{
		Config:       cfg,
		Registry:     registry,
		LLMRegistry:  llmReg,
		WorkspaceMgr: wsMgr,
		RepoRoot:     repoRoot,
	}

	if config.Exists(repoRoot) {
		dbPath := config.DBPath(repoRoot)
		store, err := db.Open(dbPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not open database: %v\n", err)
		} else {
			a.Store = store
		}
	}

	return a, nil
}

func (a *App) Close() {
	if a.Store != nil {
		a.Store.Close()
	}
}

func (a *App) EnsureStore() error {
	if a.Store != nil {
		return nil
	}
	dbPath := config.DBPath(a.RepoRoot)
	store, err := db.Open(dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	a.Store = store
	return nil
}

// SaveConfig persists the current config to disk.
func (a *App) SaveConfig() error {
	// Sync workspace list to config
	a.Config.Workspaces = nil
	for _, ws := range a.WorkspaceMgr.Workspaces {
		a.Config.Workspaces = append(a.Config.Workspaces, config.WorkspaceEntry{
			Path:       ws.Path,
			Name:       ws.Name,
			AddedAt:    ws.AddedAt,
			LastUsedAt: ws.LastUsedAt,
		})
	}

	// Sync LLM config
	if name := a.LLMRegistry.ActiveName(); name != "" {
		a.Config.LLM.Provider = name
		a.Config.LLM.Model = a.LLMRegistry.ActiveModel()
	}

	return config.Save(a.RepoRoot, a.Config)
}
