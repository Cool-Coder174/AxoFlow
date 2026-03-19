package app

import (
	"fmt"
	"os"

	"github.com/axoflow/axoflow/internal/adapters"
	"github.com/axoflow/axoflow/internal/config"
	"github.com/axoflow/axoflow/internal/db"
)

type App struct {
	Config   config.Config
	Store    *db.Store
	Registry *adapters.Registry
	RepoRoot string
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

	a := &App{
		Config:   cfg,
		Registry: registry,
		RepoRoot: repoRoot,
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
